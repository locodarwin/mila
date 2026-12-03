// Package oidctest is a stand-in OpenID Connect provider for tests: an
// httptest server with keys of its own, a discovery document, an
// authorization endpoint that signs in whoever the test says, a token
// endpoint that checks the client, the redirect address and PKCE, and ID
// tokens it can be told to get wrong.
package oidctest

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// Provider is the stand-in. Its fields say how the next sign-in goes; set
// them before it starts.
type Provider struct {
	Server       *httptest.Server
	Issuer       string
	ClientID     string
	ClientSecret string

	mu sync.Mutex
	// Email, Name and Verified are who signs in at the provider; Verified
	// nil leaves email_verified out. Subject is the provider's own name for
	// them, the ID token's sub; "" makes one from the address, lowercased, so
	// one person keeps one subject however their address is written. Extra
	// claims go into the ID token too.
	Email    string
	Name     string
	Verified any
	Subject  string
	Extra    map[string]any
	// Misbehaviors: an ID token from another issuer, for another audience,
	// already expired, signed with a key not published, or with another
	// nonce.
	TokenIssuer string
	Audience    []string
	Expired     bool
	OtherKey    bool
	WrongNonce  bool
	// IssuerInDiscovery, when set, is the issuer the discovery document
	// names instead of its own; TokenEndpoint the token endpoint. With
	// DiscoveryFails set, the discovery document is a 500 with that body.
	IssuerInDiscovery string
	TokenEndpoint     string
	DiscoveryFails    string

	key, other *rsa.PrivateKey
	codes      map[string]grant
	// Logins counts the sign-ins the authorization endpoint made.
	Logins int
}

type grant struct {
	redirect, challenge, nonce string
	claims                     map[string]any
}

// New starts a stand-in provider, closed when the test ends.
func New(t testing.TB) *Provider {
	t.Helper()
	p := &Provider{ClientID: "mila-test-client", ClientSecret: "test-secret", codes: map[string]grant{},
		Email: "person@example.com", Name: "A Person", Verified: true}
	var err error
	if p.key, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
		t.Fatal(err)
	}
	if p.other, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("GET /keys", p.keys)
	mux.HandleFunc("GET /authorize", p.authorize)
	mux.HandleFunc("POST /token", p.token)
	p.Server = httptest.NewServer(mux)
	p.Issuer = p.Server.URL
	t.Cleanup(p.Server.Close)
	return p
}

// Set changes how the next sign-ins go, under the provider's lock.
func (p *Provider) Set(f func(p *Provider)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f(p)
}

func (p *Provider) discovery(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	iss := p.Issuer
	if p.IssuerInDiscovery != "" {
		iss = p.IssuerInDiscovery
	}
	token := p.Issuer + "/token"
	if p.TokenEndpoint != "" {
		token = p.TokenEndpoint
	}
	fails := p.DiscoveryFails
	p.mu.Unlock()
	if fails != "" {
		http.Error(w, fails, http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{
		"issuer":                                iss,
		"authorization_endpoint":                p.Issuer + "/authorize",
		"token_endpoint":                        token,
		"jwks_uri":                              p.Issuer + "/keys",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"code_challenge_methods_supported":      []string{"S256"},
	})
}

func (p *Provider) keys(w http.ResponseWriter, r *http.Request) {
	pub := p.key.PublicKey
	writeJSON(w, map[string]any{"keys": []map[string]any{{
		"kty": "RSA", "kid": "k1", "use": "sig", "alg": "RS256",
		"n": b64(pub.N.Bytes()), "e": b64(big.NewInt(int64(pub.E)).Bytes()),
	}}})
}

// authorize signs in whoever the provider is set to, at once, and sends the
// browser back with a code, as a provider does once someone has signed in.
func (p *Provider) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("client_id") != p.ClientID || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		http.Error(w, "bad authorization request", http.StatusBadRequest)
		return
	}
	redirect := q.Get("redirect_uri")
	back, err := url.Parse(redirect)
	if err != nil || redirect == "" {
		http.Error(w, "bad redirect_uri", http.StatusBadRequest)
		return
	}
	p.mu.Lock()
	sub := p.Subject
	if sub == "" {
		sub = "sub-" + strings.ToLower(p.Email)
	}
	claims := map[string]any{"email": p.Email, "name": p.Name, "sub": sub}
	if p.Verified != nil {
		claims["email_verified"] = p.Verified
	}
	for k, v := range p.Extra {
		claims[k] = v
	}
	code := randomString()
	p.codes[code] = grant{redirect: redirect, challenge: q.Get("code_challenge"), nonce: q.Get("nonce"), claims: claims}
	p.Logins++
	p.mu.Unlock()
	v := back.Query()
	v.Set("code", code)
	v.Set("state", q.Get("state"))
	back.RawQuery = v.Encode()
	http.Redirect(w, r, back.String(), http.StatusFound)
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	id, secret, ok := r.BasicAuth()
	if ok {
		id, _ = url.QueryUnescape(id)
		secret, _ = url.QueryUnescape(secret)
	} else {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	if id != p.ClientID || secret != p.ClientSecret {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_client", "error_description": "The client is not known, or its secret is wrong."})
		return
	}
	p.mu.Lock()
	g, ok := p.codes[r.PostForm.Get("code")]
	delete(p.codes, r.PostForm.Get("code"))
	p.mu.Unlock()
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if !ok || r.PostForm.Get("grant_type") != "authorization_code" || r.PostForm.Get("redirect_uri") != g.redirect || b64(sum[:]) != g.challenge {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant", "error_description": "The code, its redirect address or its verifier is wrong."})
		return
	}
	writeJSON(w, map[string]any{
		"access_token": randomString(), "token_type": "Bearer", "expires_in": 3600,
		"id_token": p.IDToken(g.nonce, g.claims),
	})
}

// IDToken is an ID token as the provider is set to make it, for nonce, with
// claims.
func (p *Provider) IDToken(nonce string, claims map[string]any) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	c := map[string]any{"iss": p.Issuer, "sub": "sub-" + strings.ToLower(p.Email), "aud": p.ClientID, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(), "nonce": nonce}
	for k, v := range claims {
		c[k] = v
	}
	if p.TokenIssuer != "" {
		c["iss"] = p.TokenIssuer
	}
	if p.Audience != nil {
		c["aud"] = p.Audience
	}
	if p.Expired {
		c["iat"], c["exp"] = now.Add(-2*time.Hour).Unix(), now.Add(-time.Hour).Unix()
	}
	if p.WrongNonce {
		c["nonce"] = "another"
	}
	key := p.key
	if p.OtherKey {
		key = p.other
	}
	head, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "k1", "typ": "JWT"})
	body, _ := json.Marshal(c)
	signing := b64(head) + "." + b64(body)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		panic(err)
	}
	return signing + "." + b64(sig)
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func randomString() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return b64(b)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
