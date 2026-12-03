package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/oidctest"
)

// atProvider follows an address to the stand-in provider, which signs in at
// once and sends the browser back to Mila's sign-in address with a state and
// code.
func atProvider(t *testing.T, address string) (state, code string) {
	t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	back, err := url.Parse(res.Header.Get("Location"))
	if err != nil || res.StatusCode != http.StatusFound || back.Path != "/auth/oidc/callback" {
		t.Fatalf("provider answered %d, %q", res.StatusCode, res.Header.Get("Location"))
	}
	return back.Query().Get("state"), back.Query().Get("code")
}

// orgOver goes from a begin or try endpoint through the provider to the
// finish, as the browser does.
func orgOver(t *testing.T, c *client, path string, body any) (*http.Response, map[string]any) {
	t.Helper()
	resp, out := c.do("POST", path, body)
	if resp.StatusCode != 200 {
		t.Fatalf("%s = %d %v", path, resp.StatusCode, out)
	}
	state, code := atProvider(t, out["url"].(string))
	return c.do("POST", "/auth/oidc/finish", map[string]string{"state": state, "code": code})
}

// orgWorld is a server whose admin, shawn@example.com, has set up signing in
// with the stand-in provider for acme.test and example.com, trying it first
// (as himself, since his address is at one of them) as Mila asks.
func orgWorld(t *testing.T, d *db.DB, oauth bool) (*testServer, *client, *oidctest.Provider) {
	t.Helper()
	s := newServerWith(t, d, func(d *Deps) { d.OAuth = oauth })
	owner := s.browser(t)
	s.setup(t, owner)
	p := oidctest.New(t)
	settings := map[string]any{"provider": "okta", "button": "", "issuer": p.Issuer, "clientId": p.ClientID,
		"clientSecret": p.ClientSecret, "domain": "acme.test, example.com"}
	if resp, out := owner.do("PUT", "/admin/sign-in/organization", settings); resp.StatusCode != 409 || out["error"] != "try_first" {
		t.Fatalf("save before a try = %d %v", resp.StatusCode, out)
	}
	p.Set(func(p *oidctest.Provider) { p.Email = "shawn@example.com" })
	resp, tried := orgOver(t, owner, "/admin/sign-in/organization/try", settings)
	trial, _ := tried["trial"].(map[string]any)
	if resp.StatusCode != 200 || trial["person"] != "Shawn" || trial["email"] != "shawn@example.com" || tried["user"] != nil {
		t.Fatalf("try = %d %v", resp.StatusCode, tried)
	}
	if resp, out := owner.do("PUT", "/admin/sign-in/organization", settings); resp.StatusCode != 200 || out["on"] != true {
		t.Fatalf("save = %d %v", resp.StatusCode, out)
	}
	return s, owner, p
}

func TestOrgSignInOverHTTP(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s, owner, p := orgWorld(t, d, false)

		// The admin page never sends the secret back.
		resp, got := owner.do("GET", "/admin/sign-in/organization", nil)
		if resp.StatusCode != 200 || got["clientSecret"] != nil || got["secretSaved"] != true || got["button"] != "Sign in with Okta" ||
			got["callback"] != s.URL+"/auth/oidc/callback" {
			t.Fatalf("settings = %d %v", resp.StatusCode, got)
		}

		// The sign-in page offers the button.
		visitor := s.browser(t)

		// An address outside the domains is refused, and told to use the
		// email link: the button is no way past the second step.
		p.Set(func(p *oidctest.Provider) { p.Email = "guest@elsewhere.test" })
		resp, out := orgOver(t, visitor, "/auth/oidc/begin", map[string]string{"next": "/"})
		if resp.StatusCode != 403 || out["error"] != "outside_organization" ||
			out["message"] != "This button is for addresses at acme.test or example.com. Sign in with the email link instead." {
			t.Fatalf("outside the domains = %d %v", resp.StatusCode, out)
		}
		if _, state := visitor.do("GET", "/auth/state", nil); state["organizationButton"] != "Sign in with Okta" {
			t.Fatalf("state = %v", state)
		}

		// Decision 3: an address at the domain is told to use the button.
		resp, out = visitor.do("POST", "/auth/magic-link", map[string]string{"email": "dana@acme.test"})
		if resp.StatusCode != 403 || out["error"] != "use_organization" || !strings.Contains(out["message"].(string), "Sign in with Okta") {
			t.Fatalf("email link at the domain = %d %v", resp.StatusCode, out)
		}
		if resp, _ := visitor.do("POST", "/auth/magic-link", map[string]string{"email": "guest@elsewhere.test"}); resp.StatusCode != 204 {
			t.Fatalf("email link elsewhere = %d", resp.StatusCode)
		}

		// Someone the provider knows who isn't here is told to ask for an invite.
		p.Set(func(p *oidctest.Provider) { p.Email = "dana@acme.test" })
		resp, out = orgOver(t, visitor, "/auth/oidc/begin", map[string]string{"next": "/"})
		if resp.StatusCode != 403 || out["error"] != "not_invited" {
			t.Fatalf("unknown person = %d %v", resp.StatusCode, out)
		}

		// The admin signs in with it in another browser, to where they were going.
		p.Set(func(p *oidctest.Provider) { p.Email = "shawn@example.com" })
		resp, out = orgOver(t, visitor, "/auth/oidc/begin", map[string]string{"next": "/projects"})
		if resp.StatusCode != 200 || out["next"] != "/projects" || out["user"].(map[string]any)["email"] != "shawn@example.com" {
			t.Fatalf("sign in = %d %v", resp.StatusCode, out)
		}
		if resp, me := visitor.do("GET", "/me", nil); resp.StatusCode != 200 || me["email"] != "shawn@example.com" {
			t.Fatalf("me = %d %v", resp.StatusCode, me)
		}

		// A finish without the begin's cookie is refused: someone can't finish
		// their own sign-in in another person's browser.
		resp, begun := s.browser(t).do("POST", "/auth/oidc/begin", map[string]string{})
		if resp.StatusCode != 200 {
			t.Fatal(resp.StatusCode)
		}
		state, code := atProvider(t, begun["url"].(string))
		if resp, out := s.browser(t).do("POST", "/auth/oidc/finish", map[string]string{"state": state, "code": code}); resp.StatusCode != 403 {
			t.Fatalf("another browser = %d %v", resp.StatusCode, out)
		}

		// A person can't try or see the settings.
		if resp, _ := s.browser(t).do("GET", "/admin/sign-in/organization", nil); resp.StatusCode != 401 {
			t.Fatalf("signed out = %d", resp.StatusCode)
		}

		// Turned off, the button and the domain rule go.
		if resp, _ := owner.do("POST", "/admin/sign-in/organization/off", nil); resp.StatusCode != 204 {
			t.Fatalf("off = %d", resp.StatusCode)
		}
		if _, state := s.browser(t).do("GET", "/auth/state", nil); state["organizationButton"] != nil {
			t.Fatalf("state = %v", state)
		}
		if resp, _ := s.browser(t).do("POST", "/auth/oidc/begin", map[string]string{}); resp.StatusCode != 404 {
			t.Fatalf("begin while off = %d", resp.StatusCode)
		}
		if resp, _ := visitor.do("POST", "/auth/magic-link", map[string]string{"email": "dana@acme.test"}); resp.StatusCode != 204 {
			t.Fatalf("email link after off = %d", resp.StatusCode)
		}
	})
}

// A sign-in by another account at the provider than the one an account is
// linked to is refused, signing nobody in, until an admin unlinks it.
func TestOrgSignInLinkOverHTTP(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s, owner, p := orgWorld(t, d, false)
		_, me := owner.do("GET", "/me", nil)
		linked := func() bool {
			t.Helper()
			_, got := owner.do("GET", "/admin/second-step", nil)
			for _, person := range got["people"].([]any) {
				if pm := person.(map[string]any); pm["id"] == me["id"] {
					return pm["organizationLinked"] == true
				}
			}
			t.Fatal("not listed")
			return false
		}
		if linked() {
			t.Fatal("the try linked the admin")
		}
		p.Set(func(p *oidctest.Provider) { p.Email = "shawn@example.com" })
		if resp, out := orgOver(t, s.browser(t), "/auth/oidc/begin", map[string]string{}); resp.StatusCode != 200 {
			t.Fatalf("first sign-in = %d %v", resp.StatusCode, out)
		}
		if !linked() {
			t.Fatal("not linked after signing in")
		}

		p.Set(func(p *oidctest.Provider) { p.Subject = "someone-else" })
		visitor := s.browser(t)
		resp, out := orgOver(t, visitor, "/auth/oidc/begin", map[string]string{})
		if resp.StatusCode != 403 || out["error"] != "organization_account" ||
			out["message"] != "The Mila account for shawn@example.com signs in with another account at your organization, not this one, so Mila can't sign you in to it. Ask an admin of this Mila." {
			t.Fatalf("another subject = %d %v", resp.StatusCode, out)
		}
		if resp, _ := visitor.do("GET", "/me", nil); resp.StatusCode != 401 {
			t.Fatalf("signed in anyway: %d", resp.StatusCode)
		}

		if resp, out := owner.do("POST", "/admin/users/"+me["id"].(string)+"/organization/unlink", nil); resp.StatusCode != 204 {
			t.Fatalf("unlink = %d %v", resp.StatusCode, out)
		}
		if linked() {
			t.Fatal("still linked")
		}
		if resp, out := orgOver(t, visitor, "/auth/oidc/begin", map[string]string{}); resp.StatusCode != 200 {
			t.Fatalf("after unlinking = %d %v", resp.StatusCode, out)
		}
		if !linked() {
			t.Fatal("not linked again")
		}
	})
}

// Trying, saving, the second step rule and a reset need a recent sign-in,
// as making someone an admin does; turning the organization's sign-in off
// doesn't, since it only gives the email link back.
func TestSignInAdminNeedsRecentSignIn(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s, owner, p := orgWorld(t, d, false)
		q := "UPDATE sessions SET created_at = ?"
		if d.Dialect == db.Postgres {
			q = "UPDATE sessions SET created_at = $1"
		}
		if _, err := d.ExecContext(context.Background(), q, time.Now().Add(-11*time.Minute).UTC()); err != nil {
			t.Fatal(err)
		}
		_, me := owner.do("GET", "/me", nil)
		settings := map[string]any{"provider": "okta", "button": "", "issuer": p.Issuer, "clientId": p.ClientID,
			"clientSecret": p.ClientSecret, "domain": "acme.test, example.com"}
		for _, c := range []struct {
			method, path string
			body         any
		}{
			{"POST", "/admin/sign-in/organization/try", settings},
			{"PUT", "/admin/sign-in/organization", settings},
			{"PUT", "/admin/second-step", map[string]any{"who": "everyone", "days": 14}},
			{"POST", "/admin/users/" + me["id"].(string) + "/second-step/reset", nil},
			{"POST", "/admin/users/" + me["id"].(string) + "/organization/unlink", nil},
		} {
			if resp, body := owner.do(c.method, c.path, c.body); resp.StatusCode != 403 || body["error"] != "sign_in_again" {
				t.Errorf("%s %s with an old sign-in = %d %v", c.method, c.path, resp.StatusCode, body)
			}
		}
		if resp, body := owner.do("POST", "/admin/sign-in/organization/off", nil); resp.StatusCode != 204 {
			t.Fatalf("off with an old sign-in = %d %v", resp.StatusCode, body)
		}
		_ = s
	})
}

// The desktop app signs in through the browser's sign-in, so a browser signed
// in with the organization gives the app its code: it counts as recent, and
// for an account with passkeys, as strong as a passkey.
func TestOrgSignInForTheDesktopApp(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s, _, _ := orgWorld(t, d, false)
		browser := s.browser(t)
		if resp, out := orgOver(t, browser, "/auth/oidc/begin", map[string]string{"next": "/desktop?challenge=x"}); resp.StatusCode != 200 || out["next"] != "/desktop?challenge=x" {
			t.Fatalf("sign in = %d %v", resp.StatusCode, out)
		}
		verifier := "a-secret-only-the-app-holds-0123456789abcdef"
		resp, made := browser.do("POST", "/auth/desktop/code", map[string]string{"challenge": challengeOf(verifier)})
		if resp.StatusCode != 201 {
			t.Fatalf("code = %d %v", resp.StatusCode, made)
		}
		app := s.browser(t)
		if resp, body := app.do("POST", "/auth/desktop/finish", map[string]string{"code": made["code"].(string), "verifier": verifier}); resp.StatusCode != 200 || body["email"] != "shawn@example.com" {
			t.Fatalf("finish = %d %v", resp.StatusCode, body)
		}
	})
}

// An app connecting over OAuth asks the person on Mila's own page, signed in
// with the organization.
func TestOrgSignInForAnOAuthApp(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s, owner, _ := orgWorld(t, d, true)
		_, ws := owner.do("POST", "/workspaces", map[string]string{"name": "Team"})
		browser := s.browser(t)
		if resp, out := orgOver(t, browser, "/auth/oidc/begin", map[string]string{"next": "/oauth/authorize"}); resp.StatusCode != 200 {
			t.Fatalf("sign in = %d %v", resp.StatusCode, out)
		}
		w := actionsWorld{s: s, owner: browser, ws: ws["id"].(string)}
		h, err := auth.NewAuthorizationCodeHandler(&auth.AuthorizationCodeHandlerConfig{
			DynamicClientRegistrationConfig: &auth.DynamicClientRegistrationConfig{Metadata: &oauthex.ClientRegistrationMetadata{
				ClientName: "Test assistant", RedirectURIs: []string{"http://localhost:7777/callback"}}},
			AuthorizationCodeFetcher: func(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
				back, asked := browserSaysYes(t, w, args.URL, nil)
				if back == nil {
					t.Fatalf("consent = %v", asked)
				}
				q := back.Query()
				return &auth.AuthorizationResult{Code: q.Get("code"), State: q.Get("state"), Iss: q.Get("iss")}, nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		ct := &mcp.StreamableClientTransport{Endpoint: s.URL + mcpPath + "?workspace=Team", OAuthHandler: h, DisableStandaloneSSE: true, MaxRetries: -1}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(context.Background(), ct, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = cs.Close() }()
		if out, failed := call(t, cs, "add_task", map[string]any{"title": "From the app"}); failed {
			t.Fatalf("add_task = %v", out)
		}
	})
}
