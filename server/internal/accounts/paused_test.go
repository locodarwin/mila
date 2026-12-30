package accounts_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/authz"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// pauseNotices hears of webhooks paused.
type pauseNotices struct {
	deviceNotices
	paused []string
}

func (n *pauseNotices) WebhooksPaused(_ context.Context, workspaceID string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.paused = append(n.paused, workspaceID)
}

func (n *pauseNotices) told() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.paused)
}

// refuse has the database refuse a write to table where when holds (of
// NEW), so a transaction fails after the work before it, until the
// returned func lifts it.
func refuse(t *testing.T, d *db.DB, event, table, when string) func() {
	t.Helper()
	ctx := context.Background()
	stmts := []string{"CREATE TRIGGER refuse BEFORE " + event + " ON " + table + " WHEN " + when + " BEGIN SELECT RAISE(ABORT, 'refused'); END"}
	lift := []string{"DROP TRIGGER refuse"}
	if d.Dialect == db.Postgres {
		stmts = []string{
			"CREATE FUNCTION refuse() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'refused'; END $$",
			"CREATE TRIGGER refuse BEFORE " + event + " ON " + table + " FOR EACH ROW WHEN (" + when + ") EXECUTE FUNCTION refuse()",
		}
		lift = []string{"DROP TRIGGER refuse ON " + table, "DROP FUNCTION refuse()"}
	}
	for _, s := range stmts {
		if _, err := d.ExecContext(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	return func() {
		t.Helper()
		for _, s := range lift {
			if _, err := d.ExecContext(ctx, s); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// Whatever pauses someone's webhooks tells each workspace's admins only once
// it has happened: a change that fails after pausing them pauses nothing,
// and tells nobody.
func TestWebhooksPausedAreToldOnlyOnceDone(t *testing.T) {
	cases := []struct {
		name string
		// run does it to dana, an admin of team with a webhook of hers, or
		// to a bot of the owner's with one; refused says what the database
		// refuses at its end.
		run                   func(ctx context.Context, f *fixture, owner, dana store.User, bot string) error
		event, table, refused string
		bot                   bool
	}{
		{"signing out everywhere", func(ctx context.Context, f *fixture, owner, dana store.User, _ string) error {
			_, err := f.svc.SignOutEverywhere(ctx, owner.ID, dana.ID, "", accounts.Client{})
			return err
		}, "INSERT", "security_events", "NEW.kind = '" + accounts.EventSignedOut + "'", false},
		{"turning an account into a bot", func(ctx context.Context, f *fixture, owner, dana store.User, _ string) error {
			_, err := f.svc.ConvertToBot(ctx, owner.ID, dana.ID, owner.ID, "Dana", false, accounts.Client{})
			return err
		}, "INSERT", "security_events", "NEW.kind = '" + accounts.EventBotConverted + "'", false},
		{"deleting an account", func(ctx context.Context, f *fixture, _, dana store.User, _ string) error {
			return f.svc.DeleteAccount(ctx, dana.ID, "dana@example.com")
		}, "UPDATE", "users", "NEW.email LIKE 'deleted-%'", false},
		{"deleting a bot", func(ctx context.Context, f *fixture, owner, _ store.User, bot string) error {
			return f.svc.DeleteBot(ctx, owner.ID, bot, accounts.Client{})
		}, "INSERT", "security_events", "NEW.kind = '" + accounts.EventBotDeleted + "'", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dbtest.Each(t, func(t *testing.T, d *db.DB) {
				ctx := context.Background()
				f := newFixture(t, d)
				notices := &pauseNotices{}
				f.svc.SetNotices(notices)
				owner := f.setup(t).User
				team, err := f.svc.CreateWorkspace(ctx, owner.ID, "Team")
				if err != nil {
					t.Fatal(err)
				}
				dana := f.join(t, owner, team.ID, "dana@example.com", "Dana", authz.Admin)
				bot, _ := f.botIn(t, owner, team.ID, "Larry", authz.Member)
				hooker := dana.ID
				if c.bot {
					hooker = bot.ID
				}
				if err := f.st.InsertWebhook(ctx, sqlitedb.InsertWebhookParams{ID: uuid.NewString(), WorkspaceID: team.ID, CreatedBy: hooker,
					Url: "https://taker.example/hook", Secret: "s", Events: "[]", Now: store.Now()}); err != nil {
					t.Fatal(err)
				}
				live := func() int {
					t.Helper()
					hooks, err := f.st.ListLiveWebhooks(ctx, team.ID)
					if err != nil {
						t.Fatal(err)
					}
					return len(hooks)
				}

				lift := refuse(t, d, c.event, c.table, c.refused)
				if err := c.run(ctx, f, owner, dana, bot.ID); err == nil {
					t.Fatal("not refused")
				}
				if n, told := live(), notices.told(); n != 1 || len(told) != 0 {
					t.Fatalf("after a failure: %d live webhooks, %v told", n, told)
				}
				lift()
				if err := c.run(ctx, f, owner, dana, bot.ID); err != nil {
					t.Fatal(err)
				}
				if n, told := live(), notices.told(); n != 0 || !slices.Equal(told, []string{team.ID}) {
					t.Fatalf("once done: %d live webhooks, %v told", n, told)
				}
			})
		})
	}
}
