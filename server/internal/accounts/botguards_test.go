package accounts_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/authz"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/store"
)

// join has someone new accept an invitation to a workspace with a role.
func (f *fixture) join(t *testing.T, from store.User, ws, email, name string, role authz.Role) store.User {
	t.Helper()
	in, _, err := f.svc.AcceptInvite(context.Background(), f.invite(t, from, ws, email, role), nil, name, accounts.Client{})
	if err != nil {
		t.Fatal(err)
	}
	return in.User
}

// botIn makes a bot of owner's in a workspace, with a token reaching it alone.
func (f *fixture) botIn(t *testing.T, owner store.User, ws, name string, role authz.Role) (accounts.Bot, string) {
	t.Helper()
	b, _, _, err := f.svc.MakeBot(context.Background(), owner.ID, accounts.BotInput{
		Name: name, Workspaces: []accounts.BotPlace{{WorkspaceID: ws, Role: role}},
	}, accounts.Client{})
	if err != nil {
		t.Fatal(err)
	}
	_, secret, err := f.svc.MakeBotToken(context.Background(), owner.ID, b.ID, accounts.TokenInput{Name: "Here", Workspaces: []string{ws}}, accounts.Client{})
	if err != nil {
		t.Fatal(err)
	}
	return b, secret
}

func inWorkspace(t *testing.T, f *fixture, viewer, ws, id string) bool {
	t.Helper()
	members, err := f.svc.Members(context.Background(), viewer, ws)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		if m.ID == id {
			return true
		}
	}
	return false
}

// A bot never stays where its owner can no longer put it: it leaves with
// its owner, or when its owner steps down, and its tokens stop reaching
// there; and the token check refuses it should one ever stay.
func TestBotsFollowTheirOwnersRole(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		ws, _ := f.svc.CreateWorkspace(ctx, owner.ID, "Team")
		ada := f.join(t, owner, ws.ID, "ada@example.com", "Ada", authz.Admin)

		// Stepping down to member takes the bot out, and its token with it.
		bot, secret := f.botIn(t, ada, ws.ID, "Ada's bot", authz.Member)
		if err := f.svc.ChangeRole(ctx, owner.ID, ws.ID, ada.ID, authz.Member); err != nil {
			t.Fatal(err)
		}
		if inWorkspace(t, f, owner.ID, ws.ID, bot.ID) {
			t.Fatal("the bot stayed after its owner stepped down")
		}
		wantKind(t, second(f.svc.AuthenticateToken(ctx, secret)), accounts.Unauthenticated)

		// Leaving takes it out too.
		if err := f.svc.ChangeRole(ctx, owner.ID, ws.ID, ada.ID, authz.Admin); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.AddBotToWorkspace(ctx, ada.ID, bot.ID, ws.ID, authz.Guest); err != nil {
			t.Fatal(err)
		}
		// An owner who stays an admin keeps it.
		if err := f.svc.ChangeRole(ctx, owner.ID, ws.ID, ada.ID, authz.Owner); err != nil {
			t.Fatal(err)
		}
		if !inWorkspace(t, f, owner.ID, ws.ID, bot.ID) {
			t.Fatal("the bot left though its owner can still add it")
		}
		if err := f.svc.ChangeRole(ctx, owner.ID, ws.ID, ada.ID, authz.Admin); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.RemoveMember(ctx, owner.ID, ws.ID, ada.ID); err != nil {
			t.Fatal(err)
		}
		if inWorkspace(t, f, owner.ID, ws.ID, bot.ID) {
			t.Fatal("the bot stayed after its owner left")
		}

		// The second lock: a bot left where its owner can't add it (here by
		// hand) reaches nothing there.
		ben := f.join(t, owner, ws.ID, "ben@example.com", "Ben", authz.Admin)
		bot2, _ := f.botIn(t, ben, ws.ID, "Ben's bot", authz.Member)
		u, _ := f.st.GetUser(ctx, bot2.ID)
		if ok, err := f.svc.BotReaches(ctx, u, ws.ID); err != nil || !ok {
			t.Fatalf("reaches = %v, %v", ok, err)
		}
		if _, err := d.ExecContext(ctx, rebind(d, "UPDATE memberships SET role = 'member' WHERE user_id = ?"), ben.ID); err != nil {
			t.Fatal(err)
		}
		if ok, err := f.svc.BotReaches(ctx, u, ws.ID); err != nil || ok {
			t.Fatalf("reaches with its owner a member = %v, %v", ok, err)
		}
	})
}

// A bot goes only to someone who could have put it where it is, and its
// tokens stop: the new owner makes their own.
func TestGiveBotNeedsTheOwnersRights(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		ws, _ := f.svc.CreateWorkspace(ctx, owner.ID, "Team")
		mia := f.join(t, owner, ws.ID, "mia@example.com", "Mia", authz.Member)
		bot, secret := f.botIn(t, owner, ws.ID, "Larry", authz.Member)

		_, err := f.svc.GiveBot(ctx, owner.ID, bot.ID, mia.ID, accounts.Client{})
		wantKind(t, err, accounts.Conflict)
		if !strings.Contains(err.Error(), "Team") {
			t.Fatalf("refusal = %v", err)
		}
		if err := f.svc.ChangeRole(ctx, owner.ID, ws.ID, mia.ID, authz.Admin); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.GiveBot(ctx, owner.ID, bot.ID, mia.ID, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		wantKind(t, second(f.svc.AuthenticateToken(ctx, secret)), accounts.Unauthenticated)
	})
}

// Turning an account into a bot asks that its new owner could have added it
// everywhere it is, and not while it owns bots; it tells the person at the
// address they had, the workspaces' admins, and the admin's own log; apps'
// tokens end, its own stay.
func TestConvertGuards(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		notices := &deviceNotices{}
		f.svc.SetNotices(notices)
		owner := f.setup(t).User
		ws, _ := f.svc.CreateWorkspace(ctx, owner.ID, "Team")
		larry := f.join(t, owner, ws.ID, "larry@example.com", "Larry", authz.Member)
		// Ada, another admin of this Mila, has no part in Team.
		ada := f.member(t, owner, "ada@example.com", "Ada")
		if _, err := f.svc.SetInstanceAdmin(ctx, owner.ID, ada.ID, true, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		_, err := f.svc.ConvertToBot(ctx, ada.ID, larry.ID, ada.ID, "Larry", false, accounts.Client{})
		wantKind(t, err, accounts.Conflict)
		if !strings.Contains(err.Error(), "Team") {
			t.Fatalf("refusal = %v", err)
		}

		// Not while it owns bots.
		own, _, _, err := f.svc.MakeBot(ctx, larry.ID, accounts.BotInput{Name: "Larry's"}, accounts.Client{})
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.svc.ConvertToBot(ctx, owner.ID, larry.ID, owner.ID, "Larry", false, accounts.Client{})
		wantKind(t, err, accounts.Conflict)
		if !strings.Contains(err.Error(), "owns 1 bot") {
			t.Fatalf("refusal = %v", err)
		}
		if err := f.svc.DeleteBot(ctx, larry.ID, own.ID, accounts.Client{}); err != nil {
			t.Fatal(err)
		}

		// An app's token and its own.
		_, secret, err := f.svc.CreateToken(ctx, larry.ID, accounts.TokenInput{Name: "wintermute", CanWrite: true}, accounts.Client{})
		if err != nil {
			t.Fatal(err)
		}
		client := uuid.NewString()
		now := time.Now().UTC()
		if _, err := d.ExecContext(ctx, rebind(d, "INSERT INTO oauth_clients (id, name, redirect_uris, created_at) VALUES (?, 'App', '[]', ?)"), client, now); err != nil {
			t.Fatal(err)
		}
		if _, err := d.ExecContext(ctx, rebind(d, "INSERT INTO api_tokens (id, user_id, name, token_hash, can_write, all_workspaces, created_at, oauth_client_id) VALUES (?, ?, 'App', ?, true, true, ?, ?)"),
			uuid.NewString(), larry.ID, uuid.NewString(), now, client); err != nil {
			t.Fatal(err)
		}

		// Not while its Personal workspace holds anything, the trash included:
		// what is there was Larry's alone.
		var personal string
		spaces, _ := f.svc.Workspaces(ctx, larry.ID)
		for _, w := range spaces {
			if w.IsPersonal {
				personal = w.ID
			}
		}
		folder := uuid.NewString()
		if _, err := d.ExecContext(ctx, rebind(d, "INSERT INTO folders (id, workspace_id, name, made_by, clocks, created_at, updated_at) VALUES (?, ?, 'Private', ?, '{}', ?, ?)"),
			folder, personal, larry.ID, now, now); err != nil {
			t.Fatal(err)
		}
		for _, step := range []string{"", "UPDATE folders SET deleted_at = ? WHERE id = ?"} {
			if step != "" {
				if _, err := d.ExecContext(ctx, rebind(d, step), now, folder); err != nil {
					t.Fatal(err)
				}
			}
			_, err = f.svc.ConvertToBot(ctx, owner.ID, larry.ID, owner.ID, "Larry", false, accounts.Client{})
			wantKind(t, err, accounts.Conflict)
			if !strings.Contains(err.Error(), "Larry's Personal workspace isn't empty") {
				t.Fatalf("refusal = %v", err)
			}
		}
		if who, _ := f.st.GetUser(ctx, larry.ID); who.Email != "larry@example.com" {
			t.Fatalf("refused, yet changed: %+v", who)
		}
		// Gone from the trash for good.
		if _, err := d.ExecContext(ctx, rebind(d, "DELETE FROM folders WHERE id = ?"), folder); err != nil {
			t.Fatal(err)
		}
		// The wiki's main page, which opening the wiki makes, counts once it
		// holds words, or held them: its history keeps them.
		main := uuid.NewString()
		if _, err := d.ExecContext(ctx, rebind(d, "INSERT INTO pages (id, workspace_id, body, sort_key, clocks, created_at, updated_at) VALUES (?, ?, 'Notes to self', 'a', '{}', ?, ?)"),
			main, personal, now, now); err != nil {
			t.Fatal(err)
		}
		for _, step := range []string{"", "UPDATE pages SET body = '' WHERE id = ?"} {
			if step != "" {
				if _, err := d.ExecContext(ctx, rebind(d, step), main); err != nil {
					t.Fatal(err)
				}
				if _, err := d.ExecContext(ctx, rebind(d, "INSERT INTO page_versions (id, workspace_id, page_id, body, created_at, updated_at) VALUES (?, ?, ?, 'Notes to self', ?, ?)"),
					uuid.NewString(), personal, main, now, now); err != nil {
					t.Fatal(err)
				}
			}
			_, err = f.svc.ConvertToBot(ctx, owner.ID, larry.ID, owner.ID, "Larry", false, accounts.Client{})
			wantKind(t, err, accounts.Conflict)
		}
		// Blank, and always was: it doesn't count.
		if _, err := d.ExecContext(ctx, rebind(d, "DELETE FROM page_versions WHERE page_id = ?"), main); err != nil {
			t.Fatal(err)
		}

		// Kept by the admin: apps' tokens end, its own stay.
		if _, err := f.svc.ConvertToBot(ctx, owner.ID, larry.ID, owner.ID, "Larry", true, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if text := f.mail.sentTo("larry@example.com", "turned into a bot"); !strings.Contains(text, "by an admin of this Mila, Shawn,") || !strings.Contains(text, "owned by Shawn") {
			t.Fatalf("email to the old address = %q", text)
		}
		if len(notices.bots) != 1 || notices.bots[0] != ws.ID+"/Larry/Shawn/Shawn" {
			t.Fatalf("workspaces told = %v", notices.bots)
		}
		if got := kinds(t, f, owner.ID); !contains(got, "made_bot_of/admin") {
			t.Fatalf("admin's log = %v", got)
		}
		if _, err := f.svc.AuthenticateToken(ctx, secret); err != nil {
			t.Fatalf("its own token = %v", err)
		}
		live, _ := f.svc.Tokens(ctx, larry.ID)
		if len(live) != 1 || live[0].Name != "wintermute" {
			t.Fatalf("tokens left = %+v", live)
		}
	})
}

// Signing someone out everywhere ends their bots' tokens too, and says so
// in their log; and a bot owned by a bot does nothing.
func TestSignOutEverywhereEndsBotsTokens(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		ws, _ := f.svc.CreateWorkspace(ctx, owner.ID, "Team")
		dana := f.join(t, owner, ws.ID, "dana@example.com", "Dana", authz.Admin)
		_, secret := f.botIn(t, dana, ws.ID, "Dana's", authz.Member)
		_, other := f.botIn(t, dana, ws.ID, "Other", authz.Member)
		if _, err := f.svc.SignOutEverywhere(ctx, owner.ID, dana.ID, "", accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		wantKind(t, second(f.svc.AuthenticateToken(ctx, secret)), accounts.Unauthenticated)
		wantKind(t, second(f.svc.AuthenticateToken(ctx, other)), accounts.Unauthenticated)
		if got := kinds(t, f, dana.ID); !contains(got, "bot_tokens_ended/admin") {
			t.Fatalf("Dana's log = %v", got)
		}

		// A bot whose owner became a bot (by hand here) stops.
		mine, secret3 := f.botIn(t, owner, ws.ID, "Mine", authz.Member)
		theirs, secret4 := f.botIn(t, owner, ws.ID, "Theirs", authz.Member)
		if _, err := f.svc.AuthenticateToken(ctx, secret4); err != nil {
			t.Fatal(err)
		}
		if _, err := d.ExecContext(ctx, rebind(d, "UPDATE users SET owner_id = ? WHERE id = ?"), mine.ID, theirs.ID); err != nil {
			t.Fatal(err)
		}
		wantKind(t, second(f.svc.AuthenticateToken(ctx, secret4)), accounts.Unauthenticated)
		if _, err := f.svc.AuthenticateToken(ctx, secret3); err != nil {
			t.Fatal(err)
		}
	})
}

// Everyone owns a Personal workspace, so it doesn't count: someone who is
// only a guest makes no bots.
func TestGuestsMakeNoBots(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		ws, _ := f.svc.CreateWorkspace(ctx, owner.ID, "Team")
		gus := f.join(t, owner, ws.ID, "gus@example.com", "Gus", authz.Guest)
		_, _, _, err := f.svc.MakeBot(ctx, gus.ID, accounts.BotInput{Name: "Gus's"}, accounts.Client{})
		wantKind(t, err, accounts.Forbidden)
		if may, _, _ := f.svc.MayMakeBots(ctx, gus.ID); may {
			t.Fatal("a guest may make bots")
		}
		if err := f.svc.ChangeRole(ctx, owner.ID, ws.ID, gus.ID, authz.Member); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := f.svc.MakeBot(ctx, gus.ID, accounts.BotInput{Name: "Gus's"}, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
	})
}

// Reaching more is told by email, as making a token is; reaching less isn't.
func TestReachGrows(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		a, _ := f.svc.CreateWorkspace(ctx, owner.ID, "A")
		b, _ := f.svc.CreateWorkspace(ctx, owner.ID, "B")
		tok, _, err := f.svc.CreateToken(ctx, owner.ID, accounts.TokenInput{Name: "Script", Workspaces: []string{a.ID}}, accounts.Client{})
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range []struct {
			to   []string
			want bool
		}{{[]string{a.ID}, false}, {[]string{a.ID, b.ID}, true}, {[]string{b.ID}, true}, {nil, true}} {
			if got, err := f.svc.ReachGrows(ctx, owner.ID, "", tok.ID, c.to); err != nil || got != c.want {
				t.Fatalf("grows to %v = %v, %v", c.to, got, err)
			}
		}
		told := func() int { return f.mail.countTo(owner.Email, "reaches more") }
		if _, err := f.svc.SetTokenReach(ctx, owner.ID, tok.ID, []string{a.ID, b.ID}, accounts.Client{}); err != nil || told() != 1 {
			t.Fatalf("widened: %v, told %d", err, told())
		}
		if _, err := f.svc.SetTokenReach(ctx, owner.ID, tok.ID, []string{b.ID}, accounts.Client{}); err != nil || told() != 1 {
			t.Fatalf("narrowed: %v, told %d", err, told())
		}
		// A bot's: its owner is told.
		bot, _ := f.botIn(t, owner, a.ID, "Larry", authz.Member)
		if _, err := f.svc.AddBotToWorkspace(ctx, owner.ID, bot.ID, b.ID, authz.Member); err != nil {
			t.Fatal(err)
		}
		list, _ := f.svc.BotTokens(ctx, owner.ID, bot.ID)
		if grows, err := f.svc.ReachGrows(ctx, owner.ID, bot.ID, list[0].ID, nil); err != nil || !grows {
			t.Fatalf("bot's grows = %v, %v", grows, err)
		}
		if _, err := f.svc.SetBotTokenReach(ctx, owner.ID, bot.ID, list[0].ID, nil, accounts.Client{}); err != nil || told() != 2 {
			t.Fatalf("bot's widened: %v, told %d", err, told())
		}
	})
}

// A bot's owner is named only where the owner is in the workspace too.
func TestBotOwnerShownOnlyInside(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		ws, _ := f.svc.CreateWorkspace(ctx, owner.ID, "Team")
		ada := f.join(t, owner, ws.ID, "ada@example.com", "Ada", authz.Admin)
		gus := f.join(t, owner, ws.ID, "gus@example.com", "Gus", authz.Guest)
		bot, _ := f.botIn(t, ada, ws.ID, "Ada's bot", authz.Member)
		ownerOf := func(viewer string) string {
			t.Helper()
			people, err := f.svc.People(ctx, viewer, ws.ID)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range people {
				if p.ID == bot.ID {
					return p.Owner
				}
			}
			t.Fatal("the bot is not listed")
			return ""
		}
		if ownerOf(gus.ID) != "Ada" || ownerOf(owner.ID) != "Ada" {
			t.Fatal("owner not named while in the workspace")
		}
		// Ada steps down: an owner may keep a bot elsewhere by hand here, to
		// show the rule alone.
		if _, err := d.ExecContext(ctx, rebind(d, "DELETE FROM memberships WHERE user_id = ? AND workspace_id = ?"), ada.ID, ws.ID); err != nil {
			t.Fatal(err)
		}
		if got := ownerOf(gus.ID); got != "" {
			t.Fatalf("owner outside the workspace named: %q", got)
		}
		members, _ := f.svc.Members(ctx, owner.ID, ws.ID)
		show := accounts.OwnerShown(members)
		for _, m := range members {
			if m.ID == bot.ID && show(m) != "" {
				t.Fatalf("members name the owner: %q", show(m))
			}
		}
	})
}
