package httpapi

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"html"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/locodarwin/mila/server/internal/office"
)

// The Word and Excel editors' side of Mila (MILA_OFFICE_ORIGIN): the web
// builds of WordCraft and GridCraft that mila office install put in
// <data_dir>/office, and the relay page between them and Mila, served on an
// origin of their own and nothing else there: no API, no app, no cookies.
//
// The app frames the relay, cross-origin; the relay frames the editor, same
// origin, with ?host=parent, as the editor's bridge needs; and the relay
// passes the bridge's messages between the two, only those, only from the
// two windows they belong to. So the editor never shares an origin with
// Mila: it can't reach Mila's pages, storage or API. The browser still
// sends Mila's cookies to it when it is a port of Mila's address, since
// cookies ignore ports, but nothing here reads them.

type officeApp struct {
	version string
	csp     string
}

// OfficeSite is the editors' side: what is installed in its folder, read
// again by Reload after an install from Settings, Admin, Editing.
type OfficeSite struct {
	dir        string
	files      fs.FS
	relay      []byte
	relayCSP   string
	origin     string // the editors' own, scheme and host
	milaOrigin string
	https      bool

	mu   sync.RWMutex
	apps map[string]*officeApp
}

// hashedName matches the files whose names carry their content's hash,
// which never change under that name: the wasm, its glue, the icon and
// the snippets' folder.
var hashedName = regexp.MustCompile(`-[0-9a-f]{16}[./_]`)

// officeScript matches an inline script in an editor's index.html (one
// with no src), its text in the second group.
var officeScript = regexp.MustCompile(`(?s)<script(\s[^>]*)?>(.*?)</script>`)

func cspHash(b []byte) string {
	sum := sha256.Sum256(b)
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

// NewOfficeSite reads the editors installed in dir (none when it is empty
// or missing); origin is theirs and milaOrigin Mila's, both as browsers
// name them.
func NewOfficeSite(dir, origin, milaOrigin string) (*OfficeSite, error) {
	s := &OfficeSite{dir: dir, origin: origin, milaOrigin: milaOrigin, https: strings.HasPrefix(origin, "https:")}
	if dir != "" {
		s.files = os.DirFS(dir)
	}
	var frames []string
	for _, app := range office.Apps() {
		frames = append(frames, origin+"/"+app+"/")
	}
	if err := s.Reload(); err != nil {
		return nil, err
	}
	s.relay = []byte(strings.Replace(relayPage, "{{MILA}}", html.EscapeString(milaOrigin), 1))
	s.relayCSP = strings.Join([]string{
		"default-src 'none'",
		"script-src " + cspHash([]byte(relayScript)),
		"style-src " + cspHash([]byte(relayStyle)),
		"frame-src " + strings.Join(frames, " "),
		"base-uri 'none'",
		"form-action 'none'",
		// Mila alone may frame the relay.
		"frame-ancestors " + milaOrigin,
	}, "; ")
	return s, nil
}

// Reload reads again which editors are installed, as after an install.
func (s *OfficeSite) Reload() error {
	apps := map[string]*officeApp{}
	for _, app := range office.Apps() {
		if s.files == nil {
			continue
		}
		version := office.InstalledVersion(s.dir, app)
		if version == "" {
			continue
		}
		index, err := fs.ReadFile(s.files, app+"/index.html")
		if err != nil {
			return err
		}
		apps[app] = &officeApp{version: version, csp: editorCSP(app, index, s.origin, s.milaOrigin)}
	}
	s.mu.Lock()
	s.apps = apps
	s.mu.Unlock()
	return nil
}

// Versions are the editors installed, by app.
func (s *OfficeSite) Versions() map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]string, len(s.apps))
	for app, a := range s.apps {
		out[app] = a.version
	}
	return out
}

func (s *OfficeSite) app(name string) *officeApp {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.apps[name]
}

// editorCSP is an editor page's policy: its own inline bootstrap by hash,
// 'wasm-unsafe-eval', scripts, styles and fetches from its own folder, and
// framed by the relay, which Mila frames (frame-ancestors names every
// window above).
func editorCSP(app string, index []byte, origin, milaOrigin string) string {
	own := origin + "/" + app + "/"
	scripts := []string{own, "'wasm-unsafe-eval'"}
	for _, m := range officeScript.FindAllSubmatch(index, -1) {
		if bytes.Contains(m[1], []byte("src=")) {
			continue
		}
		scripts = append(scripts, cspHash(m[2]))
	}
	return strings.Join([]string{
		"default-src 'none'",
		"script-src " + strings.Join(scripts, " "),
		// The page's own style block, and styles the app sets from script.
		"style-src " + own + " 'unsafe-inline'",
		"img-src " + own + " data: blob:",
		"font-src " + own,
		// The wasm is fetched (and preloaded as a fetch).
		"connect-src " + own,
		"object-src 'none'",
		"base-uri 'none'",
		"form-action 'none'",
		"frame-ancestors " + origin + " " + milaOrigin,
	}, "; ")
}

const officeNone = "default-src 'none'; frame-ancestors 'none'"

func (s *OfficeSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", officeNone)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	if s.https {
		h.Set("Strict-Transport-Security", "max-age=63072000")
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		h.Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/")
	if rest == "relay.html" {
		h.Set("Content-Security-Policy", s.relayCSP)
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, "relay.html", time.Time{}, bytes.NewReader(s.relay))
		return
	}
	app, name, slash := strings.Cut(rest, "/")
	a := s.app(app)
	if a == nil {
		http.NotFound(w, r)
		return
	}
	if !slash {
		// The page's addresses are relative to its folder.
		to := "/" + app + "/"
		if r.URL.RawQuery != "" {
			to += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, to, http.StatusMovedPermanently)
		return
	}
	name = strings.TrimPrefix(path.Clean("/"+name), "/")
	if name == "" {
		name = "index.html"
	}
	f, gz := s.open(app + "/" + name)
	if f == nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = f.Close() }()
	rs, ok := f.(io.ReadSeeker)
	if !ok {
		http.Error(w, "unreadable", http.StatusInternalServerError)
		return
	}
	h.Set("Content-Security-Policy", a.csp)
	if hashedName.MatchString(name) {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-cache")
	}
	if ctype := contentType(name); ctype != "" {
		h.Set("Content-Type", ctype)
	}
	if !gz {
		http.ServeContent(w, r, name, time.Time{}, rs)
		return
	}
	h.Add("Vary", "Accept-Encoding")
	if accepts(r, "br") {
		if br := s.openBrotli(app + "/" + name); br != nil {
			defer func() { _ = br.Close() }()
			if brs, ok := br.(io.ReadSeeker); ok {
				h.Set("Content-Encoding", "br")
				r.Header.Del("Range")
				http.ServeContent(w, r, name, time.Time{}, brs)
				return
			}
		}
	}
	if accepts(r, "gzip") {
		h.Set("Content-Encoding", "gzip")
		// A range would be of the compressed bytes; send the whole file.
		r.Header.Del("Range")
		http.ServeContent(w, r, name, time.Time{}, rs)
		return
	}
	// A client that takes no gzip (rare: every browser does) gets it unpacked.
	zr, err := gzip.NewReader(rs)
	if err != nil {
		http.Error(w, "unreadable", http.StatusInternalServerError)
		return
	}
	defer func() { _ = zr.Close() }()
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, zr)
	}
}

// open finds an editor's file as it is or, for the wasm and scripts, kept
// gzipped (gz true); nil when there is no such file.
func (s *OfficeSite) open(name string) (fs.File, bool) {
	if s.files == nil || !fs.ValidPath(name) {
		return nil, false
	}
	for _, gz := range []bool{false, true} {
		n := name
		if gz {
			n += ".gz"
		}
		f, err := s.files.Open(n)
		if err != nil {
			continue
		}
		if info, err := f.Stat(); err == nil && info.Mode().IsRegular() {
			return f, gz
		}
		_ = f.Close()
	}
	return nil, false
}

// openBrotli finds the brotli copy kept beside a gzipped file; nil when
// there is none, as in an install from before Mila kept them.
func (s *OfficeSite) openBrotli(name string) fs.File {
	f, err := s.files.Open(name + ".br")
	if err != nil {
		return nil
	}
	if info, err := f.Stat(); err == nil && info.Mode().IsRegular() {
		return f
	}
	_ = f.Close()
	return nil
}

// officeHost is the Host header of a request for origin, as browsers send
// it: without the scheme's default port.
func officeHost(origin string) string {
	u, err := url.Parse(origin)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Host)
}

// requestHost is a request's Host, lower case, without the default port.
func requestHost(r *http.Request, https bool) string {
	host := strings.ToLower(r.Host)
	if https {
		return strings.TrimSuffix(host, ":443")
	}
	return strings.TrimSuffix(host, ":80")
}

// byHost sends requests for the editors' host to office and the rest to
// main. A proxy in front must pass the Host header on, as Caddy does.
func byHost(main, office http.Handler, host string, https bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requestHost(r, https) == host {
			office.ServeHTTP(w, r)
			return
		}
		main.ServeHTTP(w, r)
	})
}

// The relay page. Its script and style are allowed by hash; Mila's origin
// is in the page, not the script, so the hashes never change.
const (
	relayStyle  = `html,body{margin:0;height:100%;overflow:hidden;font:14px system-ui,sans-serif}iframe{display:block;width:100%;height:100%;border:0}`
	relayScript = `(() => {
	'use strict';
	const APPS = ['wordcraft', 'gridcraft'];
	// The bridge's messages each way; anything else stays where it is.
	const TO_APP = ['open'];
	const TO_MILA = ['ready', 'save', 'dirty', 'failed'];
	const mila = document.querySelector('meta[name="mila-origin"]').content;
	const query = new URLSearchParams(location.search);
	const app = query.get('app');
	if (window.parent === window || !APPS.includes(app)) {
		document.body.textContent = 'This page opens inside Mila.';
		return;
	}
	if (app === 'wordcraft') settle();
	const src = new URLSearchParams({ host: 'parent' });
	const author = query.get('author');
	if (author) src.set('author', author);
	const frame = document.createElement('iframe');
	frame.src = '/' + app + '/?' + src.toString();
	frame.title = app;
	frame.setAttribute('allow', 'clipboard-read; clipboard-write; fullscreen');
	frame.setAttribute('allowfullscreen', '');
	document.body.append(frame);
	const passes = (data, kinds) =>
		typeof data === 'object' &&
		data !== null &&
		typeof data.type === 'string' &&
		data.type.startsWith(app + ':') &&
		kinds.includes(data.type.slice(app.length + 1));
	// Bytes move on, not copied.
	const moved = (data) => (data.bytes instanceof ArrayBuffer ? [data.bytes] : []);
	window.addEventListener('message', (e) => {
		if (e.source === window.parent && e.origin === mila) {
			if (passes(e.data, TO_APP) && frame.contentWindow)
				frame.contentWindow.postMessage(e.data, location.origin, moved(e.data));
		} else if (e.source === frame.contentWindow && e.source !== null && e.origin === location.origin) {
			if (passes(e.data, TO_MILA)) {
				if (e.data.type === 'wordcraft:ready') hideTabs(frame.contentWindow);
				window.parent.postMessage(e.data, mila, moved(e.data));
			}
		}
	});
	// Ribbon tabs that don't fit editing a file in Mila, hidden through
	// WordCraft's own Customize Ribbon command (window.wordcraft) once it
	// says it's ready. File can't be hidden.
	async function hideTabs(win) {
		const api = win && win.wordcraft;
		if (!api || typeof api.execute !== 'function') return;
		for (const tab of ['Mailings', 'Developer', 'Citations', 'Help']) {
			try {
				await api.execute('tools.customizeRibbon', { hide: tab });
			} catch {
				// A newer WordCraft without the tab: leave it.
			}
		}
	}
	// WordCraft keeps its settings in this origin's storage, as TOML. Before
	// it starts, set what editing inside Mila needs, keeping the rest (a
	// fresh browser gets the defaults for the rest): no community (Discord)
	// button in the title bar, no notice offering to download a document's
	// missing fonts (which would go into this browser alone), and the light
	// theme whatever Mila's scheme, as Collabora is held light.
	function settle() {
		const KEY = 'wordcraft/config.toml';
		const SET = { showDiscord: 'false', fontDownloadNotice: 'false', theme: '"light"' };
		try {
			const was = localStorage.getItem(KEY);
			const text = was === null ? 'schema_version = 1\n' : was;
			// Only the top-level keys, above the first [table], so a key of
			// the same name inside a table is left alone.
			const table = text.search(/^\[/m);
			let top = table < 0 ? text : text.slice(0, table);
			const rest = table < 0 ? '' : text.slice(table);
			for (const [name, value] of Object.entries(SET)) {
				const line = name + ' = ' + value;
				const set = new RegExp('^' + name + ' = .*$', 'm');
				if (set.test(top)) top = top.replace(set, line);
				else if (/^schema_version = .*$/m.test(top)) top = top.replace(/^(schema_version = .*)$/m, '$1\n' + line);
				else top = line + '\n' + top;
			}
			const now = top + rest;
			if (now !== was) localStorage.setItem(KEY, now);
		} catch {
			// No storage (blocked or full): WordCraft's defaults stay.
		}
	}
})();`
	relayPage = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="mila-origin" content="{{MILA}}">
<title>Mila editor</title>
<style>` + relayStyle + `</style>
</head>
<body>
<script>` + relayScript + `</script>
</body>
</html>
`
)
