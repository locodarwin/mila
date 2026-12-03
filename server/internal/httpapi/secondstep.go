package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/httpapi/api"
)

// The second step after an email link (MS04): the stage between the link
// and the step, held in a cookie of its own that only these endpoints
// read, and Settings' and Admin's parts of it.

// stepCookie is the stage's cookie: it starts with the session cookie's
// name, so the origin check holds it to the same rule, and is sent only to
// the second step's endpoints.
func (h *handlers) stepCookie() string { return h.cookie + "_step" }

const stepCookiePath = "/api/v1/auth/second-step"

func (h *handlers) setStepCookie(w http.ResponseWriter, token string, maxAge time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: h.stepCookie(), Value: token, Path: stepCookiePath,
		MaxAge:   int(maxAge / time.Second),
		HttpOnly: true, Secure: h.https, SameSite: http.SameSiteStrictMode,
	})
}

func (h *handlers) stepToken(r *http.Request) string {
	if c, err := r.Cookie(h.stepCookie()); err == nil {
		return c.Value
	}
	return ""
}

func stepNeededJSON(p *accounts.PendingStep) api.SecondStepNeeded {
	out := api.SecondStepNeeded{Email: p.User.Email, Methods: make([]api.SecondStepMethod, len(p.Methods))}
	for i, m := range p.Methods {
		out.Methods[i] = api.SecondStepMethod(m)
	}
	return out
}

func (h *handlers) VerifyMagicLink(w http.ResponseWriter, r *http.Request) {
	var body api.VerifyMagicLinkJSONRequestBody
	if h.limited(w, r) || !h.decode(w, r, &body) {
		return
	}
	in, err := h.acc.VerifyMagicLink(r.Context(), body.Token, clientOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if in.Step != nil {
		h.setStepCookie(w, in.Step.Token, 10*time.Minute)
		writeJSON(w, http.StatusAccepted, stepNeededJSON(in.Step))
		return
	}
	h.signedIn(w, r, in.SignedIn)
}

func (h *handlers) GetPendingSecondStep(w http.ResponseWriter, r *http.Request) {
	if h.limited(w, r) {
		return
	}
	p, err := h.acc.PendingSecondStep(r.Context(), h.stepToken(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, stepNeededJSON(p))
}

// stepDone signs the browser in after its second step, and forgets the
// stage's cookie.
func (h *handlers) stepDone(w http.ResponseWriter, r *http.Request, in *accounts.SignedIn, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.setStepCookie(w, "", -time.Second)
	h.signedIn(w, r, in)
}

func (h *handlers) FinishSecondStepWithCode(w http.ResponseWriter, r *http.Request) {
	var body api.CodeRequest
	if h.limited(w, r) || !h.decode(w, r, &body) {
		return
	}
	in, err := h.acc.FinishWithAppCode(r.Context(), h.stepToken(r), body.Code, clientOf(r))
	h.stepDone(w, r, in, err)
}

func (h *handlers) FinishSecondStepWithRecoveryCode(w http.ResponseWriter, r *http.Request) {
	var body api.CodeRequest
	if h.limited(w, r) || !h.decode(w, r, &body) {
		return
	}
	in, err := h.acc.FinishWithRecoveryCode(r.Context(), h.stepToken(r), body.Code, clientOf(r))
	h.stepDone(w, r, in, err)
}

// SignInWithAppCode signs in with an address and an authenticator app's
// code, no email link: a stage of the second step left over from one this
// browser began isn't touched.
func (h *handlers) SignInWithAppCode(w http.ResponseWriter, r *http.Request) {
	var body api.SignInWithAppCodeJSONRequestBody
	if h.limited(w, r) || !h.decode(w, r, &body) {
		return
	}
	in, err := h.acc.SignInWithAppCode(r.Context(), body.Email, body.Code, clientOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.signedIn(w, r, in)
}

// Settings, Security

func secondStepJSON(s accounts.SecondStep) api.SecondStep {
	out := api.SecondStep{Id: s.ID, Kind: api.SecondStepKind(s.Kind), Name: s.Name, CreatedAt: s.CreatedAt}
	if s.LastUsedAt.Valid {
		out.LastUsedAt = &s.LastUsedAt.Time
	}
	return out
}

func (h *handlers) GetSecondStep(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	st, err := h.acc.SecondStepStatus(r.Context(), a.User)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := api.SecondStepStatus{Steps: make([]api.SecondStep, len(st.Steps)), Passkeys: st.Passkeys, RecoveryLeft: st.RecoveryLeft,
		Required: st.Required, DueAt: st.DueAt, PastDue: st.PastDue}
	for i, s := range st.Steps {
		out.Steps[i] = secondStepJSON(s)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) BeginAuthenticatorSetup(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	if a == nil || !h.requireRecentForSetup(w, r, a) {
		return
	}
	setup, err := h.acc.BeginAppSetup(r.Context(), a.User)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.AuthenticatorSetup{SetupId: setup.ID, Secret: setup.Secret, Uri: setup.URI, Qr: setup.QR})
}

func (h *handlers) FinishAuthenticatorSetup(w http.ResponseWriter, r *http.Request, setupID string) {
	a := h.requireUser(w, r)
	var body api.FinishAuthenticatorSetupJSONBody
	if a == nil || !h.requireRecentForSetup(w, r, a) || !h.decode(w, r, &body) {
		return
	}
	name := ""
	if body.Name != nil {
		name = *body.Name
	}
	step, codes, err := h.acc.FinishAppSetup(r.Context(), a.User, setupID, body.Code, name, clientOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := api.SecondStepAdded{Step: secondStepJSON(step)}
	if codes != nil {
		out.RecoveryCodes = &codes
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) RenameSecondStep(w http.ResponseWriter, r *http.Request, stepID string) {
	a := h.requireUser(w, r)
	var body api.NameRequest
	if a == nil || !h.decode(w, r, &body) {
		return
	}
	if err := h.acc.RenameSecondStep(r.Context(), a.User.ID, stepID, body.Name); err != nil {
		h.fail(w, r, err)
		return
	}
	noContent(w)
}

func (h *handlers) DeleteSecondStep(w http.ResponseWriter, r *http.Request, stepID string) {
	a := h.requireUser(w, r)
	if a == nil || !h.requireRecentForSetup(w, r, a) {
		return
	}
	if err := h.acc.DeleteSecondStep(r.Context(), a.User, stepID, clientOf(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	noContent(w)
}

func (h *handlers) MakeRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	if a == nil || !h.requireRecentSignIn(w, r, a) {
		return
	}
	codes, err := h.acc.MakeRecoveryCodes(r.Context(), a.User, clientOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.RecoveryCodes{Codes: codes})
}

// Settings, Admin, Sign-in

func (h *handlers) GetAdminSecondStep(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	rule, err := h.acc.SecondStepRuleFor(r.Context(), a.User.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	people, err := h.acc.SecondStepPeople(r.Context(), a.User.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := api.AdminSecondStep{Rule: api.SecondStepRule{Who: api.SecondStepRuleWho(rule.Who), Days: rule.Days},
		People: make([]api.AdminSecondStepPerson, len(people))}
	for i, p := range people {
		kinds := make([]api.SecondStepMethod, len(p.Kinds))
		for j, k := range p.Kinds {
			kinds[j] = api.SecondStepMethod(k)
		}
		out.People[i] = api.AdminSecondStepPerson{Id: p.User.ID, Name: p.User.Name, Email: p.User.Email,
			IsInstanceAdmin: p.User.IsInstanceAdmin, Kinds: kinds, RecoveryLeft: p.RecoveryLeft,
			Required: p.Required, DueAt: p.DueAt, PastDue: p.PastDue}
		if p.Organization {
			out.People[i].Organization = &p.Organization
		}
		if p.OrgLinked {
			out.People[i].OrganizationLinked = &p.OrgLinked
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) SetSecondStepRule(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	var body api.SecondStepRule
	if a == nil || !h.requireRecentSignIn(w, r, a) || !h.decode(w, r, &body) {
		return
	}
	rule, err := h.acc.SetSecondStepRule(r.Context(), a.User.ID, accounts.SecondStepRule{Who: string(body.Who), Days: body.Days}, clientOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.SecondStepRule{Who: api.SecondStepRuleWho(rule.Who), Days: rule.Days})
}

func (h *handlers) ResetSecondStep(w http.ResponseWriter, r *http.Request, userID api.UserId) {
	a := h.requireUser(w, r)
	if a == nil || !h.requireRecentSignIn(w, r, a) {
		return
	}
	// The body is optional: none keeps the person's passkeys.
	var body api.ResetSecondStepJSONBody
	if r.ContentLength != 0 && !h.decode(w, r, &body) {
		return
	}
	remove := body.RemovePasskeys != nil && *body.RemovePasskeys
	if _, err := h.acc.ResetSecondStep(r.Context(), a.User.ID, userID, remove, clientOf(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	noContent(w)
}

func (h *handlers) RemindSecondStep(w http.ResponseWriter, r *http.Request, userID api.UserId) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	if err := h.acc.RemindSecondStep(r.Context(), a.User.ID, userID); err != nil {
		h.fail(w, r, err)
		return
	}
	noContent(w)
}

func (h *handlers) BeginSecondStepKey(w http.ResponseWriter, r *http.Request, params api.BeginSecondStepKeyParams) {
	if h.limited(w, r) {
		return
	}
	kind := ""
	if params.Kind != nil {
		kind = string(*params.Kind)
	}
	c, err := h.acc.BeginStepKey(r.Context(), h.stepToken(r), kind)
	h.writeCeremony(w, r, c, err)
}

func (h *handlers) FinishSecondStepKey(w http.ResponseWriter, r *http.Request) {
	var body api.FinishSecondStepKeyJSONRequestBody
	if h.limited(w, r) || !h.decode(w, r, &body) {
		return
	}
	cred, err := json.Marshal(body.Credential)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	in, err := h.acc.FinishStepKey(r.Context(), h.stepToken(r), body.CeremonyId, cred, clientOf(r))
	h.stepDone(w, r, in, err)
}

func (h *handlers) BeginSecurityKeyRegistration(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	if a == nil || !h.requireRecentForSetup(w, r, a) {
		return
	}
	c, err := h.acc.BeginKeyRegistration(r.Context(), a.User)
	h.writeCeremony(w, r, c, err)
}

func (h *handlers) FinishSecurityKeyRegistration(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	var body api.FinishSecurityKeyRegistrationJSONBody
	if a == nil || !h.requireRecentForSetup(w, r, a) || !h.decode(w, r, &body) {
		return
	}
	cred, err := json.Marshal(body.Credential)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	name := ""
	if body.Name != nil {
		name = *body.Name
	}
	step, codes, err := h.acc.FinishKeyRegistration(r.Context(), a.User, body.CeremonyId, cred, name, clientOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := api.SecondStepAdded{Step: secondStepJSON(step)}
	if codes != nil {
		out.RecoveryCodes = &codes
	}
	writeJSON(w, http.StatusOK, out)
}
