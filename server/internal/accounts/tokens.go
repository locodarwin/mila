package accounts

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/locodarwin/mila/server/internal/authz"
	mailer "github.com/locodarwin/mila/server/internal/mail"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// API tokens: a person's way in for a script or
// another app. A token acts as its owner, and httpapi.tokenRefuses keeps it to
// the work itself, away from anything that manages the account.

// TokenPrefix starts every token, so a secret scanner can spot a leaked one.
const TokenPrefix = "mila_"

const (
	maxTokens       = 20
	maxTokenName    = 80
	tokenTouchEvery = time.Minute
)

// TokenInput is what a new token is to be.
type TokenInput struct {
	Name     string
	CanWrite bool
	// Workspaces are the ones it reaches; none for every workspace the
	// person is in, now and later.
	Workspaces    []string
	ExpiresInDays int // 0 for never
	// OAuthClientID is the app the token is for, when an app was given it
	// by OAuth: it reaches only the MCP endpoint, and replaces any the app
	// had from this person before.
	OAuthClientID string
}

// Token is an API token with the workspaces it reaches.
type Token struct {
	sqlitedb.ApiToken
	// Workspaces are the ones it reaches, when not AllWorkspaces.
	Workspaces []string
}

// CreateToken makes a token and returns it with its secret, which is never
// available again. The person is told by email.
func (s *Service) CreateToken(ctx context.Context, userID string, in TokenInput, c Client) (Token, string, error) {
	if err := s.notBot(ctx, userID); err != nil {
		return Token{}, "", err
	}
	var t Token
	var secret string
	var user store.User
	err := s.st.InTx(ctx, func(q store.Queries) error {
		var err error
		t, secret, user, err = s.makeToken(ctx, q, userID, in, c)
		return err
	})
	if err != nil {
		return Token{}, "", err
	}
	s.tokenMail(ctx, user, t.ApiToken, nil)
	return t, secret, nil
}

// makeToken makes a token inside a transaction. A bot's goes in its
// owner's security log.
func (s *Service) makeToken(ctx context.Context, q store.Queries, userID string, in TokenInput, c Client) (Token, string, store.User, error) {
	t, secret, user, err := s.makeTokenRow(ctx, q, userID, in)
	if err != nil {
		return Token{}, "", store.User{}, err
	}
	event, logTo, detail := EventTokenMade, userID, t.Name
	switch {
	case in.OAuthClientID != "":
		event = EventAppConnected
	case isBot(user):
		event, logTo, detail = EventBotTokenMade, user.OwnerID.String, user.Name+"\n"+t.Name
	}
	if _, err := record(ctx, q, logTo, event, "", detail, c, false, t.CreatedAt); err != nil {
		return Token{}, "", store.User{}, err
	}
	return t, secret, user, nil
}

// makeTokenRow is makeToken's checks and rows, without the log entry.
func (s *Service) makeTokenRow(ctx context.Context, q store.Queries, userID string, in TokenInput) (Token, string, store.User, error) {
	none := func(err error) (Token, string, store.User, error) { return Token{}, "", store.User{}, err }
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > maxTokenName {
		return none(fail(Invalid, "Give the token a name of up to 80 characters."))
	}
	// History names a change by the token that made it, beside the changes
	// automations and email make; a token must not pass for one of those.
	if reservedTokenName(name) {
		return none(fail(Invalid, "History names changes made by email or by an automation so. Give the token a name of its own."))
	}
	if in.ExpiresInDays < 0 || in.ExpiresInDays > 3650 {
		return none(fail(Invalid, "A token can last up to 10 years, or never expire."))
	}
	random, _ := newToken()
	secret := TokenPrefix + random
	hash := hashToken(secret)
	now := store.Now()
	t := Token{ApiToken: sqlitedb.ApiToken{ID: newID(), UserID: userID, Name: name, TokenHash: hash, CanWrite: in.CanWrite, CreatedAt: now}}
	if in.ExpiresInDays > 0 {
		t.ExpiresAt = sql.NullTime{Time: now.AddDate(0, 0, in.ExpiresInDays), Valid: true}
	}
	if in.OAuthClientID != "" {
		t.OauthClientID = sql.NullString{String: in.OAuthClientID, Valid: true}
	}
	user, err := q.GetUser(ctx, userID)
	if err != nil {
		return none(err)
	}
	reach, err := s.checkReach(ctx, q, userID, in.Workspaces)
	if err != nil {
		return none(err)
	}
	t.AllWorkspaces, t.Workspaces = reach == nil, reach
	if in.OAuthClientID != "" {
		if err := q.RevokeAppApiTokens(ctx, sqlitedb.RevokeAppApiTokensParams{Now: sql.NullTime{Time: now, Valid: true}, UserID: userID, ClientID: t.OauthClientID}); err != nil {
			return none(err)
		}
	}
	n, err := q.CountApiTokens(ctx, userID)
	if err != nil {
		return none(err)
	}
	if n >= maxTokens {
		if isBot(user) {
			return none(fail(Invalid, "A bot can have 20 tokens at most. Revoke one it no longer uses."))
		}
		return none(fail(Invalid, "You can have 20 tokens at most. Revoke one you no longer use."))
	}
	if err := q.InsertApiToken(ctx, sqlitedb.InsertApiTokenParams{
		ID: t.ID, UserID: userID, Name: name, TokenHash: hash, CanWrite: in.CanWrite,
		AllWorkspaces: t.AllWorkspaces, Now: now, ExpiresAt: t.ExpiresAt, OauthClientID: t.OauthClientID,
	}); err != nil {
		return none(err)
	}
	if err := setReach(ctx, q, t.ID, reach); err != nil {
		return none(err)
	}
	return t, secret, user, nil
}

// checkReach checks the workspaces a token is to reach: each one its
// person is in, named once. Nil means all of them, now and later; it
// sorts the rest.
func (s *Service) checkReach(ctx context.Context, q store.Queries, userID string, workspaces []string) ([]string, error) {
	if len(workspaces) == 0 {
		return nil, nil
	}
	out := slices.Clone(workspaces)
	slices.Sort(out)
	out = slices.Compact(out)
	for _, ws := range out {
		if _, _, err := s.access(ctx, q, userID, ws, authz.ViewWorkspace); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// setReach writes the workspaces a token reaches, nil for all.
func setReach(ctx context.Context, q store.Queries, tokenID string, reach []string) error {
	if err := q.SetApiTokenAllWorkspaces(ctx, sqlitedb.SetApiTokenAllWorkspacesParams{ID: tokenID, AllWorkspaces: reach == nil}); err != nil {
		return err
	}
	if err := q.DeleteApiTokenWorkspaces(ctx, tokenID); err != nil {
		return err
	}
	for _, ws := range reach {
		if err := q.InsertApiTokenWorkspace(ctx, sqlitedb.InsertApiTokenWorkspaceParams{TokenID: tokenID, WorkspaceID: ws}); err != nil {
			return err
		}
	}
	return nil
}

// reservedTokenName is a name history gives changes that came another way.
func reservedTokenName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	return lower == "email" || strings.HasPrefix(lower, "automation") || lower == "an automation"
}

// tokenMail tells the person a token was made, or an app connected; for a
// bot's token, its owner, as owner.
func (s *Service) tokenMail(ctx context.Context, user store.User, t sqlitedb.ApiToken, bot *store.User) {
	// On this computer there is no mailbox: the security log has it.
	if s.cfg.Local {
		return
	}
	if bot != nil {
		m := mailer.Message{
			To:      user.Email,
			Subject: "A new API token was made for your bot " + bot.Name,
			Text: "Hi " + user.Name + ",\n\nAn API token named \"" + t.Name + "\" was just made for your bot " + bot.Name + ". It can act as the bot, so if this was not you, revoke it now in Settings, Bots:\n\n" +
				s.cfg.BaseURL + "/settings/bots/" + bot.ID + "\n",
		}
		if err := s.mail.Send(ctx, m); err != nil {
			s.log.Warn("API token email not sent", "err", err)
		}
		return
	}
	m := mailer.Message{
		To:      user.Email,
		Subject: "A new API token was made for your Mila account",
		Text: "Hi " + user.Name + ",\n\nAn API token named \"" + t.Name + "\" was just made for your account. It can act as you, so if this was not you, revoke it now in Settings, API tokens:\n\n" +
			s.cfg.BaseURL + "/settings/tokens\n",
	}
	if t.OauthClientID.Valid {
		m.Subject = "An app was connected to your Mila account"
		// The name is the app's own words, which a stranger chose: said as
		// such, so it can't pass for Mila speaking.
		m.Text = "Hi " + user.Name + ",\n\nAn app that calls itself \"" + t.Name + "\" was just connected to your account, and can now use Mila's tools as you. That name is the app's own; Mila doesn't check it. If this was not you, revoke it now in Settings, API tokens:\n\n" +
			s.cfg.BaseURL + "/settings/tokens\n"
	}
	if err := s.mail.Send(ctx, m); err != nil {
		// The token is made, and is in the security log; that is enough.
		s.log.Warn("API token email not sent", "err", err)
	}
}

// Tokens lists someone's tokens that are not revoked, newest first.
func (s *Service) Tokens(ctx context.Context, userID string) ([]Token, error) {
	return tokens(ctx, s.st, userID)
}

func tokens(ctx context.Context, q store.Queries, userID string) ([]Token, error) {
	list, err := q.ListApiTokens(ctx, userID)
	if err != nil {
		return nil, err
	}
	reach, err := q.ListUserApiTokenWorkspaces(ctx, userID)
	if err != nil {
		return nil, err
	}
	by := map[string][]string{}
	for _, r := range reach {
		by[r.TokenID] = append(by[r.TokenID], r.WorkspaceID)
	}
	out := make([]Token, len(list))
	for i, t := range list {
		out[i] = Token{ApiToken: t}
		if !t.AllWorkspaces {
			out[i].Workspaces = by[t.ID]
			if out[i].Workspaces == nil {
				out[i].Workspaces = []string{}
			}
		}
	}
	return out, nil
}

// RevokeToken stops one of the person's tokens working, at once.
func (s *Service) RevokeToken(ctx context.Context, userID, tokenID string, c Client) error {
	if err := s.notBot(ctx, userID); err != nil {
		return err
	}
	return s.st.InTx(ctx, func(q store.Queries) error {
		return revokeToken(ctx, q, userID, tokenID, userID, EventTokenRevoked, "", c)
	})
}

// revokeToken revokes one of someone's tokens and logs it in logTo's
// security log, the token's name after prefix.
func revokeToken(ctx context.Context, q store.Queries, userID, tokenID, logTo, event, prefix string, c Client) error {
	now := store.Now()
	name, err := q.RevokeApiToken(ctx, sqlitedb.RevokeApiTokenParams{ID: tokenID, UserID: userID, Now: sql.NullTime{Time: now, Valid: true}})
	if errors.Is(err, sql.ErrNoRows) {
		return fail(NotFound, "No such token.")
	}
	if err != nil {
		return err
	}
	_, err = record(ctx, q, logTo, event, "", prefix+name, c, false, now)
	return err
}

// SetTokenReach changes the workspaces one of the person's tokens reaches:
// none for all of them, now and later. The secret stays, and so does
// whether it may write.
func (s *Service) SetTokenReach(ctx context.Context, userID, tokenID string, workspaces []string, c Client) (Token, error) {
	if err := s.notBot(ctx, userID); err != nil {
		return Token{}, err
	}
	var t Token
	var user store.User
	grew := false
	err := s.st.InTx(ctx, func(q store.Queries) error {
		var err error
		if user, err = q.GetUser(ctx, userID); err != nil {
			return err
		}
		t, grew, err = s.setTokenReach(ctx, q, userID, tokenID, workspaces)
		if err != nil {
			return err
		}
		_, err = record(ctx, q, userID, EventTokenReachChanged, "", t.Name, c, false, store.Now())
		return err
	})
	if err == nil && grew {
		s.reachMail(ctx, user, t, nil)
	}
	return t, err
}

// ReachGrows reports whether a change to a token's workspaces would let it
// reach one it doesn't now: that asks for a recent sign-in, as making a
// token does, while narrowing one never does. botID is "" for the person's
// own token.
func (s *Service) ReachGrows(ctx context.Context, actorID, botID, tokenID string, workspaces []string) (bool, error) {
	userID := actorID
	if botID != "" {
		if _, _, err := s.bot(ctx, s.st, actorID, botID, false); err != nil {
			return false, err
		}
		userID = botID
	}
	row, err := s.st.GetApiToken(ctx, sqlitedb.GetApiTokenParams{ID: tokenID, UserID: userID})
	if errors.Is(err, sql.ErrNoRows) {
		return false, fail(NotFound, "No such token.")
	}
	if err != nil {
		return false, err
	}
	return s.grows(ctx, s.st, row, workspaces)
}

// grows reports whether workspaces (none for all) reach beyond what a token
// reaches now.
func (s *Service) grows(ctx context.Context, q store.Queries, t sqlitedb.ApiToken, workspaces []string) (bool, error) {
	if t.AllWorkspaces {
		return false, nil
	}
	if len(workspaces) == 0 {
		return true, nil
	}
	now, err := q.ListApiTokenWorkspaces(ctx, t.ID)
	if err != nil {
		return false, err
	}
	for _, ws := range workspaces {
		if !slices.Contains(now, ws) {
			return true, nil
		}
	}
	return false, nil
}

// reachMail tells someone that one of their tokens, or their bot's, now
// reaches more workspaces than before, as making one tells them.
func (s *Service) reachMail(ctx context.Context, user store.User, t Token, bot *store.User) {
	if s.cfg.Local {
		return
	}
	whose, where := "your account", s.cfg.BaseURL+"/settings/tokens"
	if bot != nil {
		whose, where = "your bot "+bot.Name, s.cfg.BaseURL+"/settings/bots/"+bot.ID
	}
	if err := s.mail.Send(ctx, mailer.Message{
		To:      user.Email,
		Subject: "An API token of yours now reaches more of Mila",
		Text: "Hi " + user.Name + ",\n\nThe API token \"" + t.Name + "\" of " + whose + " was just changed to reach more workspaces than before. If this was not you, revoke it now:\n\n" +
			where + "\n",
	}); err != nil {
		s.log.Warn("API token email not sent", "err", err)
	}
}

func (s *Service) setTokenReach(ctx context.Context, q store.Queries, userID, tokenID string, workspaces []string) (Token, bool, error) {
	row, err := q.GetApiToken(ctx, sqlitedb.GetApiTokenParams{ID: tokenID, UserID: userID})
	if errors.Is(err, sql.ErrNoRows) {
		return Token{}, false, fail(NotFound, "No such token.")
	}
	if err != nil {
		return Token{}, false, err
	}
	reach, err := s.checkReach(ctx, q, userID, workspaces)
	if err != nil {
		return Token{}, false, err
	}
	grew, err := s.grows(ctx, q, row, reach)
	if err != nil {
		return Token{}, false, err
	}
	if err := setReach(ctx, q, tokenID, reach); err != nil {
		return Token{}, false, err
	}
	row.AllWorkspaces = reach == nil
	return Token{ApiToken: row, Workspaces: reach}, grew, nil
}

// AuthenticateToken finds who a token acts as. One that is unknown, revoked or
// past its date is Unauthenticated, as is one whose owner has gone.
func (s *Service) AuthenticateToken(ctx context.Context, secret string) (*Authenticated, error) {
	refused := fail(Unauthenticated, "That API token is not valid, or has expired or been revoked.")
	if !strings.HasPrefix(secret, TokenPrefix) {
		return nil, refused
	}
	t, err := s.st.GetApiTokenByHash(ctx, hashToken(secret))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, refused
	}
	if err != nil {
		return nil, err
	}
	now := store.Now()
	if t.ExpiresAt.Valid && !t.ExpiresAt.Time.After(now) {
		return nil, refused
	}
	user, err := s.st.GetUser(ctx, t.UserID)
	if err != nil {
		return nil, err
	}
	if user.DeletedAt.Valid {
		return nil, refused
	}
	if isBot(user) {
		on, err := s.botsAllowed(ctx, s.st)
		if err != nil {
			return nil, err
		}
		if !on {
			return nil, fail(Unauthenticated, "Bots are turned off on this Mila, so a bot's tokens do not work. An instance admin can turn them on again.")
		}
		// A bot goes with its owner; one left behind, or owned by a bot,
		// does nothing.
		if owner, err := s.st.GetUser(ctx, user.OwnerID.String); errors.Is(err, sql.ErrNoRows) || err == nil && (owner.DeletedAt.Valid || isBot(owner)) {
			return nil, refused
		} else if err != nil {
			return nil, err
		}
	}
	auth := &Authenticated{User: user, Token: &t}
	if !t.AllWorkspaces {
		if auth.Reach, err = s.st.ListApiTokenWorkspaces(ctx, t.ID); err != nil {
			return nil, err
		}
	}
	if !t.LastUsedAt.Valid || now.Sub(t.LastUsedAt.Time) > tokenTouchEvery {
		if err := s.st.TouchApiToken(ctx, sqlitedb.TouchApiTokenParams{
			ID: t.ID, Now: sql.NullTime{Time: now, Valid: true}, Before: sql.NullTime{Time: now.Add(-tokenTouchEvery), Valid: true},
		}); err != nil {
			return nil, err
		}
	}
	return auth, nil
}

// NoteWebhook puts a change to where a webhook sends, or who can check it, in the
// person's security log: it is a way out for the workspace's work.
func (s *Service) NoteWebhook(ctx context.Context, userID, address string, c Client) error {
	return s.st.InTx(ctx, func(q store.Queries) error {
		_, err := record(ctx, q, userID, EventWebhookChanged, "", address, c, false, store.Now())
		return err
	})
}
