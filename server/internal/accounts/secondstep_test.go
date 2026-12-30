package accounts_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/keyfile"
	"github.com/locodarwin/mila/server/internal/mail"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// RFC 6238's test vectors for SHA-1, cut to six digits as the apps show them.
func TestTOTPVectors(t *testing.T) {
	key := []byte("12345678901234567890")
	for _, v := range []struct {
		unix int64
		code string
	}{{59, "287082"}, {1111111109, "081804"}, {1111111111, "050471"}, {1234567890, "005924"}, {2000000000, "279037"}, {20000000000, "353130"}} {
		if got := accounts.TOTPCode(key, v.unix/30); got != v.code {
			t.Errorf("at %d: %s, want %s", v.unix, got, v.code)
		}
	}
	// GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ is that key in base32: a code from the
	// step before or after is taken (a clock a little off), two away isn't.
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	now := time.Unix(1111111111, 0)
	for _, c := range []struct {
		at   time.Time
		want int64
	}{{now, 37037037}, {now.Add(-30 * time.Second), 37037036}, {now.Add(30 * time.Second), 37037038}, {now.Add(-60 * time.Second), -1}, {now.Add(90 * time.Second), -1}} {
		code := accounts.TOTPCode(key, c.at.Unix()/30)
		if got := accounts.TOTPMatch(secret, code, now); got != c.want {
			t.Errorf("code from %v: step %d, want %d", c.at, got, c.want)
		}
	}
	if accounts.TOTPMatch(secret, "12345", now) != -1 || accounts.TOTPMatch("not base32!", "050471", now) != -1 {
		t.Error("a short code or a bad key matched")
	}
}

// addApp sets up an authenticator app for someone and returns its key and
// the recovery codes that came with it.
func addApp(t *testing.T, f *fixture, u store.User, name string) (string, []string) {
	t.Helper()
	ctx := context.Background()
	setup, err := f.svc.BeginAppSetup(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	if len(setup.QR) < 21 || !strings.HasPrefix(setup.URI, "otpauth://totp/Mila:") {
		t.Fatalf("setup = %+v", setup)
	}
	// A wrong code leaves the setup open for another try.
	_, _, err = f.svc.FinishAppSetup(ctx, u, setup.ID, "000000", name, accounts.Client{})
	if accounts.KindOf(err) != accounts.Invalid && accounts.AppCodeAt(setup.Secret, time.Now()) != "000000" {
		t.Fatalf("a wrong code: %v", err)
	}
	step, codes, err := f.svc.FinishAppSetup(ctx, u, setup.ID, accounts.AppCodeAt(setup.Secret, time.Now()), name, accounts.Client{})
	if err != nil {
		t.Fatal(err)
	}
	if step.Kind != accounts.StepApp || step.Name != name {
		t.Fatalf("step = %+v", step)
	}
	return setup.Secret, codes
}

// linkFor asks for an email link and opens it.
func linkFor(t *testing.T, f *fixture, email string) (*accounts.EmailSignIn, error) {
	t.Helper()
	ctx := context.Background()
	if err := f.svc.RequestMagicLink(ctx, email, accounts.Client{}); err != nil {
		t.Fatal(err)
	}
	return f.svc.VerifyMagicLink(ctx, f.mail.lastToken(t), accounts.Client{UserAgent: "phone"})
}

func TestSecondStepWithAnAuthenticatorApp(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		f.svc.StepTries(1000, 1000) // TestSecondStepTriesPerPerson has the limit

		secret, codes := addApp(t, f, owner, "Phone")
		if len(codes) != 10 {
			t.Fatalf("recovery codes = %v", codes)
		}
		if got := kinds(t, f, owner.ID); got[0] != "authenticator_added/" {
			t.Errorf("log = %v", got)
		}

		// The email link stops at the second step, which grants nothing.
		in, err := linkFor(t, f, "shawn@example.com")
		if err != nil || in.Step == nil || in.SignedIn != nil {
			t.Fatalf("link = %+v, %v", in, err)
		}
		if strings.Join(in.Step.Methods, ",") != "app,recovery" {
			t.Errorf("methods = %v", in.Step.Methods)
		}
		if _, err := f.svc.Authenticate(ctx, in.Step.Token, ""); accounts.KindOf(err) != accounts.Unauthenticated {
			t.Errorf("the stage's token works as a session: %v", err)
		}
		if p, err := f.svc.PendingSecondStep(ctx, in.Step.Token); err != nil || p.User.ID != owner.ID {
			t.Fatalf("pending = %+v, %v", p, err)
		}

		// A wrong code, then the right one.
		_, err = f.svc.FinishWithAppCode(ctx, in.Step.Token, "000000", accounts.Client{})
		if accounts.AppCodeAt(secret, time.Now()) != "000000" {
			wantKind(t, err, accounts.Invalid)
		}
		// The code that turned the app on signs nobody in; the next one does.
		_, err = f.svc.FinishWithAppCode(ctx, in.Step.Token, accounts.AppCodeAt(secret, time.Now()), accounts.Client{})
		wantKind(t, err, accounts.Invalid)
		code := accounts.AppCodeAt(secret, time.Now().Add(30*time.Second))
		done, err := f.svc.FinishWithAppCode(ctx, in.Step.Token, code[:3]+" "+code[3:], accounts.Client{UserAgent: "phone"})
		if err != nil {
			t.Fatal(err)
		}
		a, err := f.svc.Authenticate(ctx, done.SessionToken, "")
		if err != nil || a.Session.Method != accounts.MethodSecondStep {
			t.Fatalf("session = %+v, %v", a, err)
		}
		events, _, _ := f.svc.SecurityEvents(ctx, owner.ID, "", 1)
		if events[0].Kind != accounts.EventSignIn || events[0].Detail != "app\nPhone" {
			t.Errorf("sign-in logged as %+v", events[0])
		}

		// The stage worked once, and the code works once.
		_, err = f.svc.FinishWithAppCode(ctx, in.Step.Token, code, accounts.Client{})
		wantKind(t, err, accounts.Unauthenticated)
		again, err := linkFor(t, f, "shawn@example.com")
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.svc.FinishWithAppCode(ctx, again.Step.Token, code, accounts.Client{})
		wantKind(t, err, accounts.Invalid)

		// A recovery code, typed as people do, works once.
		in2, err := f.svc.FinishWithRecoveryCode(ctx, again.Step.Token, strings.ToUpper(codes[0]), accounts.Client{})
		if err != nil || in2.User.ID != owner.ID {
			t.Fatalf("recovery code: %v", err)
		}
		if !strings.Contains(f.mail.last().Subject, "recovery code") {
			t.Errorf("no email for the recovery code: %q", f.mail.last().Subject)
		}
		third, _ := linkFor(t, f, "shawn@example.com")
		_, err = f.svc.FinishWithRecoveryCode(ctx, third.Step.Token, codes[0], accounts.Client{})
		wantKind(t, err, accounts.Invalid)
		st, err := f.svc.SecondStepStatus(ctx, owner)
		if err != nil || st.RecoveryLeft != 9 || len(st.Steps) != 1 {
			t.Fatalf("status = %+v, %v", st, err)
		}

		// Five tries and the stage is over, right code or not.
		for range 4 {
			_, _ = f.svc.FinishWithAppCode(ctx, third.Step.Token, "999999", accounts.Client{})
		}
		_, err = f.svc.FinishWithAppCode(ctx, third.Step.Token, accounts.AppCodeAt(secret, time.Now().Add(-30*time.Second)), accounts.Client{})
		wantKind(t, err, accounts.Unauthenticated)

		// New recovery codes end the old ones.
		fresh, err := f.svc.MakeRecoveryCodes(ctx, owner, accounts.Client{})
		if err != nil || len(fresh) != 10 {
			t.Fatalf("new codes = %v, %v", fresh, err)
		}
		fourth, _ := linkFor(t, f, "shawn@example.com")
		_, err = f.svc.FinishWithRecoveryCode(ctx, fourth.Step.Token, codes[1], accounts.Client{})
		wantKind(t, err, accounts.Invalid)
		if _, err := f.svc.FinishWithRecoveryCode(ctx, fourth.Step.Token, fresh[1], accounts.Client{}); err != nil {
			t.Fatal(err)
		}

		// Removing the last turns it off, with the codes.
		steps, _ := f.st.ListSecondSteps(ctx, owner.ID)
		if err := f.svc.DeleteSecondStep(ctx, owner, steps[0].ID, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if in, err := linkFor(t, f, "shawn@example.com"); err != nil || in.Step != nil {
			t.Fatalf("after removing it: %+v, %v", in, err)
		}
		if left, _ := f.st.ListUnusedRecoveryCodes(ctx, owner.ID); len(left) != 0 {
			t.Errorf("%d recovery codes left", len(left))
		}
	})
}

func TestSecondStepTriesPerPerson(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		addApp(t, f, owner, "Phone")
		f.svc.StepTries(1, 3)
		var err error
		for range 4 {
			in, lerr := linkFor(t, f, "shawn@example.com")
			if lerr != nil {
				t.Fatal(lerr)
			}
			_, err = f.svc.FinishWithAppCode(ctx, in.Step.Token, "999999", accounts.Client{})
		}
		wantKind(t, err, apperr.TooMany)
	})
}

func TestSecondStepUnreadableKey(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		_, codes := addApp(t, f, owner, "Phone")
		// The database moved to a server without its key.
		moved, err := accounts.New(f.st, f.mail, quietLog(), accounts.Config{
			BaseURL: "http://localhost:8080", Origin: "http://localhost:8080", RPID: "localhost", Secrets: keyfile.At(t.TempDir()),
		})
		if err != nil {
			t.Fatal(err)
		}
		f.svc = moved
		in, _ := linkFor(t, f, "shawn@example.com")
		_, err = moved.FinishWithAppCode(ctx, in.Step.Token, "123456", accounts.Client{})
		if accounts.KindOf(err) != accounts.Invalid || !strings.Contains(err.Error(), "recovery code") {
			t.Fatalf("got %v", err)
		}
		if _, err := moved.FinishWithRecoveryCode(ctx, in.Step.Token, codes[2], accounts.Client{}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestSecondStepRequired(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		dana := f.member(t, owner, "dana@example.com", "Dana")

		_, err := f.svc.SetSecondStepRule(ctx, dana.ID, accounts.SecondStepRule{Who: accounts.RequireEveryone, Days: 14}, accounts.Client{})
		wantKind(t, err, accounts.Forbidden)
		_, err = f.svc.SetSecondStepRule(ctx, owner.ID, accounts.SecondStepRule{Who: accounts.RequireEveryone, Days: 0}, accounts.Client{})
		wantKind(t, err, accounts.Invalid)

		const dueSubject = "Set up a second step"
		if _, err := f.svc.SetSecondStepRule(ctx, owner.ID, accounts.SecondStepRule{Who: accounts.RequireAdmins, Days: 14}, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		// The admin is told (in the background).
		waitFor(t, func() bool { return f.mail.countTo("", dueSubject) == 1 })
		if text := f.mail.sentTo("shawn@example.com", dueSubject); !strings.Contains(text, "Settings, Security") {
			t.Errorf("email = %q", text)
		}
		// Every admin hears of the change itself.
		if text := f.mail.sentTo("shawn@example.com", "Who must use a second step for Mila changed"); !strings.Contains(text, "from nobody to admins, 14 days") {
			t.Errorf("admins' email = %q", text)
		}

		// Dana isn't asked; the admin is reminded, and signs in.
		if in, err := linkFor(t, f, "dana@example.com"); err != nil || in.Step != nil || in.Due != nil {
			t.Fatalf("Dana: %+v, %v", in, err)
		}
		in, err := linkFor(t, f, "shawn@example.com")
		if err != nil || in.Step != nil || in.Due == nil || time.Until(*in.Due) < 13*24*time.Hour {
			t.Fatalf("owner: %+v, %v", in, err)
		}

		// Widening the rule tells Dana, and not the admin again.
		if _, err := f.svc.SetSecondStepRule(ctx, owner.ID, accounts.SecondStepRule{Who: accounts.RequireEveryone, Days: 14}, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		waitFor(t, func() bool { return f.mail.countTo("", dueSubject) == 2 })
		if f.mail.countTo("dana@example.com", dueSubject) != 1 {
			t.Errorf("Dana wasn't told")
		}
		people, err := f.svc.SecondStepPeople(ctx, owner.ID)
		if err != nil || len(people) != 2 || people[0].DueAt == nil || !people[0].Required {
			t.Fatalf("people = %+v, %v", people, err)
		}

		// Past the days, the link alone stops working.
		if err := f.st.RestartSecondStepDue(ctx, sqlitedb.RestartSecondStepDueParams{UserID: dana.ID, Since: store.Now().Add(-15 * 24 * time.Hour)}); err != nil {
			t.Fatal(err)
		}
		_, err = linkFor(t, f, "dana@example.com")
		wantKind(t, err, accounts.Forbidden)
		st, _ := f.svc.SecondStepStatus(ctx, dana)
		if !st.PastDue || !st.Required {
			t.Errorf("Dana's status = %+v", st)
		}
		err = f.svc.RemindSecondStep(ctx, owner.ID, dana.ID)
		wantKind(t, err, accounts.Conflict)

		// The way back: a reset from the server's command line gives the days again.
		if _, _, err := f.svc.ResetSecondStepByEmail(ctx, "Dana@Example.com", false); err != nil {
			t.Fatal(err)
		}
		if in, err := linkFor(t, f, "dana@example.com"); err != nil || in.Due == nil {
			t.Fatalf("after the reset: %+v, %v", in, err)
		}
		if got := kinds(t, f, dana.ID); !contains(got, "second_step_reset/command") {
			t.Errorf("Dana's log = %v", got)
		}

		// With an app, Dana can't remove her only one while it's required.
		addApp(t, f, dana, "Phone")
		steps, _ := f.st.ListSecondSteps(ctx, dana.ID)
		err = f.svc.DeleteSecondStep(ctx, dana, steps[0].ID, accounts.Client{})
		wantKind(t, err, accounts.Conflict)

		// An admin's reset takes it, in both logs.
		if _, err := f.svc.ResetSecondStep(ctx, owner.ID, dana.ID, false, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if got := kinds(t, f, dana.ID); got[0] != "second_step_reset/admin" || got[1] != "authenticator_removed/admin" {
			t.Errorf("Dana's log = %v", got)
		}
		if got := kinds(t, f, owner.ID); got[0] != "reset_second_step_of/admin" {
			t.Errorf("owner's log = %v", got)
		}
		if in, err := linkFor(t, f, "dana@example.com"); err != nil || in.Step != nil {
			t.Fatalf("after the admin's reset: %+v, %v", in, err)
		}
		if err := f.svc.RemindSecondStep(ctx, owner.ID, dana.ID); err != nil {
			t.Fatal(err)
		}
		err = f.svc.RemindSecondStep(ctx, owner.ID, dana.ID)
		wantKind(t, err, accounts.Conflict)

		// Turning it off lets the link alone work again.
		if _, err := f.svc.SetSecondStepRule(ctx, owner.ID, accounts.SecondStepRule{Who: accounts.RequireNobody, Days: 14}, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if in, err := linkFor(t, f, "shawn@example.com"); err != nil || in.Step != nil || in.Due != nil {
			t.Fatalf("turned off: %+v, %v", in, err)
		}
	})
}

func TestSignOutEverywhereTakesTheSecondStep(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		dana := f.member(t, owner, "dana@example.com", "Dana")
		addApp(t, f, dana, "Not Dana's")
		in, _ := linkFor(t, f, "dana@example.com")
		if _, err := f.svc.SignOutEverywhere(ctx, owner.ID, dana.ID, "", accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.PendingSecondStep(ctx, in.Step.Token); accounts.KindOf(err) != accounts.Unauthenticated {
			t.Errorf("the stage outlived the sign-out: %v", err)
		}
		if in, err := linkFor(t, f, "dana@example.com"); err != nil || in.Step != nil {
			t.Fatalf("after: %+v, %v", in, err)
		}
		if !strings.Contains(f.mail.sentTo("dana@example.com", "signed out"), "second step") {
			t.Error("the email doesn't say the second step went")
		}
		if err := f.svc.DeleteAccount(ctx, dana.ID, "dana@example.com"); err != nil {
			t.Fatal(err)
		}
	})
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for range 200 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out")
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (o *outbox) last() mail.Message {
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.sent) == 0 {
		return mail.Message{}
	}
	return o.sent[len(o.sent)-1]
}

// sentTo is the text of the newest email to an address whose subject has
// the words.
func (o *outbox) sentTo(to, subject string) string {
	o.mu.Lock()
	defer o.mu.Unlock()
	for i := len(o.sent) - 1; i >= 0; i-- {
		if m := o.sent[i]; m.To == to && strings.Contains(m.Subject, subject) {
			return m.Text
		}
	}
	return ""
}

// countTo is how many emails went to an address ("" for any) whose subject
// has the words.
func (o *outbox) countTo(to, subject string) int {
	o.mu.Lock()
	defer o.mu.Unlock()
	n := 0
	for _, m := range o.sent {
		if (to == "" || m.To == to) && strings.Contains(m.Subject, subject) {
			n++
		}
	}
	return n
}

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// A security key counts as a second step, and a passkey stands for one where
// it is required; neither can be the only one removed then.
func TestSecondStepKeysAndPasskeys(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		now := store.Now()
		if err := f.st.CreateSecondStep(ctx, sqlitedb.CreateSecondStepParams{
			ID: uuid.NewString(), UserID: owner.ID, Kind: accounts.StepKey, Name: "YubiKey", CredentialID: []byte("key-1"), Credential: "{}", Now: now,
		}); err != nil {
			t.Fatal(err)
		}
		in, err := linkFor(t, f, "shawn@example.com")
		if err != nil || in.Step == nil || strings.Join(in.Step.Methods, ",") != "key" {
			t.Fatalf("with a key: %+v, %v", in, err)
		}
		steps, _ := f.st.ListSecondSteps(ctx, owner.ID)
		if err := f.svc.DeleteSecondStep(ctx, owner, steps[0].ID, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if got := kinds(t, f, owner.ID); got[0] != "security_key_removed/" {
			t.Errorf("log = %v", got)
		}

		// Only a passkey: the link alone works, until a second step is required.
		passkey := uuid.NewString()
		if _, err := d.ExecContext(ctx, rebind(d, "INSERT INTO passkeys (id, user_id, credential_id, credential, name, created_at) VALUES (?, ?, ?, ?, ?, ?)"),
			passkey, owner.ID, []byte("pk-1"), "{}", "Laptop", now); err != nil {
			t.Fatal(err)
		}
		if in, err := linkFor(t, f, "shawn@example.com"); err != nil || in.Step != nil {
			t.Fatalf("a passkey alone: %+v, %v", in, err)
		}
		if _, err := f.svc.SetSecondStepRule(ctx, owner.ID, accounts.SecondStepRule{Who: accounts.RequireAdmins, Days: 3}, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if in, err := linkFor(t, f, "shawn@example.com"); err != nil || in.Step == nil || strings.Join(in.Step.Methods, ",") != "passkey" {
			t.Fatalf("required, with a passkey: %+v, %v", in, err)
		}
		err = f.svc.DeletePasskey(ctx, owner.ID, passkey, accounts.Client{})
		wantKind(t, err, accounts.Conflict)
	})
}

// A security key is asked of a key: cross-platform, with the security-key
// hint, kept off the key and with no PIN, so the browser offers the key
// rather than saving a passkey on this device or a password manager. At
// sign-in the key's way lists only keys, with the same hint, and the
// passkey's only passkeys, with none.
func TestSecurityKeyOptions(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User

		c, err := f.svc.BeginKeyRegistration(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		creation, ok := c.Options.(*protocol.CredentialCreation)
		if !ok {
			t.Fatalf("options = %T", c.Options)
		}
		sel := creation.Response.AuthenticatorSelection
		if sel.AuthenticatorAttachment != protocol.CrossPlatform ||
			sel.ResidentKey != protocol.ResidentKeyRequirementDiscouraged ||
			sel.UserVerification != protocol.VerificationDiscouraged {
			t.Errorf("authenticator selection = %+v", sel)
		}
		if h := creation.Response.Hints; len(h) != 1 || h[0] != protocol.PublicKeyCredentialHintSecurityKey {
			t.Errorf("hints = %v", h)
		}
		// What the browser gets, as JSON.
		raw, err := json.Marshal(c.Options)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`"hints":["security-key"]`, `"authenticatorAttachment":"cross-platform"`, `"userVerification":"discouraged"`} {
			if !bytes.Contains(raw, []byte(want)) {
				t.Errorf("options lack %s: %s", want, raw)
			}
		}

		// A security key and a passkey, then an email link's second step.
		cred := func(id string) string {
			b, err := json.Marshal(webauthn.Credential{ID: []byte(id)})
			if err != nil {
				t.Fatal(err)
			}
			return string(b)
		}
		now := store.Now()
		if err := f.st.CreateSecondStep(ctx, sqlitedb.CreateSecondStepParams{
			ID: uuid.NewString(), UserID: owner.ID, Kind: accounts.StepKey, Name: "YubiKey", CredentialID: []byte("key-1"), Credential: cred("key-1"), Now: now,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := d.ExecContext(ctx, rebind(d, "INSERT INTO passkeys (id, user_id, credential_id, credential, name, created_at) VALUES (?, ?, ?, ?, ?, ?)"),
			uuid.NewString(), owner.ID, []byte("pk-1"), cred("pk-1"), "Laptop", now); err != nil {
			t.Fatal(err)
		}
		in, err := linkFor(t, f, "shawn@example.com")
		if err != nil || in.Step == nil {
			t.Fatalf("link: %+v, %v", in, err)
		}
		begin := func(kind string) protocol.PublicKeyCredentialRequestOptions {
			t.Helper()
			c, err := f.svc.BeginStepKey(ctx, in.Step.Token, kind)
			if err != nil {
				t.Fatalf("%q: %v", kind, err)
			}
			a, ok := c.Options.(*protocol.CredentialAssertion)
			if !ok {
				t.Fatalf("options = %T", c.Options)
			}
			return a.Response
		}
		allowed := func(o protocol.PublicKeyCredentialRequestOptions) string {
			var ids []string
			for _, c := range o.AllowedCredentials {
				ids = append(ids, string(c.CredentialID))
			}
			return strings.Join(ids, ",")
		}
		key := begin(accounts.StepKey)
		if allowed(key) != "key-1" || key.UserVerification != protocol.VerificationDiscouraged ||
			len(key.Hints) != 1 || key.Hints[0] != protocol.PublicKeyCredentialHintSecurityKey {
			t.Errorf("key: allowed %q, %+v", allowed(key), key)
		}
		pk := begin(accounts.StepPasskey)
		if allowed(pk) != "pk-1" || pk.UserVerification != protocol.VerificationPreferred || len(pk.Hints) != 0 {
			t.Errorf("passkey: allowed %q, %+v", allowed(pk), pk)
		}
		if either := begin(""); allowed(either) != "pk-1,key-1" || len(either.Hints) != 0 {
			t.Errorf("either: allowed %q, %+v", allowed(either), either)
		}
		_, err = f.svc.BeginStepKey(ctx, in.Step.Token, "app")
		wantKind(t, err, accounts.Invalid)

		// With no passkey, the passkey's way has nothing to ask for.
		if _, err := d.ExecContext(ctx, rebind(d, "DELETE FROM passkeys WHERE user_id = ?"), owner.ID); err != nil {
			t.Fatal(err)
		}
		_, err = f.svc.BeginStepKey(ctx, in.Step.Token, accounts.StepPasskey)
		wantKind(t, err, accounts.Invalid)
	})
}
