package collabora

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseDiscovery(t *testing.T) {
	f, err := os.Open("testdata/discovery.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	info, err := ParseDiscovery(f)
	if err != nil {
		t.Fatal(err)
	}
	if info.Proof != nil || info.OldProof != nil {
		t.Error("proof keys from a discovery with none")
	}
	got := info.Actions
	const src = "http://192.168.1.35:9980/browser/38e5d6ebeb/cool.html?"
	for _, ext := range Extensions {
		a, ok := got[ext]
		if !ok || a.Edit != src || a.View != src {
			t.Errorf("%s: %+v", ext, a)
		}
	}
	// Actions named by type rather than extension, and others than edit and
	// view, are left out.
	if _, ok := got[""]; ok {
		t.Error("an action with no extension was kept")
	}
	if a := got["pptx"]; a.Edit != src {
		t.Errorf("pptx: %+v", a)
	}
	if _, err := ParseDiscovery(strings.NewReader("<wopi-discovery></wopi-discovery>")); err == nil {
		t.Error("an empty discovery was taken")
	}
	if _, err := ParseDiscovery(strings.NewReader("not xml")); err == nil {
		t.Error("something else was taken")
	}
	bad := `<wopi-discovery><net-zone><app name="x"><action name="edit" ext="docx" urlsrc="javascript:alert(1)"/></app></net-zone></wopi-discovery>`
	if _, err := ParseDiscovery(strings.NewReader(bad)); err == nil {
		t.Error("an urlsrc that is not http was taken")
	}
}

func TestDiscoveryIsKept(t *testing.T) {
	body, err := os.ReadFile("testdata/discovery.xml")
	if err != nil {
		t.Fatal(err)
	}
	asked, failing := 0, false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if r.URL.Path != "/hosting/discovery" || failing {
			http.Error(w, "no", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	d := NewDiscovery(srv.URL + "/")
	now := time.Now()
	d.now = func() time.Time { return now }
	for range 3 {
		if _, err := d.Actions(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if asked != 1 {
		t.Fatalf("asked %d times within the hour", asked)
	}
	now = now.Add(61 * time.Minute)
	failing = true
	if _, err := d.Actions(context.Background()); err == nil {
		t.Fatal("a failure was not passed on")
	}
	if _, err := d.Actions(context.Background()); err == nil || asked != 2 {
		t.Fatalf("a failure was not kept for a minute: %v, asked %d", err, asked)
	}
	failing = false
	now = now.Add(2 * time.Minute)
	if _, err := d.Actions(context.Background()); err != nil || asked != 3 {
		t.Fatalf("asked again: %v, %d", err, asked)
	}
}

// A caller that gives up neither spoils the fetch for the next nor holds
// it up, callers of the moment share one fetch, and a fetch that ran out of
// time is not kept.
func TestDiscoveryCallerGivesUp(t *testing.T) {
	body, err := os.ReadFile("testdata/discovery.xml")
	if err != nil {
		t.Fatal(err)
	}
	var asked atomic.Int32
	release := make(chan struct{})
	slow := atomic.Bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if slow.Load() {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
		<-release
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	d := NewDiscovery(srv.URL)

	ctx, cancel := context.WithCancel(context.Background())
	gaveUp := make(chan error, 1)
	go func() { _, err := d.Actions(ctx); gaveUp <- err }()
	for asked.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := <-gaveUp; !errors.Is(err, context.Canceled) {
		t.Fatalf("the caller that gave up got %v", err)
	}
	// The next caller joins the same fetch, which goes on.
	got := make(chan error, 1)
	go func() { _, err := d.Actions(context.Background()); got <- err }()
	close(release)
	if err := <-got; err != nil {
		t.Fatalf("after a caller gave up: %v", err)
	}
	if n := asked.Load(); n != 1 {
		t.Fatalf("asked %d times", n)
	}

	// A fetch that runs out of time is not kept.
	d2 := NewDiscovery(srv.URL)
	d2.timeout = 20 * time.Millisecond
	slow.Store(true)
	if _, err := d2.Actions(context.Background()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a slow Collabora: %v", err)
	}
	slow.Store(false)
	if _, err := d2.Actions(context.Background()); err != nil {
		t.Fatalf("a timeout was kept: %v", err)
	}
}

func TestActionURL(t *testing.T) {
	raw, err := ActionURL("http://collabora.internal:9980/browser/abc/cool.html?<ui=UI_LLCC&>", "https://office.example.com", LaunchParams{
		WOPISrc: "https://mila.example.com/wopi/files/f1", Lang: "en-US",
	})
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "https" || u.Host != "office.example.com" || u.Path != "/browser/abc/cool.html" {
		t.Errorf("address %s", raw)
	}
	q := u.Query()
	if q.Get("WOPISrc") != "https://mila.example.com/wopi/files/f1" || q.Get("lang") != "en-US" ||
		q.Get("closebutton") != "1" || q.Get("darkTheme") != "false" || q.Get("ui_defaults") != "SavedUIState=false" || strings.Contains(raw, "UI_LLCC") {
		t.Errorf("query %s", u.RawQuery)
	}
}

func TestTokens(t *testing.T) {
	key := []byte(strings.Repeat("k", 32))
	s, err := NewSigner(key)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	tok := Token{User: "u1", Session: "s1", Workspace: "w1", File: "f1", Write: true, Expires: now.Add(TokenLife)}
	raw := s.Sign(tok)

	got, err := s.Verify(raw, now)
	if err != nil || got.User != "u1" || got.Session != "s1" || got.Workspace != "w1" || got.File != "f1" || !got.Write || !got.Expires.Equal(tok.Expires) {
		t.Fatalf("verify: %+v, %v", got, err)
	}

	// A token for reading only says so.
	ro := tok
	ro.Write = false
	if got, err := s.Verify(s.Sign(ro), now); err != nil || got.Write {
		t.Fatalf("read only: %+v, %v", got, err)
	}

	if _, err := s.Verify(raw, now.Add(TokenLife)); err == nil {
		t.Error("an expired token was taken")
	}

	// Another key's token, and changed tokens, are refused.
	other, _ := NewSigner([]byte(strings.Repeat("o", 32)))
	if _, err := other.Verify(raw, now); err == nil {
		t.Error("another key's token was taken")
	}
	payload, sig, _ := strings.Cut(strings.TrimPrefix(raw, tokenPrefix), ".")
	for name, bad := range map[string]string{
		"empty":         "",
		"no prefix":     strings.TrimPrefix(raw, tokenPrefix),
		"no signature":  tokenPrefix + payload,
		"bad signature": tokenPrefix + payload + "." + strings.Repeat("A", len(sig)),
		"other file":    resign(t, raw, `"f":"f1"`, `"f":"f2"`),
		"other ws":      resign(t, raw, `"w":"w1"`, `"w":"w2"`),
		"other session": resign(t, raw, `"s":"s1"`, `"s":"s2"`),
		"no session":    s.Sign(Token{User: "u1", Workspace: "w1", File: "f1", Expires: now.Add(TokenLife)}),
		"write flag":    resign(t, s.Sign(ro), `"wr":false`, `"wr":true`),
		"later expiry":  resign(t, raw, `"exp":`, `"exp":9`),
	} {
		if _, err := s.Verify(bad, now); err == nil {
			t.Errorf("%s: taken", name)
		}
	}
	if _, err := NewSigner([]byte("short")); err == nil {
		t.Error("a short key was taken")
	}
}

// resign changes a token's payload and keeps its old signature.
func resign(t *testing.T, raw, from, to string) string {
	t.Helper()
	payload, sig, _ := strings.Cut(strings.TrimPrefix(raw, tokenPrefix), ".")
	body, err := decode(payload)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(body), from, to, 1)
	if changed == string(body) {
		t.Fatalf("%q not in %s", from, body)
	}
	return tokenPrefix + encode([]byte(changed)) + "." + sig
}

func TestAutosaves(t *testing.T) {
	a := NewAutosaves()
	now := time.Now()
	a.now = func() time.Time { return now }
	if a.Foldable("v1", "u1") {
		t.Fatal("an unknown version is foldable")
	}
	a.Made("v1", "u1", "")
	if !a.Foldable("v1", "u1") || a.Foldable("v1", "u2") {
		t.Fatal("only its maker's next autosave folds it")
	}
	now = now.Add(FoldWithin - time.Second)
	a.Made("v2", "u1", "v1")
	if a.Foldable("v1", "u1") {
		t.Fatal("a folded version is still remembered")
	}
	now = now.Add(FoldWithin)
	if a.Foldable("v2", "u1") {
		t.Fatal("an autosave older than the window folds")
	}
	a.Made("v3", "u1", "")
	if len(a.saves) != 1 {
		t.Fatalf("old autosaves are kept: %d", len(a.saves))
	}
	unlock := a.Lock("f1")
	done := make(chan struct{})
	go func() { defer close(done); a.Lock("f1")() }()
	select {
	case <-done:
		t.Fatal("a file's lock was taken twice")
	case <-time.After(20 * time.Millisecond):
	}
	a.Lock("f2")()
	unlock()
	<-done
	a.mu.Lock()
	left := len(a.files)
	a.mu.Unlock()
	if left != 0 {
		t.Fatalf("%d file locks kept after use", left)
	}
}

func TestCovers(t *testing.T) {
	for name, want := range map[string]bool{"a.docx": true, "B.XLSX": true, "c.ods": true, "d.pdf": false, "docx": false, "e.pptx": false} {
		if Covers(name) != want {
			t.Errorf("%s: %v", name, !want)
		}
	}
}

func decode(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(s) }
func encode(b []byte) string          { return base64.RawURLEncoding.EncodeToString(b) }
