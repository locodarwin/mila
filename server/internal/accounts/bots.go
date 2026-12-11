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

// Bots: accounts that are clearly not people. A bot has a name and a
// picture and belongs to workspaces as a member or guest, so tasks can be
// assigned to it and it can be mentioned; it acts only through API tokens
// its owner makes, and never signs in. The account is who did what; its
// tokens are its keys, revoked and replaced without changing that.

// The kinds of account.
const (
	KindPerson = "person"
	KindBot    = "bot"
)

const (
	// MaxBots is how many bots one person may own.
	MaxBots = 25
	// botsKey is the instance setting that turns bots off ("off"); unset,
	// people may make them.
	botsKey = "bots"
)

// errBotSignIn refuses every way of signing in as a bot.
var errBotSignIn = fail(Forbidden, "A bot can't sign in. It works only through the API tokens its owner makes.")

// isBot reports whether an account is a bot.
func isBot(u store.User) bool { return u.Kind == KindBot }

// BotReaches reports whether a bot's token may reach a workspace as far as
// its owner goes: only where the owner could add the bot with its role
// there. Dropping bots when their owner leaves or steps down keeps this so;
// this is the second lock. Anyone else, or a bot not in the workspace (the
// usual checks refuse that), passes.
func (s *Service) BotReaches(ctx context.Context, bot store.User, workspaceID string) (bool, error) {
	if !isBot(bot) {
		return true, nil
	}
	m, err := s.st.GetMembership(ctx, sqlitedb.GetMembershipParams{WorkspaceID: workspaceID, UserID: bot.ID})
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	owner, err := s.st.GetMembership(ctx, sqlitedb.GetMembershipParams{WorkspaceID: workspaceID, UserID: bot.OwnerID.String})
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return authz.CanAddBotAs(authz.Role(owner.Role), authz.Role(m.Role)), nil
}

// IsBot reports whether an account is a bot, for other packages.
func IsBot(u store.User) bool { return isBot(u) }

// botEmail is the reserved address a bot holds, under .invalid (RFC 2606),
// which reaches nobody: email stays unique and required for people, and
// nothing ever shows or sends to it.
func botEmail(id string) string { return "bot-" + id + "@bot.invalid" }

// notBot refuses what only a person may do.
func (s *Service) notBot(ctx context.Context, userID string) error {
	u, err := s.st.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	if isBot(u) {
		return fail(Forbidden, "A bot can't do that.")
	}
	return nil
}

// botsAllowed reports whether the instance lets people make bots, and
// bots' tokens work.
func (s *Service) botsAllowed(ctx context.Context, q store.Queries) (bool, error) {
	// On this computer there is no admin to ask, and Settings, Admin is
	// closed: bots are simply on.
	if s.cfg.Local {
		return true, nil
	}
	v, err := q.GetInstanceSetting(ctx, botsKey)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	return v != "off", err
}

// BotsAllowed reports whether people may make bots on this instance.
func (s *Service) BotsAllowed(ctx context.Context) (bool, error) { return s.botsAllowed(ctx, s.st) }

// SetBotsAllowed is the instance admins' switch. Off, nobody can make a
// bot and every bot's tokens stop working until it is on again.
func (s *Service) SetBotsAllowed(ctx context.Context, adminID string, on bool) error {
	if _, err := s.admin(ctx, s.st, adminID, authz.ManageBots); err != nil {
		return err
	}
	value := "on"
	if !on {
		value = "off"
	}
	return s.st.SetInstanceSetting(ctx, botsKey, value)
}

// BotWorkspace is a workspace a bot is in, with its role there.
type BotWorkspace struct {
	ID   string
	Name string
	Role string
}

// Bot is a bot as its owner sees it.
type Bot struct {
	store.User
	OwnerName  string
	Workspaces []BotWorkspace
	// Tokens is how many of its tokens are not revoked.
	Tokens int
	// LastUsedAt is when one of those was last used; nil for never.
	LastUsedAt *time.Time
}

// BotPlace is a workspace a new bot joins, and its role there.
type BotPlace struct {
	WorkspaceID string
	Role        authz.Role
}

// BotInput is a new bot: its name, where it joins, and the token it is
// made with, if any.
type BotInput struct {
	Name       string
	Workspaces []BotPlace
	Token      *TokenInput
}

// bot loads a bot someone may manage: the owner, or with ManageBots an
// instance admin (asAdmin). Anything else is NotFound, so a bot's ID says
// nothing to others.
func (s *Service) bot(ctx context.Context, q store.Queries, actorID, botID string, asAdmin bool) (store.User, store.User, error) {
	actor, err := q.GetUser(ctx, actorID)
	if err != nil {
		return store.User{}, store.User{}, err
	}
	b, err := q.GetUser(ctx, botID)
	missing := errors.Is(err, sql.ErrNoRows) || err == nil && (!isBot(b) || b.DeletedAt.Valid)
	if err != nil && !missing {
		return store.User{}, store.User{}, err
	}
	if missing {
		return actor, b, fail(NotFound, "No such bot.")
	}
	if authz.CanManageBot(actor.ID, isBot(actor) || actor.DeletedAt.Valid, b.OwnerID.String) {
		return actor, b, nil
	}
	if asAdmin && authz.CanInstance(actor.IsInstanceAdmin && !actor.DeletedAt.Valid && !isBot(actor), authz.ManageBots) {
		return actor, b, nil
	}
	return actor, b, fail(NotFound, "No such bot.")
}

// botView fills in a bot's owner, workspaces and tokens.
func (s *Service) botView(ctx context.Context, q store.Queries, b store.User) (Bot, error) {
	out := Bot{User: b}
	if b.OwnerID.Valid {
		owner, err := q.GetUser(ctx, b.OwnerID.String)
		if err != nil {
			return Bot{}, err
		}
		out.OwnerName = owner.Name
	}
	spaces, err := q.ListWorkspacesForUser(ctx, b.ID)
	if err != nil {
		return Bot{}, err
	}
	out.Workspaces = make([]BotWorkspace, len(spaces))
	for i, w := range spaces {
		out.Workspaces[i] = BotWorkspace{ID: w.ID, Name: w.Name, Role: w.Role}
	}
	list, err := q.ListApiTokens(ctx, b.ID)
	if err != nil {
		return Bot{}, err
	}
	out.Tokens = len(list)
	for _, t := range list {
		if t.LastUsedAt.Valid && (out.LastUsedAt == nil || t.LastUsedAt.Time.After(*out.LastUsedAt)) {
			at := t.LastUsedAt.Time
			out.LastUsedAt = &at
		}
	}
	return out, nil
}

// Bots lists the bots someone owns, by name.
func (s *Service) Bots(ctx context.Context, ownerID string) ([]Bot, error) {
	if err := s.notBot(ctx, ownerID); err != nil {
		return nil, err
	}
	list, err := s.st.ListBotsOf(ctx, sql.NullString{String: ownerID, Valid: true})
	if err != nil {
		return nil, err
	}
	out := make([]Bot, len(list))
	for i, b := range list {
		if out[i], err = s.botView(ctx, s.st, b); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// GetBot is one of someone's bots.
func (s *Service) GetBot(ctx context.Context, actorID, botID string) (Bot, error) {
	_, b, err := s.bot(ctx, s.st, actorID, botID, false)
	if err != nil {
		return Bot{}, err
	}
	return s.botView(ctx, s.st, b)
}

// MayMakeBots reports whether someone may make a bot now, and why not.
func (s *Service) MayMakeBots(ctx context.Context, userID string) (bool, string, error) {
	err := s.canMakeBot(ctx, s.st, userID)
	if err != nil && KindOf(err) == 0 {
		return false, "", err
	}
	if err != nil {
		return false, err.Error(), nil
	}
	return true, "", nil
}

// canMakeBot checks someone may make one more bot.
func (s *Service) canMakeBot(ctx context.Context, q store.Queries, userID string) error {
	owner, err := q.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	on, err := s.botsAllowed(ctx, q)
	if err != nil {
		return err
	}
	if !on {
		return fail(Forbidden, "Bots are turned off on this Mila. An instance admin can turn them on in Settings, Admin.")
	}
	spaces, err := q.ListWorkspacesForUser(ctx, userID)
	if err != nil {
		return err
	}
	best := authz.Guest
	for _, w := range spaces {
		// Everyone owns their Personal workspace; it says nothing, except on
		// this computer, where a bot may join it.
		if r := authz.Role(w.Role); (!w.IsPersonal || s.cfg.Local) && authz.Can(r, authz.EditContent) {
			best = authz.Member
		}
	}
	if !authz.CanMakeBot(isBot(owner) || owner.DeletedAt.Valid, best, on) {
		if isBot(owner) {
			return fail(Forbidden, "A bot can't make bots.")
		}
		return fail(Forbidden, "Only a member of a shared workspace can make a bot, not a guest.")
	}
	n, err := q.CountBotsOf(ctx, sql.NullString{String: userID, Valid: true})
	if err != nil {
		return err
	}
	if n >= MaxBots {
		return fail(Conflict, "You have %d bots, the most there can be. Delete one you no longer use.", MaxBots)
	}
	return nil
}

// MakeBot makes a bot owned by someone, adds it to the workspaces chosen
// and, if asked, makes its first token, whose secret is returned this once.
func (s *Service) MakeBot(ctx context.Context, ownerID string, in BotInput, c Client) (Bot, *Token, string, error) {
	name, err := cleanName(in.Name, "Name")
	if err != nil {
		return Bot{}, nil, "", err
	}
	var bot store.User
	var owner store.User
	var token *Token
	var secret string
	err = s.st.InTx(ctx, func(q store.Queries) error {
		if err := s.canMakeBot(ctx, q, ownerID); err != nil {
			return err
		}
		var err error
		if owner, err = q.GetUser(ctx, ownerID); err != nil {
			return err
		}
		id := newID()
		now := store.Now()
		if err := q.CreateBot(ctx, sqlitedb.CreateBotParams{
			ID: id, Email: botEmail(id), Name: name, Now: now, OwnerID: sql.NullString{String: ownerID, Valid: true},
		}); err != nil {
			return err
		}
		if bot, err = q.GetUser(ctx, id); err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, p := range in.Workspaces {
			if seen[p.WorkspaceID] {
				continue
			}
			seen[p.WorkspaceID] = true
			if err := s.addBot(ctx, q, owner, bot, p.WorkspaceID, p.Role); err != nil {
				return err
			}
		}
		if _, err := record(ctx, q, ownerID, EventBotMade, "", name, c, false, now); err != nil {
			return err
		}
		if in.Token != nil {
			if in.Token.Name == "" {
				in.Token.Name = "First token"
			}
			t, sec, _, err := s.makeToken(ctx, q, id, *in.Token, c)
			if err != nil {
				return err
			}
			token, secret = &t, sec
		}
		return nil
	})
	if err != nil {
		return Bot{}, nil, "", err
	}
	s.botJoined(ctx, bot.ID, in.Workspaces)
	if token != nil {
		s.tokenMail(ctx, owner, token.ApiToken, &bot)
	}
	view, err := s.botView(ctx, s.st, bot)
	return view, token, secret, err
}

// addBot puts a bot in a workspace with a role, by the workspace's rules
// for adding people: the bot's owner must be allowed to invite someone
// with that role there, and a bot is only a member or a guest.
func (s *Service) addBot(ctx context.Context, q store.Queries, owner, bot store.User, workspaceID string, role authz.Role) error {
	ws, actor, err := s.access(ctx, q, owner.ID, workspaceID, authz.ViewWorkspace)
	if err != nil {
		return err
	}
	// A Personal workspace is one person's alone; on this computer, where
	// nobody else is, their bots may join it too.
	if ws.IsPersonal && !s.cfg.Local {
		return fail(Invalid, "A bot can't join a Personal workspace. Add it to a shared one.")
	}
	if !authz.BotRole(role) {
		return fail(Invalid, "A bot joins a workspace as a member or a guest.")
	}
	// Nobody shares a project with a guest on this computer, so a guest
	// would see nothing.
	if s.cfg.Local && role != authz.Member {
		return fail(Invalid, "On this computer a bot joins a workspace as a member.")
	}
	if !authz.CanAddBotAs(actor, role) {
		return fail(Forbidden, "Only the owners and admins of %s can add a bot to it, as they add people.", ws.Name)
	}
	if _, err := q.GetMembership(ctx, sqlitedb.GetMembershipParams{WorkspaceID: workspaceID, UserID: bot.ID}); err == nil {
		return fail(Conflict, "%s is in %s already.", bot.Name, ws.Name)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err := q.CreateMembership(ctx, sqlitedb.CreateMembershipParams{
		WorkspaceID: workspaceID, UserID: bot.ID, Role: string(role), Now: store.Now(),
	}); err != nil {
		return err
	}
	return store.ResetMember(ctx, q, workspaceID, bot.ID)
}

// botJoined tells the bot's new workspaces' people it is there.
func (s *Service) botJoined(ctx context.Context, botID string, places []BotPlace) {
	s.events.MembershipChanged(botID)
	for _, p := range places {
		s.events.AccessChanged(p.WorkspaceID, botID)
	}
	s.peopleChanged(ctx, botID)
}

// AddBotToWorkspace adds one of someone's bots to a workspace.
func (s *Service) AddBotToWorkspace(ctx context.Context, actorID, botID, workspaceID string, role authz.Role) (Bot, error) {
	var b store.User
	err := s.st.InTx(ctx, func(q store.Queries) error {
		owner, bot, err := s.bot(ctx, q, actorID, botID, false)
		if err != nil {
			return err
		}
		b = bot
		return s.addBot(ctx, q, owner, bot, workspaceID, role)
	})
	if err != nil {
		return Bot{}, err
	}
	s.botJoined(ctx, botID, []BotPlace{{WorkspaceID: workspaceID, Role: role}})
	return s.botView(ctx, s.st, b)
}

// RemoveBotFromWorkspace takes one of someone's bots out of a workspace,
// whatever their own role there. A workspace's owners and admins can
// remove it too, as they remove anyone (RemoveMember).
func (s *Service) RemoveBotFromWorkspace(ctx context.Context, actorID, botID, workspaceID string) (Bot, error) {
	var b store.User
	var out removal
	err := s.st.InTx(ctx, func(q store.Queries) error {
		_, bot, err := s.bot(ctx, q, actorID, botID, false)
		if err != nil {
			return err
		}
		b = bot
		if _, err := q.GetMembership(ctx, sqlitedb.GetMembershipParams{WorkspaceID: workspaceID, UserID: botID}); errors.Is(err, sql.ErrNoRows) {
			return fail(NotFound, "%s is not in that workspace.", bot.Name)
		} else if err != nil {
			return err
		}
		return s.removeMembership(ctx, q, workspaceID, botID, &out)
	})
	if err != nil {
		return Bot{}, err
	}
	out.bots = append(out.bots, botID)
	s.removed(ctx, workspaceID, out)
	s.peopleChanged(ctx, actorID)
	return s.botView(ctx, s.st, b)
}

// RenameBot changes one of someone's bots' name.
func (s *Service) RenameBot(ctx context.Context, actorID, botID, name string) (Bot, error) {
	name, err := cleanName(name, "Name")
	if err != nil {
		return Bot{}, err
	}
	_, b, err := s.bot(ctx, s.st, actorID, botID, false)
	if err != nil {
		return Bot{}, err
	}
	if b.Name != name {
		if err := s.st.UpdateUserName(ctx, sqlitedb.UpdateUserNameParams{ID: botID, Name: name, Now: store.Now()}); err != nil {
			return Bot{}, err
		}
		s.peopleChanged(ctx, botID)
		b.Name = name
	}
	return s.botView(ctx, s.st, b)
}

// SetBotAvatar gives one of someone's bots a picture by its file key, or
// removes it when key is empty.
func (s *Service) SetBotAvatar(ctx context.Context, actorID, botID, key string) (Bot, error) {
	_, b, err := s.bot(ctx, s.st, actorID, botID, false)
	if err != nil {
		return Bot{}, err
	}
	if b.Avatar.String != key {
		if err := s.setAvatar(ctx, botID, key); err != nil {
			return Bot{}, err
		}
		b.Avatar = sql.NullString{String: key, Valid: key != ""}
	}
	return s.botView(ctx, s.st, b)
}

// BotTokens lists one of someone's bots' tokens, newest first.
func (s *Service) BotTokens(ctx context.Context, actorID, botID string) ([]Token, error) {
	if _, _, err := s.bot(ctx, s.st, actorID, botID, false); err != nil {
		return nil, err
	}
	return tokens(ctx, s.st, botID)
}

// MakeBotToken makes a token for one of someone's bots, reaching its
// workspaces as asked. It goes in the owner's security log and emails them.
func (s *Service) MakeBotToken(ctx context.Context, actorID, botID string, in TokenInput, c Client) (Token, string, error) {
	in.OAuthClientID = ""
	var t Token
	var secret string
	var owner, bot store.User
	err := s.st.InTx(ctx, func(q store.Queries) error {
		var err error
		if owner, bot, err = s.bot(ctx, q, actorID, botID, false); err != nil {
			return err
		}
		if on, err := s.botsAllowed(ctx, q); err != nil {
			return err
		} else if !on {
			return fail(Forbidden, "Bots are turned off on this Mila, so their tokens don't work. An instance admin can turn them on in Settings, Admin.")
		}
		t, secret, _, err = s.makeToken(ctx, q, botID, in, c)
		return err
	})
	if err != nil {
		return Token{}, "", err
	}
	s.tokenMail(ctx, owner, t.ApiToken, &bot)
	return t, secret, nil
}

// RevokeBotToken stops one of a bot's tokens working, at once.
func (s *Service) RevokeBotToken(ctx context.Context, actorID, botID, tokenID string, c Client) error {
	return s.st.InTx(ctx, func(q store.Queries) error {
		owner, bot, err := s.bot(ctx, q, actorID, botID, false)
		if err != nil {
			return err
		}
		return revokeToken(ctx, q, botID, tokenID, owner.ID, EventBotTokenRevoked, bot.Name+"\n", c)
	})
}

// SetBotTokenReach changes the workspaces one of a bot's tokens reaches,
// keeping its secret: none for all of the bot's, now and later.
func (s *Service) SetBotTokenReach(ctx context.Context, actorID, botID, tokenID string, workspaces []string, c Client) (Token, error) {
	var t Token
	var owner, bot store.User
	grew := false
	err := s.st.InTx(ctx, func(q store.Queries) error {
		var err error
		if owner, bot, err = s.bot(ctx, q, actorID, botID, false); err != nil {
			return err
		}
		if t, grew, err = s.setTokenReach(ctx, q, botID, tokenID, workspaces); err != nil {
			return err
		}
		_, err = record(ctx, q, owner.ID, EventBotTokenReachChanged, "", bot.Name+"\n"+t.Name, c, false, store.Now())
		return err
	})
	if err == nil && grew {
		s.reachMail(ctx, owner, t, &bot)
	}
	return t, err
}

// DeleteBot deletes one of someone's bots, or any bot for an instance
// admin. As deleting an account, its tokens stop at once and it leaves
// every workspace, while its past work keeps its name.
func (s *Service) DeleteBot(ctx context.Context, actorID, botID string, c Client) error {
	actor, b, err := s.bot(ctx, s.st, actorID, botID, true)
	if err != nil {
		return err
	}
	method, by := "", ""
	if actor.ID != b.OwnerID.String {
		method, by = MethodAdmin, actor.Name
	}
	return s.deleteBot(ctx, b, method, by, c)
}

// deleteBot deletes a bot: its assignments end through sync, and it is
// taken out of everything, keeping its name for what it did. The owner's
// security log says so, with the admin's name when method is admin.
func (s *Service) deleteBot(ctx context.Context, bot store.User, method, by string, c Client) error {
	var pausedIn []string
	defer func() {
		for _, ws := range pausedIn {
			s.notices.WebhooksPaused(ctx, ws)
		}
	}()
	memberships, err := s.st.ListUserMemberships(ctx, bot.ID)
	if err != nil {
		return err
	}
	coMembers := map[string]bool{}
	for _, m := range memberships {
		ids, err := s.st.ListMemberIDs(ctx, m.ID)
		if err != nil {
			return err
		}
		for _, id := range ids {
			coMembers[id] = true
		}
		if s.content != nil && !m.DeletedAt.Valid {
			if err := s.content.Forget(ctx, m.ID, bot.ID); err != nil {
				return err
			}
		}
	}
	err = s.st.InTx(ctx, func(q store.Queries) error {
		hooked, err := q.ListWebhookWorkspacesOf(ctx, bot.ID)
		if err != nil {
			return err
		}
		for _, ws := range hooked {
			paused := false
			if err := s.pauseWebhooksOf(ctx, q, ws, bot.ID, &paused); err != nil {
				return err
			}
			if paused {
				pausedIn = append(pausedIn, ws)
			}
		}
		if err := deleteUserRows(ctx, q, bot); err != nil {
			return err
		}
		if err := q.RetireBot(ctx, sqlitedb.RetireBotParams{ID: bot.ID, Now: store.NullNow()}); err != nil {
			return err
		}
		if !bot.OwnerID.Valid {
			return nil
		}
		owner, err := q.GetUser(ctx, bot.OwnerID.String)
		if err != nil || owner.DeletedAt.Valid {
			return err
		}
		detail := bot.Name
		if method == MethodAdmin {
			detail += "\n" + by
		}
		_, err = record(ctx, q, owner.ID, EventBotDeleted, method, detail, c, false, store.Now())
		return err
	})
	if err != nil {
		return err
	}
	others := make([]string, 0, len(coMembers)+1)
	for id := range coMembers {
		others = append(others, id)
	}
	s.events.MembershipChanged(append(others, bot.ID)...)
	if len(others) > 0 {
		s.events.PeopleChanged(others...)
	}
	s.log.Info("bot deleted", "bot", bot.ID, "workspaces_left", len(memberships))
	return nil
}

// AdminBot is a bot as the admin page lists it.
type AdminBot struct {
	sqlitedb.ListAllBotsRow
	LastUsedAt *time.Time
}

// AllBots lists every bot on the instance, for its admins.
func (s *Service) AllBots(ctx context.Context, adminID string) ([]AdminBot, error) {
	if _, err := s.admin(ctx, s.st, adminID, authz.ManageBots); err != nil {
		return nil, err
	}
	list, err := s.st.ListAllBots(ctx)
	if err != nil {
		return nil, err
	}
	uses, err := s.st.ListBotTokenUses(ctx)
	if err != nil {
		return nil, err
	}
	last := map[string]time.Time{}
	for _, u := range uses {
		if u.LastUsedAt.Time.After(last[u.UserID]) {
			last[u.UserID] = u.LastUsedAt.Time
		}
	}
	out := make([]AdminBot, len(list))
	for i, b := range list {
		out[i] = AdminBot{ListAllBotsRow: b}
		if t, ok := last[b.ID]; ok {
			out[i].LastUsedAt = &t
		}
	}
	return out, nil
}

// livePerson loads an account that is a person and not deleted.
func livePerson(ctx context.Context, q store.Queries, id, what string) (store.User, error) {
	u, err := q.GetUser(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (u.DeletedAt.Valid || isBot(u)) {
		return u, fail(NotFound, "No such %s.", what)
	}
	return u, err
}

// roomForBot checks a person may own one more bot.
func roomForBot(ctx context.Context, q store.Queries, owner store.User) error {
	n, err := q.CountBotsOf(ctx, sql.NullString{String: owner.ID, Valid: true})
	if err != nil {
		return err
	}
	if n >= MaxBots {
		return fail(Conflict, "%s has %d bots, the most there can be.", owner.Name, MaxBots)
	}
	return nil
}

// GiveBot gives a bot to another owner, for an instance admin. Both owners'
// security logs say so.
func (s *Service) GiveBot(ctx context.Context, adminID, botID, ownerID string, c Client) (AdminBot, error) {
	err := s.st.InTx(ctx, func(q store.Queries) error {
		admin, err := s.admin(ctx, q, adminID, authz.ManageBots)
		if err != nil {
			return err
		}
		_, b, err := s.bot(ctx, q, adminID, botID, true)
		if err != nil {
			return err
		}
		if b.OwnerID.String == ownerID {
			return nil
		}
		owner, err := livePerson(ctx, q, ownerID, "person to give it to")
		if err != nil {
			return err
		}
		if err := roomForBot(ctx, q, owner); err != nil {
			return err
		}
		places, err := q.ListWorkspacesForUser(ctx, botID)
		if err != nil {
			return err
		}
		held := make([]heldPlace, len(places))
		for i, p := range places {
			held[i] = heldPlace{ID: p.ID, Name: p.Name, Role: authz.Role(p.Role)}
		}
		if err := ownerMayHold(ctx, q, owner, b.Name, held); err != nil {
			return err
		}
		// The new owner makes its tokens anew: the old owner's keys stop.
		if err := q.RevokeUserApiTokens(ctx, sqlitedb.RevokeUserApiTokensParams{UserID: botID, Now: sql.NullTime{Time: store.Now(), Valid: true}}); err != nil {
			return err
		}
		if err := q.SetBotOwner(ctx, sqlitedb.SetBotOwnerParams{ID: botID, OwnerID: sql.NullString{String: ownerID, Valid: true}, Now: store.Now()}); err != nil {
			return err
		}
		now := store.Now()
		if b.OwnerID.Valid {
			if before, err := q.GetUser(ctx, b.OwnerID.String); err != nil {
				return err
			} else if !before.DeletedAt.Valid {
				if _, err := record(ctx, q, before.ID, EventBotGivenAway, MethodAdmin, b.Name+"\n"+owner.Name+"\n"+admin.Name, c, false, now); err != nil {
					return err
				}
			}
		}
		_, err = record(ctx, q, ownerID, EventBotReceived, MethodAdmin, b.Name+"\n"+ownerNameOf(ctx, q, b)+"\n"+admin.Name, c, false, now)
		return err
	})
	if err != nil {
		return AdminBot{}, err
	}
	s.peopleChanged(ctx, botID)
	all, err := s.AllBots(ctx, adminID)
	if err != nil {
		return AdminBot{}, err
	}
	for _, b := range all {
		if b.ID == botID {
			return b, nil
		}
	}
	return AdminBot{}, fail(NotFound, "No such bot.")
}

// heldPlace is a workspace a bot is in, or would be, with its role there.
type heldPlace struct {
	ID, Name string
	Role     authz.Role
}

// ownerMayHold refuses an owner who could not have added the bot to each of
// its workspaces with its role there (CanAddBotAs): a bot never reaches
// further than its owner could put it.
func ownerMayHold(ctx context.Context, q store.Queries, owner store.User, botName string, places []heldPlace) error {
	var out []string
	for _, p := range places {
		m, err := q.GetMembership(ctx, sqlitedb.GetMembershipParams{WorkspaceID: p.ID, UserID: owner.ID})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err != nil || !authz.CanAddBotAs(authz.Role(m.Role), p.Role) {
			out = append(out, p.Name)
		}
	}
	if len(out) > 0 {
		slices.Sort(out)
		return fail(Conflict, "%s can't own %s: they can't add people to %s, where it is. Take it out of %s first, or choose someone who runs %s.",
			owner.Name, botName, strings.Join(out, ", "), plural(len(out), "that workspace", "those workspaces"), plural(len(out), "it", "them"))
	}
	return nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// ownerNameOf is the name of a bot's owner, or "nobody".
func ownerNameOf(ctx context.Context, q store.Queries, b store.User) string {
	if !b.OwnerID.Valid {
		return "nobody"
	}
	o, err := q.GetUser(ctx, b.OwnerID.String)
	if err != nil {
		return "nobody"
	}
	return o.Name
}

// ConvertToBot turns an account into a bot owned by someone, for an
// instance admin who typed its name to confirm. See convert.
func (s *Service) ConvertToBot(ctx context.Context, adminID, targetID, ownerID, typedName string, keepTokens bool, c Client) (AdminBot, error) {
	admin, err := s.admin(ctx, s.st, adminID, authz.ManageBots)
	if err != nil {
		return AdminBot{}, err
	}
	target, err := livePerson(ctx, s.st, targetID, "account")
	if err != nil {
		return AdminBot{}, err
	}
	if strings.TrimSpace(typedName) != target.Name {
		return AdminBot{}, fail(Invalid, "Type the account's name, %s, to confirm.", target.Name)
	}
	if targetID == adminID {
		return AdminBot{}, fail(Invalid, "You can't turn your own account into a bot.")
	}
	if err := s.convert(ctx, target, ownerID, MethodAdmin, admin.ID, admin.Name, keepTokens, c); err != nil {
		return AdminBot{}, err
	}
	all, err := s.AllBots(ctx, adminID)
	if err != nil {
		return AdminBot{}, err
	}
	for _, b := range all {
		if b.ID == targetID {
			return b, nil
		}
	}
	return AdminBot{}, fail(NotFound, "No such bot.")
}

// MakeBotCommand is `mila user make-bot <email> --owner <email>
// [--keep-tokens]`, run at the server.
func (s *Service) MakeBotCommand(ctx context.Context, rawEmail, rawOwner string, keepTokens bool) (store.User, error) {
	email, err := normalizeEmail(rawEmail)
	if err != nil {
		return store.User{}, err
	}
	ownerEmail, err := normalizeEmail(rawOwner)
	if err != nil {
		return store.User{}, err
	}
	target, err := s.st.GetUserByEmail(ctx, email)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (target.DeletedAt.Valid || isBot(target)) {
		return store.User{}, fail(NotFound, "No person has the email %s.", email)
	}
	if err != nil {
		return store.User{}, err
	}
	owner, err := s.st.GetUserByEmail(ctx, ownerEmail)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (owner.DeletedAt.Valid || isBot(owner)) {
		return store.User{}, fail(NotFound, "No person has the email %s.", ownerEmail)
	}
	if err != nil {
		return store.User{}, err
	}
	if err := s.convert(ctx, target, owner.ID, MethodCommand, "", "", keepTokens, Client{}); err != nil {
		return store.User{}, err
	}
	return s.st.GetUser(ctx, target.ID)
}

// trashDays is how long the trash keeps what was deleted: syncer.TrashDays,
// whose package imports this one.
const trashDays = 30

// convert turns a person's account into a bot owned by ownerID. It keeps
// the name, picture, history and workspaces. It drops the email address,
// passkeys, second step and every other way of signing in, and signs it
// out everywhere; an admin or owner role becomes member, and its own
// Personal workspace, which must be empty, goes to the new owner, shared
// from now on. What was the person's alone goes too, as when an account is
// deleted: their My Day, reminders and personal views, and their exports.
// Its API tokens end unless keepTokens says to keep them (an agent's
// account that goes on working): a person's tokens used as the bot would
// reach what its new owner may. It is refused while the account is the
// instance's last admin, the only owner of a shared workspace, or has
// anything in its Personal workspace, the trash included.
func (s *Service) convert(ctx context.Context, target store.User, ownerID, method, adminID, by string, keepTokens bool, c Client) error {
	if target.ID == ownerID {
		return fail(Invalid, "An account can't own itself as a bot. Choose another owner.")
	}
	sessions, err := s.st.ListActiveSessions(ctx, sqlitedb.ListActiveSessionsParams{UserID: target.ID, Now: store.Now()})
	if err != nil {
		return err
	}
	var pausedIn, personal, shared []string
	var owner store.User
	var tokensEnded int
	oldEmail := target.Email
	defer func() {
		for _, ws := range pausedIn {
			s.notices.WebhooksPaused(ctx, ws)
		}
	}()
	err = s.st.InTxConn(ctx, func(q store.Queries, tx *sql.Tx) error {
		target, err := livePerson(ctx, q, target.ID, "account")
		if err != nil {
			return err
		}
		oldEmail = target.Email
		if owner, err = livePerson(ctx, q, ownerID, "owner"); err != nil {
			return err
		}
		if err := roomForBot(ctx, q, owner); err != nil {
			return err
		}
		// Its own bots would be left owned by a bot, working on.
		if n, err := q.CountBotsOf(ctx, sql.NullString{String: target.ID, Valid: true}); err != nil {
			return err
		} else if n > 0 {
			return fail(Conflict, "%s owns %d %s. Give them to someone else or delete them first.", target.Name, n, plural(int(n), "bot", "bots"))
		}
		if target.IsInstanceAdmin {
			if err := q.LockInstanceAdmins(ctx); err != nil {
				return err
			}
			n, err := q.CountInstanceAdmins(ctx)
			if err != nil {
				return err
			}
			if n <= 1 {
				return fail(Conflict, "%s is this Mila's only admin. Make someone else an admin first.", target.Name)
			}
		}
		memberships, err := q.ListUserMemberships(ctx, target.ID)
		if err != nil {
			return err
		}
		var blockers []string
		for _, m := range memberships {
			role := authz.Role(m.Role)
			switch {
			case m.IsPersonal:
				// Only an empty one: what the person put there was theirs
				// alone, and turning the account into a bot is no way to it.
				n, err := q.CountWorkspaceWork(ctx, m.ID)
				if err != nil {
					return err
				}
				if n > 0 {
					return fail(Conflict, "%s's Personal workspace isn't empty, and only they can see what's in it. Ask them to move what they want to keep to a shared workspace and delete the rest first. Deleted things count until they leave the trash, %d days after.", target.Name, trashDays)
				}
				personal = append(personal, m.ID)
			case role == authz.Owner && !m.DeletedAt.Valid:
				if err := q.LockOwners(ctx, m.ID); err != nil {
					return err
				}
				n, err := q.CountOwners(ctx, m.ID)
				if err != nil {
					return err
				}
				if n <= 1 {
					blockers = append(blockers, m.Name)
				}
			}
			if role == authz.Owner || role == authz.Admin {
				paused := false
				if err := s.pauseWebhooksOf(ctx, q, m.ID, target.ID, &paused); err != nil {
					return err
				}
				if paused {
					pausedIn = append(pausedIn, m.ID)
				}
			}
		}
		if len(blockers) > 0 {
			slices.Sort(blockers)
			return fail(Conflict, "%s is the only owner of %s. Make someone else an owner there first.", target.Name, strings.Join(blockers, ", "))
		}
		// The owner must be someone who could have added it, with the role it
		// ends with, to every shared workspace it is in: turning an account
		// into a bot is no way into a workspace for its new owner.
		var held []heldPlace
		for _, m := range memberships {
			if m.IsPersonal || m.DeletedAt.Valid {
				continue
			}
			role := authz.Member
			if authz.Role(m.Role) == authz.Guest {
				role = authz.Guest
			}
			held = append(held, heldPlace{ID: m.ID, Name: m.Name, Role: role})
			shared = append(shared, m.ID)
		}
		if err := ownerMayHold(ctx, q, owner, target.Name, held); err != nil {
			return err
		}
		// What apps were given by OAuth, the person said yes to. Their own
		// API tokens end too, unless the admin keeps them, which is how an
		// agent's account keeps working: a person's tokens, wherever they
		// were left, would act as the bot.
		if _, err := q.RevokeUserAppApiTokens(ctx, sqlitedb.RevokeUserAppApiTokensParams{UserID: target.ID, Now: sql.NullTime{Time: store.Now(), Valid: true}}); err != nil {
			return err
		}
		if !keepTokens {
			live, err := q.ListApiTokens(ctx, target.ID)
			if err != nil {
				return err
			}
			tokensEnded = len(live)
			if err := q.RevokeUserApiTokens(ctx, sqlitedb.RevokeUserApiTokensParams{UserID: target.ID, Now: sql.NullTime{Time: store.Now(), Valid: true}}); err != nil {
				return err
			}
		}
		// What only the person saw goes, as when an account is deleted: the
		// bot's owner reads what the bot can, and these were never theirs.
		// Their exports too, which may hold their Personal workspace as it
		// was before they emptied it.
		if s.content != nil {
			for _, m := range memberships {
				if err := s.content.ForgetPrivate(ctx, tx, m.ID, target.ID); err != nil {
					return err
				}
			}
		}
		now := store.Now()
		// Its Personal workspace, empty, goes to the owner, shared from now
		// on, with the bot still in it as a member.
		for _, ws := range personal {
			if err := q.MakeWorkspaceShared(ctx, sqlitedb.MakeWorkspaceSharedParams{ID: ws, Name: clip(target.Name+"'s workspace", 200), Now: now}); err != nil {
				return err
			}
			if err := q.CreateMembership(ctx, sqlitedb.CreateMembershipParams{WorkspaceID: ws, UserID: owner.ID, Role: string(authz.Owner), Now: now}); err != nil {
				return err
			}
			if err := store.ResetMember(ctx, q, ws, owner.ID); err != nil {
				return err
			}
		}
		if err := q.DemoteMemberships(ctx, target.ID); err != nil {
			return err
		}
		// Every way of signing in, and what goes with a person's own use.
		for _, del := range []func(context.Context, string) error{
			q.DeleteUserPasskeys, q.DeleteUserSessions, q.DeleteUserKnownDevices, q.DeleteUserEmailChanges,
			q.DeleteUserSecondSteps, q.DeleteUserRecoveryCodes, q.DeleteUserSignInSteps, q.DeleteUserSecondStepDue,
			q.DeleteUserSecondStepReset, q.DeleteUserSecondStepFailures, q.DeleteUserAppCodeState,
			q.DeleteUserDesktopCodes, q.DeleteUserOAuthCodes, q.DeleteUserPushSubscriptions,
			q.DeleteUserIcalTokens, q.DeleteUserInboundAddresses, q.DeleteUserInboundMail, q.DeleteUserDigest,
			q.DeleteUserExports, q.DeleteUserImports, q.DeleteUserCopies,
		} {
			if err := del(ctx, target.ID); err != nil {
				return err
			}
		}
		if _, err := q.DeleteUserOIDCLinks(ctx, target.ID); err != nil {
			return err
		}
		if err := q.DeleteUserOIDCSignIns(ctx, sql.NullString{String: target.ID, Valid: true}); err != nil {
			return err
		}
		if err := q.DeleteUserChallenges(ctx, sql.NullString{String: target.ID, Valid: true}); err != nil {
			return err
		}
		if err := q.DeleteMagicLinks(ctx, target.Email); err != nil {
			return err
		}
		if err := q.MakeBot(ctx, sqlitedb.MakeBotParams{
			ID: target.ID, OwnerID: sql.NullString{String: owner.ID, Valid: true}, Email: botEmail(target.ID), Now: sql.NullTime{Time: now, Valid: true},
		}); err != nil {
			return err
		}
		detail := target.Name
		if method == MethodAdmin {
			detail += "\n" + by
		}
		if _, err := record(ctx, q, owner.ID, EventBotConverted, method, detail, c, false, now); err != nil {
			return err
		}
		// And in the admin's own log.
		if method == MethodAdmin && adminID != "" {
			if _, err := record(ctx, q, adminID, EventMadeBotOf, MethodAdmin, target.Name+"\n"+oldEmail+"\n"+owner.Name, c, false, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	// The person is told at the address that is theirs no more, and each
	// shared workspace's owners and admins in the app.
	who := "an admin of this Mila, " + by + ","
	if method != MethodAdmin {
		who = "an admin of this Mila, at the server,"
	}
	tokens := "its work and its API tokens stay"
	if !keepTokens {
		tokens = "its work stays, and its API tokens stopped working"
		if tokensEnded == 0 {
			tokens = "its work stays"
		}
	}
	if err := s.mail.Send(ctx, mailer.Message{
		To:      oldEmail,
		Subject: "Your Mila account was turned into a bot",
		Text: "Hi " + target.Name + ",\n\nYour Mila account was just turned into a bot by " + who + " and is now owned by " + owner.Name +
			". It can no longer sign in, and this address is no longer on it; " + tokens + ". Your My Day, reminders, personal views and exports were deleted.\n\nIf you did not expect this, ask an admin of this Mila.\n",
	}); err != nil {
		s.log.Warn("telling an account it became a bot", "err", err)
	}
	for _, ws := range shared {
		s.notices.BotConverted(ctx, ws, target.Name, owner.Name, by)
	}
	for _, sess := range sessions {
		s.events.SessionEnded(sess.ID)
	}
	s.events.MembershipChanged(target.ID, ownerID)
	for _, ws := range personal {
		s.events.AccessChanged(ws, ownerID)
	}
	s.peopleChanged(ctx, target.ID)
	s.log.Info("account turned into a bot", "user", target.ID, "owner", ownerID, "method", method)
	return nil
}
