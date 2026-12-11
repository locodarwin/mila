package accounts_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/authz"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/keyfile"
	"github.com/locodarwin/mila/server/internal/oidctest"
	"github.com/locodarwin/mila/server/internal/store"
)

func orgFixture(t *testing.T, d *db.DB) (*fixture, *oidctest.Provider) {
	t.Helper()
	// The stand-in provider is on this computer.
	return orgService(t, d, t.TempDir(), true), oidctest.New(t)
}

// orgService is a service on d with its secrets in keys, which may reach a
// provider inside this server's network when allowPrivate is set.
func orgService(t *testing.T, d *db.DB, keys string, allowPrivate bool) *fixture {
	t.Helper()
	st := store.New(d)
	box := &outbox{}
	svc, err := accounts.New(st, box, slog.New(slog.NewTextHandler(io.Discard, nil)), accounts.Config{
		BaseURL: "http://localhost:8080", Origin: "http://localhost:8080", RPID: "localhost",
		Secrets: keyfile.At(keys), OIDCAllowPrivate: allowPrivate,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{svc: svc, st: st, d: d, mail: box}
}

// Unless MILA_OIDC_ALLOW_PRIVATE is on, the provider must be on the public
// internet: an issuer inside this server's network is refused when tried
// or saved, with the setting named, and settings saved with it on stop
// reaching the provider once it is off. With it on, the same provider works.
func TestOrgProviderInsideTheNetwork(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		keys := t.TempDir()
		f := orgService(t, d, keys, false)
		p := oidctest.New(t) // on 127.0.0.1
		owner := f.setup(t)
		in := orgSettings(p, "acme.test")

		_, _, err := f.svc.TryOrgSignIn(ctx, owner.User.ID, in)
		wantKind(t, err, accounts.Invalid)
		wantMessage(t, err, "MILA_OIDC_ALLOW_PRIVATE")
		for _, issuer := range []string{"https://10.0.0.5/realms/acme", "https://192.168.1.20", "https://[::1]:8443",
			"https://keycloak.internal", "https://sso.local/application/o/mila/", "https://169.254.169.254"} {
			in := in
			in.Issuer = issuer
			_, _, err := f.svc.TryOrgSignIn(ctx, owner.User.ID, in)
			wantMessage(t, err, "MILA_OIDC_ALLOW_PRIVATE")
			_, err = f.svc.SaveOrgSignIn(ctx, owner.User.ID, "", in, accounts.Client{})
			wantMessage(t, err, "MILA_OIDC_ALLOW_PRIVATE")
		}

		// With the setting on, it is set up; turned off again, sign-ins
		// can't reach it, though the settings name it.
		allowed := orgService(t, d, keys, true)
		turnOn(t, allowed, p, *owner, in)
		if _, _, err := allowed.svc.BeginOrgSignIn(ctx, "/"); err != nil {
			t.Fatalf("begin with the setting on: %v", err)
		}
		_, _, err = f.svc.BeginOrgSignIn(ctx, "/")
		wantKind(t, err, apperr.Unavailable)
	})
}

func orgSettings(p *oidctest.Provider, domain string) accounts.OrgSettings {
	return accounts.OrgSettings{Provider: "okta", Button: "Sign in with Acme", Issuer: p.Issuer,
		ClientID: p.ClientID, Secret: p.ClientSecret, Domain: domain}
}

// atProvider goes where a sign-in's address leads, as a browser would, and
// comes back with the state and code the provider sent it back with.
func atProvider(t *testing.T, address string) (state, code string) {
	t.Helper()
	if !strings.HasPrefix(address, "http") {
		t.Fatalf("not an address: %q", address)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	back, err := url.Parse(res.Header.Get("Location"))
	if err != nil || res.StatusCode != http.StatusFound {
		t.Fatalf("provider answered %d, %q", res.StatusCode, res.Header.Get("Location"))
	}
	if back.Path != accounts.OrgCallbackPath {
		t.Fatalf("sent back to %q", back)
	}
	return back.Query().Get("state"), back.Query().Get("code")
}

// turnOn tries the settings as the admin and saves them.
func turnOn(t *testing.T, f *fixture, p *oidctest.Provider, admin accounts.SignedIn, in accounts.OrgSettings) {
	t.Helper()
	ctx := context.Background()
	address, browser, err := f.svc.TryOrgSignIn(ctx, admin.User.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	state, code := atProvider(t, address)
	done, err := f.svc.FinishOrgSignIn(ctx, state, code, browser, admin.User.ID, accounts.Client{})
	if err != nil || done.Trial == nil {
		t.Fatalf("try = %+v, %v", done, err)
	}
	if _, err := f.svc.SaveOrgSignIn(ctx, admin.User.ID, "", in, accounts.Client{}); err != nil {
		t.Fatal(err)
	}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var e *apperr.Error
	if !errors.As(err, &e) || e.Code != code {
		t.Fatalf("got %v, want the code %s", err, code)
	}
}

func TestOrgSignIn(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f, p := orgFixture(t, d)
		owner := f.setup(t)
		ws, _ := f.svc.CreateWorkspace(ctx, owner.User.ID, "Team")
		token := f.invite(t, owner.User, ws.ID, "dana@acme.test", authz.Member)
		dana, _, err := f.svc.AcceptInvite(ctx, token, nil, "Dana", accounts.Client{})
		if err != nil {
			t.Fatal(err)
		}

		// Off: no button, and no way to begin.
		if b, err := f.svc.OrgButton(ctx); err != nil || b != "" {
			t.Fatalf("button while off = %q, %v", b, err)
		}
		_, _, err = f.svc.BeginOrgSignIn(ctx, "/")
		wantKind(t, err, accounts.NotFound)

		turnOn(t, f, p, *owner, orgSettings(p, "acme.test"))
		if b, _ := f.svc.OrgButton(ctx); b != "Sign in with Acme" {
			t.Fatalf("button = %q", b)
		}

		// Dana signs in, and goes where she was going.
		p.Set(func(p *oidctest.Provider) { p.Email, p.Name = "Dana@Acme.test", "Dana D" })
		begin := func(next string) (string, string, string) {
			t.Helper()
			address, browser, err := f.svc.BeginOrgSignIn(ctx, next)
			if err != nil {
				t.Fatal(err)
			}
			u, _ := url.Parse(address)
			if u.Query().Get("code_challenge_method") != "S256" || u.Query().Get("nonce") == "" || u.Query().Get("redirect_uri") != "http://localhost:8080/auth/oidc/callback" {
				t.Fatalf("authorization address = %s", address)
			}
			state, code := atProvider(t, address)
			return state, code, browser
		}
		state, code, browser := begin("/desktop?challenge=x")
		done, err := f.svc.FinishOrgSignIn(ctx, state, code, browser, "", accounts.Client{UserAgent: "laptop"})
		if err != nil || done.SignedIn == nil || done.SignedIn.User.ID != dana.User.ID || done.Next != "/desktop?challenge=x" {
			t.Fatalf("finish = %+v, %v", done, err)
		}
		auth, err := f.svc.Authenticate(ctx, done.SignedIn.SessionToken, "")
		if err != nil || auth.Session.Method != accounts.MethodOrganization {
			t.Fatalf("session = %+v, %v", auth, err)
		}
		events, _, _ := f.svc.SecurityEvents(ctx, dana.User.ID, "", 10)
		if events[0].Kind != accounts.EventSignIn || events[0].Method != accounts.MethodOrganization || events[0].Detail != "Sign in with Acme" {
			t.Fatalf("security log = %+v", events[0])
		}

		// The state works once.
		_, err = f.svc.FinishOrgSignIn(ctx, state, code, browser, "", accounts.Client{})
		wantKind(t, err, accounts.Forbidden)
		// Only in the browser that began it.
		state, code, _ = begin("/")
		_, err = f.svc.FinishOrgSignIn(ctx, state, code, "another browser", "", accounts.Client{})
		wantKind(t, err, accounts.Forbidden)
		// A state Mila never made.
		_, code, browser = begin("/")
		_, err = f.svc.FinishOrgSignIn(ctx, "made-up", code, browser, "", accounts.Client{})
		wantKind(t, err, accounts.Forbidden)
		// Somewhere else than this site to go to becomes the start.
		state, code, browser = begin("https://elsewhere.test/")
		if done, err := f.svc.FinishOrgSignIn(ctx, state, code, browser, "", accounts.Client{}); err != nil || done.Next != "/" {
			t.Fatalf("next = %+v, %v", done, err)
		}

		// Someone the provider knows who isn't on this Mila: ask for an invite.
		p.Set(func(p *oidctest.Provider) { p.Email = "stranger@acme.test" })
		state, code, browser = begin("/")
		_, err = f.svc.FinishOrgSignIn(ctx, state, code, browser, "", accounts.Client{})
		wantCode(t, err, "not_invited")

		// ID tokens that must be refused, each with the provider otherwise right.
		// ID tokens that must be refused, each with the provider otherwise
		// right: a person is refused, and an admin's try says why.
		cases := []struct {
			name, why string
			spoil     func(p *oidctest.Provider)
		}{
			{"unverified email", "email_verified", func(p *oidctest.Provider) { p.Verified = false }},
			{"no email_verified", "email_verified", func(p *oidctest.Provider) { p.Verified = nil }},
			{"verified as text", "", func(p *oidctest.Provider) { p.Verified = "true" }},
			{"wrong issuer", "another issuer", func(p *oidctest.Provider) { p.TokenIssuer = "https://evil.test" }},
			{"wrong audience", "another app (its audience", func(p *oidctest.Provider) { p.Audience = []string{"another-app"} }},
			{"expired", "had expired", func(p *oidctest.Provider) { p.Expired = true }},
			{"unpublished key", "signature", func(p *oidctest.Provider) { p.OtherKey = true }},
			{"another nonce", "nonce", func(p *oidctest.Provider) { p.WrongNonce = true }},
			{"no email", "no email address", func(p *oidctest.Provider) { p.Email = "" }},
			{"two audiences, azp another", "azp", func(p *oidctest.Provider) {
				p.Audience = []string{p.ClientID, "another-app"}
				p.Extra = map[string]any{"azp": "another-app"}
			}},
		}
		saved := orgSettings(p, "acme.test")
		saved.Secret = ""
		for _, c := range cases {
			p.Set(func(p *oidctest.Provider) {
				p.Email, p.Verified, p.TokenIssuer, p.Audience, p.Expired, p.OtherKey, p.WrongNonce, p.Extra = "dana@acme.test", true, "", nil, false, false, false, nil
				c.spoil(p)
			})
			state, code, browser := begin("/")
			done, err := f.svc.FinishOrgSignIn(ctx, state, code, browser, "", accounts.Client{})
			address, tryBrowser, tryErr := f.svc.TryOrgSignIn(ctx, owner.User.ID, saved)
			if tryErr != nil {
				t.Fatal(tryErr)
			}
			tState, tCode := atProvider(t, address)
			tried, tryErr := f.svc.FinishOrgSignIn(ctx, tState, tCode, tryBrowser, owner.User.ID, accounts.Client{})
			if c.why == "" {
				if err != nil || done.SignedIn == nil || tryErr != nil || tried.Trial == nil {
					t.Errorf("%s: %+v, %v; try %v", c.name, done, err, tryErr)
				}
				continue
			}
			if accounts.KindOf(err) != accounts.Forbidden {
				t.Errorf("%s: got %+v, %v; want it refused", c.name, done, err)
			}
			if tryErr == nil || !strings.Contains(tryErr.Error(), c.why) {
				t.Errorf("%s: the try said %v; want %q in it", c.name, tryErr, c.why)
			}
		}

		// Turned off meanwhile: a sign-in on its way doesn't finish.
		p.Set(func(p *oidctest.Provider) {
			p.Email, p.Verified, p.Extra, p.Audience = "dana@acme.test", true, nil, nil
		})
		state, code, browser = begin("/")
		if on, err := f.svc.TurnOffOrgSignIn(ctx, "", accounts.Client{}); err != nil || !on {
			t.Fatalf("turn off = %v, %v", on, err)
		}
		_, err = f.svc.FinishOrgSignIn(ctx, state, code, browser, "", accounts.Client{})
		wantKind(t, err, accounts.Forbidden)
		if on, err := f.svc.TurnOffOrgSignIn(ctx, "", accounts.Client{}); err != nil || on {
			t.Fatalf("turning off again = %v, %v", on, err)
		}
	})
}

func TestOrgTryAndSave(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f, p := orgFixture(t, d)
		owner := f.setup(t) // shawn@example.com
		ws, _ := f.svc.CreateWorkspace(ctx, owner.User.ID, "Team")
		token := f.invite(t, owner.User, ws.ID, "dana@acme.test", authz.Member)
		dana, _, _ := f.svc.AcceptInvite(ctx, token, nil, "Dana", accounts.Client{})
		in := orgSettings(p, "Acme.test, @eu.acme.test")

		// Only admins.
		_, _, err := f.svc.TryOrgSignIn(ctx, dana.User.ID, in)
		wantKind(t, err, accounts.Forbidden)
		_, err = f.svc.SaveOrgSignIn(ctx, dana.User.ID, "", in, accounts.Client{})
		wantKind(t, err, accounts.Forbidden)
		_, err = f.svc.OrgSignInSettings(ctx, dana.User.ID)
		wantKind(t, err, accounts.Forbidden)
		_, err = f.svc.TurnOffOrgSignIn(ctx, dana.User.ID, accounts.Client{})
		wantKind(t, err, accounts.Forbidden)

		// Saving needs a try first.
		_, err = f.svc.SaveOrgSignIn(ctx, owner.User.ID, "", in, accounts.Client{})
		wantCode(t, err, "try_first")

		// Settings that can't work say why at once.
		bad := in
		bad.Issuer = "http://example.com"
		_, _, err = f.svc.TryOrgSignIn(ctx, owner.User.ID, bad)
		wantKind(t, err, accounts.Invalid)
		bad.Issuer, bad.Domain = p.Issuer, "not a domain!"
		_, _, err = f.svc.TryOrgSignIn(ctx, owner.User.ID, bad)
		wantKind(t, err, accounts.Invalid)
		bad = in
		bad.Secret = ""
		_, _, err = f.svc.TryOrgSignIn(ctx, owner.User.ID, bad)
		wantKind(t, err, accounts.Invalid) // no secret entered and none saved
		p.Set(func(p *oidctest.Provider) { p.IssuerInDiscovery = p.Issuer + "/other" })
		_, _, err = f.svc.TryOrgSignIn(ctx, owner.User.ID, in)
		if accounts.KindOf(err) != accounts.Invalid || !strings.Contains(err.Error(), "/other") {
			t.Fatalf("issuer mismatch = %v", err)
		}
		p.Set(func(p *oidctest.Provider) { p.IssuerInDiscovery = "" })

		// A try whose secret is wrong says the provider refused it.
		wrong := in
		wrong.Secret = "wrong"
		address, browser, err := f.svc.TryOrgSignIn(ctx, owner.User.ID, wrong)
		if err != nil {
			t.Fatal(err)
		}
		state, code := atProvider(t, address)
		_, err = f.svc.FinishOrgSignIn(ctx, state, code, browser, owner.User.ID, accounts.Client{})
		if accounts.KindOf(err) != accounts.Invalid || !strings.Contains(err.Error(), "invalid_client") {
			t.Fatalf("wrong secret = %v", err)
		}

		// A try that works says who it found, and signs nobody in.
		p.Set(func(p *oidctest.Provider) { p.Email = "dana@acme.test" })
		address, browser, err = f.svc.TryOrgSignIn(ctx, owner.User.ID, in)
		if err != nil {
			t.Fatal(err)
		}
		state, code = atProvider(t, address)
		// Only the admin who began it sees it.
		_, err = f.svc.FinishOrgSignIn(ctx, state, code, browser, dana.User.ID, accounts.Client{})
		wantKind(t, err, accounts.Forbidden)
		state, code = atProvider(t, address)
		_, err = f.svc.FinishOrgSignIn(ctx, state, code, browser, owner.User.ID, accounts.Client{})
		wantKind(t, err, accounts.Forbidden) // that state was spent by the refused one
		address, browser, _ = f.svc.TryOrgSignIn(ctx, owner.User.ID, in)
		state, code = atProvider(t, address)
		done, err := f.svc.FinishOrgSignIn(ctx, state, code, browser, owner.User.ID, accounts.Client{})
		if err != nil || done.SignedIn != nil || done.Trial == nil || done.Trial.Person != "Dana" || !done.Trial.MustUse || done.Trial.Email != "dana@acme.test" {
			t.Fatalf("try = %+v, %v", done, err)
		}
		// Not on yet.
		if b, _ := f.svc.OrgButton(ctx); b != "" {
			t.Fatalf("a try turned it on: %q", b)
		}

		// A try of other settings doesn't count for these.
		other := in
		other.ClientID = "another"
		_, err = f.svc.SaveOrgSignIn(ctx, owner.User.ID, "", other, accounts.Client{UserAgent: "admin's"})
		wantCode(t, err, "try_first")
		saved, err := f.svc.SaveOrgSignIn(ctx, owner.User.ID, "", in, accounts.Client{UserAgent: "admin's"})
		if err != nil || !saved.On || saved.Domain != "acme.test, eu.acme.test" || !saved.SecretSaved || saved.Secret != "" {
			t.Fatalf("saved = %+v, %v", saved, err)
		}
		// The secret is sealed in the database.
		var raw string
		if err := d.QueryRowContext(ctx, rebind(d, `SELECT value FROM instance_setting WHERE key = 'oidc'`)).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(raw, p.ClientSecret) || !strings.Contains(raw, "sealed:v1:") {
			t.Fatalf("stored = %s", raw)
		}
		events, _, _ := f.svc.SecurityEvents(ctx, owner.User.ID, "", 10)
		if events[0].Kind != accounts.EventOrgSignInChanged || events[0].Detail != "Sign in with Acme" || events[0].Method != accounts.MethodAdmin {
			t.Fatalf("admin's log = %+v", events[0])
		}

		// While on, the button's words change without a try, the secret left
		// empty keeping the one saved.
		in.Button, in.Secret = "Sign in with Acme SSO", ""
		if saved, err := f.svc.SaveOrgSignIn(ctx, owner.User.ID, "", in, accounts.Client{}); err != nil || saved.Button != "Sign in with Acme SSO" {
			t.Fatalf("button change = %+v, %v", saved, err)
		}

		// The admin's own domain: a try as someone else isn't enough.
		in.Domain = "acme.test, example.com"
		_, err = f.svc.SaveOrgSignIn(ctx, owner.User.ID, "", in, accounts.Client{})
		wantCode(t, err, "try_first")
		p.Set(func(p *oidctest.Provider) { p.Email = "shawn@example.com" })
		turnOn(t, f, p, *owner, in)

		// Turned off by the admin, it needs a try to come back on.
		if on, err := f.svc.TurnOffOrgSignIn(ctx, owner.User.ID, accounts.Client{}); err != nil || !on {
			t.Fatalf("off = %v, %v", on, err)
		}
		st, _ := f.svc.OrgSignInSettings(ctx, owner.User.ID)
		if st.On || st.ClientID != p.ClientID || !st.SecretSaved {
			t.Fatalf("after turning off = %+v", st)
		}
		events, _, _ = f.svc.SecurityEvents(ctx, owner.User.ID, "", 10)
		if events[0].Kind != accounts.EventOrgSignInChanged || events[0].Detail != "" {
			t.Fatalf("admin's log = %+v", events[0])
		}
	})
}

func TestOrgDomainKeepsEmailLinks(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f, p := orgFixture(t, d)
		owner := f.setup(t)
		ws, _ := f.svc.CreateWorkspace(ctx, owner.User.ID, "Team")
		token := f.invite(t, owner.User, ws.ID, "dana@acme.test", authz.Member)
		if _, _, err := f.svc.AcceptInvite(ctx, token, nil, "Dana", accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		p.Set(func(p *oidctest.Provider) { p.Email = "dana@acme.test" })
		turnOn(t, f, p, *owner, orgSettings(p, "acme.test"))
		sent := f.mail.count()

		// At the domain, account or not: refused alike, pointing to the button.
		for _, email := range []string{"Dana@ACME.test", "nobody@acme.test"} {
			err := f.svc.RequestMagicLink(ctx, email, accounts.Client{})
			wantCode(t, err, "use_organization")
			if !strings.Contains(err.Error(), "Sign in with Acme") || !strings.Contains(err.Error(), "acme.test") {
				t.Errorf("message = %q", err)
			}
		}
		// Elsewhere, guests and outside people, and a subdomain not listed.
		for _, email := range []string{"shawn@example.com", "guest@elsewhere.test", "x@sub.acme.test", "x@acme.test.evil"} {
			if err := f.svc.RequestMagicLink(ctx, email, accounts.Client{}); err != nil {
				t.Errorf("%s: %v", email, err)
			}
		}
		if f.mail.count() != sent+1 {
			t.Fatalf("sent %d links, want 1 (to the owner)", f.mail.count()-sent)
		}
		// The server's command for a sign-in link is the way back in, still.
		if _, err := f.svc.LoginLink(ctx, "dana@acme.test"); err != nil {
			t.Fatal(err)
		}
		// Turned off from the server, the email link is back.
		if _, err := f.svc.TurnOffOrgSignIn(ctx, "", accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.RequestMagicLink(ctx, "dana@acme.test", accounts.Client{}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestOrgSignInEntraVerifiedDomain(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f, p := orgFixture(t, d)
		owner := f.setup(t)
		in := orgSettings(p, "example.com")
		in.Provider, in.Button = "entra", ""
		// Entra ID sends no email_verified; xms_edov says it owns the domain.
		p.Set(func(p *oidctest.Provider) { p.Email, p.Verified = "shawn@example.com", nil })
		address, browser, err := f.svc.TryOrgSignIn(ctx, owner.User.ID, in)
		if err != nil {
			t.Fatal(err)
		}
		state, code := atProvider(t, address)
		_, err = f.svc.FinishOrgSignIn(ctx, state, code, browser, owner.User.ID, accounts.Client{})
		if accounts.KindOf(err) != accounts.Invalid || !strings.Contains(err.Error(), "xms_edov") {
			t.Fatalf("without xms_edov = %v", err)
		}
		p.Set(func(p *oidctest.Provider) { p.Extra = map[string]any{"xms_edov": true} })
		turnOn(t, f, p, *owner, in)
		if b, _ := f.svc.OrgButton(ctx); b != "Sign in with Microsoft Entra ID" {
			t.Fatalf("default button = %q", b)
		}
		address, browser, _ = f.svc.BeginOrgSignIn(ctx, "/")
		state, code = atProvider(t, address)
		if done, err := f.svc.FinishOrgSignIn(ctx, state, code, browser, "", accounts.Client{}); err != nil || done.SignedIn.User.ID != owner.User.ID {
			t.Fatalf("finish = %+v, %v", done, err)
		}
	})
}

// orgSignInAs runs a whole sign-in with the organization as whoever the
// provider is set to.
func orgSignInAs(t *testing.T, f *fixture) (*accounts.OrgFinish, error) {
	t.Helper()
	address, browser, err := f.svc.BeginOrgSignIn(context.Background(), "/")
	if err != nil {
		t.Fatal(err)
	}
	state, code := atProvider(t, address)
	return f.svc.FinishOrgSignIn(context.Background(), state, code, browser, "", accounts.Client{UserAgent: "laptop"})
}

// count counts the rows of a table naming a user.
func count(t *testing.T, d *db.DB, table, userID string) int {
	t.Helper()
	var n int
	if err := d.QueryRowContext(context.Background(), rebind(d, "SELECT COUNT(*) FROM "+table+" WHERE user_id = ?"), userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// An account's first sign-in with the organization links it to the
// provider's subject, and from then on only that subject signs in to it,
// whatever address the provider gives: someone who can change their own
// address at the provider, or who is given a leaver's, doesn't get the
// account.
func TestOrgSignInLinksTheSubject(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f, p := orgFixture(t, d)
		owner := f.setup(t)
		ws, _ := f.svc.CreateWorkspace(ctx, owner.User.ID, "Team")
		dana, _, err := f.svc.AcceptInvite(ctx, f.invite(t, owner.User, ws.ID, "dana@acme.test", authz.Member), nil, "Dana", accounts.Client{})
		if err != nil {
			t.Fatal(err)
		}
		eli, _, err := f.svc.AcceptInvite(ctx, f.invite(t, owner.User, ws.ID, "eli@acme.test", authz.Member), nil, "Eli", accounts.Client{})
		if err != nil {
			t.Fatal(err)
		}

		// An admin's try, here as Dana, links nothing.
		p.Set(func(p *oidctest.Provider) { p.Email, p.Subject = "dana@acme.test", "dana-at-acme" })
		turnOn(t, f, p, *owner, orgSettings(p, "acme.test"))
		if n := count(t, d, "oidc_links", dana.User.ID); n != 0 {
			t.Fatalf("a try linked %d", n)
		}

		// Her first sign-in links her account, which her log says.
		done, err := orgSignInAs(t, f)
		if err != nil || done.SignedIn.User.ID != dana.User.ID {
			t.Fatalf("first sign-in = %+v, %v", done, err)
		}
		if got := kinds(t, f, dana.User.ID); !strings.HasPrefix(got[0], "sign_in/organization") || got[1] != "org_linked/organization" {
			t.Fatalf("Dana's log = %v", got)
		}
		linked := func(id string) bool {
			t.Helper()
			people, err := f.svc.SecondStepPeople(ctx, owner.User.ID)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range people {
				if p.User.ID == id {
					return p.OrgLinked
				}
			}
			t.Fatalf("%s isn't listed", id)
			return false
		}
		if !linked(dana.User.ID) || linked(eli.User.ID) {
			t.Fatal("the admin page doesn't show who is linked")
		}

		// The same subject signs in again, however the address is written.
		p.Set(func(p *oidctest.Provider) { p.Email = "Dana@ACME.test" })
		if done, err := orgSignInAs(t, f); err != nil || done.SignedIn.User.ID != dana.User.ID {
			t.Fatalf("again = %+v, %v", done, err)
		}

		// Another subject at the provider with her verified address is
		// refused, told nothing of whom the account is linked to, and gets no
		// session.
		sessions := count(t, d, "sessions", dana.User.ID)
		p.Set(func(p *oidctest.Provider) { p.Email, p.Subject = "dana@acme.test", "someone-else" })
		_, err = orgSignInAs(t, f)
		wantCode(t, err, "organization_account")
		if strings.Contains(err.Error(), "dana-at-acme") || strings.Contains(err.Error(), "someone-else") {
			t.Errorf("the refusal names a subject: %v", err)
		}
		if got := kinds(t, f, dana.User.ID); got[0] != "org_sign_in_refused/organization" {
			t.Fatalf("Dana's log = %v", got)
		}
		if n := count(t, d, "sessions", dana.User.ID); n != sessions {
			t.Fatalf("sessions %d, then %d", sessions, n)
		}

		// Her subject with Eli's address (she changed it at the provider) is
		// refused too: one subject, one account.
		p.Set(func(p *oidctest.Provider) { p.Email, p.Subject = "eli@acme.test", "dana-at-acme" })
		_, err = orgSignInAs(t, f)
		wantCode(t, err, "organization_account")
		if got := kinds(t, f, eli.User.ID); got[0] != "org_sign_in_refused/organization" {
			t.Fatalf("Eli's log = %v", got)
		}
		if n := count(t, d, "oidc_links", eli.User.ID); n != 0 {
			t.Fatalf("Eli was linked: %d", n)
		}

		// Only an admin unlinks, and then the next subject links afresh.
		_, err = f.svc.UnlinkOrgAccount(ctx, eli.User.ID, dana.User.ID, accounts.Client{})
		wantKind(t, err, accounts.Forbidden)
		if was, err := f.svc.UnlinkOrgAccount(ctx, owner.User.ID, dana.User.ID, accounts.Client{}); err != nil || !was {
			t.Fatalf("unlink = %v, %v", was, err)
		}
		if got := kinds(t, f, dana.User.ID); got[0] != "org_unlinked/admin" {
			t.Fatalf("Dana's log = %v", got)
		}
		if got := kinds(t, f, owner.User.ID); got[0] != "unlinked_org_of/admin" {
			t.Fatalf("the admin's log = %v", got)
		}
		if was, err := f.svc.UnlinkOrgAccount(ctx, owner.User.ID, dana.User.ID, accounts.Client{}); err != nil || was {
			t.Fatalf("unlink again = %v, %v", was, err)
		}
		p.Set(func(p *oidctest.Provider) { p.Email, p.Subject = "dana@acme.test", "dana-anew" })
		if done, err := orgSignInAs(t, f); err != nil || done.SignedIn.User.ID != dana.User.ID {
			t.Fatalf("after unlinking = %+v, %v", done, err)
		}
		p.Set(func(p *oidctest.Provider) { p.Subject = "dana-at-acme" })
		_, err = orgSignInAs(t, f)
		wantCode(t, err, "organization_account")

		// Another connection has links of its own: its first sign-in links
		// again, and the old one's link stays for if it comes back.
		p2 := oidctest.New(t)
		p2.Set(func(p *oidctest.Provider) { p.Email, p.Subject = "dana@acme.test", "dana-at-p2" })
		turnOn(t, f, p2, *owner, orgSettings(p2, "acme.test"))
		if linked(dana.User.ID) {
			t.Fatal("linked under the new connection before signing in with it")
		}
		if done, err := orgSignInAs(t, f); err != nil || done.SignedIn.User.ID != dana.User.ID {
			t.Fatalf("with the new connection = %+v, %v", done, err)
		}
		if !linked(dana.User.ID) || count(t, d, "oidc_links", dana.User.ID) != 2 {
			t.Fatal("not linked under both connections")
		}
		p2.Set(func(p *oidctest.Provider) { p.Subject = "someone-else" })
		_, err = orgSignInAs(t, f)
		wantCode(t, err, "organization_account")

		// Deleting the account takes its links.
		if err := f.svc.DeleteAccount(ctx, dana.User.ID, "dana@acme.test"); err != nil {
			t.Fatal(err)
		}
		if n := count(t, d, "oidc_links", dana.User.ID); n != 0 {
			t.Fatalf("links left: %d", n)
		}
	})
}

// From the server, for an admin refused by their own link.
func TestUnlinkOrgAccountByEmail(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f, p := orgFixture(t, d)
		owner := f.setup(t)
		p.Set(func(p *oidctest.Provider) { p.Email = "shawn@example.com" })
		turnOn(t, f, p, *owner, orgSettings(p, "example.com"))
		if _, err := orgSignInAs(t, f); err != nil {
			t.Fatal(err)
		}
		p.Set(func(p *oidctest.Provider) { p.Subject = "made-anew" })
		_, err := orgSignInAs(t, f)
		wantCode(t, err, "organization_account")
		u, was, err := f.svc.UnlinkOrgAccountByEmail(ctx, "Shawn@Example.com")
		if err != nil || !was || u.ID != owner.User.ID {
			t.Fatalf("unlink = %+v, %v, %v", u, was, err)
		}
		if got := kinds(t, f, owner.User.ID); got[0] != "org_unlinked/command" {
			t.Fatalf("log = %v", got)
		}
		if _, err := orgSignInAs(t, f); err != nil {
			t.Fatal(err)
		}
		_, _, err = f.svc.UnlinkOrgAccountByEmail(ctx, "nobody@example.com")
		wantKind(t, err, accounts.NotFound)
	})
}
