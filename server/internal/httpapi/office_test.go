package httpapi

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"
	"github.com/locodarwin/mila/server/internal/dbtest"
)

const (
	testBoot = "\nimport init from './w-0123456789abcdef.js';\n"
	testWasm = "\x00asm the editor"
)

// installEditor puts a stand-in WordCraft where mila office install would.
func installEditor(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	app := filepath.Join(dir, "wordcraft")
	index := `<!DOCTYPE html><html><head><script type="module">` + testBoot + `</script>` +
		`<script src="./x.js"></script></head><body></body></html>`
	gz := func(s string) string {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		_, _ = io.WriteString(zw, s)
		_ = zw.Close()
		return buf.String()
	}
	br := func(s string) string {
		var buf bytes.Buffer
		bw := brotli.NewWriter(&buf)
		_, _ = io.WriteString(bw, s)
		_ = bw.Close()
		return buf.String()
	}
	// The scripts have no brotli copy, as in an install from before Mila
	// kept them.
	for name, body := range map[string]string{
		"index.html":                          index,
		"version":                             "0.20.1\n",
		"w-0123456789abcdef_bg.wasm.gz":       gz(testWasm),
		"w-0123456789abcdef_bg.wasm.br":       br(testWasm),
		"w-0123456789abcdef.js.gz":            gz("export default 1"),
		"snippets/e-0123456789abcdef/a.js.gz": gz("x"),
		"NOTICE":                              "notice",
	} {
		p := filepath.Join(app, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func getFrom(h http.Handler, host, target string, header map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, target, nil)
	r.Host = host
	for k, v := range header {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestOfficeSite(t *testing.T) {
	const mila, editors = "https://mila.example", "https://office.mila.example"
	s, err := NewOfficeSite(installEditor(t), editors, mila)
	if err != nil {
		t.Fatal(err)
	}
	if v := s.Versions(); len(v) != 1 || v["wordcraft"] != "0.20.1" {
		t.Fatalf("versions %v", v)
	}
	get := func(target string, gz bool) *httptest.ResponseRecorder {
		h := map[string]string{}
		if gz {
			h["Accept-Encoding"] = "gzip, br"
		}
		return getFrom(s, "office.mila.example", target, h)
	}

	// The relay: framed by Mila alone, framing the editors' folders alone.
	w := get("/relay.html?app=wordcraft&author=Ada", true)
	csp := w.Header().Get("Content-Security-Policy")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `<meta name="mila-origin" content="https://mila.example">`) {
		t.Fatalf("relay: %d %q", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `const SET = { showDiscord: 'false', fontDownloadNotice: 'false', theme: '"light"' };`) {
		t.Error("the relay doesn't turn off WordCraft's community button and missing fonts notice, or hold it light")
	}
	if !strings.Contains(w.Body.String(), "'Mailings', 'Developer', 'Citations', 'Help'") {
		t.Error("the relay doesn't hide WordCraft's tabs")
	}
	for _, want := range []string{
		"default-src 'none'",
		"script-src " + cspHash([]byte(relayScript)) + ";",
		"frame-src https://office.mila.example/wordcraft/ https://office.mila.example/gridcraft/;",
		"frame-ancestors https://mila.example",
	} {
		if !strings.Contains(csp, want) {
			t.Errorf("the relay's policy %q lacks %q", csp, want)
		}
	}
	if !strings.HasSuffix(csp, "frame-ancestors https://mila.example") {
		t.Errorf("the relay may be framed by more than Mila: %q", csp)
	}
	if !strings.Contains(w.Body.String(), "<script>"+relayScript+"</script>") ||
		!strings.Contains(w.Body.String(), "<style>"+relayStyle+"</style>") {
		t.Error("the relay's script or style is not the one hashed")
	}

	w = get("/wordcraft?host=parent&author=A", false)
	if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/wordcraft/?host=parent&author=A" {
		t.Fatalf("no slash: %d to %q", w.Code, w.Header().Get("Location"))
	}

	w = get("/wordcraft/?host=parent", true)
	csp = w.Header().Get("Content-Security-Policy")
	for _, want := range []string{
		"default-src 'none'",
		"script-src https://office.mila.example/wordcraft/ 'wasm-unsafe-eval' " + cspHash([]byte(testBoot)) + ";",
		"connect-src https://office.mila.example/wordcraft/;",
		"frame-ancestors https://office.mila.example https://mila.example",
	} {
		if !strings.Contains(csp, want) {
			t.Errorf("the editor's policy %q lacks %q", csp, want)
		}
	}
	if w.Code != http.StatusOK || strings.Count(csp, "sha256-") != 1 || w.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("editor page: %d %v", w.Code, w.Header())
	}

	w = get("/wordcraft/w-0123456789abcdef_bg.wasm", true)
	if w.Code != http.StatusOK || w.Header().Get("Content-Encoding") != "br" ||
		w.Header().Get("Content-Type") != "application/wasm" ||
		w.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("wasm: %d %v", w.Code, w.Header())
	}
	if b, err := io.ReadAll(brotli.NewReader(w.Body)); err != nil || string(b) != testWasm {
		t.Fatalf("the brotli wasm unpacks to %q, %v", b, err)
	}
	w = getFrom(s, "office.mila.example", "/wordcraft/w-0123456789abcdef_bg.wasm", map[string]string{"Accept-Encoding": "gzip"})
	if w.Code != http.StatusOK || w.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("wasm to a browser without brotli: %d %v", w.Code, w.Header())
	}
	if w = get("/wordcraft/w-0123456789abcdef.js", true); w.Code != http.StatusOK || w.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("a script with no brotli copy: %d %v", w.Code, w.Header())
	}
	w = get("/wordcraft/w-0123456789abcdef_bg.wasm", false)
	if w.Code != http.StatusOK || w.Header().Get("Content-Encoding") != "" || w.Body.String() != testWasm {
		t.Fatalf("wasm without gzip: %d %v %q", w.Code, w.Header(), w.Body.String())
	}
	if w = get("/wordcraft/snippets/e-0123456789abcdef/a.js", true); w.Code != http.StatusOK ||
		!strings.HasPrefix(w.Header().Get("Content-Type"), "text/javascript") {
		t.Fatalf("snippet: %d %v", w.Code, w.Header())
	}
	for _, missing := range []string{
		"/", "/index.html", "/api/v1/instance", "/healthz", "/wordcraft/nothing.wasm",
		"/wordcraft/../gridcraft/index.html", "/gridcraft/", "/other/",
	} {
		w = get(missing, true)
		if w.Code != http.StatusNotFound || w.Header().Get("Content-Security-Policy") != officeNone {
			t.Errorf("%s: %d, %q; want 404 under the closed policy", missing, w.Code, w.Header().Get("Content-Security-Policy"))
		}
	}
	r := httptest.NewRequest(http.MethodPost, "/relay.html", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, r)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", rec.Code)
	}
}

// One process, two hosts: the editors' host gets the editors and nothing of
// Mila's, cookie or not; Mila's host gets Mila, with leave to frame the
// relay and nothing else.
func TestOfficeTwoHosts(t *testing.T) {
	dir := installEditor(t)
	for _, c := range []struct{ name, mila, editors string }{
		{"a name of its own", "https://mila.example", "https://office.mila.example"},
		{"a port of its own", "http://192.168.1.37:8080", "http://192.168.1.37:8081"},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newTest(t, Deps{Origin: c.mila, OfficeOrigin: c.editors, OfficeDir: dir, HTTPS: strings.HasPrefix(c.mila, "https:")})
			milaHost, editorsHost := officeHost(c.mila), officeHost(c.editors)
			cookie := map[string]string{"Cookie": cookieName + "=a-session; " + deviceCookie + "=a-device", "Origin": c.mila}
			for _, target := range []string{"/relay.html?app=wordcraft", "/wordcraft/", "/", "/api/v1/instance", "/api/v1/me", "/healthz", "/_app/version.json"} {
				w := getFrom(h, editorsHost, target, cookie)
				if len(w.Header().Values("Set-Cookie")) != 0 {
					t.Errorf("%s on the editors' host set a cookie: %q", target, w.Header().Values("Set-Cookie"))
				}
				if strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") || w.Header().Get("Access-Control-Allow-Origin") != "" {
					t.Errorf("%s on the editors' host answered like Mila: %v", target, w.Header())
				}
				ok := strings.HasPrefix(target, "/relay.html") || target == "/wordcraft/"
				if ok != (w.Code == http.StatusOK) {
					t.Errorf("%s on the editors' host: %d", target, w.Code)
				}
			}
			// Mila's host: no editors, and the app may frame the relay.
			if w := getFrom(h, milaHost, "/wordcraft/w-0123456789abcdef_bg.wasm", nil); w.Code != http.StatusNotFound {
				t.Errorf("Mila's host serves the editors: %d", w.Code)
			}
			if w := getFrom(h, milaHost, "/relay.html", nil); strings.Contains(w.Body.String(), "mila-origin") {
				t.Error("Mila's host serves the relay")
			}
			app := getFrom(h, milaHost, "/", nil).Header().Get("Content-Security-Policy")
			if !strings.Contains(app, "frame-src 'self' "+c.editors+"/relay.html") || !strings.Contains(app, "frame-ancestors 'none'") ||
				strings.Contains(app, "wasm-unsafe-eval") {
				t.Errorf("the app's policy: %q", app)
			}
			var inst struct {
				Office *struct {
					Origin string            `json:"origin"`
					Apps   map[string]string `json:"apps"`
				} `json:"office"`
			}
			w := getFrom(h, milaHost, "/api/v1/instance", nil)
			if err := json.Unmarshal(w.Body.Bytes(), &inst); err != nil || inst.Office == nil ||
				inst.Office.Origin != c.editors || inst.Office.Apps["wordcraft"] != "0.20.1" || len(inst.Office.Apps) != 1 {
				t.Errorf("instance: %s (%v)", w.Body.String(), err)
			}

			// A listener of its own serves the editors whatever the Host.
			only, err := Office(Deps{Origin: c.mila, OfficeOrigin: c.editors, OfficeDir: dir})
			if err != nil {
				t.Fatal(err)
			}
			if w := getFrom(only, milaHost, "/relay.html?app=wordcraft", nil); w.Code != http.StatusOK {
				t.Errorf("office listener, relay: %d", w.Code)
			}
			if w := getFrom(only, milaHost, "/api/v1/instance", cookie); w.Code != http.StatusNotFound || len(w.Header().Values("Set-Cookie")) != 0 {
				t.Errorf("office listener, API: %d %v", w.Code, w.Header())
			}
		})
	}
}

// Off, the default: nothing of the editors anywhere, and the app's policy
// as it always was.
func TestOfficeOff(t *testing.T) {
	h := newTest(t, Deps{Origin: "https://mila.example", OfficeDir: installEditor(t)})
	if csp := get(h, "/").Header().Get("Content-Security-Policy"); strings.Contains(csp, "relay.html") {
		t.Errorf("the app's policy changed: %q", csp)
	}
	if w := getFrom(h, "office.mila.example", "/relay.html?app=wordcraft", nil); strings.Contains(w.Body.String(), "mila-origin") {
		t.Error("the relay is served with the editors off")
	}
	if body := get(h, "/api/v1/instance").Body.String(); strings.Contains(body, "office") {
		t.Errorf("instance names the editors: %s", body)
	}
	// On, with nothing installed: not offered.
	h = newTest(t, Deps{Origin: "https://mila.example", OfficeOrigin: "https://office.mila.example", OfficeDir: t.TempDir()})
	if body := get(h, "/api/v1/instance").Body.String(); strings.Contains(body, "office") {
		t.Errorf("instance offers editors that are not installed: %s", body)
	}
}

// The editors' origin is same-site with Mila's (a sibling name, or another
// port of Mila's address), so the browser sends Mila's cookies with what it
// asks Mila for. Every write still needs Mila's own Origin, and nothing lets
// the editors read an answer.
func TestOfficeOriginCannotWrite(t *testing.T) {
	s := newServerWith(t, dbtest.Open(t), func(d *Deps) {
		// On, as a port of Mila's address.
		addr, port, _ := strings.Cut(strings.TrimPrefix(d.Origin, "http://"), ":")
		p, _ := strconv.Atoi(port)
		d.OfficeOrigin, d.OfficeDir = "http://"+addr+":"+strconv.Itoa(p+1), installEditor(t)
	})
	c := s.browser(t)
	s.setup(t, c)
	host := strings.TrimPrefix(s.URL, "http://")
	addr, port, _ := strings.Cut(host, ":")
	p, _ := strconv.Atoi(port)
	for _, editors := range []string{
		"http://" + addr + ":" + strconv.Itoa(p+1), // a port of its own
		"http://office.localhost:" + port,          // a name of its own
	} {
		c.origin = editors
		if resp, body := c.do("POST", "/workspaces", map[string]string{"name": "From the editors"}); resp.StatusCode != http.StatusForbidden || body["error"] != "bad_origin" {
			t.Errorf("POST from %s = %d %v", editors, resp.StatusCode, body)
		}
		for _, method := range []string{"GET", "OPTIONS"} {
			resp, _ := c.do(method, "/me", nil)
			for _, h := range []string{"Access-Control-Allow-Origin", "Access-Control-Allow-Credentials"} {
				if v := resp.Header.Get(h); v != "" {
					t.Errorf("%s /me from %s: %s %q", method, editors, h, v)
				}
			}
		}
	}
}
