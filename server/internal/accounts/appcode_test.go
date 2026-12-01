package accounts_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/keyfile"
	"github.com/locodarwin/mila/server/internal/mail"
	"github.com/locodarwin/mila/server/internal/store"
)

// Signing in with an address and an authenticator app's code, no email:
// the right code signs in, as a method of its own that counts as a second
// step, and works once, here or at the second step.
func TestSignInWithAnAppCode(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		f.svc.StepTries(1000, 1000)
		owner := f.setup(t).User
		secret, codes := addApp(t, f, owner, "Phone")
		// The rule that requires a second step asks nothing more of it.
		if _, err := f.svc.SetSecondStepRule(ctx, owner.ID, accounts.SecondStepRule{Who: accounts.RequireEveryone, Days: 3}, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		sent := f.mail.count()

		code := accounts.AppCodeAt(secret, time.Now().Add(30*time.Second))
		in, err := f.svc.SignInWithAppCode(ctx, " Shawn@Example.com ", code[:3]+" "+code[3:], accounts.Client{UserAgent: "laptop"})
		if err != nil || in.User.ID != owner.ID {
			t.Fatalf("sign-in = %+v, %v", in, err)
		}
		if f.mail.count() != sent {
			t.Errorf("an email was sent: %q", f.mail.last().Subject)
		}
		a, err := f.svc.Authenticate(ctx, in.SessionToken, "")
		if err != nil || a.Session.Method != "totp" {
			t.Fatalf("session = %+v, %v", a, err)
		}
		events, _, _ := f.svc.SecurityEvents(ctx, owner.ID, "", 1)
		if events[0].Kind != accounts.EventSignIn || events[0].Method != "totp" || events[0].Detail != "Phone" || events[0].UserAgent != "laptop" {
			t.Errorf("sign-in logged as %+v", events[0])
		}

		// The code works once: not again here, nor at the second step.
		_, err = f.svc.SignInWithAppCode(ctx, owner.Email, code, accounts.Client{})
		wantMessage(t, err, "used already")
		stage, err := linkFor(t, f, owner.Email)
		if err != nil || stage.Step == nil {
			t.Fatalf("link = %+v, %v", stage, err)
		}
		_, err = f.svc.FinishWithAppCode(ctx, stage.Step.Token, code, accounts.Client{})
		wantMessage(t, err, "used already")

		// Recovery codes are for after the email link only.
		_, err = f.svc.SignInWithAppCode(ctx, owner.Email, codes[0], accounts.Client{})
		wantKind(t, err, accounts.Invalid)
		if left, _ := f.st.ListUnusedRecoveryCodes(ctx, owner.ID); len(left) != 10 {
			t.Errorf("%d recovery codes left", len(left))
		}
	})
}

// A wrong code, an address with no account, an account with no app, one
// whose apps a reset took, and a deleted person's all get the same answer.
func TestAppCodeAnswersAlike(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		f.svc.StepTries(1000, 1000)
		owner := f.setup(t).User
		secret, _ := addApp(t, f, owner, "Phone")
		dana := f.member(t, owner, "dana@example.com", "Dana")
		eli := f.member(t, owner, "eli@example.com", "Eli")
		eliSecret, _ := addApp(t, f, eli, "Phone")
		fay := f.member(t, owner, "fay@example.com", "Fay")
		faySecret, _ := addApp(t, f, fay, "Phone")
		if _, err := f.svc.ResetSecondStep(ctx, owner.ID, eli.ID, false, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if _, err := d.ExecContext(ctx, rebind(d, "UPDATE users SET deleted_at = ? WHERE id = ?"), time.Now().UTC(), fay.ID); err != nil {
			t.Fatal(err)
		}

		wrong := "000000"
		if accounts.AppCodeAt(secret, time.Now()) == wrong {
			wrong = "000001"
		}
		later := time.Now().Add(30 * time.Second)
		var first error
		for _, c := range []struct{ who, email, code string }{
			{"a wrong code", owner.Email, wrong},
			{"no account", "nobody@example.com", "123456"},
			{"no app", dana.Email, "123456"},
			{"apps taken by a reset", eli.Email, accounts.AppCodeAt(eliSecret, later)},
			{"a deleted person", fay.Email, accounts.AppCodeAt(faySecret, later)},
		} {
			in, err := f.svc.SignInWithAppCode(ctx, c.email, c.code, accounts.Client{})
			if in != nil {
				t.Fatalf("%s signed in", c.who)
			}
			wantKind(t, err, accounts.Invalid)
			if first == nil {
				first = err
				wantMessage(t, err, "That code didn't work. Check the app, or use the email link.")
			} else if err.Error() != first.Error() {
				t.Errorf("%s: %q, not %q", c.who, err, first)
			}
		}
		// Nothing is kept for an address with no account.
		var n int
		if err := d.QueryRowContext(ctx, "SELECT COUNT(*) FROM second_step_failures").Scan(&n); err != nil || n != 3 {
			t.Errorf("failure rows = %d, %v; want the owner's, Dana's and Eli's", n, err)
		}
	})
}

// Codes refused here are counted in the database, 30 a day at most, with
// an email after 5 in a row; past that even the right code gets the same
// answer as a wrong one. The second step's count is apart: the email link
// and its code still sign the person in.
func TestAppCodesCappedADay(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		f.svc.StepTries(1000, 1000) // the limit in memory, apart
		owner := f.setup(t).User
		secret, _ := addApp(t, f, owner, "Phone")
		const warned = "Someone is trying codes"
		wrong := "000000"
		if accounts.AppCodeAt(secret, time.Now()) == wrong || accounts.AppCodeAt(secret, time.Now().Add(30*time.Second)) == wrong {
			wrong = "000001"
		}
		tryWrong := func(n int) {
			t.Helper()
			for range n {
				_, err := f.svc.SignInWithAppCode(ctx, owner.Email, wrong, accounts.Client{})
				wantKind(t, err, accounts.Invalid)
			}
		}
		tryWrong(4)
		if f.mail.countTo(owner.Email, warned) != 0 {
			t.Fatal("warned after 4")
		}
		tryWrong(1)
		if text := f.mail.sentTo(owner.Email, warned); !strings.Contains(text, "with your email address and a code from an authenticator app") ||
			!strings.Contains(text, "the email link and your passkeys still sign you in") {
			t.Fatalf("warning = %q", text)
		}
		tryWrong(25)
		right := accounts.AppCodeAt(secret, time.Now().Add(30*time.Second))
		_, err := f.svc.SignInWithAppCode(ctx, owner.Email, right, accounts.Client{})
		wantMessage(t, err, "That code didn't work. Check the app, or use the email link.")
		var failed, apart int
		if err := d.QueryRowContext(ctx, rebind(d, "SELECT app_failed, failed FROM second_step_failures WHERE user_id = ?"), owner.ID).Scan(&failed, &apart); err != nil || failed != 30 || apart != 0 {
			t.Fatalf("counted %d here and %d at the second step, %v", failed, apart, err)
		}

		// The email link's second step is untouched.
		stage, err := linkFor(t, f, owner.Email)
		if err != nil || stage.Step == nil {
			t.Fatalf("link = %+v, %v", stage, err)
		}
		if _, err := f.svc.FinishWithAppCode(ctx, stage.Step.Token, right, accounts.Client{}); err != nil {
			t.Fatalf("second step after the cap here = %v", err)
		}

		// A day on, the next code signs in here.
		if _, err := d.ExecContext(ctx, rebind(d, "UPDATE second_step_failures SET app_since = ? WHERE user_id = ?"), time.Now().Add(-25*time.Hour).UTC(), owner.ID); err != nil {
			t.Fatal(err)
		}
		// A day on, the cap no longer hides what the code is: the one the
		// second step took was used already.
		_, err = f.svc.SignInWithAppCode(ctx, owner.Email, right, accounts.Client{})
		wantMessage(t, err, "used already")
	})
}

// Each address takes a few codes, then one every five minutes, whether it
// has an account or not, with the same answer.
func TestAppCodeTriesPerAddress(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		addApp(t, f, owner, "Phone")
		f.svc.StepTries(1, 3)
		var messages []string
		for _, email := range []string{owner.Email, "nobody@example.com"} {
			var err error
			for range 4 {
				_, err = f.svc.SignInWithAppCode(ctx, email, "999999", accounts.Client{})
			}
			if accounts.KindOf(err) != apperr.TooMany {
				t.Fatalf("%s: %v", email, err)
			}
			messages = append(messages, err.Error())
		}
		if messages[0] != messages[1] {
			t.Errorf("answers differ: %q", messages)
		}
		// Another address has tries of its own, and the second step is apart.
		_, err := f.svc.SignInWithAppCode(ctx, "dana@example.com", "999999", accounts.Client{})
		wantKind(t, err, accounts.Invalid)
	})
}

// While signing in with the organization is on, an address at its domains
// is sent to its button, whether it has an account or not.
func TestAppCodeAtTheOrgDomain(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f, p := orgFixture(t, d)
		f.svc.StepTries(1000, 1000)
		owner := f.setup(t)
		dana := f.member(t, owner.User, "dana@acme.test", "Dana")
		secret, _ := addApp(t, f, dana, "Phone")
		turnOn(t, f, p, *owner, orgSettings(p, "acme.test"))
		code := accounts.AppCodeAt(secret, time.Now().Add(30*time.Second))
		for _, email := range []string{dana.Email, "nobody@acme.test"} {
			_, err := f.svc.SignInWithAppCode(ctx, email, code, accounts.Client{})
			wantCode(t, err, "use_organization")
			wantMessage(t, err, "not with an authenticator app. Use the Sign in with Acme button instead.")
		}
		// Anyone else signs in as before.
		ownerSecret, _ := addApp(t, f, owner.User, "Phone")
		if _, err := f.svc.SignInWithAppCode(ctx, owner.User.Email, accounts.AppCodeAt(ownerSecret, time.Now().Add(30*time.Second)), accounts.Client{}); err != nil {
			t.Fatal(err)
		}
	})
}

// heldMail holds the warning about codes until released, and sends the rest.
type heldMail struct {
	release chan struct{}
	sent    chan string
}

func (m heldMail) Send(_ context.Context, msg mail.Message) error {
	if strings.Contains(msg.Subject, "trying codes") {
		<-m.release
		m.sent <- msg.Subject
	}
	return nil
}

// On the server, a refused code is counted, and the person warned, after
// the answer: neither the writes nor the email say by their time that the
// address has an account.
func TestAppCodeCountedAfterAnswering(t *testing.T) {
	ctx := context.Background()
	d := dbtest.Open(t)
	m := heldMail{release: make(chan struct{}), sent: make(chan string, 1)}
	svc, err := accounts.New(store.New(d), m, quietLog(), accounts.Config{
		BaseURL: "http://localhost:8080", Origin: "http://localhost:8080", RPID: "localhost", SignInMailAfter: true,
		Secrets: keyfile.At(t.TempDir()),
	})
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{svc: svc, st: store.New(d), d: d, mail: &outbox{}}
	owner := f.setup(t).User
	svc.StepTries(1000, 1000)
	secret, _ := addApp(t, f, owner, "Phone")
	wrong := "000000"
	if accounts.AppCodeAt(secret, time.Now()) == wrong || accounts.AppCodeAt(secret, time.Now().Add(30*time.Second)) == wrong {
		wrong = "000001"
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 5 {
			if _, err := svc.SignInWithAppCode(ctx, owner.Email, wrong, accounts.Client{}); accounts.KindOf(err) != accounts.Invalid {
				t.Errorf("a wrong code = %v", err)
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the answer waited for the warning")
	}
	close(m.release)
	select {
	case <-m.sent:
	case <-time.After(5 * time.Second):
		t.Fatal("no warning was sent")
	}
	waitFor(t, func() bool {
		var n int
		err := d.QueryRowContext(ctx, rebind(d, "SELECT app_failed FROM second_step_failures WHERE user_id = ?"), owner.ID).Scan(&n)
		return err == nil && n == 5
	})
}
