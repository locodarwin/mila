package httpapi

// Settings, Admin, Editing: which in-browser editor for Word and Excel files
// this server offers (MILA_EDITOR), installing and updating WordCraft and
// GridCraft as mila office install does, and checking the editor from the
// server. The setting itself stays in the environment, like every other.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/locodarwin/mila/server/internal/authz"
	"github.com/locodarwin/mila/server/internal/collabora"
	"github.com/locodarwin/mila/server/internal/config"
	"github.com/locodarwin/mila/server/internal/httpapi/api"
	"github.com/locodarwin/mila/server/internal/office"
)

// editing is what the page shows of the editor, and the editors' install.
type editing struct {
	editor, from string
	ignored      []string
	baseURL      string
	officeOrigin string
	officeListen string
	officeDir    string
	collaboraURL string
	install      func(ctx context.Context, in office.Installer) error

	mu       sync.Mutex
	state    api.EditorInstallState
	message  string
	started  time.Time
	finished time.Time
}

func newEditing(d Deps, editor string) *editing {
	e := &editing{
		editor: editor, from: d.EditorFrom, ignored: d.EditorIgnored, baseURL: d.BaseURL,
		officeOrigin: d.OfficeOrigin, officeListen: d.OfficeListen, officeDir: d.OfficeDir,
		collaboraURL: strings.TrimRight(d.CollaboraURL, "/"),
		install:      d.OfficeInstall,
		state:        api.EditorInstallStateIdle,
	}
	if e.install == nil {
		e.install = func(ctx context.Context, in office.Installer) error { return in.Install(ctx, office.Pinned) }
	}
	if e.baseURL == "" {
		e.baseURL = d.Origin
	}
	return e
}

// officeNames are what the editors are called on the page.
var officeNames = map[string]string{"wordcraft": "WordCraft", "gridcraft": "GridCraft"}

func officeName(app string) string {
	if n := officeNames[app]; n != "" {
		return n
	}
	return app
}

// editingAdmin is the caller, when they may use Settings, Admin, Editing.
func (h *handlers) editingAdmin(w http.ResponseWriter, r *http.Request) bool {
	a := h.requireUser(w, r)
	if a == nil {
		return false
	}
	if err := h.acc.InstanceAccess(r.Context(), a.User.ID, authz.ManageEditors); err != nil {
		h.fail(w, r, err)
		return false
	}
	return true
}

func (e *editing) installState() api.EditorInstall {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := api.EditorInstall{State: e.state, Message: e.message}
	if !e.started.IsZero() {
		at := e.started
		out.StartedAt = &at
	}
	if !e.finished.IsZero() {
		at := e.finished
		out.FinishedAt = &at
	}
	return out
}

func (h *handlers) GetEditing(w http.ResponseWriter, r *http.Request) {
	if !h.editingAdmin(w, r) {
		return
	}
	e := h.editing
	out := api.EditingStatus{
		Editor: api.EditingStatusEditor(e.editor), From: e.from, Ignored: e.ignored, BaseUrl: e.baseURL,
	}
	if out.Ignored == nil {
		out.Ignored = []string{}
	}
	switch e.editor {
	case config.EditorWordCraft:
		// Read again, for editors installed by mila office install since.
		if h.officeSite != nil {
			if err := h.officeSite.Reload(); err != nil {
				h.log.Warn("reading the installed editors", "err", err)
			}
		}
		wc := &api.EditingWordCraft{Origin: e.officeOrigin, Listen: e.officeListen, Install: e.installState()}
		for _, st := range office.Status(e.officeDir) {
			wc.Apps = append(wc.Apps, api.EditorApp{App: st.App, Name: officeName(st.App), Installed: st.Version, Pinned: st.Pinned})
		}
		out.Wordcraft = wc
	case config.EditorCollabora:
		c := &api.EditingCollabora{Url: e.collaboraURL}
		if h.collabora != nil {
			if n := h.collabora.lastCall.Load(); n != 0 {
				at := time.Unix(0, n).UTC()
				c.LastCall = &at
			}
		}
		out.Collabora = c
	}
	writeJSON(w, http.StatusOK, out)
}

// installTime is the most an install from the page may take.
const installTime = 30 * time.Minute

func (h *handlers) InstallEditors(w http.ResponseWriter, r *http.Request) {
	if !h.editingAdmin(w, r) {
		return
	}
	e := h.editing
	if e.editor != config.EditorWordCraft {
		writeError(w, http.StatusConflict, "not_wordcraft", "Install is for WordCraft and GridCraft, and they aren't this Mila's editor. Set MILA_EDITOR=wordcraft and restart Mila first.")
		return
	}
	e.mu.Lock()
	if e.state == api.EditorInstallStateRunning {
		e.mu.Unlock()
		writeError(w, http.StatusConflict, "running", "An install is already under way.")
		return
	}
	e.state, e.message, e.started, e.finished = api.EditorInstallStateRunning, "Starting", time.Now().UTC(), time.Time{}
	e.mu.Unlock()
	go h.runInstall()
	writeJSON(w, http.StatusAccepted, e.installState())
}

// runInstall installs the editors on its own, apart from the request,
// saying how it goes in the install's message, and serves them once done.
func (h *handlers) runInstall() {
	e := h.editing
	ctx, cancel := context.WithTimeout(context.Background(), installTime)
	defer cancel()
	say := func(msg string) {
		e.mu.Lock()
		e.message = msg
		e.mu.Unlock()
	}
	in := office.Installer{Dir: e.officeDir, Progress: func(rel office.Release, step office.Step, done, total int64) {
		name := officeName(rel.App) + " " + rel.Version
		switch step {
		case office.Downloading:
			switch {
			case total > 0:
				say(fmt.Sprintf("Downloading %s: %d of %d MB", name, done>>20, (total+(1<<20)-1)>>20))
			case done > 0:
				say(fmt.Sprintf("Downloading %s: %d MB", name, done>>20))
			default:
				say("Downloading " + name)
			}
		case office.Unpacking:
			say("Unpacking " + name)
		case office.Done:
			say("Installed " + name)
		}
	}}
	err := func() (err error) {
		defer func() {
			if p := recover(); p != nil {
				err = fmt.Errorf("the install stopped: %v", p)
			}
		}()
		return e.install(ctx, in)
	}()
	if err == nil && h.officeSite != nil {
		err = h.officeSite.Reload()
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.finished = time.Now().UTC()
	if err != nil {
		h.log.Warn("installing the Word and Excel editors", "err", err)
		e.state, e.message = api.EditorInstallStateFailed, installFailure(err)
		return
	}
	var names []string
	for _, st := range office.Status(e.officeDir) {
		if st.Version != "" {
			names = append(names, officeName(st.App)+" "+st.Version)
		}
	}
	e.state, e.message = api.EditorInstallStateDone, "Installed "+strings.Join(names, " and ")+". Files opens Word and Excel files in them now."
}

// installFailure says plainly why an install failed, and what to try.
func installFailure(err error) string {
	var urlErr *url.Error
	var opErr *net.OpError
	var dnsErr *net.DNSError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "The download took longer than half an hour, so Mila stopped it. Try again, or install them at the server with mila office install --from <folder>, from a folder holding the two zips."
	case strings.Contains(err.Error(), "sha256"):
		return "A download didn't match the checksum this Mila pins, so it wasn't installed. " + err.Error()
	case errors.As(err, &urlErr) || errors.As(err, &opErr) || errors.As(err, &dnsErr):
		return "Mila couldn't download the editors from GitHub: " + err.Error() + ". Check that this server can reach github.com, or install them at the server with mila office install --from <folder>, from a folder holding the two zips."
	case strings.Contains(err.Error(), ": 404 "), strings.Contains(err.Error(), ": 403 "), strings.Contains(err.Error(), ": 5"):
		return "GitHub didn't hand over the editors: " + err.Error() + ". Try again later."
	}
	return "Installing failed: " + err.Error()
}

// checkClient is how the check reaches the editors: a short wait, and no
// following a redirect to somewhere else.
var checkClient = &http.Client{
	Timeout: 10 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 || req.URL.Host != via[0].URL.Host {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

func (h *handlers) CheckEditor(w http.ResponseWriter, r *http.Request) {
	if !h.editingAdmin(w, r) {
		return
	}
	var out api.EditorCheck
	switch h.editing.editor {
	case config.EditorWordCraft:
		out = h.checkWordCraft(r.Context())
	case config.EditorCollabora:
		out = h.checkCollabora(r.Context())
	default:
		writeError(w, http.StatusConflict, "no_editor", "This Mila has no editor for Word and Excel files to check.")
		return
	}
	out.Ok = true
	for _, f := range out.Findings {
		if f.State != api.Ok {
			out.Ok = false
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func finding(state api.EditorFindingState, format string, a ...any) api.EditorFinding {
	return api.EditorFinding{State: state, What: fmt.Sprintf(format, a...)}
}

// fetchPage asks for an address from the server, saying in words what went
// wrong; it gives the body's start when it answered 200.
func fetchPage(ctx context.Context, address string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return "", err
	}
	res, err := checkClient.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return "", err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("it answered %s", res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	return string(body), err
}

func (h *handlers) checkWordCraft(ctx context.Context) api.EditorCheck {
	e := h.editing
	out := api.EditorCheck{}
	add := func(f api.EditorFinding) { out.Findings = append(out.Findings, f) }
	origin := e.officeOrigin
	if body, err := fetchPage(ctx, origin+"/relay.html"); err != nil {
		add(finding(api.Problem, "From this server, %s didn't answer: %v. Check that the name leads to this server, and that a proxy in front passes it on to Mila with its Host header.", origin, err))
	} else if !strings.Contains(body, `name="mila-origin"`) {
		add(finding(api.Problem, "%s answered, but not with Mila's editors. A proxy in front may send that name somewhere else.", origin))
	} else {
		add(finding(api.Ok, "The editors' address, %s, answers from this server.", origin))
	}
	for _, st := range office.Status(e.officeDir) {
		name := officeName(st.App)
		switch {
		case st.Version == "":
			add(finding(api.Problem, "%s isn't installed. Install puts it in place.", name))
			continue
		case st.Version != st.Pinned:
			add(finding(api.Problem, "%s %s is installed, and this Mila was tested with %s. Update installs that one.", name, st.Version, st.Pinned))
		default:
			add(finding(api.Ok, "%s %s is installed, the version this Mila was tested with.", name, st.Version))
		}
		if _, err := fetchPage(ctx, origin+"/"+st.App+"/"); err != nil {
			add(finding(api.Problem, "%s didn't answer at %s/%s/: %v.", name, origin, st.App, err))
		}
	}
	return out
}

func (h *handlers) checkCollabora(ctx context.Context) api.EditorCheck {
	e := h.editing
	out := api.EditorCheck{}
	add := func(f api.EditorFinding) { out.Findings = append(out.Findings, f) }
	// A fetch of its own, apart from the one WOPI calls use and keep.
	info, err := collabora.NewDiscovery(e.collaboraURL).Info(ctx)
	if err != nil {
		reason := err.Error()
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			reason = urlErr.Err.Error()
		}
		reason = strings.TrimPrefix(reason, collabora.ErrUnavailable.Error()+": ")
		add(finding(api.Problem, "From this server, Collabora didn't answer at %s/hosting/discovery: %s. Check that it's running and that this server can reach that address.", e.collaboraURL, reason))
		return out
	}
	add(finding(api.Ok, "Collabora answers at %s.", e.collaboraURL))
	if name, version, err := collabora.Capabilities(ctx, e.collaboraURL); err == nil && version != "" {
		v := strings.TrimSpace(name + " " + version)
		out.Version = &v
		add(finding(api.Ok, "It is %s.", v))
	} else {
		add(finding(api.Unknown, "It didn't say which version it is."))
	}
	word, excel := info.Actions["docx"].Edit != "", info.Actions["xlsx"].Edit != ""
	switch {
	case word && excel:
		add(finding(api.Ok, "It edits Word and Excel files."))
	case word:
		add(finding(api.Problem, "It edits Word files but not Excel files."))
	case excel:
		add(finding(api.Problem, "It edits Excel files but not Word files."))
	default:
		add(finding(api.Problem, "It says it edits neither Word nor Excel files."))
	}
	proof := info.Proof != nil
	out.ProofKey = &proof
	if proof {
		add(finding(api.Ok, "It publishes a proof key, and Mila checks every call it makes with it."))
	} else {
		add(finding(api.Problem, "It publishes no proof key, so Mila can't tell its calls from anyone else's who holds an access token. Collabora publishes one unless its proof key file is missing."))
	}
	if h.collabora != nil && h.collabora.lastCall.Load() != 0 {
		add(finding(api.Ok, "It has called Mila back since Mila started, so Mila's address is among its allowed hosts."))
	} else {
		add(finding(api.Unknown, "It hasn't called Mila back since Mila started, so whether %s is among its allowed hosts (aliasgroup1) can't be told yet. Open a Word or Excel file in Files to find out.", e.baseURL))
	}
	return out
}
