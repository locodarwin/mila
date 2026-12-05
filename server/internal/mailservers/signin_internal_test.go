package mailservers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/msauth"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// A sign-in kept in memory, and the one it writes, are for the mailbox and
// app they were made for: a profile changed to another meanwhile gets a
// new one, and the old one's sign-in is not kept for it, however the two
// interleave. A change that leaves the mailbox as it was (how often it is
// checked) keeps both.
func TestASignInIsForWhatItWasMadeFor(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		st := store.New(d)
		s, err := New(Deps{Store: st, Log: slog.New(slog.NewTextHandler(io.Discard, nil))},
			Config{MicrosoftApp: msauth.Config{ClientID: "3f2a0000-0000-0000-0000-000000009c1e", Tenant: "common"}})
		if err != nil {
			t.Fatal(err)
		}
		id := uuid.NewString()
		set := Settings{Transport: TransportIMAP, Host: "outlook.office365.com", Port: 993, Security: "tls", Auth: AuthMicrosoft,
			Username: "tasks@contoso.com", Mailbox: "INBOX", Address: "tasks+{token}@contoso.com", Poll: 60, After: "keep"}
		write := func(set Settings) stored {
			t.Helper()
			raw, err := json.Marshal(set)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := st.GetEmailServer(ctx, id); err != nil {
				err = st.InsertEmailServer(ctx, sqlitedb.InsertEmailServerParams{ID: id, Kind: Receiving, Name: "Tasks", Settings: string(raw), Now: store.Now()})
				if err != nil {
					t.Fatal(err)
				}
			} else if _, err := st.UpdateEmailServer(ctx, sqlitedb.UpdateEmailServerParams{ID: id, Name: "Tasks", Settings: string(raw), Now: store.Now()}); err != nil {
				t.Fatal(err)
			}
			row, err := st.GetEmailServer(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			p, err := load(row)
			if err != nil {
				t.Fatal(err)
			}
			return p
		}
		first := write(set)
		m := s.microsoftOf(first)
		kept := rowStore{st, id, signInOf(first.settings)}

		// Checked less often: the same mailbox, the same sign-in.
		set.Poll = 300
		again := write(set)
		if s.microsoftOf(again) != m {
			t.Error("a change of how often the mailbox is checked made a new sign-in")
		}
		if err := kept.Put(ctx, "signed-in"); err != nil {
			t.Fatalf("keeping a sign-in for the same mailbox: %v", err)
		}

		// Another mailbox: a new sign-in in memory, and the old one's,
		// coming back now, is not kept.
		set.Username = "other@contoso.com"
		other := write(set)
		if s.microsoftOf(other) == m {
			t.Error("another mailbox kept the old mailbox's sign-in")
		}
		if err := kept.Put(ctx, "signed-in-late"); !errors.Is(err, errProfileChanged) {
			t.Fatalf("a sign-in for the old mailbox: %v", err)
		}
		if row, _ := st.GetEmailServer(ctx, id); row.Secret == "signed-in-late" {
			t.Fatal("a sign-in for the old mailbox was kept")
		}
		// So for another app.
		set.Username, set.ClientID = "tasks@contoso.com", "4f2a0000-0000-0000-0000-000000009c1e"
		write(set)
		if err := kept.Put(ctx, "signed-in-late"); !errors.Is(err, errProfileChanged) {
			t.Fatalf("a sign-in for the old app: %v", err)
		}
	})
}
