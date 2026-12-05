package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/httpapi/api"
	"github.com/locodarwin/mila/server/internal/mailservers"
)

// Settings, Admin, Email: the email servers Mila sends through and the
// mailboxes email to task reads. Closed to API tokens (tokenRefuses) and in
// the desktop app's mode (localOnly), as all of /admin is. Every change
// needs a recent sign-in, as other changes to how Mila reaches the outside
// do; mailservers asks authz and writes the security log.

// emailServersOn is the service, or answers that there is none (tests).
func (h *handlers) emailServersOn(w http.ResponseWriter, r *http.Request) *accounts.Authenticated {
	a := h.requireUser(w, r)
	if a == nil {
		return nil
	}
	if h.emailServers == nil {
		h.fail(w, r, apperr.New(apperr.Unavailable, "Email servers can't be set up on this server."))
		return nil
	}
	return a
}

// emailServerChange is the admin making a change, once signed in recently.
func (h *handlers) emailServerChange(w http.ResponseWriter, r *http.Request) *accounts.Authenticated {
	a := h.emailServersOn(w, r)
	if a == nil || !h.requireRecentSignIn(w, r, a) {
		return nil
	}
	return a
}

func emailServerSettingsJSON(s mailservers.Settings) api.EmailServerSettings {
	var out api.EmailServerSettings
	raw, _ := json.Marshal(s)
	_ = json.Unmarshal(raw, &out)
	return out
}

func emailServerJSON(p mailservers.Profile) api.EmailServer {
	out := api.EmailServer{
		Id: p.ID, Kind: api.EmailServerKind(p.Kind), Name: p.Name, Server: p.Server,
		Settings: emailServerSettingsJSON(p.Settings), PasswordSet: p.PasswordSet,
	}
	if p.Needs != "" {
		n := api.EmailServerNeeds(p.Needs)
		out.Needs = &n
	}
	if p.Microsoft != nil {
		m := microsoftJSON(p.Settings.Username, *p.Microsoft)
		out.Microsoft = &m
	}
	if !p.CreatedAt.IsZero() {
		out.CreatedAt, out.UpdatedAt = &p.CreatedAt, &p.UpdatedAt
	}
	return out
}

func emailServerListJSON(l mailservers.List) api.EmailServerList {
	out := api.EmailServerList{
		Sending: make([]api.EmailServer, len(l.Sending)), Receiving: make([]api.EmailServer, len(l.Receiving)),
		MicrosoftApp: l.Options.MicrosoftApp,
	}
	for i, p := range l.Sending {
		out.Sending[i] = emailServerJSON(p)
	}
	for i, p := range l.Receiving {
		out.Receiving[i] = emailServerJSON(p)
	}
	str := func(v string) *string {
		if v == "" {
			return nil
		}
		return &v
	}
	out.InUse.Sending, out.InUse.Receiving = str(l.InUse[mailservers.Sending]), str(l.InUse[mailservers.Receiving])
	out.Problems.Sending, out.Problems.Receiving = str(l.Problems[mailservers.Sending]), str(l.Problems[mailservers.Receiving])
	out.Files.Sending, out.Files.Receiving = l.Options.SendFiles, l.Options.ReadFiles
	return out
}

// emailServerInput is a profile as the request has it.
type emailServerInput struct {
	Kind     string               `json:"kind"`
	Name     string               `json:"name"`
	Settings mailservers.Settings `json:"settings"`
	Password string               `json:"password"`
}

func (in emailServerInput) input() mailservers.Input {
	return mailservers.Input{Kind: in.Kind, Name: in.Name, Settings: in.Settings, Password: in.Password}
}

func (h *handlers) ListEmailServers(w http.ResponseWriter, r *http.Request) {
	a := h.emailServersOn(w, r)
	if a == nil {
		return
	}
	l, err := h.emailServers.List(r.Context(), a.User.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, emailServerListJSON(l))
}

func (h *handlers) CreateEmailServer(w http.ResponseWriter, r *http.Request) {
	a := h.emailServerChange(w, r)
	var body emailServerInput
	if a == nil || !h.decode(w, r, &body) {
		return
	}
	p, err := h.emailServers.Create(r.Context(), a.User.ID, body.input(), clientOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, emailServerJSON(p))
}

func (h *handlers) UpdateEmailServer(w http.ResponseWriter, r *http.Request, serverID api.ServerId) {
	a := h.emailServerChange(w, r)
	var body emailServerInput
	if a == nil || !h.decode(w, r, &body) {
		return
	}
	p, err := h.emailServers.Update(r.Context(), a.User.ID, serverID, body.input(), clientOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, emailServerJSON(p))
}

func (h *handlers) DeleteEmailServer(w http.ResponseWriter, r *http.Request, serverID api.ServerId) {
	a := h.emailServerChange(w, r)
	if a == nil {
		return
	}
	if err := h.emailServers.Delete(r.Context(), a.User.ID, serverID, clientOf(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	noContent(w)
}

func (h *handlers) UseEmailServer(w http.ResponseWriter, r *http.Request) {
	a := h.emailServerChange(w, r)
	var body api.UseEmailServerJSONBody
	if a == nil || !h.decode(w, r, &body) {
		return
	}
	id := ""
	if body.Id != nil {
		id = *body.Id
	}
	ctx := r.Context()
	if err := h.emailServers.Use(ctx, a.User.ID, string(body.Kind), id, clientOf(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	l, err := h.emailServers.List(ctx, a.User.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, emailServerListJSON(l))
}

// emailCheckAllowed spends one of the admin's checks and test emails, or
// answers that they have had enough for now.
func (h *handlers) emailCheckAllowed(w http.ResponseWriter, a *accounts.Authenticated) bool {
	if h.emailCheckLimit.Allow(a.User.ID) {
		return true
	}
	w.Header().Set("Retry-After", "60")
	writeError(w, http.StatusTooManyRequests, "rate_limited", "That is enough checks and test emails for now. Try again in a minute.")
	return false
}

func (h *handlers) CheckEmailServer(w http.ResponseWriter, r *http.Request, serverID api.ServerId) {
	a := h.emailServersOn(w, r)
	if a == nil || !h.emailCheckAllowed(w, a) {
		return
	}
	what, err := h.emailServers.Check(r.Context(), a.User.ID, serverID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		What string `json:"what"`
	}{what})
}

func (h *handlers) TestEmailServer(w http.ResponseWriter, r *http.Request, serverID api.ServerId) {
	a := h.emailServersOn(w, r)
	if a == nil || !h.emailCheckAllowed(w, a) {
		return
	}
	to, err := h.emailServers.SendTest(r.Context(), a.User.ID, serverID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		To string `json:"to"`
	}{to})
}

func (h *handlers) ExportEmailServers(w http.ResponseWriter, r *http.Request, params api.ExportEmailServersParams) {
	a := h.emailServersOn(w, r)
	if a == nil {
		return
	}
	id := ""
	if params.Id != nil {
		id = *params.Id
	}
	e, err := h.emailServers.Export(r.Context(), a.User.ID, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	name := "mila-email-servers.json"
	if id != "" && len(e.Servers) == 1 {
		name = "mila-email-server-" + fileSafe(e.Servers[0].Name) + ".json"
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	writeJSON(w, http.StatusOK, e)
}

// fileSafe is a name made fit for a file's name: letters and digits, the
// rest dashes.
func fileSafe(name string) string {
	out := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, name)
	out = strings.Trim(out, "-")
	if out == "" || len(out) > 60 {
		return "profile"
	}
	return out
}

func (h *handlers) ImportEmailServers(w http.ResponseWriter, r *http.Request) {
	a := h.emailServerChange(w, r)
	var body api.ImportEmailServersJSONBody
	if a == nil || !h.decodeLimit(w, r, &body, 2<<20) {
		return
	}
	made, err := h.emailServers.Import(r.Context(), a.User.ID, body.Text, clientOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]api.EmailServer, len(made))
	for i, p := range made {
		out[i] = emailServerJSON(p)
	}
	writeJSON(w, http.StatusCreated, out)
}

func (h *handlers) ConnectEmailServerMicrosoft(w http.ResponseWriter, r *http.Request, serverID api.ServerId) {
	a := h.emailServerChange(w, r)
	if a == nil {
		return
	}
	st, err := h.emailServers.ConnectMicrosoft(r.Context(), a.User.ID, serverID, clientOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	mailbox := ""
	if l, err := h.emailServers.List(r.Context(), a.User.ID); err == nil {
		for _, p := range l.Receiving {
			if p.ID == serverID {
				mailbox = p.Settings.Username
			}
		}
	}
	writeJSON(w, http.StatusOK, microsoftJSON(mailbox, st))
}

func (h *handlers) CancelEmailServerMicrosoft(w http.ResponseWriter, r *http.Request, serverID api.ServerId) {
	a := h.emailServersOn(w, r)
	if a == nil {
		return
	}
	if err := h.emailServers.CancelMicrosoft(r.Context(), a.User.ID, serverID); err != nil {
		h.fail(w, r, err)
		return
	}
	noContent(w)
}

func (h *handlers) DisconnectEmailServerMicrosoft(w http.ResponseWriter, r *http.Request, serverID api.ServerId) {
	a := h.emailServerChange(w, r)
	if a == nil {
		return
	}
	if err := h.emailServers.DisconnectMicrosoft(r.Context(), a.User.ID, serverID, clientOf(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	noContent(w)
}
