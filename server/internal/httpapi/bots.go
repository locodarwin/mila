package httpapi

import (
	"net/http"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/authz"
	"github.com/locodarwin/mila/server/internal/httpapi/api"
)

// Bots: a person's own (Settings, Bots) and every bot for the instance's
// admins (Settings, Admin). None of it is open to a token (tokenRefuses),
// so no bot manages bots.

func botJSON(b accounts.Bot) api.Bot {
	out := api.Bot{
		Id: b.ID, Name: b.Name, Avatar: avatarPath(b.Avatar), OwnerId: b.OwnerID.String, OwnerName: b.OwnerName,
		CreatedAt: b.CreatedAt, Tokens: b.Tokens, LastUsedAt: b.LastUsedAt, Workspaces: make([]api.BotWorkspace, len(b.Workspaces)),
	}
	// Only an account turned into a bot became one after it was made.
	if b.BotSince.Valid && b.BotSince.Time.Sub(b.CreatedAt) > 0 {
		out.BotSince = &b.BotSince.Time
	}
	for i, w := range b.Workspaces {
		out.Workspaces[i] = api.BotWorkspace{WorkspaceId: w.ID, Name: w.Name, Role: api.Role(w.Role)}
	}
	return out
}

func adminBotJSON(b accounts.AdminBot) api.AdminBot {
	return api.AdminBot{
		Id: b.ID, Name: b.Name, Avatar: avatarPath(b.Avatar), OwnerId: b.OwnerID.String, OwnerName: b.OwnerName,
		Workspaces: int(b.Workspaces), CreatedAt: b.CreatedAt, LastUsedAt: b.LastUsedAt,
	}
}

func (h *handlers) ListBots(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	list, err := h.acc.Bots(r.Context(), a.User.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	may, why, err := h.acc.MayMakeBots(r.Context(), a.User.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := api.BotList{Bots: make([]api.Bot, len(list)), CanMake: may, Max: accounts.MaxBots}
	if why != "" {
		out.Why = &why
	}
	for i, b := range list {
		out.Bots[i] = botJSON(b)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) MakeBot(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	var body api.NewBot
	if a == nil || !h.decode(w, r, &body) {
		return
	}
	in := accounts.BotInput{Name: body.Name}
	for _, p := range body.Workspaces {
		in.Workspaces = append(in.Workspaces, accounts.BotPlace{WorkspaceID: p.WorkspaceId, Role: authz.Role(p.Role)})
	}
	if body.Token != nil {
		// A secret shown once asks for a recent sign-in, as any token does.
		if !h.requireRecentSignIn(w, r, a) {
			return
		}
		in.Token = &accounts.TokenInput{CanWrite: body.Token.CanWrite}
		if body.Token.Name != nil {
			in.Token.Name = *body.Token.Name
		}
	}
	b, t, secret, err := h.acc.MakeBot(r.Context(), a.User.ID, in, clientOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := api.MadeBot{Bot: botJSON(b)}
	if t != nil {
		out.Token = &api.NewApiToken{Token: tokenJSON(*t), Secret: secret}
	}
	writeJSON(w, http.StatusCreated, out)
}

func (h *handlers) GetBot(w http.ResponseWriter, r *http.Request, botID api.BotId) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	b, err := h.acc.GetBot(r.Context(), a.User.ID, botID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, botJSON(b))
}

func (h *handlers) RenameBot(w http.ResponseWriter, r *http.Request, botID api.BotId) {
	a := h.requireUser(w, r)
	var body api.RenameBotJSONRequestBody
	if a == nil || !h.decode(w, r, &body) {
		return
	}
	// A bot's rename tells everyone who shares a workspace with it, as a
	// person's does, and counts toward its owner's.
	if !h.renameLimit.Allow(a.User.ID) {
		w.Header().Set("Retry-After", "120")
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many name changes. Try again later.")
		return
	}
	b, err := h.acc.RenameBot(r.Context(), a.User.ID, botID, body.Name)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, botJSON(b))
}

func (h *handlers) DeleteBot(w http.ResponseWriter, r *http.Request, botID api.BotId) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	if _, err := h.acc.GetBot(r.Context(), a.User.ID, botID); err != nil {
		h.fail(w, r, err)
		return
	}
	if err := h.acc.DeleteBot(r.Context(), a.User.ID, botID, clientOf(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) SetBotAvatar(w http.ResponseWriter, r *http.Request, botID api.BotId) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	if !h.avatarLimit.Allow(a.User.ID) {
		w.Header().Set("Retry-After", "120")
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many picture changes. Try again later.")
		return
	}
	if _, err := h.acc.GetBot(r.Context(), a.User.ID, botID); err != nil {
		h.fail(w, r, err)
		return
	}
	key, ok := h.uploadAvatar(w, r)
	if !ok {
		return
	}
	b, err := h.acc.SetBotAvatar(r.Context(), a.User.ID, botID, key)
	if err != nil {
		h.fail(w, r, err) // the file is swept up later
		return
	}
	writeJSON(w, http.StatusOK, botJSON(b))
}

func (h *handlers) RemoveBotAvatar(w http.ResponseWriter, r *http.Request, botID api.BotId) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	if !h.avatarLimit.Allow(a.User.ID) {
		w.Header().Set("Retry-After", "120")
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many picture changes. Try again later.")
		return
	}
	b, err := h.acc.SetBotAvatar(r.Context(), a.User.ID, botID, "")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, botJSON(b))
}

func (h *handlers) AddBotToWorkspace(w http.ResponseWriter, r *http.Request, botID api.BotId, workspaceID api.WorkspaceId) {
	a := h.requireUser(w, r)
	var body api.AddBotToWorkspaceJSONRequestBody
	if a == nil || !h.decode(w, r, &body) {
		return
	}
	b, err := h.acc.AddBotToWorkspace(r.Context(), a.User.ID, botID, workspaceID, authz.Role(body.Role))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, botJSON(b))
}

func (h *handlers) RemoveBotFromWorkspace(w http.ResponseWriter, r *http.Request, botID api.BotId, workspaceID api.WorkspaceId) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	b, err := h.acc.RemoveBotFromWorkspace(r.Context(), a.User.ID, botID, workspaceID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, botJSON(b))
}

func (h *handlers) ListBotTokens(w http.ResponseWriter, r *http.Request, botID api.BotId) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	list, err := h.acc.BotTokens(r.Context(), a.User.ID, botID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, tokensJSON(list))
}

func (h *handlers) MakeBotToken(w http.ResponseWriter, r *http.Request, botID api.BotId) {
	a := h.requireUser(w, r)
	var body api.MakeBotTokenJSONRequestBody
	if a == nil || !h.requireRecentSignIn(w, r, a) || !h.decode(w, r, &body) {
		return
	}
	in := accounts.TokenInput{Name: body.Name, CanWrite: body.CanWrite, Workspaces: reachOf(nil, body.WorkspaceIds)}
	if body.ExpiresInDays != nil {
		in.ExpiresInDays = *body.ExpiresInDays
		if in.ExpiresInDays < 1 {
			writeError(w, http.StatusBadRequest, "invalid", "A token lasts at least a day.")
			return
		}
	}
	t, secret, err := h.acc.MakeBotToken(r.Context(), a.User.ID, botID, in, clientOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, api.NewApiToken{Token: tokenJSON(t), Secret: secret})
}

func (h *handlers) SetBotTokenReach(w http.ResponseWriter, r *http.Request, botID api.BotId, tokenID string) {
	a := h.requireUser(w, r)
	var body api.SetBotTokenReachJSONRequestBody
	if a == nil || !h.decode(w, r, &body) {
		return
	}
	if grows, err := h.acc.ReachGrows(r.Context(), a.User.ID, botID, tokenID, body.WorkspaceIds); err != nil {
		h.fail(w, r, err)
		return
	} else if grows && !h.requireRecentSignIn(w, r, a) {
		return
	}
	t, err := h.acc.SetBotTokenReach(r.Context(), a.User.ID, botID, tokenID, body.WorkspaceIds, clientOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, tokenJSON(t))
}

func (h *handlers) RevokeBotToken(w http.ResponseWriter, r *http.Request, botID api.BotId, tokenID string) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	if err := h.acc.RevokeBotToken(r.Context(), a.User.ID, botID, tokenID, clientOf(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Admin

func (h *handlers) adminBots(w http.ResponseWriter, r *http.Request, a *accounts.Authenticated) {
	list, err := h.acc.AllBots(r.Context(), a.User.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	on, err := h.acc.BotsAllowed(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := api.AdminBots{Allowed: on, Bots: make([]api.AdminBot, len(list))}
	for i, b := range list {
		out.Bots[i] = adminBotJSON(b)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) ListAdminBots(w http.ResponseWriter, r *http.Request) {
	if a := h.requireUser(w, r); a != nil {
		h.adminBots(w, r, a)
	}
}

func (h *handlers) SetBotsAllowed(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	var body api.SetBotsAllowedJSONRequestBody
	if a == nil || !h.decode(w, r, &body) {
		return
	}
	if err := h.acc.SetBotsAllowed(r.Context(), a.User.ID, body.Allowed); err != nil {
		h.fail(w, r, err)
		return
	}
	h.adminBots(w, r, a)
}

func (h *handlers) GiveBot(w http.ResponseWriter, r *http.Request, botID api.BotId) {
	a := h.requireUser(w, r)
	var body api.GiveBotJSONRequestBody
	if a == nil || !h.requireRecentSignIn(w, r, a) || !h.decode(w, r, &body) {
		return
	}
	b, err := h.acc.GiveBot(r.Context(), a.User.ID, botID, body.OwnerId, clientOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, adminBotJSON(b))
}

func (h *handlers) AdminDeleteBot(w http.ResponseWriter, r *http.Request, botID api.BotId) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	if err := h.acc.InstanceAccess(r.Context(), a.User.ID, authz.ManageBots); err != nil {
		h.fail(w, r, err)
		return
	}
	if err := h.acc.DeleteBot(r.Context(), a.User.ID, botID, clientOf(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) MakeUserBot(w http.ResponseWriter, r *http.Request, userID api.UserId) {
	a := h.requireUser(w, r)
	var body api.MakeUserBotJSONRequestBody
	if a == nil || !h.requireRecentSignIn(w, r, a) || !h.decode(w, r, &body) {
		return
	}
	keep := body.KeepTokens != nil && *body.KeepTokens
	b, err := h.acc.ConvertToBot(r.Context(), a.User.ID, userID, body.OwnerId, body.ConfirmName, keep, clientOf(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, adminBotJSON(b))
}
