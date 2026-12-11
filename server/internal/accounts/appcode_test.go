package accounts_test

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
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

		// The code works once: not again here, with the same answer as a
		// wrong code, nor at the second step.
		_, err = f.svc.SignInWithAppCode(ctx, owner.Email, code, accounts.Client{})
		wantMessage(t, err, "That code didn't work. Check the app, or use the email link.")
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
		// Every address is counted alike, with an account or not, and the
		// second step's count is left alone.
		var n, apart int
		if err := d.QueryRowContext(ctx, "SELECT COUNT(*) FROM app_code_tries WHERE failed = 1 AND in_a_row = 1").Scan(&n); err != nil || n != 5 {
			t.Errorf("counted for %d addresses, %v", n, err)
		}
		if err := d.QueryRowContext(ctx, "SELECT COUNT(*) FROM second_step_failures").Scan(&apart); err != nil || apart != 0 {
			t.Errorf("second step failures = %d, %v", apart, err)
		}
	})
}

// wrongCode is a code that none of the steps around now gives for secret.
func wrongCode(secret string) string {
	for _, c := range []string{"000000", "000001", "000002"} {
		ok := true
		for d := -2; d <= 2; d++ {
			if accounts.AppCodeAt(secret, time.Now().Add(time.Duration(d)*30*time.Second)) == c {
				ok = false
			}
		}
		if ok {
			return c
		}
	}
	panic("no wrong code")
}

// Five wrong codes in a row close signing in with a code for the person,
// with an email and an entry in their security log each time, until they
// sign in by email link and its step; meanwhile even the right code gets
// the same answer as a wrong one. The second step's count is apart.
func TestAppCodeClosesAfterFiveInARow(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		f.svc.StepTries(1000, 1000) // the limit in memory, apart
		owner := f.setup(t).User
		secret, codes := addApp(t, f, owner, "Phone")
		const paused = "with an authenticator app code is paused"
		wrong := wrongCode(secret)
		tryWrong := func(n int) {
			t.Helper()
			for range n {
				_, err := f.svc.SignInWithAppCode(ctx, owner.Email, wrong, accounts.Client{UserAgent: "guesser"})
				wantMessage(t, err, "That code didn't work. Check the app, or use the email link.")
			}
		}
		pausedEntries := func() int {
			t.Helper()
			n := 0
			for _, k := range kinds(t, f, owner.ID) {
				if k == "app_code_paused/" {
					n++
				}
			}
			return n
		}

		tryWrong(4)
		if f.mail.countTo(owner.Email, paused) != 0 || pausedEntries() != 0 {
			t.Fatal("closed after 4")
		}
		tryWrong(1)
		text := f.mail.sentTo(owner.Email, paused)
		if !strings.Contains(text, "5 codes in a row were just refused") || !strings.Contains(text, "sign in once with an email link (and your second step), a passkey, or your organization's button") {
			t.Fatalf("email = %q", text)
		}
		events, _, _ := f.svc.SecurityEvents(ctx, owner.ID, "", 1)
		if events[0].Kind != accounts.EventAppCodePaused || events[0].Detail != "5" || events[0].UserAgent != "guesser" {
			t.Fatalf("logged as %+v", events[0])
		}
		right := accounts.AppCodeAt(secret, time.Now().Add(30*time.Second))
		_, err := f.svc.SignInWithAppCode(ctx, owner.Email, right, accounts.Client{})
		wantMessage(t, err, "That code didn't work. Check the app, or use the email link.")
		tryWrong(3)
		if f.mail.countTo(owner.Email, paused) != 1 || pausedEntries() != 1 {
			t.Fatal("told again while closed")
		}

		// The email link and its step still work, and open it again.
		stage, err := linkFor(t, f, owner.Email)
		if err != nil || stage.Step == nil {
			t.Fatalf("link = %+v, %v", stage, err)
		}
		if _, err := f.svc.FinishWithRecoveryCode(ctx, stage.Step.Token, codes[0], accounts.Client{}); err != nil {
			t.Fatalf("second step while closed = %v", err)
		}
		if _, err := f.svc.SignInWithAppCode(ctx, owner.Email, right, accounts.Client{}); err != nil {
			t.Fatalf("after the email link = %v", err)
		}

		// Closing again tells them again.
		tryWrong(5)
		if f.mail.countTo(owner.Email, paused) != 2 || pausedEntries() != 2 {
			t.Fatalf("closed again: %d emails, %d entries", f.mail.countTo(owner.Email, paused), pausedEntries())
		}
		var apart int
		if err := d.QueryRowContext(ctx, rebind(d, "SELECT COUNT(*) FROM second_step_failures WHERE user_id = ?"), owner.ID).Scan(&apart); err != nil || apart != 0 {
			t.Fatalf("second step failures = %d, %v", apart, err)
		}
	})
}

// 30 wrong codes in a day close it too, opened again or not, until the day
// is over.
func TestAppCodesCappedADay(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		f.svc.StepTries(1000, 1000)
		owner := f.setup(t).User
		secret, _ := addApp(t, f, owner, "Phone")
		wrong := wrongCode(secret)
		for i := range 30 {
			if i%4 == 0 {
				// Opened again each time, as an email link would.
				if _, err := d.ExecContext(ctx, rebind(d, "UPDATE app_code_tries SET in_a_row = 0 WHERE email = ?"), owner.Email); err != nil {
					t.Fatal(err)
				}
				if _, err := d.ExecContext(ctx, "DELETE FROM app_code_people"); err != nil {
					t.Fatal(err)
				}
			}
			_, err := f.svc.SignInWithAppCode(ctx, owner.Email, wrong, accounts.Client{})
			wantKind(t, err, accounts.Invalid)
		}
		if _, err := d.ExecContext(ctx, rebind(d, "UPDATE app_code_tries SET in_a_row = 0 WHERE email = ?"), owner.Email); err != nil {
			t.Fatal(err)
		}
		if _, err := d.ExecContext(ctx, "DELETE FROM app_code_people"); err != nil {
			t.Fatal(err)
		}
		right := accounts.AppCodeAt(secret, time.Now().Add(30*time.Second))
		_, err := f.svc.SignInWithAppCode(ctx, owner.Email, right, accounts.Client{})
		wantMessage(t, err, "That code didn't work. Check the app, or use the email link.")

		// A day on, the right code signs in, and takes its own count back.
		if _, err := d.ExecContext(ctx, rebind(d, "UPDATE app_code_tries SET since = ? WHERE email = ?"), time.Now().Add(-25*time.Hour).UTC(), owner.Email); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.SignInWithAppCode(ctx, owner.Email, right, accounts.Client{}); err != nil {
			t.Fatalf("a day later = %v", err)
		}
		var failed, inARow int
		if err := d.QueryRowContext(ctx, rebind(d, "SELECT failed, in_a_row FROM app_code_tries WHERE email = ?"), owner.Email).Scan(&failed, &inARow); err != nil || failed != 0 || inARow != 0 {
			t.Fatalf("counts after it worked = %d, %d, %v", failed, inARow, err)
		}
	})
}

// Tries made at once are each counted before their codes are checked, so
// racing them checks no more codes than one at a time would: five in a row,
// or what is left of the day's 30.
func TestAppCodeTriesRacing(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		f.svc.StepTries(1000, 1000)
		owner := f.setup(t).User
		secret, _ := addApp(t, f, owner, "Phone")
		wrong := wrongCode(secret)
		var checked atomic.Int64
		f.svc.AppCodeTried(func() { checked.Add(1) })
		race := func() {
			t.Helper()
			var wg sync.WaitGroup
			for range 20 {
				wg.Go(func() {
					if _, err := f.svc.SignInWithAppCode(ctx, owner.Email, wrong, accounts.Client{}); accounts.KindOf(err) != accounts.Invalid {
						t.Errorf("a wrong code = %v", err)
					}
				})
			}
			wg.Wait()
		}
		race()
		// At most five; fewer when the person's pause lands first.
		if n := checked.Load(); n > 5 {
			t.Fatalf("%d codes checked in a row", n)
		}
		if n := f.mail.countTo(owner.Email, "is paused"); n != 1 {
			t.Fatalf("%d emails", n)
		}
		checked.Store(0)
		// Opened again, with 2 of the day's 30 left.
		if _, err := d.ExecContext(ctx, rebind(d, "UPDATE app_code_tries SET in_a_row = 0, failed = 28 WHERE email = ?"), owner.Email); err != nil {
			t.Fatal(err)
		}
		if _, err := d.ExecContext(ctx, "DELETE FROM app_code_people"); err != nil {
			t.Fatal(err)
		}
		race()
		if n := checked.Load(); n > 2 {
			t.Fatalf("%d codes checked with 2 left of the day", n)
		}
	})
}

// A key that can't be opened, for whatever reason, is the server's trouble:
// it is logged, and the person gets the same answer as for a wrong code.
func TestAppCodeWithABrokenKey(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		f.svc.StepTries(1000, 1000)
		owner := f.setup(t).User
		secret, _ := addApp(t, f, owner, "Phone")
		if _, err := d.ExecContext(ctx, rebind(d, "UPDATE second_steps SET secret = ? WHERE user_id = ?"), "not sealed", owner.ID); err != nil {
			t.Fatal(err)
		}
		_, err := f.svc.SignInWithAppCode(ctx, owner.Email, accounts.AppCodeAt(secret, time.Now().Add(30*time.Second)), accounts.Client{})
		wantMessage(t, err, "That code didn't work. Check the app, or use the email link.")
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

// heldMail holds the email saying sign-in by code is paused until
// released, and sends the rest.
type heldMail struct {
	release chan struct{}
	sent    chan string
}

func (m heldMail) Send(_ context.Context, msg mail.Message) error {
	if strings.Contains(msg.Subject, "is paused") {
		<-m.release
		m.sent <- msg.Subject
	}
	return nil
}

// On the server, the person is told sign-in by code is paused after the
// answer: neither the email nor the log entry says by its time that the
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
	wrong := wrongCode(secret)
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
		t.Fatal("the answer waited for the email")
	}
	close(m.release)
	select {
	case <-m.sent:
	case <-time.After(5 * time.Second):
		t.Fatal("no email was sent")
	}
	waitFor(t, func() bool {
		events, _, err := svc.SecurityEvents(ctx, owner.ID, "", 1)
		return err == nil && len(events) == 1 && events[0].Kind == accounts.EventAppCodePaused
	})
}

// Tidying while a try is being counted waits for it: the row an address's
// try made is held until its count, so the try never finds it gone.
func TestAppCodeTidiedWhileCounting(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		f.svc.StepTries(1000, 1000)
		owner := f.setup(t).User
		secret, _ := addApp(t, f, owner, "Phone")
		wrong := wrongCode(secret)
		if _, err := f.svc.SignInWithAppCode(ctx, owner.Email, wrong, accounts.Client{}); accounts.KindOf(err) != accounts.Invalid {
			t.Fatal(err)
		}
		// Its day is over, so tidying would remove it.
		if _, err := d.ExecContext(ctx, rebind(d, "UPDATE app_code_tries SET since = ? WHERE email = ?"), time.Now().Add(-48*time.Hour).UTC(), owner.Email); err != nil {
			t.Fatal(err)
		}
		tidied := make(chan error, 1)
		f.svc.AppCodeCounting(func() {
			go func() {
				_, err := f.svc.Tidy(context.Background(), time.Now())
				tidied <- err
			}()
			// Give tidying the time to take the row, were it free to.
			select {
			case err := <-tidied:
				tidied <- err
			case <-time.After(300 * time.Millisecond):
			}
		})
		_, err := f.svc.SignInWithAppCode(ctx, owner.Email, wrong, accounts.Client{})
		wantMessage(t, err, "That code didn't work. Check the app, or use the email link.")
		f.svc.AppCodeCounting(nil)
		if err := <-tidied; err != nil {
			t.Fatalf("tidying = %v", err)
		}
		var inARow int
		if err := d.QueryRowContext(ctx, rebind(d, "SELECT in_a_row FROM app_code_tries WHERE email = ?"), owner.Email).Scan(&inARow); err != nil || inARow != 2 {
			t.Fatalf("in a row = %d, %v", inARow, err)
		}
	})
}

// Tidying forgets every address's tries by their age alone, with an account
// or not; a pause is kept with the person, and stays.
func TestAppCodePauseOutlivesTidying(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		f.svc.StepTries(1000, 1000)
		owner := f.setup(t).User
		secret, codes := addApp(t, f, owner, "Phone")
		wrong := wrongCode(secret)
		for _, email := range []string{owner.Email, "nobody@example.com"} {
			for range 5 {
				if _, err := f.svc.SignInWithAppCode(ctx, email, wrong, accounts.Client{}); accounts.KindOf(err) != accounts.Invalid {
					t.Fatal(err)
				}
			}
		}
		if _, err := d.ExecContext(ctx, rebind(d, "UPDATE app_code_tries SET since = ?"), time.Now().Add(-25*time.Hour).UTC()); err != nil {
			t.Fatal(err)
		}
		tidied, err := f.svc.Tidy(ctx, time.Now())
		if err != nil || tidied.AppCodeTries != 2 {
			t.Fatalf("tidied %+v, %v", tidied, err)
		}
		// The count in a row went with the address's row; the pause didn't.
		right := accounts.AppCodeAt(secret, time.Now().Add(30*time.Second))
		_, err = f.svc.SignInWithAppCode(ctx, owner.Email, right, accounts.Client{})
		wantMessage(t, err, "That code didn't work. Check the app, or use the email link.")
		stage, err := linkFor(t, f, owner.Email)
		if err != nil || stage.Step == nil {
			t.Fatalf("link = %+v, %v", stage, err)
		}
		if _, err := f.svc.FinishWithRecoveryCode(ctx, stage.Step.Token, codes[0], accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.SignInWithAppCode(ctx, owner.Email, right, accounts.Client{}); err != nil {
			t.Fatalf("after the email link = %v", err)
		}
	})
}

// Someone with no authenticator app hears nothing of a pause, which changes
// nothing they could see.
func TestAppCodePauseUntoldWithoutAnApp(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		f.svc.StepTries(1000, 1000)
		owner := f.setup(t).User
		dana := f.member(t, owner, "dana@example.com", "Dana")
		for range 6 {
			if _, err := f.svc.SignInWithAppCode(ctx, dana.Email, "123456", accounts.Client{}); accounts.KindOf(err) != accounts.Invalid {
				t.Fatal(err)
			}
		}
		if n := f.mail.countTo(dana.Email, "is paused"); n != 0 {
			t.Errorf("%d emails", n)
		}
		for _, k := range kinds(t, f, dana.ID) {
			if strings.HasPrefix(k, accounts.EventAppCodePaused) {
				t.Errorf("logged %s", k)
			}
		}
	})
}

// Moving to a new address leaves behind what a stranger tried there before,
// and the pause of the old one.
func TestAppCodeAfterAnEmailChange(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		f.svc.StepTries(1000, 1000)
		owner := f.setup(t).User
		secret, _ := addApp(t, f, owner, "Phone")
		wrong := wrongCode(secret)
		for _, email := range []string{owner.Email, "new@example.com"} {
			for range 6 {
				if _, err := f.svc.SignInWithAppCode(ctx, email, wrong, accounts.Client{}); accounts.KindOf(err) != accounts.Invalid {
					t.Fatal(err)
				}
			}
		}
		if err := f.svc.RequestEmailChange(ctx, owner.ID, "", "new@example.com"); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.ConfirmEmailChange(ctx, owner.ID, f.mail.lastToken(t), accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.SignInWithAppCode(ctx, "new@example.com", accounts.AppCodeAt(secret, time.Now().Add(30*time.Second)), accounts.Client{}); err != nil {
			t.Fatalf("at the new address = %v", err)
		}
	})
}

// A reset made before resets were given their end gets 14 days.
func TestOldResetsGetFourteenDays(t *testing.T) {
	dbtest.EachURL(t, func(t *testing.T, url string) {
		ctx := context.Background()
		d, err := db.Open(ctx, url)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = d.Close() }()
		if _, err := d.MigrateTo(ctx, 52); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-3 * 24 * time.Hour).UTC().Truncate(time.Microsecond)
		if _, err := d.ExecContext(ctx, rebind(d, "INSERT INTO users (id, email, name, is_instance_admin, settings, created_at, updated_at) VALUES (?, ?, ?, ?, '{}', ?, ?)"),
			"u1", "old@example.com", "Old", false, at, at); err != nil {
			t.Fatal(err)
		}
		if _, err := d.ExecContext(ctx, rebind(d, "INSERT INTO second_step_resets (user_id, reset_at) VALUES (?, ?)"), "u1", at); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
		row, err := store.New(d).GetSecondStepReset(ctx, "u1")
		if err != nil || !row.EndsAt.Valid {
			t.Fatalf("reset = %+v, %v", row, err)
		}
		if diff := row.EndsAt.Time.Sub(at.Add(14 * 24 * time.Hour)); diff < -time.Millisecond || diff > time.Millisecond {
			t.Fatalf("ends %v, %v after reset_at + 14 days", row.EndsAt.Time, diff)
		}
	})
}

// A few wrong codes a day add up: tidying forgets the address's counts, not
// the person's, so the fifth wrong in a row pauses this way, once, however
// many days apart. A code that works starts the person's count again.
func TestAppCodeWrongCodesAddUpOverDays(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		f.svc.StepTries(1000, 1000)
		owner := f.setup(t).User
		secret, _ := addApp(t, f, owner, "Phone")
		wrong := wrongCode(secret)
		const paused = "is paused"
		tryWrong := func(n int) {
			t.Helper()
			for range n {
				_, err := f.svc.SignInWithAppCode(ctx, owner.Email, wrong, accounts.Client{})
				wantMessage(t, err, "That code didn't work. Check the app, or use the email link.")
			}
		}
		nextDay := func() {
			t.Helper()
			if _, err := d.ExecContext(ctx, "UPDATE app_code_tries SET since = "+map[bool]string{true: "$1", false: "?"}[d.Dialect == db.Postgres], time.Now().Add(-25*time.Hour).UTC()); err != nil {
				t.Fatal(err)
			}
			if tidied, err := f.svc.Tidy(ctx, time.Now()); err != nil || tidied.AppCodeTries != 1 {
				t.Fatalf("tidied %+v, %v", tidied, err)
			}
		}

		// Four, then a code that works: the count starts again.
		tryWrong(4)
		if _, err := f.svc.SignInWithAppCode(ctx, owner.Email, accounts.AppCodeAt(secret, time.Now().Add(30*time.Second)), accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		tryWrong(4)
		if f.mail.countTo(owner.Email, paused) != 0 {
			t.Fatal("paused after 4 since the code that worked")
		}
		nextDay()
		tryWrong(1)
		if n := f.mail.countTo(owner.Email, paused); n != 1 {
			t.Fatalf("%d emails at the fifth wrong in a row, a day apart", n)
		}
		tryWrong(3)
		nextDay()
		tryWrong(4)
		if n := f.mail.countTo(owner.Email, paused); n != 1 {
			t.Fatalf("%d emails while paused", n)
		}
		_, err := f.svc.SignInWithAppCode(ctx, owner.Email, accounts.AppCodeAt(secret, time.Now().Add(60*time.Second)), accounts.Client{})
		wantMessage(t, err, "That code didn't work. Check the app, or use the email link.")
	})
}

// A sign-in that clears wrong codes tried for the person says so in their
// log, and from three on, emails them: a stranger's few a day don't go
// unseen behind their own sign-ins by code.
func TestAppCodeWrongBeforeASignIn(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		f.svc.StepTries(1000, 1000)
		owner := f.setup(t).User
		secret, codes := addApp(t, f, owner, "Phone")
		wrong := wrongCode(secret)
		const told = "Wrong authenticator app codes were tried"
		tryWrong := func(n int) {
			t.Helper()
			for range n {
				if _, err := f.svc.SignInWithAppCode(ctx, owner.Email, wrong, accounts.Client{}); accounts.KindOf(err) != accounts.Invalid {
					t.Fatal(err)
				}
			}
		}
		before := func() []string {
			t.Helper()
			events, _, err := f.svc.SecurityEvents(ctx, owner.ID, "", 100)
			if err != nil {
				t.Fatal(err)
			}
			var out []string
			for _, ev := range events {
				if ev.Kind == accounts.EventAppCodeWrongBefore {
					out = append(out, ev.Detail)
				}
			}
			return out
		}

		tryWrong(3)
		if _, err := f.svc.SignInWithAppCode(ctx, owner.Email, accounts.AppCodeAt(secret, time.Now().Add(30*time.Second)), accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if got := before(); len(got) != 1 || got[0] != "3" {
			t.Fatalf("logged %v", got)
		}
		text := f.mail.sentTo(owner.Email, told)
		if f.mail.countTo(owner.Email, told) != 1 || !strings.Contains(text, "3 wrong codes from an authenticator app were tried for your email address") {
			t.Fatalf("%d emails: %q", f.mail.countTo(owner.Email, told), text)
		}

		// One, before an email link and its step: in the log, no email.
		tryWrong(1)
		stage, err := linkFor(t, f, owner.Email)
		if err != nil || stage.Step == nil {
			t.Fatalf("link = %+v, %v", stage, err)
		}
		if _, err := f.svc.FinishWithRecoveryCode(ctx, stage.Step.Token, codes[0], accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if got := before(); len(got) != 2 || got[0] != "1" {
			t.Fatalf("logged %v", got)
		}
		if n := f.mail.countTo(owner.Email, told); n != 1 {
			t.Fatalf("%d emails after one wrong code", n)
		}

		// One, before a code that works: in the log, no email.
		dana := f.member(t, owner, "dana@example.com", "Dana")
		danaSecret, _ := addApp(t, f, dana, "Phone")
		if _, err := f.svc.SignInWithAppCode(ctx, dana.Email, wrongCode(danaSecret), accounts.Client{}); accounts.KindOf(err) != accounts.Invalid {
			t.Fatal(err)
		}
		if _, err := f.svc.SignInWithAppCode(ctx, dana.Email, accounts.AppCodeAt(danaSecret, time.Now().Add(30*time.Second)), accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		events, _, _ := f.svc.SecurityEvents(ctx, dana.ID, "", 100)
		var details []string
		for _, ev := range events {
			if ev.Kind == accounts.EventAppCodeWrongBefore {
				details = append(details, ev.Detail)
			}
		}
		if len(details) != 1 || details[0] != "1" {
			t.Fatalf("Dana's log = %v", details)
		}
		if n := f.mail.countTo(dana.Email, told); n != 0 {
			t.Fatalf("%d emails to Dana", n)
		}
	})
}
