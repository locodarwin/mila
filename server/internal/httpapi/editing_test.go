package httpapi

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/keyfile"
	"github.com/locodarwin/mila/server/internal/office"
)

// editorZips writes a stand-in web build of each editor, as its release
// zips it, to a folder, and gives the releases pinned to them.
func editorZips(t *testing.T) (string, []office.Release) {
	t.Helper()
	dir := t.TempDir()
	var releases []office.Release
	for _, app := range office.Apps() {
		r := office.Release{App: app, Version: "9.9.9"}
		path := filepath.Join(dir, r.Zip())
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		prefix := app + "-web-" + r.Version + "/"
		for name, body := range map[string]string{
			"index.html":                    `<!DOCTYPE html><html><head><script type="module">import init from './a-0123456789abcdef.js';</script></head><body></body></html>`,
			"a-0123456789abcdef.js":         "export default 1",
			"a-0123456789abcdef_bg.wasm":    "\x00asm",
			"LICENSE-MIT":                   "MIT",
			"snippets/s-0123456789abcdef/x": "x",
		} {
			w, err := zw.Create(prefix + name)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write([]byte(body))
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
		raw, _ := os.ReadFile(path)
		sum := sha256.Sum256(raw)
		r.SHA256 = hex.EncodeToString(sum[:])
		releases = append(releases, r)
	}
	return dir, releases
}

// Settings, Admin, Editing with no editor: it says so, Install and the
// check refuse, and neither editor's routes answer.
func TestEditingNone(t *testing.T) {
	s := newAuthServer(t)
	owner := s.browser(t)
	s.setup(t, owner)
	resp, out := owner.do("GET", "/admin/editing", nil)
	if resp.StatusCode != 200 || out["editor"] != "none" || out["from"] != "" || out["wordcraft"] != nil || out["collabora"] != nil {
		t.Fatalf("editing = %d %v", resp.StatusCode, out)
	}
	if resp, _ := owner.do("POST", "/admin/editing/install", nil); resp.StatusCode != http.StatusConflict {
		t.Errorf("install = %d", resp.StatusCode)
	}
	if resp, _ := owner.do("POST", "/admin/editing/check", nil); resp.StatusCode != http.StatusConflict {
		t.Errorf("check = %d", resp.StatusCode)
	}
	_, list := owner.doList("GET", "/workspaces")
	ws := list[0]["id"].(string)
	_, up := s.uploadFile(t, owner, "/workspaces/"+ws+"/file-uploads", nil, "Plan.docx", "v1")
	file := up["file"].(map[string]any)["id"].(string)
	if resp, _ := owner.do("POST", "/workspaces/"+ws+"/files/"+file+"/office", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("launch = %d", resp.StatusCode)
	}
	if resp, _ := s.wopi(t, "GET", "/wopi/files/"+file, "x", ""); resp.StatusCode != http.StatusNotFound {
		t.Errorf("wopi = %d", resp.StatusCode)
	}
	if _, inst := owner.do("GET", "/instance", nil); inst["office"] != nil {
		t.Errorf("instance = %v", inst)
	}
	req, _ := http.NewRequest("GET", s.URL+"/relay.html", nil)
	req.Host = "office.example"
	if res, err := http.DefaultClient.Do(req); err != nil || strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors "+s.URL) {
		t.Errorf("the relay answered with no editor: %v", err)
	} else {
		_ = res.Body.Close()
	}

	// Only instance admins.
	_, team := owner.do("POST", "/workspaces", map[string]string{"name": "Team"})
	other := s.join(t, owner, team["id"].(string), "ann@example.com", "Ann", "owner")
	if resp, _ := other.do("GET", "/admin/editing", nil); resp.StatusCode != http.StatusForbidden {
		t.Errorf("a member's editing = %d", resp.StatusCode)
	}
}

// With WordCraft and GridCraft the editor, Install puts them in place as
// mila office install does (here from a folder of zips), they're served at
// once, and the check finds their address answering.
func TestEditingWordCraft(t *testing.T) {
	zips, releases := editorZips(t)
	officeDir := t.TempDir()
	s := newServerWith(t, dbtest.Open(t), func(d *Deps) {
		// Another name for the same server: localhost against 127.0.0.1.
		d.OfficeOrigin = strings.Replace(d.Origin, "127.0.0.1", "localhost", 1)
		d.OfficeDir = officeDir
		d.OfficeInstall = func(ctx context.Context, in office.Installer) error {
			in.From = zips
			return in.Install(ctx, releases)
		}
	})
	owner := s.browser(t)
	s.setup(t, owner)
	_, out := owner.do("GET", "/admin/editing", nil)
	wc, _ := out["wordcraft"].(map[string]any)
	if out["editor"] != "wordcraft" || out["from"] != "" || wc == nil || wc["install"].(map[string]any)["state"] != "idle" {
		t.Fatalf("editing = %v", out)
	}
	for _, a := range wc["apps"].([]any) {
		if app := a.(map[string]any); app["installed"] != "" || app["pinned"] == "" {
			t.Errorf("before the install: %v", app)
		}
	}
	if _, inst := owner.do("GET", "/instance", nil); inst["office"] != nil {
		t.Errorf("instance offers editors not installed: %v", inst)
	}
	if resp, body := owner.do("POST", "/admin/editing/install", nil); resp.StatusCode != http.StatusAccepted || body["state"] != "running" {
		t.Fatalf("install = %d %v", resp.StatusCode, body)
	}
	var install map[string]any
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		_, out = owner.do("GET", "/admin/editing", nil)
		install = out["wordcraft"].(map[string]any)["install"].(map[string]any)
		if install["state"] != "running" {
			break
		}
	}
	if install["state"] != "done" || !strings.Contains(install["message"].(string), "WordCraft 9.9.9 and GridCraft 9.9.9") {
		t.Fatalf("install = %v", install)
	}
	_, inst := owner.do("GET", "/instance", nil)
	o, _ := inst["office"].(map[string]any)
	if o == nil || o["editor"] != "wordcraft" || o["apps"].(map[string]any)["gridcraft"] != "9.9.9" {
		t.Fatalf("instance after the install = %v", inst)
	}
	resp, check := owner.do("POST", "/admin/editing/check", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("check = %d %v", resp.StatusCode, check)
	}
	whats := ""
	for _, f := range check["findings"].([]any) {
		whats += f.(map[string]any)["state"].(string) + ": " + f.(map[string]any)["what"].(string) + "\n"
	}
	// Answering, installed, but not the versions pinned: 9.9.9 isn't.
	for _, want := range []string{"ok: The editors' address", "problem: WordCraft 9.9.9 is installed, and this Mila was tested with"} {
		if !strings.Contains(whats, want) {
			t.Errorf("findings lack %q:\n%s", want, whats)
		}
	}
	if strings.Contains(whats, "didn't answer") || strings.Contains(whats, "plain HTTP") || check["ok"] != false {
		t.Errorf("findings:\n%s", whats)
	}

	// A second install while one runs is refused; one that fails says why.
	s2 := newServerWith(t, dbtest.Open(t), func(d *Deps) {
		d.OfficeOrigin = "http://office.example:1"
		d.OfficeDir = t.TempDir()
		d.OfficeInstall = func(ctx context.Context, in office.Installer) error {
			in.From = t.TempDir()
			return in.Install(ctx, releases)
		}
	})
	c := s2.browser(t)
	s2.setup(t, c)
	c.do("POST", "/admin/editing/install", nil)
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		_, out = c.do("GET", "/admin/editing", nil)
		install = out["wordcraft"].(map[string]any)["install"].(map[string]any)
		if install["state"] != "running" {
			break
		}
	}
	if install["state"] != "failed" || !strings.HasPrefix(install["message"].(string), "Installing failed: wordcraft 9.9.9:") {
		t.Fatalf("a failed install = %v", install)
	}
	_, check = c.do("POST", "/admin/editing/check", nil)
	if f := check["findings"].([]any)[0].(map[string]any); f["state"] != "problem" || !strings.Contains(f["what"].(string), "didn't answer") {
		t.Errorf("an address that doesn't answer: %v", f)
	}
}

// With Collabora the editor, the check reads its discovery and
// capabilities, and says whether it has called Mila back.
func TestEditingCollabora(t *testing.T) {
	cool := fakeCollabora(t)
	s := newServerWith(t, dbtest.Open(t), func(d *Deps) {
		d.Editor, d.EditorFrom = "collabora", "MILA_EDITOR"
		d.EditorIgnored = []string{"MILA_OFFICE_ORIGIN"}
		d.CollaboraURL = cool.URL
		d.Secrets = keyfile.At(t.TempDir())
	})
	owner := s.browser(t)
	s.setup(t, owner)
	_, out := owner.do("GET", "/admin/editing", nil)
	c, _ := out["collabora"].(map[string]any)
	if out["editor"] != "collabora" || out["from"] != "MILA_EDITOR" || c == nil || c["url"] != cool.URL || c["last_call"] != nil ||
		len(out["ignored"].([]any)) != 1 {
		t.Fatalf("editing = %v", out)
	}
	if resp, _ := owner.do("POST", "/admin/editing/install", nil); resp.StatusCode != http.StatusConflict {
		t.Errorf("install = %d", resp.StatusCode)
	}
	_, check := owner.do("POST", "/admin/editing/check", nil)
	if check["version"] != "Collabora Online Development Edition 26.04.1.2" || check["proof_key"] != false || check["ok"] != false {
		t.Fatalf("check = %v", check)
	}
	whats := ""
	for _, f := range check["findings"].([]any) {
		whats += f.(map[string]any)["state"].(string) + ": " + f.(map[string]any)["what"].(string) + "\n"
	}
	for _, want := range []string{"ok: Collabora answers", "ok: It edits Word and Excel files.", "problem: It publishes no proof key", "unknown: It hasn't called Mila back"} {
		if !strings.Contains(whats, want) {
			t.Errorf("findings lack %q:\n%s", want, whats)
		}
	}

	// Collabora not answering, said plainly.
	cool.Close()
	_, check = owner.do("POST", "/admin/editing/check", nil)
	if f := check["findings"].([]any); len(f) != 1 || !strings.Contains(f[0].(map[string]any)["what"].(string), "didn't answer at "+cool.URL+"/hosting/discovery") {
		t.Errorf("findings = %v", f)
	}
}
