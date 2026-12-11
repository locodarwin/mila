package accounts_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/keyfile"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// An email-to-task address's token is kept sealed, with its hash to find it
// by: the owner sees it, the database holds it only sealed. Tokens kept before
// Mila sealed them are shown and found as they are, and sealed at start.
// Restored without the key, an address still finds its mail but can't be
// shown, and says why.
func TestEmailAddressTokensAreSealed(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		keys := t.TempDir()
		f := orgService(t, d, keys, false)
		owner := f.setup(t)
		ws, err := f.svc.CreateWorkspace(ctx, owner.User.ID, "Team")
		if err != nil {
			t.Fatal(err)
		}
		row := func(id string) sqlitedb.InboundAddress {
			t.Helper()
			rows, err := f.st.ListInboundAddresses(ctx, sqlitedb.ListInboundAddressesParams{UserID: owner.User.ID, WorkspaceID: ws.ID})
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range rows {
				if r.ID == id {
					return r
				}
			}
			t.Fatalf("no address %s", id)
			return sqlitedb.InboundAddress{}
		}
		found := func(token string) string {
			t.Helper()
			a, err := f.st.GetInboundAddressByToken(ctx, sqlitedb.GetInboundAddressByTokenParams{
				TokenHash: sql.NullString{String: accounts.InboundTokenHash(token), Valid: true}, Token: token,
			})
			if err == sql.ErrNoRows {
				return ""
			}
			if err != nil {
				t.Fatal(err)
			}
			return a.ID
		}
		shown := func(svc *accounts.Service) map[string]accounts.EmailAddress {
			t.Helper()
			list, _, _, err := svc.EmailAddresses(ctx, owner.User.ID, ws.ID)
			if err != nil {
				t.Fatal(err)
			}
			out := map[string]accounts.EmailAddress{}
			for _, a := range list {
				out[a.ID] = a
			}
			return out
		}

		made, err := f.svc.CreateEmailAddress(ctx, owner.User.ID, ws.ID, accounts.EmailAddressInput{}, accounts.Client{})
		if err != nil {
			t.Fatal(err)
		}
		r := row(made.ID)
		if len(made.Token) != 26 || !keyfile.IsSealed(r.Token) || r.TokenHash.String != accounts.InboundTokenHash(made.Token) {
			t.Fatalf("made %q, stored %+v", made.Token, r)
		}
		if found(made.Token) != made.ID || shown(f.svc)[made.ID].Token != made.Token {
			t.Fatal("not found or not shown by its token")
		}
		renewed, err := f.svc.ReplaceEmailAddress(ctx, owner.User.ID, ws.ID, made.ID, accounts.Client{})
		if err != nil {
			t.Fatal(err)
		}
		if renewed.Token == made.Token || !keyfile.IsSealed(row(made.ID).Token) || found(made.Token) != "" || found(renewed.Token) != made.ID {
			t.Fatalf("made anew %q", renewed.Token)
		}
		if updated, err := f.svc.UpdateEmailAddress(ctx, owner.User.ID, ws.ID, made.ID, accounts.EmailAddressInput{AssignToMe: true}, accounts.Client{}); err != nil || updated.Token != renewed.Token {
			t.Fatalf("updated %q, %v", updated.Token, err)
		}

		// One from before.
		const old = "oldtokenoldtokenoldtokenzz"
		if err := f.st.InsertInboundAddress(ctx, sqlitedb.InsertInboundAddressParams{
			ID: "old-address", UserID: owner.User.ID, WorkspaceID: ws.ID, Token: old, Senders: "[]", Now: made.CreatedAt,
		}); err != nil {
			t.Fatal(err)
		}
		if found(old) != "old-address" || shown(f.svc)["old-address"].Token != old {
			t.Fatal("one from before isn't found or shown")
		}
		if n, err := f.svc.SealEmailAddresses(ctx); err != nil || n != 1 {
			t.Fatalf("sealed %d, %v", n, err)
		}
		if n, err := f.svc.SealEmailAddresses(ctx); err != nil || n != 0 {
			t.Fatalf("sealed again %d, %v", n, err)
		}
		if r := row("old-address"); !keyfile.IsSealed(r.Token) || !r.TokenHash.Valid {
			t.Fatalf("stored %+v", r)
		}
		if found(old) != "old-address" || shown(f.svc)["old-address"].Token != old {
			t.Fatal("not found or shown once sealed")
		}

		// The database on a server without the key.
		elsewhere := orgService(t, d, t.TempDir(), false)
		a := shown(elsewhere.svc)[made.ID]
		if a.Token != "" || !strings.Contains(a.Problem, "secret.key") {
			t.Fatalf("shown without the key: %+v", a)
		}
		if found(renewed.Token) != made.ID {
			t.Fatal("not found without the key")
		}
	})
}
