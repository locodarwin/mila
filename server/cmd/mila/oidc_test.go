package main

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/oidctest"
)

// mila oidc off turns signing in with the organization off, from the server,
// giving the organization's addresses the email link back; status says so.
func TestOIDCCommand(t *testing.T) {
	p := oidctest.New(t)
	flags := []string{"--data-dir", t.TempDir(), "--base-url", "http://localhost:8080"}
	var out bytes.Buffer
	if err := oidcRun(append([]string{"status"}, flags...), &out); err != nil || !strings.Contains(out.String(), "isn't set up") {
		t.Fatalf("status before = %v, %q", err, out.String())
	}

	// An admin sets it up, as the admin page does: a try, then save.
	err := withAccounts("test", flags, func(ctx context.Context, acc *accounts.Service) error {
		link, err := acc.SetupLink(ctx)
		if err != nil {
			return err
		}
		u, _ := url.Parse(link)
		owner, err := acc.CompleteSetup(ctx, u.Query().Get("token"), "Shawn", "shawn@acme.test", accounts.Client{})
		if err != nil {
			return err
		}
		p.Set(func(p *oidctest.Provider) { p.Email = "shawn@acme.test" })
		in := accounts.OrgSettings{Provider: "okta", Issuer: p.Issuer, ClientID: p.ClientID, Secret: p.ClientSecret, Domain: "acme.test"}
		address, browser, err := acc.TryOrgSignIn(ctx, owner.User.ID, in)
		if err != nil {
			return err
		}
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, err := client.Get(address)
		if err != nil {
			return err
		}
		_ = res.Body.Close()
		back, _ := url.Parse(res.Header.Get("Location"))
		if _, err := acc.FinishOrgSignIn(ctx, back.Query().Get("state"), back.Query().Get("code"), browser, owner.User.ID, accounts.Client{}); err != nil {
			return err
		}
		if _, err := acc.SaveOrgSignIn(ctx, owner.User.ID, "", in, accounts.Client{}); err != nil {
			return err
		}
		// Locked out of the email link, as the domain says.
		if err := acc.RequestMagicLink(ctx, "shawn@acme.test"); accounts.KindOf(err) != accounts.Forbidden {
			t.Errorf("email link while on = %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	out.Reset()
	if err := oidcRun(append([]string{"status"}, flags...), &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"is on", "Sign in with Okta", p.Issuer, "acme.test", "http://localhost:8080/auth/oidc/callback"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("status said %q, without %q", out.String(), want)
		}
	}
	if strings.Contains(out.String(), p.ClientSecret) {
		t.Errorf("status showed the secret: %q", out.String())
	}

	out.Reset()
	if err := oidcRun(append([]string{"off"}, flags...), &out); err != nil || !strings.Contains(out.String(), "is off") {
		t.Fatalf("off = %v, %q", err, out.String())
	}
	out.Reset()
	if err := oidcRun(append([]string{"off"}, flags...), &out); err != nil || !strings.Contains(out.String(), "already off") {
		t.Fatalf("off again = %v, %q", err, out.String())
	}
	err = withAccounts("test", flags, func(ctx context.Context, acc *accounts.Service) error {
		return acc.RequestMagicLink(ctx, "shawn@acme.test")
	})
	if err != nil {
		t.Fatalf("email link after off = %v", err)
	}
	if err := oidcRun([]string{"on"}, &out); err == nil {
		t.Fatal("an unknown oidc command was taken")
	}
}
