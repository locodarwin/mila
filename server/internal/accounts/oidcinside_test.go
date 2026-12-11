package accounts

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/coreos/go-oidc/v3/oidc"

	"github.com/locodarwin/mila/server/internal/oidctest"
	"github.com/locodarwin/mila/server/internal/publicnet"
)

// The client that reaches a provider refuses an inside address as the
// connection opens, whatever name led there, and the admin is told which
// setting allows it.
func TestOrgClientRefusesInside(t *testing.T) {
	p := oidctest.New(t) // on 127.0.0.1
	_, err := newOrgProviders(nil, false).get(context.Background(), p.Issuer, true)
	if !errors.Is(err, publicnet.ErrRefused) {
		t.Fatalf("discovery on 127.0.0.1 = %v, want it refused", err)
	}
	if msg := providerProblem(p.Issuer, err); !strings.Contains(msg, "inside this server's network") || !strings.Contains(msg, "MILA_OIDC_ALLOW_PRIVATE") {
		t.Fatalf("problem = %q", msg)
	}
	if _, err := newOrgProviders(nil, true).get(context.Background(), p.Issuer, true); err != nil {
		t.Fatalf("discovery with inside addresses allowed: %v", err)
	}
	if c := publicClient(); c.CheckRedirect == nil || c.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatal("the client follows redirects")
	}
}

// A discovery document that names its token endpoint or keys inside this
// server's network is refused, naming which, for an issuer outside it.
func TestOrgEndpointsInside(t *testing.T) {
	p := oidctest.New(t)
	read := func() *oidc.Provider {
		t.Helper()
		got, err := oidc.NewProvider(context.Background(), p.Issuer)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for endpoint, want := range map[string]string{
		"https://10.0.0.5/token":                     "token endpoint, https://10.0.0.5/token",
		"https://sso.internal/token":                 "token endpoint, https://sso.internal/token",
		"https://idp.example.com/token":              "keys (jwks_uri), " + p.Issuer + "/keys",
		"https://[fd00::1]/protocol/openid-connect/": "token endpoint, https://[fd00::1]",
	} {
		p.Set(func(p *oidctest.Provider) { p.TokenEndpoint = endpoint })
		err := checkInside(read())
		if !errors.Is(err, publicnet.ErrRefused) {
			t.Fatalf("%s: %v", endpoint, err)
		}
		if msg := providerProblem(p.Issuer, err); !strings.Contains(msg, want) || !strings.Contains(msg, "MILA_OIDC_ALLOW_PRIVATE") {
			t.Fatalf("%s: %q", endpoint, msg)
		}
	}
}
