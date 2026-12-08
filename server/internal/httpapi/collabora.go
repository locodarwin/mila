package httpapi

// Editing Word and Excel files in Collabora Online, over WOPI. The app asks
// for an editor (OpenInOffice) and posts the access token it gets into a
// frame at Collabora; Collabora then calls Mila back at /wopi/files/<id>
// with that token, outside /api/v1 and without cookies: CheckFileInfo,
// GetFile and PutFile. Every call checks the person's access as it is now,
// so a token is never worth more than their rights at the time.

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/collabora"
	"github.com/locodarwin/mila/server/internal/files"
	"github.com/locodarwin/mila/server/internal/httpapi/api"
	"github.com/locodarwin/mila/server/internal/keyfile"
	"github.com/locodarwin/mila/server/internal/syncer"
)

// collaboraHost is Mila's side of Collabora, when collabora_url is set.
type collaboraHost struct {
	// origin is Collabora's scheme and host, which browsers frame and post to.
	origin    string
	discovery *collabora.Discovery
	signer    *collabora.Signer
	autosaves *collabora.Autosaves
	// sessions are the editors open on each file that can save.
	sessions *collabora.Sessions
	// files is where Collabora reaches a file: base_url/wopi/files/.
	files string
	// self is base_url's scheme and host, as Collabora calls Mila: the start
	// of the address its proofs sign.
	self string
	// postOrigin is Mila's own origin, the only one Collabora may post
	// messages to.
	postOrigin string
	now        func() time.Time
	// lastCall is when Collabora last called with a good token and proof,
	// in Unix nanoseconds, for Settings, Admin, Editing: it says Mila's
	// address is among Collabora's allowed hosts.
	lastCall atomic.Int64
}

// tokenPurpose names the key access tokens are signed with.
const tokenPurpose = "wopi access token"

func newCollaboraHost(collaboraURL, baseURL, origin string, secrets *keyfile.Key) (*collaboraHost, error) {
	if collaboraURL == "" {
		return nil, nil
	}
	if secrets == nil {
		return nil, errors.New("collabora_url needs the data directory's key to sign access tokens")
	}
	key, err := secrets.Derive(tokenPurpose)
	if err != nil {
		return nil, err
	}
	signer, err := collabora.NewSigner(key)
	if err != nil {
		return nil, err
	}
	server := strings.TrimRight(collaboraURL, "/")
	return &collaboraHost{
		origin:     server,
		discovery:  collabora.NewDiscovery(server),
		signer:     signer,
		autosaves:  collabora.NewAutosaves(),
		sessions:   collabora.NewSessions(),
		files:      strings.TrimRight(baseURL, "/") + "/wopi/files/",
		self:       selfOf(baseURL),
		postOrigin: origin,
		now:        time.Now,
	}, nil
}

// selfOf is a base URL's scheme and host, without a default port, as
// Collabora writes the addresses it signs.
func selfOf(baseURL string) string {
	u, err := url.Parse(baseURL)
	if err != nil {
		return strings.TrimRight(baseURL, "/")
	}
	host := u.Host
	if (u.Scheme == "http" && u.Port() == "80") || (u.Scheme == "https" && u.Port() == "443") {
		host = u.Hostname()
	}
	return u.Scheme + "://" + host
}

// langTag is a language as Collabora's lang takes it: en, en-US, pt-BR.
var langTag = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8}){0,3}$`)

// lastModified is a version's time as WOPI writes it, which Collabora
// sends back to ask that nothing newer be overwritten.
func lastModified(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.0000000Z")
}

func (h *handlers) OpenInOffice(w http.ResponseWriter, r *http.Request, workspaceID api.WorkspaceId, fileID api.FileId) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	o := h.collabora
	if o == nil {
		writeError(w, http.StatusNotFound, "not_found", "This Mila has no editor for Word and Excel files set up.")
		return
	}
	// The access token lives as long as the session it was given under.
	if a.Session.ID == "" {
		writeError(w, http.StatusForbidden, "forbidden", "The editor opens from a signed-in browser, not with an API token.")
		return
	}
	var body api.OfficeLaunchRequest
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<10))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "The request body could not be read.")
		return
	}
	if strings.TrimSpace(string(raw)) != "" {
		r.Body = io.NopCloser(strings.NewReader(string(raw)))
		if !h.decode(w, r, &body) {
			return
		}
	}
	lang := "en-US"
	if body.Lang != nil && *body.Lang != "" {
		if !langTag.MatchString(*body.Lang) {
			writeError(w, http.StatusBadRequest, "invalid", "lang must be a language tag, such as en-US.")
			return
		}
		lang = *body.Lang
	}
	f, err := h.sync.CurrentFile(r.Context(), a.User.ID, workspaceID, fileID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if !collabora.Covers(f.Name) {
		writeError(w, http.StatusBadRequest, "not_office", "Only Word and Excel files (.docx, .doc, .odt, .xlsx, .xls, .ods) open in the editor.")
		return
	}
	// A file checked out (to edit in Word, say) opens read only, for its
	// holder too: their copy elsewhere is the one being changed.
	canWrite := f.CheckedOutBy == ""
	if err := h.sync.CanAddVersion(r.Context(), a.User.ID, workspaceID, fileID); err != nil {
		if apperr.KindOf(err) == 0 {
			h.fail(w, r, err)
			return
		}
		canWrite = false
	}
	actions, err := o.discovery.Actions(r.Context())
	if err != nil {
		h.log.Warn("collabora's discovery", "err", err)
		writeError(w, http.StatusServiceUnavailable, "unavailable", "The editor for Word and Excel files isn't answering. Try again in a minute.")
		return
	}
	act := actions[collabora.ExtensionOf(f.Name)]
	src := act.Edit
	if !canWrite && act.View != "" {
		src = act.View
	}
	if src == "" {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "The editor for Word and Excel files doesn't open this kind of file.")
		return
	}
	action, err := collabora.ActionURL(src, o.origin, collabora.LaunchParams{
		WOPISrc: o.files + fileID, Lang: lang,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	expires := o.now().Add(collabora.TokenLife)
	t := collabora.Token{User: a.User.ID, Session: a.Session.ID, Workspace: workspaceID, File: fileID, Write: canWrite, Expires: expires}
	token := o.signer.Sign(t)
	// Open from now, so the file isn't checked out while the editor loads.
	o.sessions.Seen(token, t)
	writeJSON(w, http.StatusOK, api.OfficeLaunch{
		ActionUrl: action, AccessToken: token, AccessTokenTtl: expires.UnixMilli(), CanWrite: canWrite,
	})
}

// wopiRoutes serves Collabora's calls. Locks, Save As and renaming are
// not offered (SupportsLocks and the rest say so), and answer 501.
func (h *handlers) wopiRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /wopi/files/{id}", h.wopiCheckFileInfo)
	mux.HandleFunc("GET /wopi/files/{id}/contents", h.wopiGetFile)
	mux.HandleFunc("POST /wopi/files/{id}/contents", h.wopiPutFile)
	mux.HandleFunc("POST /wopi/files/{id}", func(w http.ResponseWriter, r *http.Request) {
		if h.collabora == nil {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "not implemented", http.StatusNotImplemented)
	})
	mux.HandleFunc("/wopi/", http.NotFound)
}

// wopiToken reads the call's access token: this Mila's, unexpired, and for
// the file in the address. It answers the call itself when it fails.
func (h *handlers) wopiToken(w http.ResponseWriter, r *http.Request) (collabora.Token, bool) {
	o := h.collabora
	if o == nil {
		http.NotFound(w, r)
		return collabora.Token{}, false
	}
	raw := r.URL.Query().Get("access_token")
	tok, err := o.signer.Verify(raw, o.now())
	if err != nil || tok.File != r.PathValue("id") {
		http.Error(w, "invalid access token", http.StatusUnauthorized)
		return collabora.Token{}, false
	}
	// The call must be Collabora's own, signed with its proof key, so a
	// token that leaked is no use to anyone else.
	if err := o.discovery.CheckProof(r.Context(), raw, o.self+r.URL.RequestURI(), r.Header); errors.Is(err, collabora.ErrBadProof) {
		h.log.Warn("a WOPI call without Collabora's proof", "path", r.URL.Path)
		http.Error(w, "invalid proof", http.StatusUnauthorized)
		return collabora.Token{}, false
	} else if err != nil {
		h.wopiFail(w, r, err)
		return collabora.Token{}, false
	}
	if !h.apiReads.Allow(tok.User) {
		w.Header().Set("Retry-After", "30")
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return collabora.Token{}, false
	}
	// Signed out, or the session ended: the token went with it.
	live, err := h.acc.SessionLive(r.Context(), tok.User, tok.Session)
	if err != nil {
		h.wopiFail(w, r, err)
		return collabora.Token{}, false
	}
	if !live {
		http.Error(w, "invalid access token", http.StatusUnauthorized)
		return collabora.Token{}, false
	}
	o.lastCall.Store(o.now().UnixNano())
	// Collabora's calls say the editor is open, but for the save it makes
	// on closing.
	if r.Header.Get("X-COOL-WOPI-IsExitSave") != "true" {
		o.sessions.Seen(raw, tok)
	}
	return tok, true
}

// collaboraSession reads the access token an editor in the app was given,
// for KeepOfficeOpen and CloseOffice: it must be this Mila's, for this
// file, and the caller's, given under the session they call with.
func (h *handlers) collaboraSession(w http.ResponseWriter, r *http.Request, workspaceID, fileID string) (string, collabora.Token, bool) {
	a := h.requireUser(w, r)
	if a == nil {
		return "", collabora.Token{}, false
	}
	if h.collabora == nil {
		writeError(w, http.StatusNotFound, "not_found", "This Mila has no editor for Word and Excel files set up.")
		return "", collabora.Token{}, false
	}
	var body api.OfficeSessionRequest
	if !h.decode(w, r, &body) {
		return "", collabora.Token{}, false
	}
	tok, err := h.collabora.signer.Verify(body.AccessToken, h.collabora.now())
	if err != nil || tok.User != a.User.ID || tok.Session != a.Session.ID || tok.Workspace != workspaceID || tok.File != fileID {
		writeError(w, http.StatusBadRequest, "invalid", "This isn't an access token for this file of yours, or it has expired.")
		return "", collabora.Token{}, false
	}
	return body.AccessToken, tok, true
}

// KeepOfficeOpen hears from the app, every minute, that its editor is
// still open, so the file isn't checked out from under it.
func (h *handlers) KeepOfficeOpen(w http.ResponseWriter, r *http.Request, workspaceID api.WorkspaceId, fileID api.FileId) {
	raw, tok, ok := h.collaboraSession(w, r, workspaceID, fileID)
	if !ok {
		return
	}
	h.collabora.sessions.Seen(raw, tok)
	w.WriteHeader(http.StatusNoContent)
}

// CloseOffice hears from the app that its editor closed, so the file can
// be checked out again.
func (h *handlers) CloseOffice(w http.ResponseWriter, r *http.Request, workspaceID api.WorkspaceId, fileID api.FileId) {
	raw, tok, ok := h.collaboraSession(w, r, workspaceID, fileID)
	if !ok {
		return
	}
	h.collabora.sessions.Closed(raw, tok)
	w.WriteHeader(http.StatusNoContent)
}

// wopiFail answers a WOPI call that could not be done: refused (the file
// gone, or no longer the person's to see or change) or broken.
func (h *handlers) wopiFail(w http.ResponseWriter, r *http.Request, err error) {
	if checkedOut(err) {
		fileCheckedOut(w)
		return
	}
	switch apperr.KindOf(err) {
	case apperr.NotFound:
		http.Error(w, "not found", http.StatusNotFound)
	case 0:
		if r.Context().Err() == nil {
			h.log.Error("wopi call failed", "method", r.Method, "path", r.URL.Path, "err", err)
		}
		http.Error(w, "internal error", http.StatusInternalServerError)
	default:
		http.Error(w, "forbidden", http.StatusForbidden)
	}
}

func (h *handlers) wopiCheckFileInfo(w http.ResponseWriter, r *http.Request) {
	tok, ok := h.wopiToken(w, r)
	if !ok {
		return
	}
	f, err := h.sync.CurrentFile(r.Context(), tok.User, tok.Workspace, tok.File)
	if err != nil {
		h.wopiFail(w, r, err)
		return
	}
	canWrite := false
	// Checked out, it opens read only, as at launch.
	if tok.Write && f.CheckedOutBy == "" {
		err := h.sync.CanAddVersion(r.Context(), tok.User, tok.Workspace, tok.File)
		if err != nil && apperr.KindOf(err) == 0 {
			h.wopiFail(w, r, err)
			return
		}
		canWrite = err == nil
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"BaseFileName":     f.Name,
		"Size":             f.Size,
		"Version":          f.VersionID,
		"LastModifiedTime": lastModified(f.At),
		"OwnerId":          f.OwnerID,
		"UserId":           tok.User,
		"UserFriendlyName": f.UserName,
		"UserCanWrite":     canWrite,
		// Saves are versions of this file; there is no Save As, renaming
		// or locking here.
		"UserCanNotWriteRelative": true,
		"UserCanRename":           false,
		"SupportsRename":          false,
		"SupportsUpdate":          true,
		"SupportsLocks":           false,
		"PostMessageOrigin":       h.collabora.postOrigin,
		// Nothing fetched from addresses typed into the editor, no button
		// to share from inside it, and the person is never anonymous.
		"EnableInsertRemoteImage": false,
		"EnableInsertRemoteFile":  false,
		"EnableShare":             false,
		"IsAnonymousUser":         false,
		"IsAdminUser":             false,
		"EnableOwnerTermination":  false,
	})
}

func (h *handlers) wopiGetFile(w http.ResponseWriter, r *http.Request) {
	tok, ok := h.wopiToken(w, r)
	if !ok {
		return
	}
	f, err := h.sync.CurrentFile(r.Context(), tok.User, tok.Workspace, tok.File)
	if err != nil {
		h.wopiFail(w, r, err)
		return
	}
	file, err := h.files.Open(f.StorageKey)
	if err != nil {
		h.wopiFail(w, r, err)
		return
	}
	defer func() { _ = file.Close() }()
	hdr := w.Header()
	hdr.Set("Content-Type", "application/octet-stream")
	hdr.Set("Cache-Control", "no-store")
	hdr.Set("X-WOPI-ItemVersion", f.VersionID)
	http.ServeContent(w, r, "", time.Time{}, file)
}

// checkedOut says whether err is a refusal for someone's check-out.
func checkedOut(err error) bool {
	var e *apperr.Error
	return errors.As(err, &e) && e.Code == syncer.CheckedOutCode
}

// fileCheckedOut answers a save of a file someone has checked out (to
// edit in Word, say): until it is checked in, the editor saves nothing,
// the holder's saves included, since their copy elsewhere is the one
// being changed.
func fileCheckedOut(w http.ResponseWriter) {
	http.Error(w, "the file is checked out", http.StatusConflict)
}

// docChanged is Collabora's answer to a save over a version it didn't
// start from: it then offers to keep either.
func docChanged(w http.ResponseWriter) {
	writeJSON(w, http.StatusConflict, map[string]int{"COOLStatusCode": 1010})
}

func (h *handlers) wopiPutFile(w http.ResponseWriter, r *http.Request) {
	tok, ok := h.wopiToken(w, r)
	if !ok {
		return
	}
	if !tok.Write {
		http.Error(w, "this token cannot save", http.StatusForbidden)
		return
	}
	if o := r.Header.Get("X-WOPI-Override"); o != "" && o != "PUT" {
		http.Error(w, "not implemented", http.StatusNotImplemented)
		return
	}
	ctx := r.Context()
	if err := h.sync.CanAddVersion(ctx, tok.User, tok.Workspace, tok.File); err != nil {
		h.wopiFail(w, r, err)
		return
	}
	if !h.fileUploadLimit.Allow(tok.User) {
		w.Header().Set("Retry-After", "120")
		http.Error(w, "too many saves", http.StatusTooManyRequests)
		return
	}
	done, turn := h.uploadTurn(w, tok.User)
	if !turn {
		return
	}
	defer done()
	// Before the bytes, so a save of a version since replaced costs nothing.
	stamp := r.Header.Get("X-COOL-WOPI-Timestamp")
	before, err := h.sync.CurrentFile(ctx, tok.User, tok.Workspace, tok.File)
	if err != nil {
		h.wopiFail(w, r, err)
		return
	}
	if before.CheckedOutBy != "" {
		fileCheckedOut(w)
		return
	}
	if stamp != "" && stamp != lastModified(before.At) {
		docChanged(w)
		return
	}
	if err := h.files.Room(); err != nil {
		h.wopiFail(w, r, err)
		return
	}
	most, say, err := h.fileRoom(r, tok.Workspace)
	if err != nil {
		h.wopiFail(w, r, err)
		return
	}
	if most <= 0 || r.ContentLength > most {
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", say())
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, most+1)
	hold, err := h.files.Hold(tok.User, heldFor(r, most))
	if err != nil {
		h.wopiFail(w, r, err)
		return
	}
	defer hold.Release()
	key, size, head, err := hold.Save(r.Body, most)
	if errors.Is(err, files.ErrTooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", say())
		return
	}
	if err != nil {
		h.wopiFail(w, r, err)
		return
	}

	// From here to the new version, one save of this file at a time.
	unlock := h.collabora.autosaves.Lock(tok.File)
	defer unlock()
	cur, err := h.sync.CurrentFile(ctx, tok.User, tok.Workspace, tok.File)
	if err != nil {
		h.dropUpload(key)
		h.wopiFail(w, r, err)
		return
	}
	if cur.CheckedOutBy != "" {
		h.dropUpload(key)
		fileCheckedOut(w)
		return
	}
	if stamp != "" && stamp != lastModified(cur.At) {
		h.dropUpload(key)
		docChanged(w)
		return
	}
	mime := cur.Mime
	if mime == "" {
		mime = typeOf("", head, cur.Name)
	}
	limits, err := h.sync.FileLimits(ctx)
	if err != nil {
		h.dropUpload(key)
		h.wopiFail(w, r, err)
		return
	}
	// The version the editor started from must still be current as the new
	// one is made, in its transaction: an upload or a deleted version
	// landing since the check above is a conflict too.
	over := cur.VersionID
	if stamp == "" {
		over = ""
	}
	up, err := h.sync.AddFileVersionOver(ctx, tok.User, tok.Workspace, tok.File, mime, key, size, limits, over, false)
	switch {
	case up != nil && err != nil:
		// Made, and only reading it back failed: answer as saved, so
		// Collabora does not save it again.
		h.log.Warn("read back a version saved from the editor", "err", err)
	case errors.Is(err, syncer.ErrVersionChanged):
		h.dropUpload(key)
		docChanged(w)
		return
	case err != nil:
		h.dropRefused(key, err)
		if errors.Is(err, syncer.ErrOverLimit) || errors.Is(err, syncer.ErrFileTooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", say())
			return
		}
		h.wopiFail(w, r, err)
		return
	}
	// Collabora's timed saves fold into one: an autosave takes the place
	// of the person's own autosave of a few minutes before.
	if r.Header.Get("X-COOL-WOPI-IsAutosave") == "true" && r.Header.Get("X-COOL-WOPI-IsExitSave") != "true" {
		folded := ""
		if h.collabora.autosaves.Foldable(cur.VersionID, tok.User) {
			if _, _, err := h.sync.Write(ctx, tok.User, tok.Workspace, syncer.Write{
				Entity: "file_version", ID: cur.VersionID, Mode: syncer.Delete,
			}); err != nil {
				h.log.Warn("fold an autosave into the next", "err", err, slog.String("file", tok.File))
			} else {
				folded = cur.VersionID
			}
		}
		h.collabora.autosaves.Made(up.Version.ID, tok.User, folded)
	}
	writeJSON(w, http.StatusOK, map[string]string{"LastModifiedTime": lastModified(up.At)})
}
