package httpapi

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/locodarwin/mila/server/internal/collabora"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/keyfile"
	"github.com/locodarwin/mila/server/internal/syncer"
)

// fakeCollabora answers discovery as Collabora 26.04 does.
func fakeCollabora(t *testing.T) *httptest.Server {
	t.Helper()
	body, err := os.ReadFile("../collabora/testdata/discovery.xml")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/hosting/discovery":
			_, _ = w.Write(body)
		case "/hosting/capabilities":
			_, _ = w.Write([]byte(`{"productName":"Collabora Online Development Edition","productVersion":"26.04.1.2"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// wopi is Collabora calling Mila back: no cookies, the token in the query.
func (s *testServer) wopi(t *testing.T, method, path, token, body string, headers ...string) (*http.Response, []byte) {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, _ := http.NewRequest(method, s.URL+path+"?access_token="+url.QueryEscape(token), r)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	return resp, raw
}

func (s *testServer) liveVersions(t *testing.T, fileID string) int {
	t.Helper()
	var n int
	if err := s.st.DB().QueryRow("SELECT COUNT(*) FROM file_versions WHERE deleted_at IS NULL AND file_id = '" + fileID + "'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCollabora(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		cool := fakeCollabora(t)
		s := newServerWith(t, d, func(dp *Deps) {
			dp.CollaboraURL = cool.URL
			dp.Secrets = keyfile.At(t.TempDir())
		})
		owner := s.browser(t)
		s.setup(t, owner)
		_, team := owner.do("POST", "/workspaces", map[string]string{"name": "Team"})
		ws := team["id"].(string)
		base := "/workspaces/" + ws + "/"
		dana := s.join(t, owner, ws, "dana@example.com", "Dana", "member")
		danaID := dana.userID()

		_, inst := owner.do("GET", "/instance", nil)
		if exts, _ := inst["office"].(map[string]any)["extensions"].([]any); len(exts) != 6 || exts[0] != "docx" {
			t.Fatalf("instance = %v", inst)
		}

		code, out := s.uploadFile(t, owner, base+"file-uploads", nil, "Plan.docx", "v1")
		if code != 201 {
			t.Fatalf("upload = %d %v", code, out)
		}
		file := out["file"].(map[string]any)["id"].(string)
		firstVersion := out["version"].(map[string]any)["id"].(string)
		_, out = s.uploadFile(t, owner, base+"file-uploads", nil, "Budget.xlsx", "b1")
		other := out["file"].(map[string]any)["id"].(string)
		_, out = s.uploadFile(t, owner, base+"file-uploads", nil, "notes.txt", "n")
		text := out["file"].(map[string]any)["id"].(string)

		// Launching: the editor's address with the file's WOPISrc, and a token.
		resp, launch := owner.do("POST", base+"files/"+file+"/office", map[string]any{"lang": "de-DE"})
		if resp.StatusCode != 200 || launch["can_write"] != true {
			t.Fatalf("launch = %d %v", resp.StatusCode, launch)
		}
		action, _ := url.Parse(launch["action_url"].(string))
		if action.Scheme+"://"+action.Host != cool.URL || action.Path != "/browser/38e5d6ebeb/cool.html" {
			t.Fatalf("action_url = %v", action)
		}
		if q := action.Query(); q.Get("WOPISrc") != s.URL+"/wopi/files/"+file || q.Get("lang") != "de-DE" || q.Get("darkTheme") != "false" || q.Get("closebutton") != "1" {
			t.Fatalf("action query = %v", q)
		}
		if ttl, _ := launch["access_token_ttl"].(float64); ttl <= 0 {
			t.Fatalf("ttl = %v", launch["access_token_ttl"])
		}
		csp := resp.Header.Get("Content-Security-Policy")
		if !strings.Contains(csp, "frame-src 'self' "+cool.URL) || !strings.Contains(csp, "form-action 'self' "+cool.URL) {
			t.Fatalf("CSP = %s", csp)
		}
		token := launch["access_token"].(string)
		// An empty body, a bad language, and files the editor doesn't take.
		if resp, _ := owner.request("POST", base+"files/"+file+"/office", nil); resp.StatusCode != 200 {
			t.Fatalf("launch with no body = %d", resp.StatusCode)
		}
		if resp, _ := owner.do("POST", base+"files/"+file+"/office", map[string]any{"lang": "<x>"}); resp.StatusCode != 400 {
			t.Fatalf("bad lang = %d", resp.StatusCode)
		}
		if resp, body := owner.do("POST", base+"files/"+text+"/office", nil); resp.StatusCode != 400 || body["error"] != "not_office" {
			t.Fatalf("a text file = %d %v", resp.StatusCode, body)
		}
		if resp, _ := s.browser(t).do("POST", base+"files/"+file+"/office", nil); resp.StatusCode != 401 {
			t.Fatalf("signed out = %d", resp.StatusCode)
		}

		// CheckFileInfo.
		resp, raw := s.wopi(t, "GET", "/wopi/files/"+file, token, "")
		var info map[string]any
		_ = json.Unmarshal(raw, &info)
		if resp.StatusCode != 200 || info["BaseFileName"] != "Plan.docx" || info["Size"] != float64(2) ||
			info["Version"] != firstVersion || info["UserFriendlyName"] != "Shawn" || info["UserCanWrite"] != true ||
			info["UserCanNotWriteRelative"] != true || info["SupportsUpdate"] != true || info["SupportsLocks"] != false ||
			info["PostMessageOrigin"] != s.URL || info["EnableInsertRemoteImage"] != false || info["OwnerId"] != info["UserId"] {
			t.Fatalf("CheckFileInfo = %d %s", resp.StatusCode, raw)
		}
		stamp := info["LastModifiedTime"].(string)
		if !strings.HasSuffix(stamp, "Z") || len(stamp) != len("2009-06-15T13:45:30.0000000Z") {
			t.Fatalf("LastModifiedTime = %q", stamp)
		}

		// GetFile.
		resp, raw = s.wopi(t, "GET", "/wopi/files/"+file+"/contents", token, "")
		if resp.StatusCode != 200 || string(raw) != "v1" || resp.Header.Get("X-WOPI-ItemVersion") != firstVersion {
			t.Fatalf("GetFile = %d %q", resp.StatusCode, raw)
		}

		// Tokens: none, changed, or for another file.
		for name, bad := range map[string]string{"none": "", "changed": token[:len(token)-2] + "AA", "garbage": "x.y"} {
			if resp, _ := s.wopi(t, "GET", "/wopi/files/"+file, bad, ""); resp.StatusCode != 401 {
				t.Errorf("%s token = %d", name, resp.StatusCode)
			}
		}
		if resp, _ := s.wopi(t, "GET", "/wopi/files/"+other+"/contents", token, ""); resp.StatusCode != 401 {
			t.Fatalf("another file's token = %d", resp.StatusCode)
		}

		// PutFile makes a version, and answers its time.
		resp, raw = s.wopi(t, "POST", "/wopi/files/"+file+"/contents", token, "v2-edited",
			"X-WOPI-Override", "PUT", "X-COOL-WOPI-Timestamp", stamp, "X-COOL-WOPI-IsAutosave", "false")
		var put map[string]string
		_ = json.Unmarshal(raw, &put)
		if resp.StatusCode != 200 || put["LastModifiedTime"] == "" || put["LastModifiedTime"] == stamp {
			t.Fatalf("PutFile = %d %s", resp.StatusCode, raw)
		}
		if _, raw := s.wopi(t, "GET", "/wopi/files/"+file+"/contents", token, ""); string(raw) != "v2-edited" {
			t.Fatalf("after a save = %q", raw)
		}
		if n := s.liveVersions(t, file); n != 2 {
			t.Fatalf("versions = %d", n)
		}
		_, raw = s.wopi(t, "GET", "/wopi/files/"+file, token, "")
		_ = json.Unmarshal(raw, &info)
		if info["LastModifiedTime"] != put["LastModifiedTime"] || info["Size"] != float64(9) {
			t.Fatalf("CheckFileInfo after a save = %s", raw)
		}

		// A save over an older version than the current one keeps nothing.
		resp, raw = s.wopi(t, "POST", "/wopi/files/"+file+"/contents", token, "stale",
			"X-COOL-WOPI-Timestamp", stamp)
		if resp.StatusCode != 409 || strings.TrimSpace(string(raw)) != `{"COOLStatusCode":1010}` {
			t.Fatalf("conflict = %d %s", resp.StatusCode, raw)
		}
		if n := s.liveVersions(t, file); n != 2 {
			t.Fatalf("a refused save made a version: %d", n)
		}

		save := func(token, body, autosave, exit string) string {
			t.Helper()
			resp, raw := s.wopi(t, "POST", "/wopi/files/"+file+"/contents", token, body,
				"X-COOL-WOPI-IsAutosave", autosave, "X-COOL-WOPI-IsExitSave", exit)
			if resp.StatusCode != 200 {
				t.Fatalf("save %s = %d %s", body, resp.StatusCode, raw)
			}
			return string(raw)
		}
		// Autosaves fold into the next by the same person...
		save(token, "auto1", "true", "false")
		save(token, "auto2", "true", "false")
		if n := s.liveVersions(t, file); n != 3 {
			t.Fatalf("after two autosaves, versions = %d", n)
		}
		// ...but explicit saves stay, and so do saves on closing...
		save(token, "mine", "false", "false")
		save(token, "auto3", "true", "false")
		if n := s.liveVersions(t, file); n != 5 {
			t.Fatalf("an explicit save was folded: %d", n)
		}
		save(token, "exit", "true", "true")
		save(token, "auto4", "true", "false")
		if n := s.liveVersions(t, file); n != 7 {
			t.Fatalf("a save on closing was folded: %d", n)
		}
		// ...and someone else's autosave never takes the place of yours.
		resp, launch = dana.do("POST", base+"files/"+file+"/office", nil)
		if resp.StatusCode != 200 || launch["can_write"] != true {
			t.Fatalf("Dana's launch = %d %v", resp.StatusCode, launch)
		}
		danaToken := launch["access_token"].(string)
		_, raw = s.wopi(t, "GET", "/wopi/files/"+file, danaToken, "")
		_ = json.Unmarshal(raw, &info)
		if info["UserFriendlyName"] != "Dana" || info["UserId"] != danaID {
			t.Fatalf("Dana's CheckFileInfo = %s", raw)
		}
		save(danaToken, "dana-auto", "true", "false")
		if n := s.liveVersions(t, file); n != 8 {
			t.Fatalf("another person's autosave was folded: %d", n)
		}

		// Past this Mila's limit for one file.
		if resp, raw := owner.request("PUT", "/admin/files", map[string]any{"workspace": 0, "file": 4}); resp.StatusCode != 200 {
			t.Fatalf("PUT /admin/files = %d %s", resp.StatusCode, raw)
		}
		if resp, _ := s.wopi(t, "POST", "/wopi/files/"+file+"/contents", token, "too large"); resp.StatusCode != 413 {
			t.Fatalf("too large = %d", resp.StatusCode)
		}
		if n := s.liveVersions(t, file); n != 8 {
			t.Fatalf("a refused save made a version: %d", n)
		}
		if resp, _ := owner.request("PUT", "/admin/files", map[string]any{"workspace": 0, "file": 0}); resp.StatusCode != 200 {
			t.Fatal("limits back")
		}

		// Locks, Save As and renaming are not offered.
		if resp, _ := s.wopi(t, "POST", "/wopi/files/"+file, token, "", "X-WOPI-Override", "LOCK"); resp.StatusCode != 501 {
			t.Fatalf("lock = %d", resp.StatusCode)
		}
		if resp, _ := s.wopi(t, "POST", "/wopi/files/"+file+"/contents", token, "x", "X-WOPI-Override", "PUT_RELATIVE"); resp.StatusCode != 501 {
			t.Fatalf("put relative = %d", resp.StatusCode)
		}

		// Someone who loses access mid-session: their token is worth nothing.
		if resp, _ := owner.request("DELETE", base+"members/"+danaID, nil); resp.StatusCode != 204 {
			t.Fatalf("remove Dana = %d", resp.StatusCode)
		}
		for _, call := range []struct{ method, path, body string }{
			{"GET", "/wopi/files/" + file, ""},
			{"GET", "/wopi/files/" + file + "/contents", ""},
			{"POST", "/wopi/files/" + file + "/contents", "after"},
		} {
			if resp, _ := s.wopi(t, call.method, call.path, danaToken, call.body); resp.StatusCode != 404 {
				t.Errorf("%s %s after leaving = %d", call.method, call.path, resp.StatusCode)
			}
		}
		// A file in the trash is gone for the editor too.
		if resp, raw := owner.request("PATCH", base+"files/"+file, map[string]any{"deleted_at": "2026-12-07T00:00:00Z"}); resp.StatusCode != 200 {
			t.Fatalf("trash = %d %s", resp.StatusCode, raw)
		}
		if resp, _ := s.wopi(t, "GET", "/wopi/files/"+file, token, ""); resp.StatusCode != 404 {
			t.Fatalf("a trashed file = %d", resp.StatusCode)
		}

		// Signing out ends the tokens given under that session.
		otherToken := s.launch(t, owner, base, other)
		if resp, _ := s.wopi(t, "GET", "/wopi/files/"+other, otherToken, ""); resp.StatusCode != 200 {
			t.Fatalf("before signing out = %d", resp.StatusCode)
		}
		if resp, _ := owner.do("POST", "/auth/sign-out", nil); resp.StatusCode != 204 {
			t.Fatalf("sign out = %d", resp.StatusCode)
		}
		if resp, _ := s.wopi(t, "GET", "/wopi/files/"+other, otherToken, ""); resp.StatusCode != 401 {
			t.Fatalf("after signing out = %d", resp.StatusCode)
		}
	})
}

// launch opens a file in the editor and returns its access token.
func (s *testServer) launch(t *testing.T, c *client, base, file string) string {
	t.Helper()
	resp, out := c.do("POST", base+"files/"+file+"/office", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("launch = %d %v", resp.StatusCode, out)
	}
	return out["access_token"].(string)
}

func TestCollaboraOff(t *testing.T) {
	s := newAuthServer(t)
	owner := s.browser(t)
	s.setup(t, owner)
	_, list := owner.doList("GET", "/workspaces")
	ws := list[0]["id"].(string)
	_, out := s.uploadFile(t, owner, "/workspaces/"+ws+"/file-uploads", nil, "Plan.docx", "v1")
	file := out["file"].(map[string]any)["id"].(string)
	_, inst := owner.do("GET", "/instance", nil)
	if _, on := inst["office"]; on {
		t.Fatalf("instance = %v", inst)
	}
	resp, _ := owner.do("POST", "/workspaces/"+ws+"/files/"+file+"/office", nil)
	if resp.StatusCode != 404 {
		t.Fatalf("launch = %d", resp.StatusCode)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "frame-src 'self';") || !strings.Contains(csp, "form-action 'self';") {
		t.Fatalf("CSP = %s", csp)
	}
	if resp, _ := s.wopi(t, "GET", "/wopi/files/"+file, "x", ""); resp.StatusCode != 404 {
		t.Fatalf("wopi = %d", resp.StatusCode)
	}
}

// With a proof key in Collabora's discovery, every WOPI call must be signed
// with it: a token alone, or a call signed with another key, is refused.
func TestCollaboraProofs(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	modulus := base64.StdEncoding.EncodeToString(key.N.Bytes())
	exponent := base64.StdEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())
	cool := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<wopi-discovery><net-zone name="external-http"><app name="writer">` +
			`<action ext="docx" name="edit" urlsrc="http://office.test/browser/x/cool.html?"/></app></net-zone>` +
			`<proof-key value="unused" modulus="` + modulus + `" exponent="` + exponent + `" oldvalue="unused" oldmodulus="` + modulus + `" oldexponent="` + exponent + `"/>` +
			`</wopi-discovery>`))
	}))
	defer cool.Close()
	s := newServerWith(t, dbtest.Open(t), func(dp *Deps) {
		dp.CollaboraURL = cool.URL
		dp.Secrets = keyfile.At(t.TempDir())
	})
	owner := s.browser(t)
	s.setup(t, owner)
	_, list := owner.doList("GET", "/workspaces")
	base := "/workspaces/" + list[0]["id"].(string) + "/"
	_, out := s.uploadFile(t, owner, base+"file-uploads", nil, "Plan.docx", "v1")
	file := out["file"].(map[string]any)["id"].(string)
	token := s.launch(t, owner, base, file)

	signed := func(k *rsa.PrivateKey, path string) []string {
		ticks := collabora.Ticks(time.Now())
		sum := sha256.Sum256(collabora.ProofBody(token, s.URL+path+"?access_token="+url.QueryEscape(token), ticks))
		sig, err := rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, sum[:])
		if err != nil {
			t.Fatal(err)
		}
		return []string{"X-WOPI-TimeStamp", strconv.FormatInt(ticks, 10), "X-WOPI-Proof", base64.StdEncoding.EncodeToString(sig)}
	}
	info := "/wopi/files/" + file
	if resp, raw := s.wopi(t, "GET", info, token, "", signed(key, info)...); resp.StatusCode != 200 {
		t.Fatalf("signed CheckFileInfo = %d %s", resp.StatusCode, raw)
	}
	contents := info + "/contents"
	if resp, raw := s.wopi(t, "GET", contents, token, "", signed(key, contents)...); resp.StatusCode != 200 || string(raw) != "v1" {
		t.Fatalf("signed GetFile = %d %q", resp.StatusCode, raw)
	}
	if resp, raw := s.wopi(t, "POST", contents, token, "v2", signed(key, contents)...); resp.StatusCode != 200 {
		t.Fatalf("signed PutFile = %d %s", resp.StatusCode, raw)
	}
	for name, headers := range map[string][]string{
		"unsigned":             nil,
		"another key":          signed(other, info),
		"signed for elsewhere": signed(key, contents),
	} {
		if resp, _ := s.wopi(t, "GET", info, token, "", headers...); resp.StatusCode != 401 {
			t.Errorf("%s = %d", name, resp.StatusCode)
		}
	}
}

// The editor and check-outs: a file open in the editor where its person may
// save isn't checked out from under it, until the app says it closed; a
// file checked out (to edit in Word, say) opens read only, for its holder
// too, and no save of it is kept.
func TestCollaboraAndCheckouts(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		cool := fakeCollabora(t)
		s := newServerWith(t, d, func(dp *Deps) {
			dp.CollaboraURL = cool.URL
			dp.Secrets = keyfile.At(t.TempDir())
		})
		owner := s.browser(t)
		s.setup(t, owner)
		_, team := owner.do("POST", "/workspaces", map[string]string{"name": "Team"})
		ws := team["id"].(string)
		base := "/workspaces/" + ws + "/"
		dana := s.join(t, owner, ws, "dana@example.com", "Dana", "member")
		_, out := s.uploadFile(t, owner, base+"file-uploads", nil, "Plan.docx", "v1")
		file := out["file"].(map[string]any)["id"].(string)
		checkOut := func(c *client) (int, map[string]any) {
			t.Helper()
			resp, out := c.do("POST", base+"actions/check-out-file", map[string]any{"file": file})
			return resp.StatusCode, out
		}
		session := func(c *client, method, token string) {
			t.Helper()
			if resp, raw := c.request(method, base+"files/"+file+"/office", map[string]any{"access_token": token}); resp.StatusCode != 204 {
				t.Fatalf("%s office = %d %s", method, resp.StatusCode, raw)
			}
		}

		// Dana has it open in the editor: nobody checks it out, Dana included.
		danaToken := s.launch(t, dana, base, file)
		code, out := checkOut(owner)
		if msg, _ := out["message"].(string); code != 409 || out["error"] != syncer.OpenInEditorCode ||
			msg != "Dana has this file open in the Word and Excel editor, where changes save as they're made. It can be checked out once it's closed there." {
			t.Fatalf("checking out a file open in the editor = %d %v", code, out)
		}
		code, out = checkOut(dana)
		if msg, _ := out["message"].(string); code != 409 || out["error"] != syncer.OpenInEditorCode || !strings.HasPrefix(msg, "You have this file open") {
			t.Fatalf("Dana checking out her open file = %d %v", code, out)
		}
		// Two people have it open.
		ownerToken := s.launch(t, owner, base, file)
		if code, out := checkOut(owner); code != 409 || !strings.HasPrefix(out["message"].(string), "Dana and you have this file open") {
			t.Fatalf("with two editors open = %d %v", code, out)
		}
		// Still open, and Collabora's calls say so too.
		session(dana, "PUT", danaToken)
		if resp, _ := s.wopi(t, "GET", "/wopi/files/"+file, danaToken, ""); resp.StatusCode != 200 {
			t.Fatalf("CheckFileInfo = %d", resp.StatusCode)
		}
		// Only the token's own person, under the session it was given with,
		// says anything of it.
		if resp, _ := owner.request("DELETE", base+"files/"+file+"/office", map[string]any{"access_token": danaToken}); resp.StatusCode != 400 {
			t.Fatalf("closing someone else's editor = %d", resp.StatusCode)
		}
		if resp, _ := dana.request("DELETE", base+"files/"+file+"/office", map[string]any{"access_token": "x.y"}); resp.StatusCode != 400 {
			t.Fatalf("closing with a bad token = %d", resp.StatusCode)
		}
		session(dana, "DELETE", danaToken)
		session(owner, "DELETE", ownerToken)
		// A save on closing, after the app said so, doesn't open it again.
		if resp, raw := s.wopi(t, "POST", "/wopi/files/"+file+"/contents", danaToken, "closing",
			"X-COOL-WOPI-IsExitSave", "true"); resp.StatusCode != 200 {
			t.Fatalf("save on closing = %d %s", resp.StatusCode, raw)
		}
		if resp, _ := s.wopi(t, "GET", "/wopi/files/"+file, danaToken, ""); resp.StatusCode != 200 {
			t.Fatalf("a closed editor's call = %d", resp.StatusCode)
		}

		// Closed: the owner checks it out to edit in Word.
		if code, out := checkOut(owner); code != 200 {
			t.Fatalf("check out once closed = %d %v", code, out)
		}
		versions := s.liveVersions(t, file)

		// Now it opens read only, for the holder too.
		for name, c := range map[string]*client{"Dana": dana, "the holder": owner} {
			resp, launch := c.do("POST", base+"files/"+file+"/office", nil)
			if resp.StatusCode != 200 || launch["can_write"] != false || !strings.Contains(launch["action_url"].(string), "/browser/") {
				t.Fatalf("%s's launch while checked out = %d %v", name, resp.StatusCode, launch)
			}
		}
		// The tokens given before say so too.
		for name, token := range map[string]string{"Dana": danaToken, "the holder": ownerToken} {
			_, raw := s.wopi(t, "GET", "/wopi/files/"+file, token, "")
			var info map[string]any
			_ = json.Unmarshal(raw, &info)
			if info["UserCanWrite"] != false {
				t.Fatalf("%s's CheckFileInfo while checked out = %s", name, raw)
			}
			// And no save of it is kept.
			resp, raw := s.wopi(t, "POST", "/wopi/files/"+file+"/contents", token, "over", "X-WOPI-Override", "PUT")
			if resp.StatusCode != 409 {
				t.Fatalf("%s's save while checked out = %d %s", name, resp.StatusCode, raw)
			}
		}
		if n := s.liveVersions(t, file); n != versions {
			t.Fatalf("a save of a checked-out file made a version: %d, was %d", n, versions)
		}

		// Checked in, it is the editor's again.
		if resp, out := owner.do("POST", base+"actions/check-in-file", map[string]any{"file": file}); resp.StatusCode != 200 {
			t.Fatalf("check in = %d %v", resp.StatusCode, out)
		}
		_, raw := s.wopi(t, "GET", "/wopi/files/"+file, danaToken, "")
		var info map[string]any
		_ = json.Unmarshal(raw, &info)
		if info["UserCanWrite"] != true {
			t.Fatalf("CheckFileInfo once checked in = %s", raw)
		}
		if resp, raw := s.wopi(t, "POST", "/wopi/files/"+file+"/contents", danaToken, "after", "X-WOPI-Override", "PUT"); resp.StatusCode != 200 {
			t.Fatalf("a save once checked in = %d %s", resp.StatusCode, raw)
		}
	})
}
