// Package linkimage fetches an image from another site's address, once, so
// that Mila can keep it as an attachment and serve it itself. Pages never
// load an image from another site (the CSP allows only Mila's own), since
// that would tell the site who reads the page and when.
//
// Anyone who can write to a task or page can make the server fetch an
// address, so the fetch is kept to web servers on the public internet, as
// webhooks are (internal/webhooks/address.go): ports 80 and 443 only, never
// one of this server's own addresses; every address a name answers with is
// checked before it is dialed, and the address dialed is the one checked;
// each redirect is checked again, and only a few are followed. An address
// the operator allows inside the network is reached only by an address that
// names it, never by a redirect. A failure says no more than that the image
// could not be fetched, so the answers map nothing. Only images are kept,
// known by their bytes, never by the name or the type the site claims.
package linkimage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/locodarwin/mila/server/internal/files"
	"github.com/locodarwin/mila/server/internal/webhooks"
)

const (
	// MaxRedirects is how many times a site may send the fetch on.
	MaxRedirects = 3
	// Timeout is how long a fetch may take in all, bytes included.
	Timeout = 20 * time.Second
	// maxURL is the longest address taken.
	maxURL = 2048
)

// Types are the image types Mila shows, as the app's IMAGE_TYPES has them.
var Types = []string{"image/png", "image/jpeg", "image/gif", "image/webp", "image/svg+xml"}

// Error is a fetch that failed, with words for people.
type Error struct {
	// Code says what went wrong, for a program: invalid (not an address
	// that can be fetched), refused (an address Mila does not fetch from,
	// as the address itself shows), unfetchable (anything that went wrong
	// on the way, said no more precisely), not_image or too_large.
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

func fail(code, msg string) *Error { return &Error{Code: code, Message: msg} }

var (
	errRefused  = errors.New("refused address")
	errTooMany  = errors.New("too many redirects")
	errBadRedir = errors.New("redirected to an address that is not fetched")
)

// refused and unfetchable are the answers for an address Mila won't fetch
// from, and for anything that failed on the way.
var (
	refused     = fail("refused", "Mila can't fetch images from that address. It fetches them from web sites on the internet.")
	unfetchable = fail("unfetchable", "Mila couldn't fetch an image from that address.")
)

// hops notes, for one fetch, whether it has been sent on: an address the
// operator allows is reached only before.
type hops struct{ redirected atomic.Bool }

type hopsKey struct{}

// direct says whether a fetch's next connection is for the address it was
// given, not one a site sent it to.
func direct(ctx context.Context) bool {
	h, _ := ctx.Value(hopsKey{}).(*hops)
	return h == nil || !h.redirected.Load()
}

// Fetcher fetches images. Its zero value is not usable: make one with New.
type Fetcher struct {
	allow   map[netip.AddrPort]bool
	resolve func(ctx context.Context, host string) ([]netip.Addr, error)
	// own lists this server's own addresses, never fetched from.
	own func() []netip.Addr
	// internet stands in for sites on the internet, in tests alone.
	internet map[netip.AddrPort]bool
	client   *http.Client
	// Timeout bounds each fetch; Timeout unless a test sets it.
	Timeout time.Duration
}

// New makes a Fetcher. allow lists addresses inside this server's network
// that it may reach all the same (a test's server, a NAS), each an IP
// address and port.
func New(allow []netip.AddrPort) *Fetcher {
	f := &Fetcher{allow: map[netip.AddrPort]bool{}, internet: map[netip.AddrPort]bool{}, own: ownAddresses, Timeout: Timeout}
	for _, a := range allow {
		f.allow[netip.AddrPortFrom(a.Addr().Unmap(), a.Port())] = true
	}
	f.resolve = func(ctx context.Context, host string) ([]netip.Addr, error) {
		return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	}
	f.client = &http.Client{
		Transport: &http.Transport{
			Proxy:       nil,
			DialContext: f.dial,
			// Every request dials, so each is checked as it connects: a redirect
			// never rides a connection opened for an address it may not reach.
			DisableKeepAlives:      true,
			TLSHandshakeTimeout:    5 * time.Second,
			ResponseHeaderTimeout:  10 * time.Second,
			MaxIdleConns:           4,
			IdleConnTimeout:        30 * time.Second,
			MaxResponseHeaderBytes: 64 << 10,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if h, ok := req.Context().Value(hopsKey{}).(*hops); ok {
				h.redirected.Store(true)
			}
			if len(via) > MaxRedirects {
				return errTooMany
			}
			if _, err := f.check(req.URL, false); err != nil {
				return errBadRedir
			}
			return nil
		},
	}
	return f
}

// SetResolver replaces how names are looked up, for tests.
func (f *Fetcher) SetResolver(r func(ctx context.Context, host string) ([]netip.Addr, error)) {
	f.resolve = r
}

// ownAddresses are the addresses of this server's own network interfaces,
// read afresh each time, as they can change.
func ownAddresses() []netip.Addr {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	out := make([]netip.Addr, 0, len(addrs))
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok {
			if ip, ok := netip.AddrFromSlice(n.IP); ok {
				out = append(out, ip.Unmap())
			}
		}
	}
	return out
}

// webPort says whether a port is one a web server answers on.
func webPort(port uint16) bool { return port == 80 || port == 443 }

// allowed says whether an address may be dialed: a web server's port on the
// internet that is not this server's own, or, for an address given directly
// rather than by a redirect, one the operator named.
func (f *Fetcher) allowed(ip netip.Addr, port uint16, direct bool) bool {
	ip = ip.Unmap()
	ap := netip.AddrPortFrom(ip, port)
	if f.internet[ap] || direct && f.allow[ap] {
		return true
	}
	if !webPort(port) || !webhooks.IsPublic(ip) {
		return false
	}
	for _, own := range f.own() {
		if own == ip {
			return false
		}
	}
	return true
}

// dial looks the host up itself, keeps only the addresses allowed, and
// dials those, so a name that answers with an inside address, or answers
// differently a second time, never reaches inside. The dialer checks the
// address again as the connection opens, the last word.
func (f *Fetcher) dial(ctx context.Context, network, address string) (net.Conn, error) {
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return nil, err
	}
	first := direct(ctx)
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || !f.allowed(ap.Addr(), ap.Port(), first) {
			return errRefused
		}
		return nil
	}}
	var addrs []netip.Addr
	if ip, err := netip.ParseAddr(host); err == nil {
		addrs = []netip.Addr{ip}
	} else if addrs, err = f.resolve(ctx, host); err != nil {
		return nil, err
	}
	last := errRefused
	for _, ip := range addrs {
		if !f.allowed(ip, uint16(port), first) {
			continue
		}
		conn, err := dialer.DialContext(ctx, network, netip.AddrPortFrom(ip.Unmap(), uint16(port)).String())
		if err == nil {
			return conn, nil
		}
		last = err
	}
	return nil, last
}

// check reads an address as it will be fetched: http or https, no name and
// password, and none that is plainly not a web site on the internet (a name
// for the inside of a network, an inside IP address, a port other than 80
// or 443) unless, given directly, the operator allows it.
func (f *Fetcher) check(u *url.URL, direct bool) (*url.URL, error) {
	if u == nil || u.Host == "" || u.Opaque != "" {
		return nil, fail("invalid", "That is not a web address.")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fail("invalid", "Only addresses starting with http:// or https:// can be fetched.")
	}
	if u.User != nil {
		return nil, fail("invalid", "Leave the name and password out of the address.")
	}
	host := strings.ToLower(u.Hostname())
	if webhooks.InsideName(host) {
		return nil, refused
	}
	portText := u.Port()
	if portText == "" {
		portText = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	p, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return nil, fail("invalid", "That is not a web address.")
	}
	port := uint16(p)
	if ip, err := netip.ParseAddr(host); err == nil {
		if !f.allowed(ip, port, direct) {
			return nil, refused
		}
		return u, nil
	}
	// A name on another port can only be one the operator allows, by the
	// address it answers with.
	if !webPort(port) && !f.portAllowed(port, direct) {
		return nil, refused
	}
	return u, nil
}

// portAllowed says whether any address the fetch may reach is on port.
func (f *Fetcher) portAllowed(port uint16, direct bool) bool {
	for ap := range f.internet {
		if ap.Port() == port {
			return true
		}
	}
	if direct {
		for ap := range f.allow {
			if ap.Port() == port {
				return true
			}
		}
	}
	return false
}

// Image is a fetched image, its bytes still to be read.
type Image struct {
	// Body is the image's bytes, from the first; the caller closes it.
	Body io.ReadCloser
	// Mime is its type, from its first bytes.
	Mime string
	// Name is a file name for it, from its address, ending as its type does.
	Name string
}

// Fetch opens the image at raw. The bytes are the caller's to read within
// ctx, which bounds the whole fetch; Fetch itself gives up after f.Timeout.
func (f *Fetcher) Fetch(ctx context.Context, raw string) (*Image, context.CancelFunc, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxURL {
		return nil, nil, fail("invalid", "That is not a web address.")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, nil, fail("invalid", "That is not a web address.")
	}
	u, err := f.check(parsed, true)
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(context.WithValue(ctx, hopsKey{}, &hops{}), f.Timeout)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		cancel()
		return nil, nil, fail("invalid", "That is not a web address.")
	}
	req.Header.Set("Accept", "image/png,image/jpeg,image/gif,image/webp,image/svg+xml;q=0.9,*/*;q=0.1")
	req.Header.Set("User-Agent", "Mila (image fetch)")
	res, err := f.client.Do(req)
	if err != nil {
		cancel()
		return nil, nil, unfetchable
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		_ = res.Body.Close()
		cancel()
		return nil, nil, unfetchable
	}
	head := make([]byte, 512)
	n, err := io.ReadFull(res.Body, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		_ = res.Body.Close()
		cancel()
		return nil, nil, unfetchable
	}
	head = head[:n]
	kind := Sniff(head)
	if kind == "" {
		_ = res.Body.Close()
		cancel()
		return nil, nil, fail("not_image", "That address isn't an image Mila can show: it can be PNG, JPEG, GIF, WebP or SVG.")
	}
	body := struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(head), res.Body), res.Body}
	return &Image{Body: body, Mime: kind, Name: nameOf(res.Request.URL, kind)}, cancel, nil
}

// Sniff is an image's type from its first bytes, or "" for anything that
// is not an image Mila shows.
func Sniff(head []byte) string {
	switch t, _, _ := mime.ParseMediaType(http.DetectContentType(head)); t {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return t
	}
	if isSVG(head) {
		return "image/svg+xml"
	}
	return ""
}

// isSVG says whether a document starts as an SVG does: its root element,
// perhaps after an XML declaration, comments and a doctype.
func isSVG(head []byte) bool {
	s := bytes.TrimPrefix(head, []byte("\xef\xbb\xbf"))
	for {
		s = bytes.TrimLeft(s, " \t\r\n")
		switch {
		case bytes.HasPrefix(s, []byte("<?xml")):
			end := bytes.Index(s, []byte("?>"))
			if end < 0 {
				return false
			}
			s = s[end+2:]
		case bytes.HasPrefix(s, []byte("<!--")):
			end := bytes.Index(s, []byte("-->"))
			if end < 0 {
				return false
			}
			s = s[end+3:]
		case bytes.HasPrefix(s, []byte("<!DOCTYPE")) || bytes.HasPrefix(s, []byte("<!doctype")):
			end := bytes.IndexByte(s, '>')
			if end < 0 {
				return false
			}
			s = s[end+1:]
		default:
			return bytes.HasPrefix(s, []byte("<svg")) && len(s) > 4 && strings.ContainsRune(" \t\r\n>/", rune(s[4]))
		}
	}
}

// extensions are each type's usual file name ending.
var extensions = map[string][]string{
	"image/png":     {".png"},
	"image/jpeg":    {".jpg", ".jpeg"},
	"image/gif":     {".gif"},
	"image/webp":    {".webp"},
	"image/svg+xml": {".svg"},
}

// nameOf is a file name for an image from where it came: the last part of
// its address, ending as its type does.
func nameOf(u *url.URL, kind string) string {
	base := ""
	if u != nil {
		base = path.Base(u.Path)
		if unescaped, err := url.PathUnescape(base); err == nil {
			base = unescaped
		}
	}
	if base == "." || base == "/" {
		base = ""
	}
	ext := strings.ToLower(path.Ext(base))
	for _, e := range extensions[kind] {
		if ext == e {
			return files.CleanName(base)
		}
	}
	base = strings.TrimSuffix(base, path.Ext(base))
	if base == "" {
		base = "image"
	}
	if len(base) > 200 {
		base = base[:200]
	}
	return files.CleanName(base + extensions[kind][0])
}
