package httpapi

import (
	"net/http"
	"time"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/httpapi/api"
)

// Signing in with the organization's OpenID Connect provider, and its
// settings on the admin page (accounts/oidc.go).

// orgCookie ties a sign-in on its way at the provider to the browser that
// began it, so nobody can finish a sign-in of theirs in someone else's
// browser. SameSite=Lax: the provider sends the browser back by a link.
const orgCookie = "mila_oidc"

func (h *handlers) setOrgCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: orgCookie, Value: token, Path: "/", MaxAge: int((10 * time.Minute) / time.Second),
		HttpOnly: true, Secure: h.https, SameSite: http.SameSiteLaxMode,
	})
}

func (h *handlers) clearOrgCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: orgCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: h.https, SameSite: http.SameSiteLaxMode,
	})
}

func (h *handlers) BeginOrgSignIn(w http.ResponseWriter, r *http.Request) {
	var body api.BeginOrgSignInJSONBody
	if h.limited(w, r) || !h.decode(w, r, &body) {
		return
	}
	next := ""
	if body.Next != nil {
		next = *body.Next
	}
	address, browser, err := h.acc.BeginOrgSignIn(r.Context(), next)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.setOrgCookie(w, browser)
	writeJSON(w, http.StatusOK, api.OrgSignInAddress{Url: address})
}

func (h *handlers) FinishOrgSignIn(w http.ResponseWriter, r *http.Request) {
	var body api.FinishOrgSignInJSONBody
	if h.limited(w, r) || !h.decode(w, r, &body) {
		return
	}
	browser := ""
	if c, err := r.Cookie(orgCookie); err == nil {
		browser = c.Value
	}
	viewer := ""
	if a := authOf(r); a != nil {
		viewer = a.User.ID
	}
	done, err := h.acc.FinishOrgSignIn(r.Context(), body.State, body.Code, browser, viewer, clientOf(r))
	h.clearOrgCookie(w)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if t := done.Trial; t != nil {
		out := api.OrgSignInFinish{}
		out.Trial = &struct {
			Email   string `json:"email"`
			MustUse bool   `json:"mustUse"`
			Name    string `json:"name"`
			Person  string `json:"person"`
		}{Email: t.Email, MustUse: t.MustUse, Name: t.Name, Person: t.Person}
		writeJSON(w, http.StatusOK, out)
		return
	}
	// As signedIn does: the session this browser had ends.
	if old, ok := h.sessionCookie(r); ok {
		if err := h.acc.SignOut(r.Context(), old); err != nil {
			h.log.Warn("ending the session a sign-in replaced", "err", err)
		}
	}
	h.setSessionCookie(w, done.SignedIn.SessionToken)
	h.setDeviceCookie(w, done.SignedIn.DeviceToken)
	user := userJSON(done.SignedIn.User)
	writeJSON(w, http.StatusOK, api.OrgSignInFinish{User: &user, Next: &done.Next})
}

func orgSignInJSON(o accounts.OrgSignIn) api.OrgSignIn {
	out := api.OrgSignIn{
		Provider: api.OrgSignInProvider(o.Provider), Button: o.Button, Issuer: o.Issuer, ClientId: o.ClientID,
		Domain: o.Domain, On: o.On, SecretSaved: o.SecretSaved, Callback: o.Callback,
	}
	if out.Provider == "" {
		out.Provider = "okta"
	}
	if o.SecretProblem != "" {
		out.SecretProblem = &o.SecretProblem
	}
	if o.ProviderProblem != "" {
		out.ProviderProblem = &o.ProviderProblem
	}
	return out
}

func orgSettingsOf(body api.OrgSignInSettings) accounts.OrgSettings {
	in := accounts.OrgSettings{Provider: string(body.Provider), Button: body.Button, Issuer: body.Issuer,
		ClientID: body.ClientId, Domain: body.Domain}
	if body.ClientSecret != nil {
		in.Secret = *body.ClientSecret
	}
	return in
}

func (h *handlers) GetOrgSignIn(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	o, err := h.acc.OrgSignInSettings(r.Context(), a.User.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, orgSignInJSON(o))
}

// Saving and trying need a recent strong sign-in, as making someone an
// admin does: they decide how everyone at the domains signs in. Turning it
// off doesn't: it only gives the email link back, and is the rescue.

func (h *handlers) SaveOrgSignIn(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	var body api.OrgSignInSettings
	if a == nil || !h.requireRecentSignIn(w, r, a) || !h.decode(w, r, &body) {
		return
	}
	o, err := h.acc.SaveOrgSignIn(r.Context(), a.User.ID, a.Session.ID, orgSettingsOf(body), clientOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, orgSignInJSON(o))
}

func (h *handlers) TryOrgSignIn(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	var body api.OrgSignInSettings
	if a == nil || !h.requireRecentSignIn(w, r, a) || !h.decode(w, r, &body) {
		return
	}
	address, browser, err := h.acc.TryOrgSignIn(r.Context(), a.User.ID, orgSettingsOf(body))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.setOrgCookie(w, browser)
	writeJSON(w, http.StatusOK, api.OrgSignInAddress{Url: address})
}

func (h *handlers) TurnOffOrgSignIn(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	if _, err := h.acc.TurnOffOrgSignIn(r.Context(), a.User.ID, clientOf(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	noContent(w)
}

// UnlinkOrgAccount needs a recent sign-in, as a second step's reset does:
// it opens the account to whoever signs in first with its address.
func (h *handlers) UnlinkOrgAccount(w http.ResponseWriter, r *http.Request, userID api.UserId) {
	a := h.requireUser(w, r)
	if a == nil || !h.requireRecentSignIn(w, r, a) {
		return
	}
	if _, err := h.acc.UnlinkOrgAccount(r.Context(), a.User.ID, userID, clientOf(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	noContent(w)
}
