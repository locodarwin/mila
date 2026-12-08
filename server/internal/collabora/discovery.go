package collabora

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Action is where Collabora edits and shows one kind of file: the urlsrc of
// its edit and view actions, either of which may be missing.
type Action struct {
	Edit, View string
}

// discoveryXML is the part of discovery.xml Mila reads.
type discoveryXML struct {
	Zones []struct {
		Name string `xml:"name,attr"`
		Apps []struct {
			Name    string `xml:"name,attr"`
			Actions []struct {
				Name   string `xml:"name,attr"`
				Ext    string `xml:"ext,attr"`
				URLSrc string `xml:"urlsrc,attr"`
			} `xml:"action"`
		} `xml:"app"`
	} `xml:"net-zone"`
	Proof *struct {
		Modulus     string `xml:"modulus,attr"`
		Exponent    string `xml:"exponent,attr"`
		OldModulus  string `xml:"oldmodulus,attr"`
		OldExponent string `xml:"oldexponent,attr"`
	} `xml:"proof-key"`
}

// Info is what Mila reads from discovery: each extension's actions, and
// the keys Collabora signs its calls with (Proof, and OldProof while a new
// key takes over), both nil when it publishes none.
type Info struct {
	Actions         map[string]Action
	Proof, OldProof *rsa.PublicKey
}

// ParseDiscovery reads Collabora's discovery.xml: each extension's actions,
// and its proof keys. Actions named by type rather than extension are left
// out, and so is any whose urlsrc is not an http or https URL. A proof key
// that is there but can't be read is an error, never no key.
func ParseDiscovery(r io.Reader) (*Info, error) {
	var d discoveryXML
	dec := xml.NewDecoder(io.LimitReader(r, 4<<20))
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("discovery: %w", err)
	}
	out := map[string]Action{}
	for _, z := range d.Zones {
		for _, app := range z.Apps {
			for _, a := range app.Actions {
				ext := strings.ToLower(a.Ext)
				if ext == "" {
					continue
				}
				u, err := url.Parse(a.URLSrc)
				if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
					continue
				}
				got := out[ext]
				switch a.Name {
				case "edit":
					if got.Edit == "" {
						got.Edit = a.URLSrc
					}
				case "view":
					if got.View == "" {
						got.View = a.URLSrc
					}
				default:
					continue
				}
				out[ext] = got
			}
		}
	}
	if len(out) == 0 {
		return nil, errors.New("discovery: no actions for any extension")
	}
	info := &Info{Actions: out}
	if p := d.Proof; p != nil {
		var err error
		if info.Proof, err = rsaKey(p.Modulus, p.Exponent); err != nil {
			return nil, fmt.Errorf("discovery: proof-key: %w", err)
		}
		if p.OldModulus != "" {
			if info.OldProof, err = rsaKey(p.OldModulus, p.OldExponent); err != nil {
				return nil, fmt.Errorf("discovery: proof-key's old key: %w", err)
			}
		}
	}
	return info, nil
}

// Discovery fetches Collabora's discovery when it is first needed and
// keeps it an hour, or a minute after Collabora failed to answer, so one
// that is down is not asked again on every click. The fetch runs on its
// own, under a timeout of its own, so a caller that gives up neither
// spoils it for others nor holds anyone up; callers that come while it
// runs wait for the same fetch.
type Discovery struct {
	base    string
	client  *http.Client
	now     func() time.Time
	timeout time.Duration

	// refreshGap is how soon after a good fetch Refresh may fetch again.
	refreshGap time.Duration

	mu     sync.Mutex
	info   *Info
	err    error
	until  time.Time
	tried  time.Time
	flight *flight
}

// flight is a fetch under way, which every caller of the moment waits for.
type flight struct {
	done chan struct{}
	info *Info
	err  error
}

// NewDiscovery reads the discovery of the Collabora at base (collabora_url),
// as Mila reaches it. Collabora writes urlsrc with the host the request
// used, so asking at the address browsers use gives addresses they reach.
func NewDiscovery(base string) *Discovery {
	return &Discovery{
		base:    strings.TrimRight(base, "/"),
		client:  &http.Client{},
		now:     time.Now,
		timeout: 10 * time.Second,

		refreshGap: time.Minute,
	}
}

// ErrUnavailable is Collabora not answering its discovery, or answering
// with something that is not one.
var ErrUnavailable = errors.New("collabora's discovery could not be read")

// Actions are the actions of each extension Collabora handles.
func (d *Discovery) Actions(ctx context.Context) (map[string]Action, error) {
	info, err := d.Info(ctx)
	if err != nil {
		return nil, err
	}
	return info.Actions, nil
}

// Info is discovery as kept, or fetched when it is not.
func (d *Discovery) Info(ctx context.Context) (*Info, error) {
	d.mu.Lock()
	if d.now().Before(d.until) {
		info, err := d.info, d.err
		d.mu.Unlock()
		return info, err
	}
	f := d.start()
	d.mu.Unlock()
	return d.wait(ctx, f)
}

// Refresh fetches discovery again, as when a call's proof fails in case
// Collabora's keys changed, unless the last good fetch was under
// refreshGap ago (or the last try, good or not): a stream of bad proofs
// can't make Mila ask Collabora on every call. It says whether it fetched.
func (d *Discovery) Refresh(ctx context.Context) (*Info, bool, error) {
	d.mu.Lock()
	if !d.tried.IsZero() && d.now().Sub(d.tried) < d.refreshGap {
		info, err := d.info, d.err
		d.mu.Unlock()
		if info == nil && err == nil {
			err = ErrUnavailable
		}
		return info, false, err
	}
	f := d.start()
	d.mu.Unlock()
	info, err := d.wait(ctx, f)
	return info, true, err
}

// start is the fetch under way, or a new one; d.mu is held.
func (d *Discovery) start() *flight {
	if d.flight != nil {
		return d.flight
	}
	f := &flight{done: make(chan struct{})}
	d.flight = f
	go d.run(f)
	return f
}

func (d *Discovery) wait(ctx context.Context, f *flight) (*Info, error) {
	select {
	case <-f.done:
		return f.info, f.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// run fetches, keeps what came back, and lets the waiting callers go. A
// fetch that ran out of time is not kept: the next caller tries again.
func (d *Discovery) run(f *flight) {
	ctx, cancel := context.WithTimeout(context.Background(), d.timeout)
	defer cancel()
	info, err := d.fetch(ctx)
	if err != nil {
		err = fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	d.mu.Lock()
	d.flight = nil
	d.tried = d.now()
	switch {
	case err == nil:
		d.info, d.err, d.until = info, nil, d.now().Add(time.Hour)
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled):
		// Not kept.
	default:
		d.info, d.err, d.until = nil, err, d.now().Add(time.Minute)
	}
	d.mu.Unlock()
	f.info, f.err = info, err
	close(f.done)
}

func (d *Discovery) fetch(ctx context.Context) (*Info, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.base+"/hosting/discovery", nil)
	if err != nil {
		return nil, err
	}
	res, err := d.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", res.StatusCode)
	}
	return ParseDiscovery(res.Body)
}

// placeholder is one of WOPI's optional <name=VALUE&> parts of a urlsrc,
// which Collabora's leave out but other WOPI clients write.
var placeholder = regexp.MustCompile(`<[^>]*>`)

// LaunchParams are what the editor's page is told in its address.
type LaunchParams struct {
	// WOPISrc is where Collabora reaches the file: base_url/wopi/files/<id>.
	WOPISrc string
	// Lang is the language of Collabora's menus, as en-US.
	Lang string
}

// ActionURL is the address to post the access token to: urlsrc with the
// WOPISrc and Collabora's UI settings added, and its scheme and host made
// collabora_url's (origin), which Mila's Content-Security-Policy lets it
// frame, should a proxy have answered discovery under another name.
func ActionURL(urlsrc, origin string, p LaunchParams) (string, error) {
	u, err := url.Parse(placeholder.ReplaceAllString(urlsrc, ""))
	if err != nil {
		return "", err
	}
	o, err := url.Parse(origin)
	if err != nil || o.Host == "" {
		return "", fmt.Errorf("collabora_url %q is not an address", origin)
	}
	u.Scheme, u.Host = o.Scheme, o.Host
	q := u.Query()
	q.Set("WOPISrc", p.WOPISrc)
	if p.Lang != "" {
		q.Set("lang", p.Lang)
	}
	// Collabora's own Close, which tells Mila (UI_Close) to go back to the file.
	q.Set("closebutton", "1")
	// Always Collabora's light theme, whatever Mila's scheme: its dark theme
	// draws the page dark too, which is hard to read. SavedUIState=false lets
	// this win over Dark Mode chosen inside Collabora before; it only affects
	// the settings Mila sends here.
	q.Set("darkTheme", "false")
	q.Set("ui_defaults", "SavedUIState=false")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// Capabilities is what Collabora says of itself at /hosting/capabilities:
// its product's name and version, for Settings, Admin, Editing.
func Capabilities(ctx context.Context, base string) (name, version string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/hosting/capabilities", nil)
	if err != nil {
		return "", "", err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("status %d", res.StatusCode)
	}
	var c struct {
		Name    string `json:"productName"`
		Version string `json:"productVersion"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&c); err != nil {
		return "", "", err
	}
	return c.Name, c.Version, nil
}
