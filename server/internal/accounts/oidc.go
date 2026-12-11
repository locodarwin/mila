package accounts

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/authz"
	"github.com/locodarwin/mila/server/internal/keyfile"
	"github.com/locodarwin/mila/server/internal/publicnet"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// Signing in with an organization: its OpenID Connect provider (Okta,
// Microsoft Entra ID, Google Workspace, Authentik or any other) signs people
// in who are on this Mila already, matched by the verified email address it
// gives. Decided by Shawn, 2026-11-30: existing people only, for now; and
// addresses at the organization's domains must sign in this way, so turning
// someone off there ends their access here, while everyone else keeps the
// email link.
//
// The address only finds the account. Which person may sign in to it is the
// provider's subject (the ID token's sub), which the account's first sign-in
// this way links it to (oidc_links), and from then on no other subject signs
// in to it, whatever address the provider gives: a provider that lets people
// change their own address, or an address passed on to someone new, would
// otherwise hand over the account. The first sign-in is trusted as it comes,
// since an account from before has nothing else to go on; an admin removes a
// link to let another subject in (UnlinkOrgAccount).
//
// The settings are an instance setting, the client secret sealed with the
// data directory's key. Each sign-in on its way is an oidc_signins row: the
// authorization code flow with PKCE, a state and a nonce, tied to the browser
// that began it by a cookie, so nobody can finish a sign-in of theirs in
// someone else's browser. An admin's Try signing in runs the same flow with
// the settings not yet saved, and saving asks for a try that worked, so a
// mistake can't lock anyone out.

const (
	// orgKey is the instance setting holding the settings, and what the
	// secret is sealed for.
	orgKey = "oidc"
	// orgSignInLifetime is how long someone has at the provider.
	orgSignInLifetime = 10 * time.Minute
	// orgTryCounts is how long a try that worked lets its settings be saved.
	orgTryCounts = time.Hour
	// orgProviderKept is how long the provider's discovery document is kept
	// for sign-ins; a try always reads it afresh.
	orgProviderKept = 10 * time.Minute
	// OrgCallbackPath is the sign-in address the provider sends people back
	// to, on this Mila: an app page that finishes the sign-in.
	OrgCallbackPath = "/auth/oidc/callback"
)

// OrgProviders are the kinds of provider the settings offer, with the name
// each goes by. The kind only changes the default button and, for Microsoft
// Entra ID, which claim says the address is verified.
var OrgProviders = map[string]string{
	"okta":      "Okta",
	"entra":     "Microsoft Entra ID",
	"google":    "Google Workspace",
	"authentik": "Authentik",
	"other":     "your organization",
}

// OrgSettings are the organization sign-in's settings as an admin enters
// them. Secret is a new client secret, or "" to keep the one saved; it is
// never given back. Domain is one or more domains, separated by commas or
// spaces.
type OrgSettings struct {
	Provider, Button, Issuer, ClientID, Secret, Domain string
}

// OrgSignIn is the organization sign-in as the admin page shows it.
type OrgSignIn struct {
	OrgSettings
	// SecretSaved says a client secret is saved; SecretProblem, that it
	// can't be opened here (the key that sealed it is missing or another).
	SecretSaved   bool
	SecretProblem string
	// ProviderProblem says why signing in this way is on but not enforced:
	// its provider is inside this server's network and the server doesn't
	// allow that (MILA_OIDC_ALLOW_PRIVATE).
	ProviderProblem string
	On              bool
	// Callback is the sign-in address to give the provider.
	Callback string
}

// OrgTrial is what a try found: the address the provider gave, its name for
// the person, and who that is on this Mila ("" for nobody).
type OrgTrial struct {
	Email, Name, Person string
	// MustUse says the address is at one of the domains being tried, so
	// its owner would sign in this way only.
	MustUse bool
}

// OrgFinish is a finished organization sign-in: a session and where to go,
// or for a try, what it found.
type OrgFinish struct {
	SignedIn *SignedIn
	Next     string
	Trial    *OrgTrial
}

// orgStored is the setting as stored.
type orgStored struct {
	Provider string   `json:"provider"`
	Button   string   `json:"button"`
	Issuer   string   `json:"issuer"`
	ClientID string   `json:"client_id"`
	Secret   string   `json:"secret"` // sealed
	Domains  []string `json:"domains"`
	On       bool     `json:"on"`
}

// orgConn is what the flow needs: the settings with the secret open.
type orgConn struct {
	Provider string   `json:"provider"`
	Button   string   `json:"button"`
	Issuer   string   `json:"issuer"`
	ClientID string   `json:"client_id"`
	Secret   string   `json:"secret"`
	Domains  []string `json:"domains"`
}

// fingerprint is the hash of what a try proves: the connection (issuer,
// client ID, secret), the kind of provider (which decides which claims are
// checked) and the domains (who signs in this way), in any order.
func (c orgConn) fingerprint() string {
	domains := slices.Clone(c.Domains)
	slices.Sort(domains)
	sum := sha256.Sum256([]byte(c.Issuer + "\x00" + c.ClientID + "\x00" + c.Secret + "\x00" + c.Provider + "\x00" + strings.Join(domains, ",")))
	return hex.EncodeToString(sum[:])
}

// orgProviders keeps providers' discovery documents (and with them their
// keys, which go-oidc fetches and refreshes) for sign-ins.
type orgProviders struct {
	client *http.Client
	// allowPrivate lets the provider be inside this server's network.
	allowPrivate bool
	mu           sync.Mutex
	kept         map[string]keptProvider
	// inside are the issuers whose provider was refused for an address
	// inside this server's network when Mila last checked the saved
	// settings: as it started, or as they were saved (see checkOrgReach).
	// Only the setting lets them through, which takes a restart.
	inside map[string]bool
	// told is when the admins were last told that a sign-in was refused
	// for reaching an issuer's provider inside this server's network.
	told map[string]time.Time
}

// note keeps whether reaching issuer's provider was refused for an address
// inside this server's network, as the saved settings were checked. Only
// that refusal counts, the connection's own check (publicnet.ErrRefused)
// and never words in an answer; any other failure (a provider that is
// down, slow or answers an error) changes nothing, and the organization's
// sign-in stays enforced.
func (o *orgProviders) note(issuer string, err error) {
	if err != nil && !errors.Is(err, publicnet.ErrRefused) {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.inside[issuer] = err != nil
}

func (o *orgProviders) isInside(issuer string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.inside[issuer]
}

// tellAgain says whether the admins should hear of a sign-in refused for
// issuer's provider being reached inside this server's network: once an
// hour at most, whoever keeps trying.
func (o *orgProviders) tellAgain(issuer string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if at, ok := o.told[issuer]; ok && time.Since(at) < time.Hour {
		return false
	}
	o.told[issuer] = time.Now()
	return true
}

type keptProvider struct {
	p  *oidc.Provider
	at time.Time
}

func newOrgProviders(client *http.Client, allowPrivate bool) *orgProviders {
	if client == nil && allowPrivate {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	if client == nil {
		client = publicClient()
	}
	return &orgProviders{client: client, allowPrivate: allowPrivate, kept: map[string]keptProvider{}, inside: map[string]bool{}, told: map[string]time.Time{}}
}

// publicClient reaches a provider only on the public internet. An admin
// who isn't the person running the server chooses the issuer, and the
// discovery document names the keys' address and the token endpoint, so
// none of them may be a way to send requests to what sits beside Mila on its
// network. Each connection's address is checked as it opens, after the name
// was looked up, and no redirect is followed, as for webhooks; and no proxy
// is used, whose address would be the one checked.
func publicClient() *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: publicnet.Control}
	return &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			DialContext:         dialer.DialContext,
			TLSHandshakeTimeout: 5 * time.Second,
			MaxIdleConns:        4,
			IdleConnTimeout:     90 * time.Second,
			ForceAttemptHTTP2:   true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// allowPrivateHint is how a provider inside this server's network is let
// through, for the admin.
const allowPrivateHint = "The server's MILA_OIDC_ALLOW_PRIVATE setting allows a provider there, such as your own Keycloak or Authentik."

// insideError is an address of the provider's refused for being inside
// this server's network, by its name or as an IP address written out.
type insideError struct{ what, address string }

func (e insideError) Error() string {
	return "the provider's " + e.what + ", " + clip(e.address, 200) + ", is inside this server's network"
}

func (e insideError) Unwrap() error { return publicnet.ErrRefused }

// refusedInside says an error is a connection refused for an address
// inside this server's network, even where a library kept only its words.
func refusedInside(err error) bool {
	return errors.Is(err, publicnet.ErrRefused) || strings.Contains(err.Error(), publicnet.ErrRefused.Error())
}

// get is issuer's provider, read afresh when fresh is set or the one kept is
// old.
func (o *orgProviders) get(ctx context.Context, issuer string, fresh bool) (*oidc.Provider, error) {
	o.mu.Lock()
	k, ok := o.kept[issuer]
	o.mu.Unlock()
	if ok && !fresh && time.Since(k.at) < orgProviderKept {
		return k.p, nil
	}
	p, err := oidc.NewProvider(oidc.ClientContext(ctx, o.client), issuer)
	if err != nil {
		return nil, err
	}
	o.mu.Lock()
	o.kept[issuer] = keptProvider{p: p, at: time.Now()}
	o.mu.Unlock()
	return p, nil
}

// loadOrg reads the stored settings; ok is false when there are none.
func (s *Service) loadOrg(ctx context.Context, q store.Queries) (orgStored, bool, error) {
	raw, err := q.GetInstanceSetting(ctx, orgKey)
	if errors.Is(err, sql.ErrNoRows) {
		return orgStored{}, false, nil
	}
	if err != nil {
		return orgStored{}, false, err
	}
	var o orgStored
	if err := json.Unmarshal([]byte(raw), &o); err != nil {
		return orgStored{}, false, fmt.Errorf("reading the organization sign-in's settings: %w", err)
	}
	return o, true, nil
}

// openSecret is the stored client secret, open; "" with a reason when it
// can't be opened here.
func (s *Service) openSecret(o orgStored) (string, string) {
	if o.Secret == "" {
		return "", ""
	}
	if s.cfg.Secrets == nil {
		return "", "This server has no key to open the client secret with."
	}
	plain, err := s.cfg.Secrets.Open(o.Secret, orgKey)
	if errors.Is(err, keyfile.ErrUnreadable) {
		return "", "The client secret was sealed with a key this Mila does not have (" + keyfile.Name + " in its data directory), as when the database is restored on another server. Enter it again."
	}
	if err != nil {
		return "", "The client secret can't be opened: " + err.Error()
	}
	return plain, ""
}

func (o orgStored) conn(secret string) orgConn {
	return orgConn{Provider: o.Provider, Button: o.Button, Issuer: o.Issuer, ClientID: o.ClientID, Secret: secret, Domains: o.Domains}
}

// SealedSample is one value Mila sealed in the database before it kept a
// check of its key (the organization sign-in's client secret, or an
// authenticator app's key), to tell at start whether secret.key is the one
// that sealed them. found is false when there is none.
func (s *Service) SealedSample(ctx context.Context) (keyfile.Sealed, bool, error) {
	o, ok, err := s.loadOrg(ctx, s.st)
	if err != nil {
		return keyfile.Sealed{}, false, err
	}
	if ok && keyfile.IsSealed(o.Secret) {
		return keyfile.Sealed{Value: o.Secret, Purpose: orgKey}, true, nil
	}
	apps, err := s.st.SampleAppSecret(ctx)
	if err != nil || len(apps) == 0 || !keyfile.IsSealed(apps[0].Secret) {
		return keyfile.Sealed{}, false, err
	}
	return keyfile.Sealed{Value: apps[0].Secret, Purpose: appSecretPurpose(apps[0].UserID)}, true, nil
}

// OrgButton is the words on the sign-in page's organization button, or ""
// when signing in with the organization is off or not enforced (orgBlocked).
func (s *Service) OrgButton(ctx context.Context) (string, error) {
	o, ok, err := s.loadOrg(ctx, s.st)
	if err != nil || !ok || !s.orgEnforced(o) {
		return "", err
	}
	return o.Button, nil
}

// orgMustUse says whether an address must sign in with the organization: it
// is on and enforced, and the address is at one of its domains. The
// button's words come with it, for the message.
func (s *Service) orgMustUse(ctx context.Context, email string) (string, bool, error) {
	o, ok, err := s.loadOrg(ctx, s.st)
	if err != nil || !ok || !s.orgEnforced(o) {
		return "", false, err
	}
	return o.Button, atDomain(email, o.Domains), nil
}

// orgBlocked says why signing in with the organization, though on, can't
// work on this server, or "": its provider is inside this server's network,
// by the issuer's name or address, or as Mila reached it when it last
// checked the saved settings (at start, or as they were saved), and the
// server doesn't allow that. Settings saved before Mila refused such
// providers do that after an upgrade, as do settings saved while the server
// allowed it; rather than lock everyone at the domains out, the
// organization's sign-in isn't enforced meanwhile (orgEnforced), and they
// sign in the other ways, until whoever runs the server allows it. A
// refusal as someone signs in changes none of this (see insideAtSignIn).
func (s *Service) orgBlocked(o orgStored) string {
	if !o.On || s.cfg.OIDCAllowPrivate {
		return ""
	}
	u, err := url.Parse(o.Issuer)
	if err != nil || !publicnet.InsideHost(u.Hostname()) && !s.org.isInside(o.Issuer) {
		return ""
	}
	return "Signing in with your organization is on, but its provider, " + clip(o.Issuer, 200) +
		", is inside this server's network, which Mila doesn't reach unless the server's MILA_OIDC_ALLOW_PRIVATE setting is on. Until it is, people at " +
		domainWords(o.Domains) + " sign in with the email link or a passkey instead, and the sign-in page has no button."
}

// orgEnforced says signing in with the organization is on and can work, so
// addresses at its domains must use it.
func (s *Service) orgEnforced(o orgStored) bool { return o.On && s.orgBlocked(o) == "" }

// CheckOrgProvider looks at the saved organization sign-in as Mila starts:
// when its provider is inside this server's network and the server doesn't
// allow that, it says so in the log, and the sign-in isn't enforced until
// it does. A provider that is refused only once Mila reaches it (a name
// that leads inside) is found by reading its settings.
func (s *Service) CheckOrgProvider(ctx context.Context) {
	o, ok, err := s.loadOrg(ctx, s.st)
	if err != nil || !ok || !o.On || s.cfg.OIDCAllowPrivate {
		return
	}
	if why := s.orgBlocked(o); why != "" {
		s.log.Error("organization sign-in: " + why)
		return
	}
	if s.checkOrgReach(ctx, o.Issuer) {
		s.log.Error("organization sign-in: " + s.orgBlocked(o))
	}
}

// checkOrgReach reads issuer's provider afresh, for the saved settings as
// Mila starts or as they are saved, and keeps whether it was refused for an
// address inside this server's network, which says so.
func (s *Service) checkOrgReach(ctx context.Context, issuer string) bool {
	_, err := s.orgProvider(ctx, issuer, true)
	s.org.note(issuer, err)
	return errors.Is(err, publicnet.ErrRefused)
}

// insideAtSignIn handles a sign-in whose provider was refused, as Mila
// reached it, for an address inside this server's network, though it
// wasn't when the saved settings were checked. That sign-in fails, and
// nothing else changes: the organization's sign-in stays enforced, since
// one answer of a name server's, perhaps someone else's doing, mustn't turn
// it off. The admins are told (once an hour at most), as is the log.
func (s *Service) insideAtSignIn(ctx context.Context, issuer string, err error) {
	if err == nil || !refusedInside(err) || s.org.allowPrivate {
		return
	}
	why := "Signing in with your organization failed just now: its provider, " + clip(issuer, 200) +
		", led inside this server's network as Mila reached it, which Mila doesn't do unless the server's MILA_OIDC_ALLOW_PRIVATE setting is on. " +
		"Signing in with it stays required for addresses at its domains, so they can't sign in while this lasts. If the provider is yours and inside the network, have whoever runs the server turn that setting on. " +
		"If not, the server's name lookups may have been tampered with."
	s.log.Error("organization sign-in: " + why)
	if s.org.tellAgain(issuer) {
		s.tellAdmins(ctx, "Signing in with your organization failed", why)
	}
}

func atDomain(email string, domains []string) bool {
	at := strings.LastIndexByte(email, '@')
	return at >= 0 && slices.Contains(domains, lowerASCII(email[at+1:]))
}

// useOrgError is the email link (or a passkey, how) refused to an address
// at the organization's domains (decision 3), with its own code so the app
// can point to the button.
func useOrgError(email, button, how string) error {
	domain := email[strings.LastIndexByte(email, '@')+1:]
	return &apperr.Error{
		Kind: Forbidden, Code: "use_organization",
		Message: "Addresses at " + domain + " sign in with their organization here, not " + how + ". Use the " + button + " button instead.",
	}
}

// domainWords names the domains in a sentence: "a.com", "a.com or b.com".
func domainWords(domains []string) string {
	switch len(domains) {
	case 0:
		return "the organization's domains"
	case 1:
		return domains[0]
	}
	return strings.Join(domains[:len(domains)-1], ", ") + " or " + domains[len(domains)-1]
}

var domainPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)

// cleanOrg checks settings an admin entered, and fills in the button's
// words when left empty. The secret is left as it came. allowPrivate lets
// the issuer be inside this server's network.
func cleanOrg(in OrgSettings, allowPrivate bool) (orgConn, error) {
	var c orgConn
	c.Provider = strings.TrimSpace(in.Provider)
	label, ok := OrgProviders[c.Provider]
	if !ok {
		return c, fail(Invalid, "Choose a provider from the list.")
	}
	if strings.TrimSpace(in.Button) == "" {
		in.Button = "Sign in with " + label
	}
	button, err := cleanName(in.Button, "The button's words")
	if err != nil {
		return c, err
	}
	if len([]rune(button)) > 60 {
		return c, fail(Invalid, "The button's words must be at most 60 characters")
	}
	c.Button = button
	c.Issuer = strings.TrimSpace(in.Issuer)
	if err := checkIssuer(c.Issuer, allowPrivate); err != nil {
		return c, err
	}
	c.ClientID = strings.TrimSpace(in.ClientID)
	if c.ClientID == "" || len(c.ClientID) > 255 || strings.ContainsFunc(c.ClientID, isControl) {
		return c, fail(Invalid, "Enter the client ID the provider gave, at most 255 characters.")
	}
	if len(in.Secret) > 1000 || strings.ContainsFunc(in.Secret, isControl) {
		return c, fail(Invalid, "That client secret is not one Mila can use.")
	}
	c.Secret = strings.TrimSpace(in.Secret)
	seen := map[string]bool{}
	for _, d := range strings.FieldsFunc(lowerASCII(in.Domain), func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n' }) {
		d = strings.TrimSuffix(strings.TrimPrefix(d, "@"), ".")
		if !domainPattern.MatchString(d) || len(d) > 253 {
			return c, fail(Invalid, "%q is not a domain, such as example.com.", d)
		}
		if !seen[d] {
			seen[d] = true
			c.Domains = append(c.Domains, d)
		}
	}
	if len(c.Domains) == 0 {
		return c, fail(Invalid, "Enter your organization's domain, such as example.com: only addresses there sign in this way.")
	}
	if len(c.Domains) > 20 {
		return c, fail(Invalid, "At most 20 domains.")
	}
	return c, nil
}

func isControl(r rune) bool { return r < 0x20 || r == 0x7f }

// checkIssuer wants an https address with no query or fragment; plain http
// only on this computer, where the tests' stand-in provider runs. Unless
// allowPrivate is set, an address inside this server's network is refused
// here when its name or IP address says so, and as the connection opens
// otherwise (publicClient).
func checkIssuer(raw string, allowPrivate bool) error {
	bad := fail(Invalid, "The issuer is the provider's https address, such as https://your-org.okta.com.")
	if raw == "" || len(raw) > 500 {
		return bad
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return bad
	}
	if !allowPrivate && publicnet.InsideHost(u.Hostname()) {
		return fail(Invalid, "The issuer, %s, is inside this server's network. %s", clip(raw, 200), allowPrivateHint)
	}
	if u.Scheme == "https" {
		return nil
	}
	if u.Scheme == "http" {
		host := u.Hostname()
		if ip := net.ParseIP(host); host == "localhost" || ip != nil && ip.IsLoopback() {
			return nil
		}
	}
	return bad
}

// OrgSignInSettings is the organization sign-in for the admin page.
func (s *Service) OrgSignInSettings(ctx context.Context, adminID string) (OrgSignIn, error) {
	if _, err := s.admin(ctx, s.st, adminID, authz.SetUpOrgSignIn); err != nil {
		return OrgSignIn{}, err
	}
	return s.orgSignInState(ctx)
}

func (s *Service) orgSignInState(ctx context.Context) (OrgSignIn, error) {
	out := OrgSignIn{Callback: s.cfg.BaseURL + OrgCallbackPath}
	o, ok, err := s.loadOrg(ctx, s.st)
	if err != nil || !ok {
		return out, err
	}
	out.Provider, out.Button, out.Issuer, out.ClientID = o.Provider, o.Button, o.Issuer, o.ClientID
	out.Domain = strings.Join(o.Domains, ", ")
	out.On = o.On
	out.SecretSaved = o.Secret != ""
	if out.SecretSaved {
		_, out.SecretProblem = s.openSecret(o)
	}
	out.ProviderProblem = s.orgBlocked(o)
	return out, nil
}

// withSavedSecret fills in the saved secret for settings that left it
// empty, only when they name the issuer and client ID it was saved with:
// otherwise the secret would go to another provider, or another app's
// sign-in would use it.
func (s *Service) withSavedSecret(ctx context.Context, c orgConn) (orgConn, error) {
	if c.Secret != "" {
		return c, nil
	}
	o, ok, err := s.loadOrg(ctx, s.st)
	if err != nil {
		return c, err
	}
	if !ok || o.Secret == "" {
		return c, fail(Invalid, "Enter the client secret the provider gave.")
	}
	if o.Issuer != c.Issuer || o.ClientID != c.ClientID {
		return c, fail(Invalid, "Enter the client secret again: the saved one goes only with the issuer and client ID it was saved with.")
	}
	secret, problem := s.openSecret(o)
	if problem != "" {
		return c, fail(Invalid, "%s", problem)
	}
	c.Secret = secret
	return c, nil
}

// orgOAuth is the OAuth side of a connection.
func (s *Service) orgOAuth(p *oidc.Provider, c orgConn) *oauth2.Config {
	return &oauth2.Config{
		ClientID: c.ClientID, ClientSecret: c.Secret, Endpoint: p.Endpoint(),
		RedirectURL: s.cfg.BaseURL + OrgCallbackPath,
		Scopes:      []string{oidc.ScopeOpenID, "email", "profile"},
	}
}

// providerProblem says why a provider's discovery document couldn't be used.
func providerProblem(issuer string, err error) string {
	var mismatch *oidc.IssuerMismatchError
	if errors.As(err, &mismatch) {
		return fmt.Sprintf("The provider at that address calls itself %s. Enter that as the issuer, exactly.", mismatch.Discovered)
	}
	var inside insideError
	if errors.As(err, &inside) {
		return "The provider's " + inside.what + ", " + clip(inside.address, 200) + ", is inside this server's network. " + allowPrivateHint
	}
	if refusedInside(err) {
		return "The issuer, " + clip(issuer, 200) + ", leads inside this server's network. " + allowPrivateHint
	}
	return fmt.Sprintf("Mila couldn't read the provider's settings from %s/.well-known/openid-configuration: %s", strings.TrimSuffix(issuer, "/"), shortError(err))
}

// statusLine is an HTTP status at the start of an error, as go-oidc puts
// one before the body of an answer it couldn't use.
var statusLine = regexp.MustCompile(`^[0-9]{3} [^:\n]*`)

// shortError is an error for the admin without whatever the provider's
// answer held: its status line, or the error's first line, cut short.
func shortError(err error) string {
	msg := err.Error()
	if m := statusLine.FindString(msg); m != "" {
		return m
	}
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		msg = msg[:i]
	}
	return clip(msg, 200)
}

// checkTokenEndpoint wants the provider's token endpoint, where the client
// secret goes, on the issuer's own host or over https.
func checkTokenEndpoint(issuer string, p *oidc.Provider) error {
	iss, err := url.Parse(issuer)
	if err != nil {
		return err
	}
	tok, err := url.Parse(p.Endpoint().TokenURL)
	if err != nil || tok.Host == "" {
		return errors.New("the provider names no token endpoint")
	}
	if tok.Scheme == "https" || tok.Scheme == iss.Scheme && strings.EqualFold(tok.Host, iss.Host) {
		return nil
	}
	return fmt.Errorf("the provider's token endpoint, %s, is neither https nor on the issuer's host, so Mila won't send it the client secret", clip(p.Endpoint().TokenURL, 200))
}

// checkInside refuses a provider whose discovery document names an address
// for its keys or token endpoint that is inside this server's network by
// its name or IP address, so the admin's try says which. A name looked up
// to an inside address is refused as the connection opens.
func checkInside(p *oidc.Provider) error {
	var named struct {
		Keys string `json:"jwks_uri"`
	}
	if err := p.Claims(&named); err != nil {
		return err
	}
	for _, e := range []insideError{{"token endpoint", p.Endpoint().TokenURL}, {"keys (jwks_uri)", named.Keys}} {
		if u, err := url.Parse(e.address); err == nil && publicnet.InsideHost(u.Hostname()) {
			return e
		}
	}
	return nil
}

// orgProvider is the issuer's provider, with its token endpoint checked,
// and unless the provider may be inside this server's network, the
// addresses its discovery document names.
func (s *Service) orgProvider(ctx context.Context, issuer string, fresh bool) (*oidc.Provider, error) {
	p, err := s.org.get(ctx, issuer, fresh)
	if err == nil {
		err = checkTokenEndpoint(issuer, p)
	}
	if err == nil && !s.org.allowPrivate {
		err = checkInside(p)
	}
	if err != nil {
		return nil, err
	}
	return p, nil
}

// begin makes the row for a sign-in on its way and the address at the
// provider to send the browser to, with the token for its cookie.
func (s *Service) begin(ctx context.Context, p *oidc.Provider, c orgConn, next string, trial string, trialHash string, by string) (string, string, error) {
	state, stateHash := newToken()
	browser, browserHash := newToken()
	nonce, _ := newToken()
	verifier := oauth2.GenerateVerifier()
	now := store.Now()
	row := sqlitedb.InsertOIDCSignInParams{
		StateHash: stateHash, BrowserHash: browserHash, Nonce: nonce, Verifier: verifier, Next: next,
		Trial: trial, TrialHash: trialHash, Now: now, ExpiresAt: now.Add(orgSignInLifetime),
	}
	if by != "" {
		row.UserID = sql.NullString{String: by, Valid: true}
	}
	if err := s.st.InsertOIDCSignIn(ctx, row); err != nil {
		return "", "", err
	}
	// Old rows go here rather than on a schedule: nothing else makes them.
	// A try's are kept as long as it lets its settings be saved.
	if err := s.st.PurgeOIDCSignIns(ctx, now.Add(-orgTryCounts-orgSignInLifetime)); err != nil {
		s.log.Warn("forgetting old organization sign-ins", "err", err)
	}
	return s.orgOAuth(p, c).AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), browser, nil
}

// nextBase stands for this site when a page to go to is resolved.
var nextBase = &url.URL{Scheme: "https", Host: "mila.invalid", Path: "/"}

// safeNextPath keeps a page to go to after signing in only when it is a path
// on this site: its path, query and fragment, else "/". It follows the rule
// of the app's safeNext, which resolves the address as the browser would
// follow it and wants it on the same site. Browsers drop a tab, CR or LF,
// read a backslash in the path as a slash, and resolve dot segments (%2e
// included) in ways Go's resolving does not copy, any of which can make a
// path start // and so name another host. So control characters are
// refused, and so is a path with an empty or dot segment once backslashes
// are read as slashes; no page of Mila's has one.
func safeNextPath(raw string) string {
	if !strings.HasPrefix(raw, "/") || len(raw) > 2000 || strings.ContainsFunc(raw, isControl) {
		return "/"
	}
	path := raw
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		path = raw[:i]
	}
	segments := strings.Split(strings.ReplaceAll(path, "\\", "/"), "/")[1:]
	for i, seg := range segments {
		seg = strings.ReplaceAll(strings.ToLower(seg), "%2e", ".")
		if (seg == "" && i < len(segments)-1) || seg == "." || seg == ".." {
			return "/"
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "/"
	}
	u = nextBase.ResolveReference(u)
	if u.Scheme != nextBase.Scheme || u.Host != nextBase.Host || u.User != nil {
		return "/"
	}
	out := u.RequestURI()
	if u.Fragment != "" {
		out += "#" + u.EscapedFragment()
	}
	return out
}

// BeginOrgSignIn starts signing someone in with the organization: the
// address at the provider to send their browser to, and the token for the
// cookie that ties the sign-in to that browser. next is where to go after.
func (s *Service) BeginOrgSignIn(ctx context.Context, next string) (string, string, error) {
	o, ok, err := s.loadOrg(ctx, s.st)
	if err != nil {
		return "", "", err
	}
	if !ok || !o.On {
		return "", "", fail(NotFound, "Signing in with your organization isn't set up on this Mila.")
	}
	secret, problem := s.openSecret(o)
	if problem != "" {
		s.log.Error("organization sign-in: " + problem)
		return "", "", fail(apperr.Unavailable, "Signing in with your organization isn't working on this Mila just now. Ask an admin of this Mila.")
	}
	c := o.conn(secret)
	p, err := s.orgProvider(ctx, c.Issuer, false)
	if err != nil {
		s.log.Warn("organization sign-in: reading the provider", "err", providerProblem(c.Issuer, err))
		s.insideAtSignIn(ctx, c.Issuer, err)
		return "", "", fail(apperr.Unavailable, "Mila couldn't reach your organization's sign-in just now. Try again in a minute, or ask an admin of this Mila.")
	}
	return s.begin(ctx, p, c, safeNextPath(next), "", "", "")
}

// TryOrgSignIn starts an admin's try of settings not yet saved: the whole
// sign-in, in a tab of its own, which ends by saying what it found instead
// of signing anyone in.
func (s *Service) TryOrgSignIn(ctx context.Context, adminID string, in OrgSettings) (string, string, error) {
	if _, err := s.admin(ctx, s.st, adminID, authz.SetUpOrgSignIn); err != nil {
		return "", "", err
	}
	if s.cfg.Secrets == nil {
		return "", "", fail(apperr.Unavailable, "This server has no key to seal the client secret with.")
	}
	c, err := cleanOrg(in, s.cfg.OIDCAllowPrivate)
	if err != nil {
		return "", "", err
	}
	if c, err = s.withSavedSecret(ctx, c); err != nil {
		return "", "", err
	}
	p, err := s.orgProvider(ctx, c.Issuer, true)
	if err != nil {
		return "", "", fail(Invalid, "%s", providerProblem(c.Issuer, err))
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return "", "", err
	}
	sealed, err := s.cfg.Secrets.Seal(string(raw), orgKey+".trial")
	if err != nil {
		return "", "", fmt.Errorf("sealing the settings tried: %w", err)
	}
	return s.begin(ctx, p, c, "", sealed, c.fingerprint(), adminID)
}

// orgRefusal is a sign-in that didn't finish: what the person is told,
// and for an admin's try, what went wrong in full.
type orgRefusal struct {
	person, admin string
}

// FinishOrgSignIn finishes a sign-in the provider sent back, with the state
// and code it gave and the browser's cookie. A sign-in finds the account by
// the verified address the provider gave, checks the provider's subject
// against the account's link (linkOrg) and starts their session; a try says
// what it found, for the admin signed in as viewer who began it, and links
// nothing.
func (s *Service) FinishOrgSignIn(ctx context.Context, state, code, browser, viewer string, c Client) (*OrgFinish, error) {
	expired := fail(Forbidden, "This sign-in has expired or was already used. Start again from the sign-in page.")
	if state == "" || code == "" || browser == "" {
		return nil, expired
	}
	row, err := s.st.UseOIDCSignIn(ctx, sqlitedb.UseOIDCSignInParams{StateHash: hashToken(state), Now: store.NullNow()})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, expired
	}
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare([]byte(hashToken(browser)), []byte(row.BrowserHash)) != 1 {
		return nil, expired
	}
	trying := row.Trial != ""
	var conn orgConn
	if trying {
		if !row.UserID.Valid || row.UserID.String != viewer {
			return nil, fail(Forbidden, "Only the admin who began this try can see how it went. Sign in as them in this browser.")
		}
		if _, err := s.admin(ctx, s.st, viewer, authz.SetUpOrgSignIn); err != nil {
			return nil, err
		}
		if s.cfg.Secrets == nil {
			return nil, fail(apperr.Unavailable, "This server has no key to open the settings tried with.")
		}
		plain, err := s.cfg.Secrets.Open(row.Trial, orgKey+".trial")
		if err != nil {
			return nil, fmt.Errorf("opening the settings tried: %w", err)
		}
		if err := json.Unmarshal([]byte(plain), &conn); err != nil {
			return nil, err
		}
	} else {
		o, ok, err := s.loadOrg(ctx, s.st)
		if err != nil {
			return nil, err
		}
		if !ok || !o.On {
			return nil, fail(Forbidden, "Signing in with your organization was turned off on this Mila meanwhile. Sign in another way.")
		}
		secret, problem := s.openSecret(o)
		if problem != "" {
			s.log.Error("organization sign-in: " + problem)
			return nil, fail(apperr.Unavailable, "Signing in with your organization isn't working on this Mila just now. Ask an admin of this Mila.")
		}
		conn = o.conn(secret)
	}
	email, name, subject, refused, err := s.orgIdentity(ctx, conn, code, row, trying)
	if err != nil {
		return nil, err
	}
	if refused != nil {
		if trying {
			return nil, fail(Invalid, "%s", refused.admin)
		}
		s.log.Info("organization sign-in refused", "why", refused.admin)
		return nil, fail(Forbidden, "%s", refused.person)
	}
	// Only addresses at the domains sign in this way: the button is no way
	// past the second step for anyone else (Shawn's decision, 2026-11-30).
	if !trying && !atDomain(email, conn.Domains) {
		return nil, &apperr.Error{Kind: Forbidden, Code: "outside_organization",
			Message: "This button is for addresses at " + domainWords(conn.Domains) + ". Sign in with the email link instead."}
	}
	user, err := s.st.GetUserByEmail(ctx, email)
	found := err == nil && !user.DeletedAt.Valid
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if trying {
		t := &OrgTrial{Email: email, Name: name, MustUse: atDomain(email, conn.Domains)}
		if found {
			t.Person = user.Name
		}
		if err := s.st.MarkOIDCTried(ctx, sqlitedb.MarkOIDCTriedParams{StateHash: hashToken(state), Now: store.NullNow(), Email: email}); err != nil {
			return nil, err
		}
		return &OrgFinish{Trial: t}, nil
	}
	if !found {
		return nil, &apperr.Error{Kind: Forbidden, Code: "not_invited",
			Message: "Nobody on this Mila has the address " + email + ". Ask someone here to invite you, then sign in again."}
	}
	if refused, err := s.linkOrg(ctx, user, conn, subject, c); err != nil {
		return nil, err
	} else if refused != nil {
		s.log.Warn("organization sign-in refused", "user", user.ID, "why", refused.admin)
		return nil, &apperr.Error{Kind: Forbidden, Code: "organization_account", Message: refused.person}
	}
	in, err := s.startSessionWith(ctx, user, c, MethodOrganization, conn.Button)
	if err != nil {
		return nil, err
	}
	return &OrgFinish{SignedIn: in, Next: safeNextPath(row.Next)}, nil
}

// linkOrg checks the provider's subject against the account's link under
// this connection, and links an account that has none yet. The first
// organization sign-in to an account is trusted as it comes (trust on first
// use): accounts from before links had nothing else to go on, and an
// invitation names only an address. From then on another subject is
// refused, and so is a subject linked to another account, whatever address
// the provider gives with it. A new link, or a refusal, goes in the
// account's security log.
//
// A connection (issuer and client ID) has links of its own, since some
// providers, Microsoft Entra ID among them, give each app its own subjects.
// So a new issuer or client ID starts afresh, every account's next sign-in
// linking it again; that is accepted, since only an admin with a recent
// sign-in and a try that worked can change them, and every admin is told.
// The old connection's links stay, and hold again if it comes back.
func (s *Service) linkOrg(ctx context.Context, user store.User, c orgConn, subject string, cl Client) (*orgRefusal, error) {
	var refused *orgRefusal
	err := s.st.InTx(ctx, func(q store.Queries) error {
		now := store.Now()
		made, err := q.LinkOIDCSubject(ctx, sqlitedb.LinkOIDCSubjectParams{
			UserID: user.ID, Issuer: c.Issuer, ClientID: c.ClientID, Subject: subject, Now: now,
		})
		if err != nil {
			return err
		}
		if made > 0 {
			_, err := record(ctx, q, user.ID, EventOrgLinked, MethodOrganization, c.Button, cl, false, now)
			return err
		}
		linked, err := q.GetOIDCLink(ctx, sqlitedb.GetOIDCLinkParams{UserID: user.ID, Issuer: c.Issuer, ClientID: c.ClientID})
		switch {
		case err == nil && linked == subject:
			return nil
		case err == nil:
			// Nothing about the account it is linked to goes to the person.
			refused = &orgRefusal{
				person: "The Mila account for " + user.Email + " signs in with another account at your organization, not this one, so Mila can't sign you in to it. Ask an admin of this Mila.",
				admin:  "The provider signed in the subject " + strconv.Quote(clip(subject, 100)) + " with the address " + user.Email + ", but that account here is linked to another subject there, so Mila refused it. If the account at the provider was made anew, or the address has passed to someone who should have this account, unlink it in Settings, Admin, Sign-in: the next sign-in links it again.",
			}
		case errors.Is(err, sql.ErrNoRows):
			// Not linked, so the subject is linked to another account.
			other := "another account"
			if id, err := q.GetOIDCLinkOwner(ctx, sqlitedb.GetOIDCLinkOwnerParams{Issuer: c.Issuer, ClientID: c.ClientID, Subject: subject}); err == nil {
				if u, err := q.GetUser(ctx, id); err == nil {
					other = "the account for " + u.Email
				}
			}
			refused = &orgRefusal{
				person: "Your account at your organization signs in to another account on this Mila, so it can't sign in to the one for " + user.Email + ". Ask an admin of this Mila.",
				admin:  "The provider gave the address " + user.Email + " for the subject " + strconv.Quote(clip(subject, 100)) + ", which is linked to " + other + " here, so Mila refused it: one account at the provider signs in to one account here. If it is the same person under a new address, unlink " + other + " in Settings, Admin, Sign-in, and the next sign-in links this one.",
			}
		default:
			return err
		}
		_, err = record(ctx, q, user.ID, EventOrgRefused, MethodOrganization, c.Button, cl, false, now)
		return err
	})
	return refused, err
}

// UnlinkOrgAccount removes an account's links to the organization's
// provider, as an admin, so that the next organization sign-in with its
// address links it again: for an account at the provider made anew, or an
// address passed on to someone who should have this account. It reopens
// the account to whoever signs in first with its address, so the handler
// asks for a recent sign-in. It goes in both people's security logs, and
// says whether there was a link.
func (s *Service) UnlinkOrgAccount(ctx context.Context, adminID, targetID string, c Client) (bool, error) {
	var n int64
	err := s.st.InTx(ctx, func(q store.Queries) error {
		actor, err := s.admin(ctx, q, adminID, authz.SetUpOrgSignIn)
		if err != nil {
			return err
		}
		target, err := liveUser(ctx, q, targetID)
		if err != nil {
			return err
		}
		if n, err = unlinkOrg(ctx, q, target, MethodAdmin, actor.Name, c); err != nil || n == 0 {
			return err
		}
		_, err = record(ctx, q, adminID, EventUnlinkedOrgOf, MethodAdmin, target.Name+" ("+target.Email+")", c, false, store.Now())
		return err
	})
	return n > 0, err
}

// UnlinkOrgAccountByEmail is UnlinkOrgAccount from the server's command
// line (`mila user unlink-organization`), for an admin refused by their
// own link, who can't reach the page. It says whether there was a link.
func (s *Service) UnlinkOrgAccountByEmail(ctx context.Context, rawEmail string) (store.User, bool, error) {
	email, err := normalizeEmail(rawEmail)
	if err != nil {
		return store.User{}, false, err
	}
	u, err := s.st.GetUserByEmail(ctx, email)
	if errors.Is(err, sql.ErrNoRows) || err == nil && u.DeletedAt.Valid {
		return u, false, fail(NotFound, "No user has the email %s.", email)
	}
	if err != nil {
		return u, false, err
	}
	var n int64
	err = s.st.InTx(ctx, func(q store.Queries) error {
		var err error
		n, err = unlinkOrg(ctx, q, u, MethodCommand, "", Client{})
		return err
	})
	return u, n > 0, err
}

// unlinkOrg removes the account's links, under every connection, noting
// it in their security log when there were any.
func unlinkOrg(ctx context.Context, q store.Queries, target store.User, method, by string, c Client) (int64, error) {
	n, err := q.DeleteUserOIDCLinks(ctx, target.ID)
	if err != nil || n == 0 {
		return n, err
	}
	_, err = record(ctx, q, target.ID, EventOrgUnlinked, method, by, c, false, store.Now())
	return n, err
}

// orgIdentity trades the code for tokens and checks the ID token: its
// issuer, audience, expiry and signature (go-oidc, against the provider's
// keys), its nonce, its subject, and a verified email address. It answers
// with the address, lowercased, the person's name there, and the subject.
func (s *Service) orgIdentity(ctx context.Context, c orgConn, code string, row sqlitedb.UseOIDCSignInRow, trying bool) (string, string, string, *orgRefusal, error) {
	broken := func(admin string) *orgRefusal {
		return &orgRefusal{person: "Your organization's sign-in didn't work with this Mila. Ask an admin of this Mila to look at its settings.", admin: admin}
	}
	p, err := s.orgProvider(ctx, c.Issuer, trying)
	if err != nil {
		if !trying {
			s.insideAtSignIn(ctx, c.Issuer, err)
		}
		return "", "", "", &orgRefusal{
			person: "Mila couldn't reach your organization's sign-in just now. Try again in a minute, or ask an admin of this Mila.",
			admin:  providerProblem(c.Issuer, err),
		}, nil
	}
	tok, err := s.orgOAuth(p, c).Exchange(oidc.ClientContext(ctx, s.org.client), code, oauth2.VerifierOption(row.Verifier))
	if err != nil {
		// What the provider said, without its answer's body.
		if refusedInside(err) {
			if !trying {
				s.insideAtSignIn(ctx, c.Issuer, err)
			}
			return "", "", "", broken("The provider's token endpoint, " + clip(p.Endpoint().TokenURL, 200) + ", leads inside this server's network. " + allowPrivateHint), nil
		}
		var re *oauth2.RetrieveError
		why := shortError(err)
		if errors.As(err, &re) {
			why = re.ErrorCode
			if re.ErrorDescription != "" {
				why += ": " + re.ErrorDescription
			}
			if why == "" && re.Response != nil {
				why = re.Response.Status
			}
		}
		return "", "", "", broken("The provider refused to finish the sign-in (" + clip(why, 300) + "). Check the client ID and secret, and that the sign-in address is the provider's redirect address."), nil
	}
	raw, _ := tok.Extra("id_token").(string)
	if raw == "" {
		return "", "", "", broken("The provider sent no ID token. Make the app there an OpenID Connect app, with the openid scope."), nil
	}
	idt, err := p.Verifier(&oidc.Config{ClientID: c.ClientID}).Verify(ctx, raw)
	if err != nil {
		if !trying {
			s.insideAtSignIn(ctx, c.Issuer, err)
		}
		return "", "", "", broken(tokenProblem(err)), nil
	}
	var claims struct {
		Email         string `json:"email"`
		EmailVerified any    `json:"email_verified"`
		DomainOwner   any    `json:"xms_edov"`
		HostedDomain  string `json:"hd"`
		Name          string `json:"name"`
		AZP           string `json:"azp"`
	}
	if err := idt.Claims(&claims); err != nil {
		return "", "", "", broken("The ID token's claims couldn't be read: " + err.Error()), nil
	}
	if subtle.ConstantTimeCompare([]byte(idt.Nonce), []byte(row.Nonce)) != 1 {
		return "", "", "", broken("The ID token isn't this sign-in's (its nonce is another)."), nil
	}
	if len(idt.Audience) > 1 && claims.AZP != c.ClientID {
		return "", "", "", broken("The ID token was given to another app (its azp isn't this client ID)."), nil
	}
	// The subject is who the person is at the provider, which their account
	// here is linked to; OpenID Connect keeps it to 255 ASCII characters.
	if idt.Subject == "" || len(idt.Subject) > 255 || !isASCII(idt.Subject) || strings.ContainsFunc(idt.Subject, isControl) {
		return "", "", "", broken("The ID token's subject (sub) is missing or isn't one OpenID Connect allows, at most 255 ASCII characters."), nil
	}
	if claims.Email == "" {
		return "", "", "", &orgRefusal{
			person: "Your organization's sign-in didn't give Mila your email address. Ask an admin of this Mila.",
			admin:  "The provider gave no email address. Let the app have the email scope, and give the people who use it an address.",
		}, nil
	}
	if !isASCII(claims.Email) {
		return "", "", "", &orgRefusal{
			person: "Your organization gave Mila an address with characters beyond plain letters and digits, which Mila doesn't sign in this way. Ask an admin of this Mila.",
			admin:  "The provider gave " + clip(claims.Email, 100) + ", which has characters beyond ASCII. Mila signs in only ASCII addresses this way, so that two addresses can't be taken for one.",
		}, nil
	}
	email, err := normalizeEmail(claims.Email)
	if err != nil {
		return "", "", "", broken("The provider gave " + clip(claims.Email, 100) + ", which isn't an email address."), nil
	}
	verified := isTrue(claims.EmailVerified) || c.Provider == "entra" && isTrue(claims.DomainOwner)
	if !verified {
		admin := "The provider didn't say it has verified " + email + " (email_verified), so Mila won't sign anyone in with it."
		if c.Provider == "entra" {
			admin = "Microsoft Entra ID doesn't say it owns the domain of " + email + ". Add the optional claim xms_edov to the app's ID token in Entra ID (Token configuration), so Mila can tell the address is verified."
		}
		return "", "", "", &orgRefusal{
			person: "Your organization hasn't verified the address " + email + ", so Mila can't sign you in with it. Ask your organization's admins to verify it.",
			admin:  admin,
		}, nil
	}
	// Google signs in any Google account, not only the Workspace's: its hd
	// claim says the account is one the Workspace manages.
	if c.Provider == "google" && !slices.Contains(c.Domains, lowerASCII(claims.HostedDomain)) {
		return "", "", "", &orgRefusal{
			person: "That Google account isn't one of your organization's Google Workspace accounts. Sign in with your organization's account, or with the email link.",
			admin:  "Google didn't say " + email + " is an account of a Workspace at " + domainWords(c.Domains) + " (its hd claim is " + strconv.Quote(clip(claims.HostedDomain, 100)) + "), so Mila won't sign it in.",
		}, nil
	}
	return email, clip(strings.TrimSpace(claims.Name), 100), idt.Subject, nil, nil
}

// isTrue takes a claim's true, which some providers send as a string.
func isTrue(v any) bool {
	switch v := v.(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(v, "true")
	}
	return false
}

// tokenProblem says why go-oidc refused an ID token, for the admin.
func tokenProblem(err error) string {
	var expired *oidc.TokenExpiredError
	msg := err.Error()
	switch {
	case refusedInside(err):
		return "Mila couldn't fetch the provider's keys: their address leads inside this server's network. " + allowPrivateHint
	case errors.As(err, &expired):
		return "The ID token had expired (at " + expired.Expiry.UTC().Format(time.RFC3339) + "). Check that this server's clock and the provider's are right."
	case strings.Contains(msg, "issued by a different provider"):
		return "The ID token was issued by another issuer than the one entered: " + msg + "."
	case strings.Contains(msg, "expected audience"):
		return "The ID token is for another app (its audience isn't this client ID): " + msg + "."
	case strings.Contains(msg, "signature"):
		return "The ID token's signature doesn't match the provider's keys: " + msg + "."
	}
	return "The ID token was refused: " + msg + "."
}

// SaveOrgSignIn saves the settings and turns signing in with the
// organization on. Turning it on, or changing what it connects to or who
// signs in with it, needs a try of these settings that worked, by this
// admin in the last hour; and when the admin's own address is at one of
// the domains, a try that signed in the admin, since from then on they sign
// in this way only. keep is the admin's own session, which stays when the
// sessions of the people at the domains end (see storeOrg).
func (s *Service) SaveOrgSignIn(ctx context.Context, adminID, keep string, in OrgSettings, c Client) (OrgSignIn, error) {
	admin, err := s.admin(ctx, s.st, adminID, authz.SetUpOrgSignIn)
	if err != nil {
		return OrgSignIn{}, err
	}
	if s.cfg.Secrets == nil {
		return OrgSignIn{}, fail(apperr.Unavailable, "This server has no key to seal the client secret with.")
	}
	conn, err := cleanOrg(in, s.cfg.OIDCAllowPrivate)
	if err != nil {
		return OrgSignIn{}, err
	}
	if conn, err = s.withSavedSecret(ctx, conn); err != nil {
		return OrgSignIn{}, err
	}
	cur, had, err := s.loadOrg(ctx, s.st)
	if err != nil {
		return OrgSignIn{}, err
	}
	same := false
	if had && cur.On {
		secret, problem := s.openSecret(cur)
		same = problem == "" && cur.conn(secret).fingerprint() == conn.fingerprint()
	}
	mine := atDomain(admin.Email, conn.Domains)
	if !same || mine && !atDomain(admin.Email, cur.Domains) {
		tried, err := s.st.ListOIDCTries(ctx, sqlitedb.ListOIDCTriesParams{
			UserID: sql.NullString{String: adminID, Valid: true}, TrialHash: conn.fingerprint(), Since: sql.NullTime{Time: store.Now().Add(-orgTryCounts), Valid: true},
		})
		if err != nil {
			return OrgSignIn{}, err
		}
		if len(tried) == 0 {
			return OrgSignIn{}, &apperr.Error{Kind: Conflict, Code: "try_first",
				Message: "Try signing in with these settings first, so a mistake can't lock anyone out. Then save."}
		}
		if mine && !slices.Contains(tried, admin.Email) {
			return OrgSignIn{}, &apperr.Error{Kind: Conflict, Code: "try_first",
				Message: "Your own address is at " + admin.Email[strings.LastIndexByte(admin.Email, '@')+1:] + ", so from now on you'll sign in this way. Try signing in as yourself first, so a mistake can't lock you out. Then save."}
		}
	}
	sealed, err := s.cfg.Secrets.Seal(conn.Secret, orgKey)
	if err != nil {
		return OrgSignIn{}, fmt.Errorf("sealing the client secret: %w", err)
	}
	stored := orgStored{Provider: conn.Provider, Button: conn.Button, Issuer: conn.Issuer, ClientID: conn.ClientID,
		Secret: sealed, Domains: conn.Domains, On: true}
	if err := s.storeOrg(ctx, stored, admin, keep, conn.Button, MethodAdmin, c); err != nil {
		return OrgSignIn{}, err
	}
	// The saved settings are checked again here, as at start: whether its
	// provider is reached inside this server's network decides, until the
	// next check, whether the sign-in is enforced (orgBlocked).
	if !s.cfg.OIDCAllowPrivate {
		s.checkOrgReach(ctx, stored.Issuer)
	}
	return s.orgSignInState(ctx)
}

// storeOrg writes the settings and notes the change in the log of whoever
// made it (by, the zero user for the command at the server). Turned on, or
// with other domains, it ends the sessions of the people at its domains
// made any other way, but the acting admin's own (keep): those sign in
// with it from now on. Every admin is emailed when it is turned on or off,
// or what it connects to or who signs in with it changes.
func (s *Service) storeOrg(ctx context.Context, o orgStored, by store.User, keep, detail, method string, c Client) error {
	raw, err := json.Marshal(o)
	if err != nil {
		return err
	}
	var was orgStored
	var ended []string
	err = s.st.InTx(ctx, func(q store.Queries) error {
		var err error
		if was, _, err = s.loadOrg(ctx, q); err != nil {
			return err
		}
		if err := q.UpsertInstanceSetting(ctx, sqlitedb.UpsertInstanceSettingParams{Key: orgKey, Value: string(raw), UpdatedAt: store.Now()}); err != nil {
			return err
		}
		if err := forgetOrgDays(ctx, q, was, o); err != nil {
			return err
		}
		if o.On && (!was.On || !slices.Equal(was.Domains, o.Domains)) {
			if ended, err = endOrgSessions(ctx, q, o, keep, c); err != nil {
				return err
			}
		}
		if by.ID == "" {
			return nil
		}
		_, err = record(ctx, q, by.ID, EventOrgSignInChanged, method, detail, c, false, store.Now())
		return err
	})
	if err != nil {
		return err
	}
	for _, id := range ended {
		s.events.SessionEnded(id)
	}
	who := "Someone at the server Mila runs on"
	if by.ID != "" {
		who = by.Name + ", an admin of Mila,"
	}
	var subject, what string
	switch {
	case o.On && !was.On:
		subject = "Signing in with your organization was turned on"
		what = who + " turned on signing in with your organization (" + o.Button + ", " + o.Issuer + ") for addresses at " + domainWords(o.Domains) + ". From now on they sign in with it only."
	case !o.On && was.On:
		subject = "Signing in with your organization was turned off"
		what = who + " turned off signing in with your organization. Addresses at " + domainWords(was.Domains) + " sign in by email link again."
	case o.On && (o.Issuer != was.Issuer || o.ClientID != was.ClientID || !slices.Equal(o.Domains, was.Domains)):
		subject = "Signing in with your organization was changed"
		what = who + " changed signing in with your organization: it now uses " + o.Issuer + " with the client ID " + o.ClientID + ", for addresses at " + domainWords(o.Domains) + " (before, " + was.Issuer + " with " + was.ClientID + ", for " + domainWords(was.Domains) + ")."
	default:
		return nil
	}
	s.tellAdmins(ctx, subject, what)
	return nil
}

// endOrgSessions ends the sessions of everyone at the organization's
// domains made any other way than by signing in with it (an email link or
// a passkey from before), but keep, noting it in their security logs. It
// returns the sessions that ended. API tokens keep working: agents use
// them, and an admin removes a departed person's in Mila.
func endOrgSessions(ctx context.Context, q store.Queries, o orgStored, keep string, c Client) ([]string, error) {
	users, err := q.ListLiveUsers(ctx)
	if err != nil {
		return nil, err
	}
	now := store.Now()
	var ended []string
	for _, u := range users {
		if !atDomain(u.Email, o.Domains) {
			continue
		}
		ids, err := q.RevokeUserSessionsByOthers(ctx, sqlitedb.RevokeUserSessionsByOthersParams{
			UserID: u.ID, Now: sql.NullTime{Time: now, Valid: true}, Method: MethodOrganization, Keep: keep,
		})
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			continue
		}
		ended = append(ended, ids...)
		if _, err := record(ctx, q, u.ID, EventSignedOut, MethodOrganization, o.Button, c, false, now); err != nil {
			return nil, err
		}
	}
	return ended, nil
}

// forgetOrgDays clears the days to set up a second step of everyone at the
// organization's domains, before and after a change. While it is on they
// sign in with it and a second step rule asks nothing of them (see
// SecondStepRule.appliesTo); days begun before then would otherwise end
// the moment it is turned off, refusing them the email link they were
// just given back. Their days begin afresh at their next email link.
func forgetOrgDays(ctx context.Context, q store.Queries, was, now orgStored) error {
	var domains []string
	if was.On {
		domains = append(domains, was.Domains...)
	}
	if now.On {
		domains = append(domains, now.Domains...)
	}
	if len(domains) == 0 {
		return nil
	}
	users, err := q.ListLiveUsers(ctx)
	if err != nil {
		return err
	}
	for _, u := range users {
		if atDomain(u.Email, domains) {
			if err := q.DeleteUserSecondStepDue(ctx, u.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// TurnOffOrgSignIn turns signing in with the organization off, keeping its
// settings to turn on again. Everyone at its domains gets the email link
// back. adminID is "" for the command at the server, which needs no admin
// and is the way back in when the provider is what fails. It says whether
// it was on.
func (s *Service) TurnOffOrgSignIn(ctx context.Context, adminID string, c Client) (bool, error) {
	method := MethodCommand
	var by store.User
	if adminID != "" {
		var err error
		if by, err = s.admin(ctx, s.st, adminID, authz.SetUpOrgSignIn); err != nil {
			return false, err
		}
		method = MethodAdmin
	}
	o, ok, err := s.loadOrg(ctx, s.st)
	if err != nil || !ok || !o.On {
		return false, err
	}
	o.On = false
	return true, s.storeOrg(ctx, o, by, "", "", method, c)
}

// OrgSignInStatus is the organization sign-in for the command at the server.
func (s *Service) OrgSignInStatus(ctx context.Context) (OrgSignIn, error) {
	return s.orgSignInState(ctx)
}
