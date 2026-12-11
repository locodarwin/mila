package accounts_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/keyfile"
	"github.com/locodarwin/mila/server/internal/oidctest"
	"github.com/locodarwin/mila/server/internal/publicnet"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// lockedLog is a log a test can read while the service writes to it.
type lockedLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// failing is a way to the provider that always fails with err.
type failing struct{ err error }

func (f failing) RoundTrip(*http.Request) (*http.Response, error) { return nil, f.err }

// answering is a way to the provider that always answers 500 with body.
type answering struct{ body string }

func (a answering) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 500, Status: "500 Internal Server Error", Body: io.NopCloser(strings.NewReader(a.body)),
		Header: http.Header{}, Request: r}, nil
}

func orgServiceWith(t *testing.T, d *db.DB, keys string, allowPrivate bool, client *http.Client, log io.Writer) *fixture {
	t.Helper()
	st := store.New(d)
	box := &outbox{}
	svc, err := accounts.New(st, box, slog.New(slog.NewTextHandler(log, nil)), accounts.Config{
		BaseURL: "http://localhost:8080", Origin: "http://localhost:8080", RPID: "localhost",
		Secrets: keyfile.At(keys), OIDCAllowPrivate: allowPrivate, OIDCClient: client,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{svc: svc, st: st, d: d, mail: box}
}

// Settings saved while a provider inside this server's network was allowed
// (or before Mila refused them) would lock everyone at the domains out
// once it isn't: the button can't work, and the email link and passkeys
// refuse them. So while the provider is refused for being inside, the
// organization's sign-in isn't enforced, the log says why at start, and
// so does Settings, Admin, Sign-in.
func TestOrgSignInNotEnforcedWhileItsProviderIsInside(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		keys := t.TempDir()
		allowed := orgService(t, d, keys, true)
		p := oidctest.New(t) // on 127.0.0.1
		owner := allowed.setup(t)
		turnOn(t, allowed, p, *owner, orgSettings(p, "acme.test"))
		wantCode(t, allowed.svc.RequestMagicLink(ctx, "dana@acme.test", accounts.Client{}), "use_organization")

		log := &lockedLog{}
		f := orgServiceWith(t, d, keys, false, nil, log)
		f.svc.CheckOrgProvider(ctx)
		if !strings.Contains(log.String(), "MILA_OIDC_ALLOW_PRIVATE") || !strings.Contains(log.String(), "level=ERROR") {
			t.Fatalf("log = %q", log.String())
		}
		if err := f.svc.RequestMagicLink(ctx, "dana@acme.test", accounts.Client{}); err != nil {
			t.Fatalf("email link while the provider is refused: %v", err)
		}
		if b, err := f.svc.OrgButton(ctx); err != nil || b != "" {
			t.Fatalf("button = %q, %v", b, err)
		}
		state, err := f.svc.OrgSignInSettings(ctx, owner.User.ID)
		if err != nil || !state.On || !strings.Contains(state.ProviderProblem, "MILA_OIDC_ALLOW_PRIVATE") {
			t.Fatalf("settings = %+v, %v", state, err)
		}
		// Allowed again, it is enforced again, with nothing to say.
		if state, _ := allowed.svc.OrgSignInSettings(ctx, owner.User.ID); state.ProviderProblem != "" {
			t.Fatalf("problem while allowed: %q", state.ProviderProblem)
		}
	})
}

// A provider by a name on the internet is refused only as Mila reaches it,
// when the name leads inside. Only that refusal stops the organization's
// sign-in being enforced: a provider that is down, or answers an error
// with any words, leaves it enforced, so nobody outside can make the
// domains' addresses sign in another way.
func TestOrgSignInFallbackOnlyForAnInsideRefusal(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		keys := t.TempDir()
		f := orgServiceWith(t, d, keys, false, nil, io.Discard)
		owner := f.setup(t)
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		must(f.st.UpsertInstanceSetting(ctx, sqlitedb.UpsertInstanceSettingParams{Key: "oidc", UpdatedAt: store.Now(),
			Value: `{"provider":"okta","button":"Sign in with Acme","issuer":"https://sso.acme.example","client_id":"mila","secret":"","domains":["acme.test"],"on":true}`}))

		for name, client := range map[string]*http.Client{
			"down":                      {Transport: failing{errors.New("dial tcp: i/o timeout")}},
			"an error naming a refusal": {Transport: answering{"refused address"}},
		} {
			svc := orgServiceWith(t, d, keys, false, client, io.Discard).svc
			svc.CheckOrgProvider(ctx)
			if _, _, err := svc.BeginOrgSignIn(ctx, "/"); err == nil {
				t.Fatalf("%s: began", name)
			}
			wantCode(t, svc.RequestMagicLink(ctx, "dana@acme.test", accounts.Client{}), "use_organization")
			if state, _ := svc.OrgSignInSettings(ctx, owner.User.ID); state.ProviderProblem != "" {
				t.Fatalf("%s: %q", name, state.ProviderProblem)
			}
		}

		// The name leads inside: refused as the connection opens.
		log := &lockedLog{}
		inside := orgServiceWith(t, d, keys, false, &http.Client{Transport: failing{publicnet.ErrRefused}}, log)
		inside.svc.CheckOrgProvider(ctx)
		if !strings.Contains(log.String(), "MILA_OIDC_ALLOW_PRIVATE") {
			t.Fatalf("log = %q", log.String())
		}
		if err := inside.svc.RequestMagicLink(ctx, "dana@acme.test", accounts.Client{}); err != nil {
			t.Fatalf("email link: %v", err)
		}
		if state, _ := inside.svc.OrgSignInSettings(ctx, owner.User.ID); !strings.Contains(state.ProviderProblem, "sso.acme.example") {
			t.Fatalf("problem = %q", state.ProviderProblem)
		}
	})
}

// switching is a way to the provider whose failure can change.
type switching struct {
	mu  sync.Mutex
	err error
}

func (s *switching) set(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
}

func (s *switching) RoundTrip(*http.Request) (*http.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return nil, s.err
}

// Once the saved settings were checked (at start, or as they were saved),
// a refusal for an inside address as someone signs in fails that sign-in
// and tells the admins, once an hour at most, but leaves the organization's
// sign-in enforced: whoever can make the server's name lookups answer with
// an inside address for a moment mustn't be able to turn it off.
func TestOrgSignInStaysEnforcedAfterARefusalAtSignIn(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		keys := t.TempDir()
		way := &switching{err: errors.New("dial tcp: i/o timeout")}
		log := &lockedLog{}
		f := orgServiceWith(t, d, keys, false, &http.Client{Transport: way}, log)
		owner := f.setup(t)
		if err := f.st.UpsertInstanceSetting(ctx, sqlitedb.UpsertInstanceSettingParams{Key: "oidc", UpdatedAt: store.Now(),
			Value: `{"provider":"okta","button":"Sign in with Acme","issuer":"https://sso.acme.example","client_id":"mila","secret":"","domains":["acme.test"],"on":true}`}); err != nil {
			t.Fatal(err)
		}
		f.svc.CheckOrgProvider(ctx) // down as Mila starts: enforced

		way.set(publicnet.ErrRefused)
		sent := f.mail.count()
		for range 2 {
			if _, _, err := f.svc.BeginOrgSignIn(ctx, "/"); err == nil {
				t.Fatal("began a sign-in with the provider refused")
			}
		}
		wantCode(t, f.svc.RequestMagicLink(ctx, "dana@acme.test", accounts.Client{}), "use_organization")
		if b, err := f.svc.OrgButton(ctx); err != nil || b != "Sign in with Acme" {
			t.Fatalf("button = %q, %v", b, err)
		}
		if state, _ := f.svc.OrgSignInSettings(ctx, owner.User.ID); state.ProviderProblem != "" {
			t.Fatalf("problem = %q", state.ProviderProblem)
		}
		if f.mail.count() != sent+1 {
			t.Fatalf("%d emails to the admins, want 1", f.mail.count()-sent)
		}
		if m := f.mail.sent[sent]; m.To != "shawn@example.com" || !strings.Contains(m.Text, "sso.acme.example") || !strings.Contains(m.Text, "MILA_OIDC_ALLOW_PRIVATE") {
			t.Fatalf("the admins' email = %+v", m)
		}
		if !strings.Contains(log.String(), "level=ERROR") {
			t.Fatalf("log = %q", log.String())
		}

		// Checked again as Mila starts, the provider refused then is a saved
		// private one: not enforced, so nobody is locked out.
		f.svc.CheckOrgProvider(ctx)
		if err := f.svc.RequestMagicLink(ctx, "dana@acme.test", accounts.Client{}); err != nil {
			t.Fatalf("email link once the start's check found it inside: %v", err)
		}
	})
}
