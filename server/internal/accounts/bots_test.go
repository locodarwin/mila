package accounts_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/authz"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

var _ = time.Second

// Turning an account into a bot keeps who it is and what it did, and takes
// away every way of signing in.
func TestTurnAccountIntoBot(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		rec := &recorder{}
		f.svc.SetEvents(rec)
		owner := f.setup(t).User
		larry := f.member(t, owner, "larry@example.com", "Larry")
		session := f.signIn(t, "larry@example.com", accounts.Client{UserAgent: "laptop"})
		registerPasskey(t, f, larry, "Laptop")
		addApp(t, f, larry, "Phone")
		// Only an admin.
		wantKind(t, second(f.svc.ConvertToBot(ctx, larry.ID, owner.ID, larry.ID, "Shawn", false, accounts.Client{})), accounts.Forbidden)
		if _, err := f.svc.SetInstanceAdmin(ctx, owner.ID, larry.ID, true, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		token, secret, err := f.svc.CreateToken(ctx, larry.ID, accounts.TokenInput{Name: "wintermute", CanWrite: true}, accounts.Client{})
		if err != nil {
			t.Fatal(err)
		}
		var personal string
		spaces, _ := f.svc.Workspaces(ctx, larry.ID)
		for _, w := range spaces {
			if w.IsPersonal {
				personal = w.ID
			}
		}
		// Larry alone owns a shared workspace: refused until someone else does.
		solo, err := f.svc.CreateWorkspace(ctx, larry.ID, "Solo")
		if err != nil {
			t.Fatal(err)
		}
		wantKind(t, second(f.svc.ConvertToBot(ctx, owner.ID, larry.ID, owner.ID, "Larry", false, accounts.Client{})), accounts.Conflict)
		if _, _, err := f.svc.AcceptInvite(ctx, f.invite(t, larry, solo.ID, owner.Email, authz.Owner), &owner, "", accounts.Client{}); err != nil {
			t.Fatal(err)
		}

		// The name typed to confirm; never oneself or to oneself.
		wantKind(t, second(f.svc.ConvertToBot(ctx, owner.ID, larry.ID, owner.ID, "larry", false, accounts.Client{})), accounts.Invalid)
		wantKind(t, second(f.svc.ConvertToBot(ctx, owner.ID, owner.ID, larry.ID, "Shawn", false, accounts.Client{})), accounts.Invalid)
		wantKind(t, second(f.svc.ConvertToBot(ctx, owner.ID, larry.ID, larry.ID, "Larry", false, accounts.Client{})), accounts.Invalid)

		// The admin keeps its tokens: an agent's account goes on working.
		bot, err := f.svc.ConvertToBot(ctx, owner.ID, larry.ID, owner.ID, "Larry", true, accounts.Client{})
		if err != nil {
			t.Fatal(err)
		}
		mailed := f.mail.count()
		if bot.Name != "Larry" || bot.OwnerID.String != owner.ID || bot.Workspaces != 3 {
			t.Fatalf("bot = %+v", bot)
		}
		u, _ := f.st.GetUser(ctx, larry.ID)
		if !accounts.IsBot(u) || u.IsInstanceAdmin || !strings.HasSuffix(u.Email, ".invalid") || u.Name != "Larry" || !u.BotSince.Valid {
			t.Fatalf("user = %+v", u)
		}
		for _, table := range []string{"passkeys", "sessions", "second_steps", "known_devices"} {
			if n := count(t, d, table, larry.ID); n != 0 {
				t.Fatalf("%d %s left", n, table)
			}
		}
		if len(rec.ended) != 2 { // the invitation's sign-in and the email link's
			t.Fatalf("sessions ended = %v", rec.ended)
		}
		// Signed out, and never in again.
		wantKind(t, second(f.svc.Authenticate(ctx, session.SessionToken, "")), accounts.Unauthenticated)
		if err := f.svc.RequestMagicLink(ctx, "larry@example.com", accounts.Client{}); err != nil || f.mail.count() != mailed {
			t.Fatalf("magic link to the old address = %v, %d mails (was %d)", err, f.mail.count(), mailed)
		}
		if err := f.svc.RequestMagicLink(ctx, u.Email, accounts.Client{}); err != nil || f.mail.count() != mailed {
			t.Fatalf("magic link to the bot's = %v, %d mails (was %d)", err, f.mail.count(), mailed)
		}
		wantKind(t, second(f.svc.LoginLink(ctx, u.Email)), accounts.Forbidden)
		// An invitation to its address is refused at the door too.
		ws, _ := f.svc.CreateWorkspace(ctx, owner.ID, "Elsewhere")
		wantKind(t, second3(f.svc.AcceptInvite(ctx, f.invite(t, owner, ws.ID, u.Email, authz.Member), nil, "", accounts.Client{})), accounts.Forbidden)

		// Whichever way it came, the last step refuses it, even holding the
		// account as it was before it became a bot.
		for _, method := range []string{accounts.MethodPasskey, accounts.MethodAppCode, accounts.MethodOrganization, accounts.MethodDesktop, accounts.MethodMagicLink} {
			wantKind(t, second(f.svc.StartSession(ctx, larry, method)), accounts.Forbidden)
		}

		// Its token still works, as it, since the admin kept it.
		auth, err := f.svc.AuthenticateToken(ctx, secret)
		if err != nil || auth.User.ID != larry.ID || auth.Token.ID != token.ID {
			t.Fatalf("token = %+v, %v", auth, err)
		}
		// Roles: member everywhere it ran things; its Personal workspace is
		// the owner's now, shared, with it still in.
		roles := map[string]string{}
		spaces, _ = f.svc.Workspaces(ctx, larry.ID)
		for _, w := range spaces {
			roles[w.ID] = w.Role
			if w.IsPersonal {
				t.Fatalf("still personal: %+v", w)
			}
		}
		if roles[solo.ID] != "member" || roles[personal] != "member" {
			t.Fatalf("roles = %v", roles)
		}
		if m, err := f.st.GetMembership(ctx, sqlitedb.GetMembershipParams{WorkspaceID: personal, UserID: owner.ID}); err != nil || m.Role != "owner" {
			t.Fatalf("owner in its Personal = %+v, %v", m, err)
		}
		// The owner's log, and the admin's (Shawn is both here).
		if got := kinds(t, f, owner.ID); !contains(got, "bot_converted/admin") || !contains(got, "made_bot_of/admin") {
			t.Fatalf("owner's log = %v", got)
		}
		// Listed as the owner's, turned into a bot after it was made.
		bots, err := f.svc.Bots(ctx, owner.ID)
		if err != nil || len(bots) != 1 || !bots[0].BotSince.Valid {
			t.Fatalf("bots = %+v, %v", bots, err)
		}
		// Not an admin again, and not twice a bot.
		wantKind(t, second(f.svc.SetInstanceAdmin(ctx, owner.ID, larry.ID, true, accounts.Client{})), accounts.Invalid)
		wantKind(t, second(f.svc.ConvertToBot(ctx, owner.ID, larry.ID, owner.ID, "Larry", false, accounts.Client{})), accounts.NotFound)
	})
}

func second3[A, B any](_ A, _ B, err error) error { return err }

// The command at the server does the same, by address.
func TestMakeBotCommand(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		f.member(t, owner, "larry@example.com", "Larry")
		wantKind(t, second(f.svc.MakeBotCommand(ctx, "nobody@example.com", owner.Email, false)), accounts.NotFound)
		// The last admin can't become one.
		wantKind(t, second(f.svc.MakeBotCommand(ctx, owner.Email, "larry@example.com", false)), accounts.Conflict)
		u, err := f.svc.MakeBotCommand(ctx, "larry@example.com", owner.Email, false)
		if err != nil || !accounts.IsBot(u) || u.OwnerID.String != owner.ID {
			t.Fatalf("make-bot = %+v, %v", u, err)
		}
		if got := kinds(t, f, owner.ID); got[0] != "bot_converted/command" {
			t.Fatalf("owner's log = %v", got)
		}
		wantKind(t, second(f.svc.LoginLink(ctx, u.Email)), accounts.Forbidden)
	})
}

// A bot can't make or manage bots, and an owner who goes takes theirs.
func TestBotsGoWithTheirOwner(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		rec := &recorder{}
		f.svc.SetEvents(rec)
		f.svc.SetContent(rec)
		owner := f.setup(t).User
		dana := f.member(t, owner, "dana@example.com", "Dana")
		spaces, _ := f.svc.Workspaces(ctx, dana.ID)
		var team string
		for _, w := range spaces {
			if !w.IsPersonal {
				team = w.ID
			}
		}
		make := func(name string) (accounts.Bot, string) {
			t.Helper()
			b, _, secret, err := f.svc.MakeBot(ctx, owner.ID, accounts.BotInput{
				Name: name, Workspaces: []accounts.BotPlace{{WorkspaceID: team, Role: authz.Member}},
				Token: &accounts.TokenInput{CanWrite: true},
			}, accounts.Client{})
			if err != nil {
				t.Fatal(err)
			}
			return b, secret
		}
		// Dana is a member there: she may make bots, but not add them to it.
		_, _, _, err := f.svc.MakeBot(ctx, dana.ID, accounts.BotInput{
			Name: "Dana's", Workspaces: []accounts.BotPlace{{WorkspaceID: team, Role: authz.Member}},
		}, accounts.Client{})
		wantKind(t, err, accounts.Forbidden)
		// A guest bot, never an admin.
		_, _, _, err = f.svc.MakeBot(ctx, owner.ID, accounts.BotInput{
			Name: "Admin bot", Workspaces: []accounts.BotPlace{{WorkspaceID: team, Role: authz.Admin}},
		}, accounts.Client{})
		wantKind(t, err, accounts.Invalid)

		kept, keptSecret := make("Kept")
		gone, goneSecret := make("Gone")
		// A bot makes nothing.
		wantKind(t, second(f.svc.Bots(ctx, gone.ID)), accounts.Forbidden)
		_, _, _, err = f.svc.MakeBot(ctx, gone.ID, accounts.BotInput{Name: "Child"}, accounts.Client{})
		wantKind(t, err, accounts.Forbidden)
		wantKind(t, second3(f.svc.CreateToken(ctx, gone.ID, accounts.TokenInput{Name: "More", CanWrite: true}, accounts.Client{})), accounts.Forbidden)
		wantKind(t, second3(f.svc.MakeBotToken(ctx, gone.ID, kept.ID, accounts.TokenInput{Name: "More"}, accounts.Client{})), accounts.NotFound)

		// Another admin is given one of Shawn's bots, and Shawn leaves.
		admin2 := f.member(t, owner, "ada@example.com", "Ada")
		if _, err := f.svc.SetInstanceAdmin(ctx, owner.ID, admin2.ID, true, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		// Not while Ada couldn't have added it where it is.
		wantKind(t, second(f.svc.GiveBot(ctx, admin2.ID, kept.ID, admin2.ID, accounts.Client{})), accounts.Conflict)
		if _, _, err := f.svc.AcceptInvite(ctx, f.invite(t, owner, team, "ada@example.com", authz.Admin), &admin2, "", accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.GiveBot(ctx, admin2.ID, kept.ID, admin2.ID, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		// Its old keys stop; the new owner makes their own.
		wantKind(t, second(f.svc.AuthenticateToken(ctx, keptSecret)), accounts.Unauthenticated)
		_, keptSecret, err = f.svc.MakeBotToken(ctx, admin2.ID, kept.ID, accounts.TokenInput{Name: "Ada's"}, accounts.Client{})
		if err != nil {
			t.Fatal(err)
		}
		// Shawn owns workspaces others use: Dana and Ada take them over.
		spaces, _ = f.svc.Workspaces(ctx, owner.ID)
		for _, w := range spaces {
			if w.IsPersonal {
				continue
			}
			members, _ := f.svc.Members(ctx, owner.ID, w.ID)
			for _, m := range members {
				if m.ID != owner.ID && m.Kind == accounts.KindPerson {
					if err := f.svc.ChangeRole(ctx, owner.ID, w.ID, m.ID, authz.Owner); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
		if err := f.svc.DeleteAccount(ctx, owner.ID, owner.Email); err != nil {
			t.Fatal(err)
		}
		u, _ := f.st.GetUser(ctx, gone.ID)
		if !u.DeletedAt.Valid || u.Name != "Gone" {
			t.Fatalf("its bot = %+v", u)
		}
		wantKind(t, second(f.svc.AuthenticateToken(ctx, goneSecret)), accounts.Unauthenticated)
		if _, err := f.svc.AuthenticateToken(ctx, keptSecret); err != nil {
			t.Fatalf("the bot given away = %v", err)
		}
		if m, _ := f.svc.Members(ctx, dana.ID, team); len(m) != 3 {
			t.Fatalf("members left = %+v", m)
		}
	})
}

// At most 25 bots each; the admin's switch stops making them.
func TestBotLimitAndSwitch(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		dana := f.member(t, owner, "dana@example.com", "Dana")
		for i := range accounts.MaxBots {
			if _, _, _, err := f.svc.MakeBot(ctx, owner.ID, accounts.BotInput{Name: "Bot " + string(rune('A'+i))}, accounts.Client{}); err != nil {
				t.Fatal(err)
			}
		}
		_, _, _, err := f.svc.MakeBot(ctx, owner.ID, accounts.BotInput{Name: "Too many"}, accounts.Client{})
		wantKind(t, err, accounts.Conflict)
		// Nobody may be given one past it either.
		b, _, _, err := f.svc.MakeBot(ctx, dana.ID, accounts.BotInput{Name: "Dana's"}, accounts.Client{})
		if err != nil {
			t.Fatal(err)
		}
		wantKind(t, second(f.svc.GiveBot(ctx, owner.ID, b.ID, owner.ID, accounts.Client{})), accounts.Conflict)
		// Only an admin turns bots off.
		wantKind(t, f.svc.SetBotsAllowed(ctx, dana.ID, false), accounts.Forbidden)
		if err := f.svc.SetBotsAllowed(ctx, owner.ID, false); err != nil {
			t.Fatal(err)
		}
		_, _, _, err = f.svc.MakeBot(ctx, dana.ID, accounts.BotInput{Name: "While off"}, accounts.Client{})
		wantKind(t, err, accounts.Forbidden)
		wantKind(t, second3(f.svc.MakeBotToken(ctx, dana.ID, b.ID, accounts.TokenInput{Name: "While off"}, accounts.Client{})), accounts.Forbidden)
		if may, why, err := f.svc.MayMakeBots(ctx, dana.ID); err != nil || may || why == "" {
			t.Fatalf("may = %v, %q, %v", may, why, err)
		}
		if err := f.svc.SetBotsAllowed(ctx, owner.ID, true); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := f.svc.MakeBot(ctx, dana.ID, accounts.BotInput{Name: "On again"}, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if got := kinds(t, f, dana.ID); got[0] != "bot_made/" {
			t.Fatalf("Dana's log = %v", got)
		}
	})
}
