package accounts_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/authz"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/oidctest"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// The guards around the second step and the organization's sign-in: who
// the organization's button is for, the way back after a reset, the saved
// client secret, what a try proves, the admins told, where the domain rule
// holds, the codes refused, addresses, recovery codes and invitations.

// orgSignIn signs someone in with the organization, as the provider says.
func orgSignIn(t *testing.T, f *fixture, p *oidctest.Provider, email string) (*accounts.OrgFinish, error) {
	t.Helper()
	p.Set(func(p *oidctest.Provider) { p.Email = email })
	address, browser, err := f.svc.BeginOrgSignIn(context.Background(), "/")
	if err != nil {
		t.Fatal(err)
	}
	state, code := atProvider(t, address)
	return f.svc.FinishOrgSignIn(context.Background(), state, code, browser, "", accounts.Client{})
}

// tryAs runs an admin's try of settings, as whoever the provider says.
func tryAs(t *testing.T, f *fixture, p *oidctest.Provider, adminID, email string, in accounts.OrgSettings) (*accounts.OrgFinish, error) {
	t.Helper()
	p.Set(func(p *oidctest.Provider) { p.Email = email })
	address, browser, err := f.svc.TryOrgSignIn(context.Background(), adminID, in)
	if err != nil {
		return nil, err
	}
	state, code := atProvider(t, address)
	return f.svc.FinishOrgSignIn(context.Background(), state, code, browser, adminID, accounts.Client{})
}

func wantMessage(t *testing.T, err error, words string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), words) {
		t.Fatalf("got %v, want %q in it", err, words)
	}
}

// Organization sign-in is only for addresses at its domains: anyone else
// (here the owner, with a security key) is refused and keeps the email link
// and its second step. Saving wants a domain.
func TestOrgSignInOnlyAtItsDomains(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f, p := orgFixture(t, d)
		owner := f.setup(t) // shawn@example.com
		f.member(t, owner.User, "dana@acme.test", "Dana")

		_, _, err := f.svc.TryOrgSignIn(ctx, owner.User.ID, orgSettings(p, ""))
		wantMessage(t, err, "Enter your organization's domain")
		_, err = f.svc.SaveOrgSignIn(ctx, owner.User.ID, "", orgSettings(p, " , "), accounts.Client{})
		wantKind(t, err, accounts.Invalid)

		// A try of someone outside the domains says they won't sign in this way.
		done, err := tryAs(t, f, p, owner.User.ID, "shawn@example.com", orgSettings(p, "acme.test"))
		if err != nil || done.Trial == nil || done.Trial.MustUse || done.Trial.Person != "Shawn" {
			t.Fatalf("try = %+v, %v", done, err)
		}
		turnOn(t, f, p, *owner, orgSettings(p, "acme.test"))

		if err := f.st.CreateSecondStep(ctx, sqlitedb.CreateSecondStepParams{
			ID: uuid.NewString(), UserID: owner.User.ID, Kind: accounts.StepKey, Name: "YubiKey", CredentialID: []byte("key-1"), Credential: "{}", Now: store.Now(),
		}); err != nil {
			t.Fatal(err)
		}
		done, err = orgSignIn(t, f, p, "shawn@example.com")
		wantCode(t, err, "outside_organization")
		wantMessage(t, err, "This button is for addresses at acme.test. Sign in with the email link instead.")
		if done != nil {
			t.Fatalf("a session for someone outside the domains: %+v", done)
		}
		if in, err := linkFor(t, f, "shawn@example.com"); err != nil || in.Step == nil {
			t.Fatalf("the email link should still ask for the key: %+v, %v", in, err)
		}
		if done, err := orgSignIn(t, f, p, "dana@acme.test"); err != nil || done.SignedIn == nil {
			t.Fatalf("Dana = %+v, %v", done, err)
		}
	})
}

// Google Workspace's provider signs in any Google account: its hd claim
// must be one of the domains.
func TestOrgSignInGoogleHostedDomain(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		f, p := orgFixture(t, d)
		owner := f.setup(t)
		f.member(t, owner.User, "dana@acme.test", "Dana")
		in := orgSettings(p, "acme.test")
		in.Provider = "google"

		_, err := tryAs(t, f, p, owner.User.ID, "dana@acme.test", in)
		wantMessage(t, err, "its hd claim")
		p.Set(func(p *oidctest.Provider) { p.Extra = map[string]any{"hd": "acme.test"} })
		turnOn(t, f, p, *owner, in)
		if done, err := orgSignIn(t, f, p, "dana@acme.test"); err != nil || done.SignedIn == nil {
			t.Fatalf("with hd = %+v, %v", done, err)
		}
		p.Set(func(p *oidctest.Provider) { p.Extra = map[string]any{"hd": "gmail.example"} })
		_, err = orgSignIn(t, f, p, "dana@acme.test")
		wantKind(t, err, accounts.Forbidden)
		wantMessage(t, err, "isn't one of your organization's Google Workspace accounts")
	})
}

// The saved client secret goes only with the issuer and client ID it was
// saved with, for a try and for saving.
func TestOrgSavedSecretStaysWithItsConnection(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f, p := orgFixture(t, d)
		owner := f.setup(t)
		turnOn(t, f, p, *owner, orgSettings(p, "acme.test"))
		kept := orgSettings(p, "acme.test")
		kept.Secret = ""

		otherClient := kept
		otherClient.ClientID = "another-client"
		otherIssuer := kept
		otherIssuer.Issuer = p.Issuer + "/elsewhere"
		for _, in := range []accounts.OrgSettings{otherClient, otherIssuer} {
			_, _, err := f.svc.TryOrgSignIn(ctx, owner.User.ID, in)
			wantMessage(t, err, "Enter the client secret again")
			_, err = f.svc.SaveOrgSignIn(ctx, owner.User.ID, "", in, accounts.Client{})
			wantMessage(t, err, "Enter the client secret again")
		}
		if _, _, err := f.svc.TryOrgSignIn(ctx, owner.User.ID, kept); err != nil {
			t.Fatalf("the same connection keeps it: %v", err)
		}
	})
}

// A try proves the kind of provider and the domains as well as the
// connection: changing either needs a new one; the domains' order doesn't.
func TestOrgTryProvesProviderAndDomains(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f, p := orgFixture(t, d)
		owner := f.setup(t)
		turnOn(t, f, p, *owner, orgSettings(p, "beta.test, acme.test"))

		other := orgSettings(p, "beta.test, acme.test")
		other.Provider = "authentik"
		_, err := f.svc.SaveOrgSignIn(ctx, owner.User.ID, "", other, accounts.Client{})
		wantCode(t, err, "try_first")
		_, err = f.svc.SaveOrgSignIn(ctx, owner.User.ID, "", orgSettings(p, "acme.test, beta.test, gamma.test"), accounts.Client{})
		wantCode(t, err, "try_first")
		if _, err := f.svc.SaveOrgSignIn(ctx, owner.User.ID, "", orgSettings(p, "acme.test, beta.test"), accounts.Client{}); err != nil {
			t.Fatalf("the same domains in another order: %v", err)
		}
	})
}

// Every admin hears when the organization's sign-in is turned on, changed
// or turned off, and when the second step rule changes.
func TestSignInChangesTellEveryAdmin(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f, p := orgFixture(t, d)
		owner := f.setup(t)
		f.member(t, owner.User, "ada@example.com", "Ada")
		if _, err := f.svc.MakeAdmin(ctx, "ada@example.com"); err != nil {
			t.Fatal(err)
		}
		told := func(subject string) int { return f.mail.countTo("ada@example.com", subject) }

		turnOn(t, f, p, *owner, orgSettings(p, "acme.test"))
		if told("was turned on") != 1 || !strings.Contains(f.mail.sentTo("ada@example.com", "was turned on"), "Shawn, an admin of Mila, turned on") {
			t.Fatalf("on: %q", f.mail.sentTo("ada@example.com", "was turned on"))
		}
		// The button's words alone tell nobody.
		in := orgSettings(p, "acme.test")
		in.Button, in.Secret = "Sign in with Acme SSO", ""
		if _, err := f.svc.SaveOrgSignIn(ctx, owner.User.ID, "", in, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if told("was changed") != 0 {
			t.Fatal("told of the button's words")
		}
		turnOn(t, f, p, *owner, orgSettings(p, "acme.test, beta.test"))
		if !strings.Contains(f.mail.sentTo("ada@example.com", "was changed"), "for addresses at acme.test or beta.test") {
			t.Fatalf("changed: %q", f.mail.sentTo("ada@example.com", "was changed"))
		}
		if _, err := f.svc.TurnOffOrgSignIn(ctx, "", accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(f.mail.sentTo("ada@example.com", "was turned off"), "Someone at the server Mila runs on turned off") {
			t.Fatalf("off: %q", f.mail.sentTo("ada@example.com", "was turned off"))
		}
		if _, err := f.svc.SetSecondStepRule(ctx, owner.User.ID, accounts.SecondStepRule{Who: accounts.RequireAdmins, Days: 7}, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(f.mail.sentTo("ada@example.com", "Who must use a second step"), "from nobody to admins, 7 days") {
			t.Fatal("not told of the rule")
		}
	})
}

// While the organization's sign-in is on, its domains hold everywhere: the
// sessions from before end when it is turned on or its domains change
// (but the saving admin's), API tokens keep working, an address can't move
// into or out of the domains, and its sessions last 7 days from signing in.
func TestOrgDomainHoldsEverywhere(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f, p := orgFixture(t, d)
		owner := f.setup(t) // shawn@example.com
		ws, _ := f.svc.CreateWorkspace(ctx, owner.User.ID, "Team")
		dana, _, err := f.svc.AcceptInvite(ctx, f.invite(t, owner.User, ws.ID, "dana@acme.test", authz.Member), nil, "Dana", accounts.Client{})
		if err != nil || dana.SessionToken == "" {
			t.Fatalf("Dana = %+v, %v", dana, err)
		}
		eli := f.member(t, owner.User, "eli@elsewhere.test", "Eli")
		_, secret, err := f.svc.CreateToken(ctx, dana.User.ID, accounts.TokenInput{Name: "Agent", CanWrite: true}, accounts.Client{})
		if err != nil {
			t.Fatal(err)
		}
		// Asked for before it is on, confirmed after.
		if err := f.svc.RequestEmailChange(ctx, eli.ID, "", "eli@acme.test"); err != nil {
			t.Fatal(err)
		}
		moving := f.mail.lastToken(t)

		turnOn(t, f, p, *owner, orgSettings(p, "acme.test"))
		_, err = f.svc.Authenticate(ctx, dana.SessionToken, "")
		wantKind(t, err, accounts.Unauthenticated)
		if got := kinds(t, f, dana.User.ID); got[0] != "session_revoked/organization" {
			t.Errorf("Dana's log = %v", got)
		}
		if _, err := f.svc.AuthenticateToken(ctx, secret); err != nil {
			t.Fatalf("Dana's API token: %v", err)
		}

		// No address moves into or out of the domains.
		wantCode(t, f.svc.RequestEmailChange(ctx, eli.ID, "", "eli@acme.test"), "use_organization")
		wantCode(t, f.svc.RequestEmailChange(ctx, dana.User.ID, "", "dana@elsewhere.test"), "use_organization")
		_, err = f.svc.ConfirmEmailChange(ctx, moving, accounts.Client{})
		wantCode(t, err, "use_organization")
		if err := f.svc.RequestEmailChange(ctx, dana.User.ID, "", "dana.d@acme.test"); err != nil {
			t.Fatalf("within the domain: %v", err)
		}

		// Adding the admin's own domain ends their other sessions, not the
		// one saving.
		other := f.signIn(t, "shawn@example.com", accounts.Client{UserAgent: "phone"})
		mine, err := f.svc.Authenticate(ctx, owner.SessionToken, "")
		if err != nil {
			t.Fatal(err)
		}
		both := orgSettings(p, "acme.test, example.com")
		if done, err := tryAs(t, f, p, owner.User.ID, "shawn@example.com", both); err != nil || done.Trial == nil {
			t.Fatalf("try = %+v, %v", done, err)
		}
		if _, err := f.svc.SaveOrgSignIn(ctx, owner.User.ID, mine.Session.ID, both, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.Authenticate(ctx, owner.SessionToken, ""); err != nil {
			t.Fatalf("the saving session ended: %v", err)
		}
		_, err = f.svc.Authenticate(ctx, other.SessionToken, "")
		wantKind(t, err, accounts.Unauthenticated)

		// A session from the organization lasts 7 days from signing in,
		// however it is used.
		done, err := orgSignIn(t, f, p, "dana@acme.test")
		if err != nil {
			t.Fatal(err)
		}
		auth, err := f.svc.Authenticate(ctx, done.SignedIn.SessionToken, "")
		if err != nil || auth.Session.ExpiresAt.After(auth.Session.CreatedAt.Add(accounts.OrgSessionMaxAge+time.Second)) {
			t.Fatalf("session = %+v, %v", auth, err)
		}
		set := func(created, expires time.Time) {
			t.Helper()
			if _, err := d.ExecContext(ctx, rebind(d, "UPDATE sessions SET created_at = ?, last_seen_at = ?, expires_at = ? WHERE id = ?"),
				created.UTC(), created.UTC(), expires.UTC(), auth.Session.ID); err != nil {
				t.Fatal(err)
			}
		}
		set(time.Now().Add(-6*24*time.Hour), time.Now().Add(24*time.Hour))
		if auth, err := f.svc.Authenticate(ctx, done.SignedIn.SessionToken, "1.2.3.4"); err != nil || auth.Session.ExpiresAt.After(auth.Session.CreatedAt.Add(accounts.OrgSessionMaxAge+time.Second)) {
			t.Fatalf("after 6 days = %+v, %v", auth, err)
		}
		set(time.Now().Add(-8*24*time.Hour), time.Now().Add(20*24*time.Hour))
		_, err = f.svc.Authenticate(ctx, done.SignedIn.SessionToken, "")
		wantKind(t, err, accounts.Unauthenticated)
	})
}

// An invitation accepted by an address at the organization's domains makes
// the account and points to the button instead of signing in.
func TestInviteAtOrgDomainSendsToTheButton(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f, p := orgFixture(t, d)
		owner := f.setup(t)
		turnOn(t, f, p, *owner, orgSettings(p, "acme.test"))
		ws, _ := f.svc.CreateWorkspace(ctx, owner.User.ID, "Team")

		in, wsID, err := f.svc.AcceptInvite(ctx, f.invite(t, owner.User, ws.ID, "wren@acme.test", authz.Member), nil, "Wren", accounts.Client{})
		if err != nil || in.SessionToken != "" || in.OrgButton != "Sign in with Acme" || in.User.Email != "wren@acme.test" || wsID != ws.ID {
			t.Fatalf("accept = %+v, %q, %v", in, wsID, err)
		}
		if done, err := orgSignIn(t, f, p, "wren@acme.test"); err != nil || done.SignedIn.User.ID != in.User.ID {
			t.Fatalf("Wren with the button = %+v, %v", done, err)
		}
		in, _, err = f.svc.AcceptInvite(ctx, f.invite(t, owner.User, ws.ID, "zoe@elsewhere.test", authz.Member), nil, "Zoe", accounts.Client{})
		if err != nil || in.SessionToken == "" || in.OrgButton != "" {
			t.Fatalf("Zoe = %+v, %v", in, err)
		}
	})
}

// Addresses are lowercased in ASCII only: the Kelvin sign is not a k, so
// "Kim" with one is nobody here, and an organization's address with one is
// refused.
func TestEmailsLowercaseASCIIOnly(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f, p := orgFixture(t, d)
		owner := f.setup(t)
		f.member(t, owner.User, "kim@example.com", "Kim")
		f.member(t, owner.User, "kim@acme.test", "Kim at Acme")
		if err := f.svc.RequestMagicLink(ctx, "Kim@example.com"); err != nil {
			t.Fatal(err)
		}
		if n := f.mail.countTo("kim@example.com", "Sign in to Mila"); n != 0 {
			t.Fatalf("a link for the Kelvin sign went to Kim (%d)", n)
		}
		turnOn(t, f, p, *owner, orgSettings(p, "acme.test"))
		_, err := orgSignIn(t, f, p, "Kim@acme.test")
		wantKind(t, err, accounts.Forbidden)
		wantMessage(t, err, "plain letters")
	})
}

// newStage opens a sign-in link made at the server, which stops at the
// second step, and returns the stage's token.
func newStage(t *testing.T, f *fixture, email string) string {
	t.Helper()
	ctx := context.Background()
	link, err := f.svc.LoginLink(ctx, email)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(link)
	in, err := f.svc.VerifyMagicLink(ctx, u.Query().Get("token"), accounts.Client{})
	if err != nil || in.Step == nil {
		t.Fatalf("link = %+v, %v", in, err)
	}
	return in.Step.Token
}

// Codes refused at the second step are kept in the database, across
// stages: 30 a day at most, and the person is emailed after 5 in a row.
func TestSecondStepCodesCappedADay(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		f.svc.StepTries(1000, 1000) // the limit in memory, apart
		owner := f.setup(t).User
		_, codes := addApp(t, f, owner, "Phone")
		const warned = "Someone is trying codes"
		wrong := "abcd-efgh-jkmn"

		tryWrong := func(token string, n int) {
			t.Helper()
			for range n {
				_, err := f.svc.FinishWithRecoveryCode(ctx, token, wrong, accounts.Client{})
				wantKind(t, err, accounts.Invalid)
			}
		}
		tryWrong(newStage(t, f, owner.Email), 4)
		if f.mail.countTo(owner.Email, warned) != 0 {
			t.Fatal("warned after 4")
		}
		tryWrong(newStage(t, f, owner.Email), 1) // 5 in a row, across stages
		if text := f.mail.sentTo(owner.Email, warned); !strings.Contains(text, "Someone who has your email link is trying codes") {
			t.Fatalf("warning = %q", text)
		}
		// One that works starts the count in a row again, not the day's.
		if _, err := f.svc.FinishWithRecoveryCode(ctx, newStage(t, f, owner.Email), codes[0], accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		for range 5 {
			tryWrong(newStage(t, f, owner.Email), 5)
		}
		if f.mail.countTo(owner.Email, warned) != 2 {
			t.Fatalf("warned %d times", f.mail.countTo(owner.Email, warned))
		}
		// 30 refused today: even a right code waits.
		_, err := f.svc.FinishWithRecoveryCode(ctx, newStage(t, f, owner.Email), codes[1], accounts.Client{})
		if accounts.KindOf(err) != apperr.TooMany || !strings.Contains(err.Error(), "today") {
			t.Fatalf("after 30 = %v", err)
		}
		// A day on, it works.
		if _, err := d.ExecContext(ctx, rebind(d, "UPDATE second_step_failures SET since = ? WHERE user_id = ?"), time.Now().Add(-25*time.Hour).UTC(), owner.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.FinishWithRecoveryCode(ctx, newStage(t, f, owner.Email), codes[1], accounts.Client{}); err != nil {
			t.Fatalf("a day later = %v", err)
		}
	})
}

// A recovery code is spent in the same transaction that takes the stage, so
// two requests racing on one stage, both past counting their try, spend one
// code between them.
func TestRecoveryCodesRacingOnOneStage(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		f.svc.StepTries(1000, 1000)
		owner := f.setup(t).User
		_, codes := addApp(t, f, owner, "Phone")
		token := newStage(t, f, owner.Email)

		const n = 2
		var tried, wg sync.WaitGroup
		tried.Add(n)
		f.svc.StepTried(func() {
			tried.Done()
			tried.Wait() // until both are past counting
		})
		errs := make([]error, n)
		for i := range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = f.svc.FinishWithRecoveryCode(ctx, token, codes[i], accounts.Client{})
			}()
		}
		wg.Wait()
		signedIn := 0
		for _, err := range errs {
			if err == nil {
				signedIn++
			}
		}
		left, err := f.st.ListUnusedRecoveryCodes(ctx, owner.ID)
		if err != nil {
			t.Fatal(err)
		}
		if signedIn != 1 || len(left) != len(codes)-1 {
			t.Fatalf("signed in %d times, %d codes left of %d (%v)", signedIn, len(left), len(codes), errs)
		}
	})
}

// A reset (the admin's or the server's) is a way back in even when a
// passkey stands for the second step: until a new second step or a passkey
// added after it, an email link signs in without one, with the days begun
// again. --remove-passkeys takes them too.
func TestResetIsAWayBackPastPasskeys(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		addPasskey := func(name string, at time.Time) {
			t.Helper()
			if _, err := d.ExecContext(ctx, rebind(d, "INSERT INTO passkeys (id, user_id, credential_id, credential, name, created_at) VALUES (?, ?, ?, ?, ?, ?)"),
				uuid.NewString(), owner.ID, []byte(name), "{}", name, at.UTC()); err != nil {
				t.Fatal(err)
			}
		}
		addPasskey("Lost phone", time.Now().Add(-time.Hour))
		if _, err := f.svc.SetSecondStepRule(ctx, owner.ID, accounts.SecondStepRule{Who: accounts.RequireAdmins, Days: 3}, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if in, err := linkFor(t, f, owner.Email); err != nil || in.Step == nil {
			t.Fatalf("before = %+v, %v", in, err)
		}

		_, keys, err := f.svc.ResetSecondStepByEmail(ctx, owner.Email, false)
		if err != nil || keys != 1 {
			t.Fatalf("reset = %d, %v", keys, err)
		}
		in, err := linkFor(t, f, owner.Email)
		if err != nil || in.Step != nil || in.Due == nil || time.Until(*in.Due) < 2*24*time.Hour {
			t.Fatalf("after the reset = %+v, %v", in, err)
		}
		if text := f.mail.sentTo(owner.Email, "was reset"); !strings.Contains(text, "For the next 3 days, or until you set up a new second step or add a passkey, an email link signs you in without one. Your passkeys still sign you in on their own.") {
			t.Fatalf("email = %q", text)
		}
		if st, err := f.svc.SecondStepStatus(ctx, owner); err != nil || st.DueAt == nil {
			t.Fatalf("status = %+v, %v", st, err)
		}

		// A passkey added since counts again.
		addPasskey("New phone", time.Now().Add(time.Minute))
		if in, err := linkFor(t, f, owner.Email); err != nil || in.Step == nil || strings.Join(in.Step.Methods, ",") != "passkey" {
			t.Fatalf("with a new passkey = %+v, %v", in, err)
		}

		// From the server, with the passkeys.
		_, keys, err = f.svc.ResetSecondStepByEmail(ctx, owner.Email, true)
		if err != nil || keys != 2 {
			t.Fatalf("reset with passkeys = %d, %v", keys, err)
		}
		if left, _ := f.svc.Passkeys(ctx, owner.ID); len(left) != 0 {
			t.Fatalf("passkeys left = %d", len(left))
		}
		if got := kinds(t, f, owner.ID); !contains(got, "passkey_removed/command") || got[0] != "second_step_reset/command" {
			t.Errorf("log = %v", got)
		}
		if text := f.mail.sentTo(owner.Email, "was reset"); !strings.Contains(text, "Your passkeys were removed too") {
			t.Fatalf("email = %q", text)
		}

		// An app set up ends what the reset left; the admin's reset starts it
		// again.
		addPasskey("Old laptop", time.Now().Add(-time.Hour))
		addApp(t, f, owner, "Phone")
		if in, err := linkFor(t, f, owner.Email); err != nil || in.Step == nil {
			t.Fatalf("with an app = %+v, %v", in, err)
		}
		if _, err := f.svc.ResetSecondStep(ctx, owner.ID, owner.ID, false, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if in, err := linkFor(t, f, owner.Email); err != nil || in.Step != nil || in.Due == nil {
			t.Fatalf("after the admin's reset = %+v, %v", in, err)
		}
	})
}

// A reset stays open only for its days: the days to set one up where this
// Mila requires a second step of the person, otherwise 14. After that it is
// as if there had been none: the passkey from before is asked for again at
// the email link, and the link no longer lets them set one up, so someone
// reading their mailbox later can't add their own.
func TestAResetEndsAfterItsDays(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		exec := func(q string, args ...any) {
			t.Helper()
			if _, err := d.ExecContext(ctx, rebind(d, q), args...); err != nil {
				t.Fatal(err)
			}
		}
		exec("INSERT INTO passkeys (id, user_id, credential_id, credential, name, created_at) VALUES (?, ?, ?, ?, ?, ?)",
			uuid.NewString(), owner.ID, []byte("lost"), "{}", "Lost phone", time.Now().Add(-30*24*time.Hour).UTC())
		// resetAgo moves the reset back, with the end it was given.
		resetAgo := func(days float64) {
			t.Helper()
			var at, ends time.Time
			if err := d.QueryRowContext(ctx, rebind(d, "SELECT reset_at, ends_at FROM second_step_resets WHERE user_id = ?"), owner.ID).Scan(&at, &ends); err != nil {
				t.Fatal(err)
			}
			moved := time.Now().Add(-time.Duration(days * 24 * float64(time.Hour))).UTC()
			exec("UPDATE second_step_resets SET reset_at = ?, ends_at = ? WHERE user_id = ?", moved, moved.Add(ends.Sub(at)), owner.ID)
		}
		open := func(want bool, when string) {
			t.Helper()
			if got, err := f.svc.ResetOpen(ctx, owner.ID); err != nil || got != want {
				t.Fatalf("%s: open = %v, %v; want %v", when, got, err, want)
			}
		}

		// Nobody is required a second step: 14 days.
		if _, _, err := f.svc.ResetSecondStepByEmail(ctx, owner.Email, false); err != nil {
			t.Fatal(err)
		}
		if text := f.mail.sentTo(owner.Email, "was reset"); !strings.Contains(text, "For the next 14 days, or until you set up") {
			t.Fatalf("email = %q", text)
		}
		open(true, "just reset")
		resetAgo(13.9)
		open(true, "after 13.9 days")
		resetAgo(14.1)
		open(false, "after 14.1 days")

		// Admins are, with 3 days to set one up: 3 days.
		if _, err := f.svc.SetSecondStepRule(ctx, owner.ID, accounts.SecondStepRule{Who: accounts.RequireAdmins, Days: 3}, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.ResetSecondStep(ctx, owner.ID, owner.ID, false, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if text := f.mail.sentTo(owner.Email, "was reset"); !strings.Contains(text, "For the next 3 days, or until you set up") {
			t.Fatalf("email = %q", text)
		}
		resetAgo(2.9)
		open(true, "after 2.9 days")
		if in, err := linkFor(t, f, owner.Email); err != nil || in.Step != nil {
			t.Fatalf("an email link while open = %+v, %v", in, err)
		}
		resetAgo(3.1)
		open(false, "after 3.1 days")
		if in, err := linkFor(t, f, owner.Email); err != nil || in.Step == nil || strings.Join(in.Step.Methods, ",") != "passkey" {
			t.Fatalf("an email link once closed = %+v, %v", in, err)
		}
		// The admin's list says the same: the passkey stands for the step.
		people, err := f.svc.SecondStepPeople(ctx, owner.ID)
		if err != nil || len(people) != 1 || people[0].DueAt != nil || people[0].PastDue {
			t.Fatalf("people = %+v, %v", people, err)
		}
	})
}

// A reset's end is fixed when it is made: changing the rule afterward
// neither opens a reset that ended nor makes one longer.
func TestAResetKeepsItsEnd(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		if _, err := d.ExecContext(ctx, rebind(d, "INSERT INTO passkeys (id, user_id, credential_id, credential, name, created_at) VALUES (?, ?, ?, ?, ?, ?)"),
			uuid.NewString(), owner.ID, []byte("lost"), "{}", "Lost phone", time.Now().Add(-30*24*time.Hour).UTC()); err != nil {
			t.Fatal(err)
		}
		rule := func(who string, days int) {
			t.Helper()
			if _, err := f.svc.SetSecondStepRule(ctx, owner.ID, accounts.SecondStepRule{Who: who, Days: days}, accounts.Client{}); err != nil {
				t.Fatal(err)
			}
		}
		resetAgo := func(days int) {
			t.Helper()
			var at, ends time.Time
			if err := d.QueryRowContext(ctx, rebind(d, "SELECT reset_at, ends_at FROM second_step_resets WHERE user_id = ?"), owner.ID).Scan(&at, &ends); err != nil {
				t.Fatal(err)
			}
			moved := time.Now().Add(-time.Duration(days) * 24 * time.Hour).UTC()
			if _, err := d.ExecContext(ctx, rebind(d, "UPDATE second_step_resets SET reset_at = ?, ends_at = ? WHERE user_id = ?"), moved, moved.Add(ends.Sub(at)), owner.ID); err != nil {
				t.Fatal(err)
			}
		}
		open := func(want bool, when string) {
			t.Helper()
			if got, err := f.svc.ResetOpen(ctx, owner.ID); err != nil || got != want {
				t.Fatalf("%s: open = %v, %v; want %v", when, got, err, want)
			}
		}

		// Reset under a rule of 3 days, which ended.
		rule(accounts.RequireAdmins, 3)
		if _, _, err := f.svc.ResetSecondStepByEmail(ctx, owner.Email, false); err != nil {
			t.Fatal(err)
		}
		resetAgo(4)
		open(false, "4 days after a reset of 3")
		rule(accounts.RequireNobody, accounts.DefaultSecondStepDays)
		open(false, "with the rule turned off, which gives 14")
		rule(accounts.RequireEveryone, 30)
		open(false, "with a rule of 30 days")

		// Reset under a rule of 30 days: a rule of 3 doesn't end it early.
		if _, _, err := f.svc.ResetSecondStepByEmail(ctx, owner.Email, false); err != nil {
			t.Fatal(err)
		}
		resetAgo(5)
		open(true, "5 days after a reset of 30")
		rule(accounts.RequireAdmins, 3)
		open(true, "with a rule of 3 days")
		resetAgo(31)
		open(false, "31 days after")
	})
}

// A passkey added after a reset ends it, as a new second step does, so
// removing that passkey doesn't open the reset again.
func TestAPasskeyAddedEndsAReset(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		if _, err := d.ExecContext(ctx, rebind(d, "INSERT INTO passkeys (id, user_id, credential_id, credential, name, created_at) VALUES (?, ?, ?, ?, ?, ?)"),
			uuid.NewString(), owner.ID, []byte("lost"), "{}", "Lost phone", time.Now().Add(-time.Hour).UTC()); err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.svc.ResetSecondStepByEmail(ctx, owner.Email, false); err != nil {
			t.Fatal(err)
		}
		if open, err := f.svc.ResetOpen(ctx, owner.ID); err != nil || !open {
			t.Fatalf("after the reset, open = %v, %v", open, err)
		}

		added := registerPasskey(t, f, owner, "New phone")
		if open, err := f.svc.ResetOpen(ctx, owner.ID); err != nil || open {
			t.Fatalf("with a new passkey, open = %v, %v", open, err)
		}
		if _, err := f.st.GetSecondStepReset(ctx, owner.ID); err == nil {
			t.Fatal("the reset is still recorded after a passkey was added")
		}
		if err := f.svc.DeletePasskey(ctx, owner.ID, added.ID, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if open, err := f.svc.ResetOpen(ctx, owner.ID); err != nil || open {
			t.Fatalf("with the new passkey removed, open = %v, %v", open, err)
		}
	})
}

// registerPasskey adds a passkey the way a browser does, through the
// registration ceremony, as a software authenticator with no attestation.
func registerPasskey(t *testing.T, f *fixture, u store.User, name string) store.Passkey {
	t.Helper()
	ctx := context.Background()
	c, err := f.svc.BeginPasskeyRegistration(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	options, ok := c.Options.(*protocol.CredentialCreation)
	if !ok {
		t.Fatalf("options = %T", c.Options)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := key.PublicKey.ECDH()
	if err != nil {
		t.Fatal(err)
	}
	point := pub.Bytes() // 0x04, X, Y
	credID := []byte(uuid.NewString())[:16]

	// CBOR, by hand: the COSE key (EC2, ES256, P-256, x, y), then the
	// attestation object.
	cose := []byte{0xa5, 0x01, 0x02, 0x03, 0x26, 0x20, 0x01, 0x21}
	cose = append(append(cose, cborBytes(point[1:33])...), 0x22)
	cose = append(cose, cborBytes(point[33:])...)
	rp := sha256.Sum256([]byte(options.Response.RelyingParty.ID))
	auth := append([]byte{}, rp[:]...)
	auth = append(auth, 0x45, 0, 0, 0, 0)    // user present and verified, attested data; count 0
	auth = append(auth, make([]byte, 16)...) // no AAGUID
	auth = append(auth, 0, byte(len(credID)))
	auth = append(append(auth, credID...), cose...)
	att := []byte{0xa3, 0x63, 'f', 'm', 't', 0x64, 'n', 'o', 'n', 'e', 0x67, 'a', 't', 't', 'S', 't', 'm', 't', 0xa0,
		0x68, 'a', 'u', 't', 'h', 'D', 'a', 't', 'a'}
	att = append(att, cborBytes(auth)...)

	client, err := json.Marshal(map[string]string{
		"type":      "webauthn.create",
		"challenge": base64.RawURLEncoding.EncodeToString(options.Response.Challenge),
		"origin":    "http://localhost:8080",
	})
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.RawURLEncoding.EncodeToString
	response, err := json.Marshal(map[string]any{
		"id": b64(credID), "rawId": b64(credID), "type": "public-key",
		"response": map[string]any{"clientDataJSON": b64(client), "attestationObject": b64(att), "transports": []string{"internal"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	k, err := f.svc.FinishPasskeyRegistration(ctx, u, c.ID, response, name, accounts.Client{})
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// cborBytes is a CBOR byte string of b.
func cborBytes(b []byte) []byte {
	switch {
	case len(b) < 24:
		return append([]byte{0x40 | byte(len(b))}, b...)
	case len(b) < 256:
		return append([]byte{0x58, byte(len(b))}, b...)
	}
	return append([]byte{0x59, byte(len(b) >> 8), byte(len(b))}, b...)
}

// The client secret goes only to a token endpoint on the issuer's host or
// over https, and a provider's answer is never repeated in full.
func TestOrgProviderChecks(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f, p := orgFixture(t, d)
		owner := f.setup(t)
		in := orgSettings(p, "acme.test")

		p.Set(func(p *oidctest.Provider) { p.TokenEndpoint = "http://elsewhere.example/token" })
		_, _, err := f.svc.TryOrgSignIn(ctx, owner.User.ID, in)
		wantMessage(t, err, "neither https nor on the issuer's host")
		p.Set(func(p *oidctest.Provider) { p.TokenEndpoint = "https://elsewhere.example/token" })
		if _, _, err := f.svc.TryOrgSignIn(ctx, owner.User.ID, in); err != nil {
			t.Fatalf("an https token endpoint elsewhere: %v", err)
		}

		p.Set(func(p *oidctest.Provider) {
			p.TokenEndpoint, p.DiscoveryFails = "", "<html>internal stack trace: db password hunter2</html>"
		})
		_, _, err = f.svc.TryOrgSignIn(ctx, owner.User.ID, in)
		wantMessage(t, err, "500 Internal Server Error")
		if strings.Contains(err.Error(), "hunter2") {
			t.Fatalf("the provider's answer came back: %v", err)
		}
	})
}

// A desktop app's sign-in made from a sign-in with the organization keeps
// its end: 7 days after the organization's sign-in, not renewed, and it
// ends with the person's other sessions when the domains change.
func TestDesktopSignInKeepsTheOrgEnd(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f, p := orgFixture(t, d)
		owner := f.setup(t)
		f.member(t, owner.User, "dana@acme.test", "Dana")
		turnOn(t, f, p, *owner, orgSettings(p, "acme.test"))
		done, err := orgSignIn(t, f, p, "dana@acme.test")
		if err != nil {
			t.Fatal(err)
		}
		browser, err := f.svc.Authenticate(ctx, done.SignedIn.SessionToken, "")
		if err != nil {
			t.Fatal(err)
		}
		const verifier = "a-secret-only-the-app-holds-0123456789abcdef"
		sum := sha256.Sum256([]byte(verifier))
		challenge := base64.RawURLEncoding.EncodeToString(sum[:])
		desktop := func() string {
			t.Helper()
			code, err := f.svc.CreateDesktopCode(ctx, browser.User.ID, browser.Session, challenge)
			if err != nil {
				t.Fatal(err)
			}
			in, err := f.svc.FinishDesktopSignIn(ctx, code, verifier, accounts.Client{})
			if err != nil {
				t.Fatal(err)
			}
			return in.SessionToken
		}
		app := desktop()
		auth, err := f.svc.Authenticate(ctx, app, "")
		if err != nil || auth.Session.Method != accounts.MethodDesktop || auth.Session.ExpiresAt.After(browser.Session.CreatedAt.Add(accounts.OrgSessionMaxAge+time.Second)) {
			t.Fatalf("app = %+v, %v", auth, err)
		}

		// Other domains end it with her other sessions; the organization's stays.
		turnOn(t, f, p, *owner, orgSettings(p, "acme.test, beta.test"))
		_, err = f.svc.Authenticate(ctx, app, "")
		wantKind(t, err, accounts.Unauthenticated)
		if _, err := f.svc.Authenticate(ctx, done.SignedIn.SessionToken, ""); err != nil {
			t.Fatalf("the organization's session: %v", err)
		}

		// Eight days on, both are over, however used.
		app = desktop()
		eightDaysAgo := time.Now().Add(-8 * 24 * time.Hour).UTC()
		if _, err := d.ExecContext(ctx, rebind(d, "UPDATE sessions SET created_at = ?, last_seen_at = ?, ends_at = ?, expires_at = ? WHERE user_id = ? AND revoked_at IS NULL"),
			eightDaysAgo, eightDaysAgo, eightDaysAgo.Add(accounts.OrgSessionMaxAge), time.Now().Add(20*24*time.Hour).UTC(), browser.User.ID); err != nil {
			t.Fatal(err)
		}
		for _, token := range []string{done.SignedIn.SessionToken, app} {
			_, err = f.svc.Authenticate(ctx, token, "")
			wantKind(t, err, accounts.Unauthenticated)
		}
	})
}

// Sign-ins under way when the organization's sign-in is turned on don't
// finish for an address at its domains: an email link asked for before, or
// a second step begun before, which spends no recovery code.
func TestSignInsUnderWayWhenOrgTurnsOn(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f, p := orgFixture(t, d)
		owner := f.setup(t)
		dana := f.member(t, owner.User, "dana@acme.test", "Dana")
		eli := f.member(t, owner.User, "eli@acme.test", "Eli")
		_, codes := addApp(t, f, eli, "Phone")

		if err := f.svc.RequestMagicLink(ctx, dana.Email); err != nil {
			t.Fatal(err)
		}
		link := f.mail.lastToken(t)
		stage := newStage(t, f, eli.Email)
		turnOn(t, f, p, *owner, orgSettings(p, "acme.test"))

		_, err := f.svc.VerifyMagicLink(ctx, link, accounts.Client{})
		wantCode(t, err, "use_organization")
		_, err = f.svc.FinishWithRecoveryCode(ctx, stage, codes[0], accounts.Client{})
		wantCode(t, err, "use_organization")
		if left, _ := f.st.ListUnusedRecoveryCodes(ctx, eli.ID); len(left) != len(codes) {
			t.Fatalf("a code was spent: %d left", len(left))
		}
	})
}
