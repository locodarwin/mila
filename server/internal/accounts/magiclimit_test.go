package accounts_test

import (
	"context"
	"strings"
	"testing"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
)

// Anyone may ask for sign-in links for an address, five an hour. A browser
// the account signed in on before has five of its own, so a stranger using
// up the five can't keep the person from signing in; and the last link of
// either five says the limit is reached.
func TestKnownBrowserHasItsOwnSignInLinks(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		dana := f.member(t, owner, "dana@example.com", "Dana")
		laptop := accounts.Client{Device: strings.Repeat("l", 43)}
		f.signIn(t, "dana@example.com", laptop)

		// Her sign-in just now was the first of anyone's five.
		stranger := accounts.Client{Device: strings.Repeat("s", 43)}
		for i := 1; i < 6; i++ {
			sent := f.mail.count()
			if err := f.svc.RequestMagicLink(ctx, "dana@example.com", stranger); err != nil {
				t.Fatal(err)
			}
			switch {
			case i < 4 && (f.mail.count() != sent+1 || strings.Contains(f.mail.sent[sent].Text, "last link")):
				t.Fatalf("link %d: %d sent", i+1, f.mail.count()-sent)
			case i == 4 && (f.mail.count() != sent+1 || !strings.Contains(f.mail.sent[sent].Text, "last link Mila sends to this address this hour")):
				t.Fatalf("the fifth link: %d sent, %q", f.mail.count()-sent, f.mail.sent[len(f.mail.sent)-1].Text)
			case i == 5 && f.mail.count() != sent:
				t.Fatal("a sixth link was sent")
			}
		}
		// Dana's own browser still gets hers, five of them, then no more.
		for i := range 6 {
			sent := f.mail.count()
			if err := f.svc.RequestMagicLink(ctx, "dana@example.com", laptop); err != nil {
				t.Fatal(err)
			}
			if want := min(1, 5-i); f.mail.count() != sent+want {
				t.Fatalf("Dana's link %d: %d sent, want %d", i+1, f.mail.count()-sent, want)
			}
			if i == 4 && !strings.Contains(f.mail.sent[sent].Text, "last link Mila sends for this browser") {
				t.Fatalf("Dana's fifth link reads %q", f.mail.sent[sent].Text)
			}
		}
		// Signed out everywhere, her browsers count as anyone's again, and
		// anyone's five are used up.
		if _, err := f.svc.SignOutEverywhere(ctx, owner.ID, dana.ID, "", accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		sent := f.mail.count()
		if err := f.svc.RequestMagicLink(ctx, "dana@example.com", laptop); err != nil {
			t.Fatal(err)
		}
		if f.mail.count() != sent {
			t.Fatal("a link for a browser no longer known, past the limit")
		}
	})
}
