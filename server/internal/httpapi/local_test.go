package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

const testLocalKey = "a-key-of-enough-length-0123456789abcdef"

func localServer(t *testing.T) *testServer {
	t.Helper()
	s := newServerLocal(t, dbtest.Open(t), testLocalKey, nil)
	if err := s.acc.EnsureLocalOwner(t.Context()); err != nil {
		t.Fatal(err)
	}
	return s
}

// signIn opens the app's first address, as its window does.
func signInLocal(t *testing.T, c *client, key string) int {
	t.Helper()
	resp, _ := c.do("GET", "/auth/local?key="+key, nil)
	return resp.StatusCode
}

func TestLocalModeSignsInOnceWithItsKey(t *testing.T) {
	s := localServer(t)
	window := s.browser(t)
	if resp, _ := window.do("GET", "/me", nil); resp.StatusCode != 401 {
		t.Fatalf("before = %d", resp.StatusCode)
	}
	if code := signInLocal(t, s.browser(t), "wrong"); code != 403 {
		t.Fatalf("a wrong key = %d", code)
	}
	signInLocal(t, window, testLocalKey)
	resp, me := window.do("GET", "/me", nil)
	if resp.StatusCode != 200 || me["name"] != "You" {
		t.Fatalf("after = %d %v", resp.StatusCode, me)
	}
	// Used once, it's gone: another program that read it later gets nothing.
	other := s.browser(t)
	if code := signInLocal(t, other, testLocalKey); code != 403 {
		t.Fatalf("again = %d", code)
	}
	if resp, _ := other.do("GET", "/me", nil); resp.StatusCode != 401 {
		t.Fatalf("the other program = %d", resp.StatusCode)
	}
	_, state := window.do("GET", "/auth/state", nil)
	if state["local"] != true || state["setupRequired"] != false {
		t.Fatalf("state = %v", state)
	}
}

func TestLocalModeProvesItKnowsTheKey(t *testing.T) {
	s := localServer(t)
	resp, err := http.Get(s.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if got := resp.Header.Get("X-Mila-Local-Proof"); got != challengeOf(testLocalKey) {
		t.Fatalf("proof = %q", got)
	}
	// Only there: nothing else needs it.
	resp, err = http.Get(s.URL + "/api/v1/auth/state")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if got := resp.Header.Get("X-Mila-Local-Proof"); got != "" {
		t.Fatalf("elsewhere = %q", got)
	}
}

func TestLocalModeAnswersOnlyToItsOwnAddress(t *testing.T) {
	s := localServer(t)
	for _, path := range []string{"/", "/api/v1/auth/state"} {
		req, err := http.NewRequest("GET", s.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = "evil.example"
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != 403 {
			t.Fatalf("%s under another name = %d", path, resp.StatusCode)
		}
	}
}

func TestLocalModeClosesWhatNeedsOtherPeople(t *testing.T) {
	s := localServer(t)
	window := s.browser(t)
	signInLocal(t, window, testLocalKey)
	_, list := window.doList("GET", "/workspaces")
	ws := "/workspaces/" + list[0]["id"].(string)
	for _, c := range [][2]string{
		{"POST", "/auth/magic-link"},
		{"POST", "/auth/app-code"},
		{"POST", "/auth/setup"},
		{"POST", "/auth/sign-out"},
		{"POST", "/auth/passkey/begin"},
		{"POST", "/auth/desktop/code"},
		{"POST", "/me/passkeys/begin"},
		{"GET", "/me/sessions"},
		{"POST", "/me/delete"},
		{"POST", ws + "/invites"},
		{"GET", "/invites/x"},
		{"POST", ws + "/webhooks"},
		{"GET", ws + "/webhooks"},
		{"GET", ws + "/email-to-task"},
		{"DELETE", ws + "/members/x"},
		{"PATCH", ws + "/members/x"},
		{"GET", ws + "/projects/x/guests"},
		{"GET", "/admin/status"},
		{"GET", "/admin/email-servers"},
		{"POST", "/admin/email-servers"},
		{"PUT", "/admin/email-servers/in-use"},
		// Bots are open, but not the instance's side of them.
		{"GET", "/admin/bots"},
		{"PUT", "/admin/bots"},
		{"POST", "/admin/users/x/make-bot"},
	} {
		if resp, _ := window.do(c[0], c[1], map[string]string{}); resp.StatusCode != 403 {
			t.Errorf("%s %s = %d", c[0], c[1], resp.StatusCode)
		}
	}
	// The rest is Mila as usual, exports included, which elsewhere want a recent sign-in.
	if resp, made := window.do("POST", ws+"/tasks", map[string]string{"title": "A task"}); resp.StatusCode != 201 {
		t.Fatalf("a task = %d %v", resp.StatusCode, made)
	}
	if resp, _ := window.do("GET", ws+"/members", nil); resp.StatusCode != 200 {
		t.Fatalf("members = %d", resp.StatusCode)
	}
	if resp, body := window.do("POST", "/me/exports", map[string]string{"workspaceId": list[0]["id"].(string), "format": "json"}); resp.StatusCode >= 400 && strings.Contains(strings.ToLower(body["error"].(string)), "sign") {
		t.Fatalf("an export = %d %v", resp.StatusCode, body)
	}
}

// The app starts the server with nothing of the environment around it, but the
// mode turns off what would reach beyond this computer whatever it was started with:
// apps connecting by OAuth, and a test email.
func TestLocalModeKeepsOAuthAndMailOffWhateverItIsTold(t *testing.T) {
	s := newServerLocal(t, dbtest.Open(t), testLocalKey, func(d *Deps) { d.OAuth = true })
	if err := s.acc.EnsureLocalOwner(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{
		{"GET", "/.well-known/oauth-authorization-server"},
		{"GET", "/.well-known/oauth-protected-resource"},
		{"GET", "/.well-known/oauth-protected-resource/api/v1/mcp"},
		{"POST", "/oauth/register"},
		{"POST", "/oauth/token"},
	} {
		req, _ := http.NewRequest(c[0], s.URL+c[1], strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != 403 {
			t.Errorf("%s %s = %d", c[0], c[1], resp.StatusCode)
		}
	}
	window := s.browser(t)
	signInLocal(t, window, testLocalKey)
	if resp, _ := window.do("POST", "/me/settings/notifications/test-email", nil); resp.StatusCode != 403 {
		t.Errorf("a test email = %d", resp.StatusCode)
	}
}

func TestElsewhereThereIsNoLocalSignIn(t *testing.T) {
	s := newServerOn(t, dbtest.Open(t))
	if code := signInLocal(t, s.browser(t), testLocalKey); code != 404 {
		t.Fatalf("= %d", code)
	}
}

const testWatchKey = "a-watch-key-of-enough-length-0123456789ab"

// watch asks for the place's news as the desktop app does, with the key given.
func watch(t *testing.T, s *testServer, key, after string) (int, map[string]any) {
	t.Helper()
	path := s.URL + "/api/v1/local/watch"
	if after != "" {
		path += "?after=" + url.QueryEscape(after)
	}
	req, _ := http.NewRequest("GET", path, nil)
	if key != "" {
		req.Header.Set("X-Mila-Watch", key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var out map[string]any
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func TestTheAppHearsOfNotificationsWhileItsWindowIsElsewhere(t *testing.T) {
	s := newServerLocal(t, dbtest.Open(t), testLocalKey, func(d *Deps) { d.LocalWatchKey = testWatchKey })
	if err := s.acc.EnsureLocalOwner(t.Context()); err != nil {
		t.Fatal(err)
	}
	window := s.browser(t)
	signInLocal(t, window, testLocalKey)
	_, ws := window.do("POST", "/workspaces", map[string]string{"name": "Personal"})
	_, me := window.do("GET", "/me", nil)

	for _, key := range []string{"", "wrong", testLocalKey} {
		if code, _ := watch(t, s, key, ""); code == 200 {
			t.Fatalf("the key %q was let in", key)
		}
	}
	// The first time, only where to start, and the workspaces.
	spaces, err := s.acc.Workspaces(t.Context(), me["id"].(string))
	if err != nil || len(spaces) < 2 {
		t.Fatalf("workspaces = %d %v", len(spaces), err)
	}
	code, first := watch(t, s, testWatchKey, "")
	if code != 200 || first["workspaces"] != float64(len(spaces)) || len(first["notices"].([]any)) != 0 {
		t.Fatalf("first = %d %v", code, first)
	}
	start := first["cursor"].(string)

	notice := func(title string, read bool) {
		t.Helper()
		id := uuid.NewString()
		at := store.Now()
		time.Sleep(time.Millisecond)
		err := s.st.InsertNotification(t.Context(), sqlitedb.InsertNotificationParams{
			ID: id, UserID: me["id"].(string), WorkspaceID: ws["id"].(string), Kind: "reminder",
			Title: title, Body: "body of " + title, InApp: true, Now: at,
		})
		if err != nil {
			t.Fatal(err)
		}
		if read {
			if _, err := s.st.MarkNotificationRead(t.Context(), sqlitedb.MarkNotificationReadParams{ID: id, UserID: me["id"].(string), Now: store.NullNow()}); err != nil {
				t.Fatal(err)
			}
		}
	}
	notice("Read already", true)
	notice("Call the broker", false)
	_, next := watch(t, s, testWatchKey, start)
	got := next["notices"].([]any)
	if len(got) != 1 || got[0].(map[string]any)["title"] != "Call the broker" || got[0].(map[string]any)["body"] != "body of Call the broker" {
		t.Fatalf("after = %v", next)
	}
	// Asked again from where it left off, nothing new.
	if _, again := watch(t, s, testWatchKey, next["cursor"].(string)); len(again["notices"].([]any)) != 0 {
		t.Fatalf("again = %v", again)
	}
	// Twenty at a time, the oldest first.
	for i := range accounts.LocalNotices + 2 {
		notice(fmt.Sprintf("Reminder %02d", i), false)
	}
	_, many := watch(t, s, testWatchKey, next["cursor"].(string))
	list := many["notices"].([]any)
	if len(list) != accounts.LocalNotices || list[0].(map[string]any)["title"] != "Reminder 00" {
		t.Fatalf("many = %d, first %v", len(list), list[0])
	}
	_, rest := watch(t, s, testWatchKey, many["cursor"].(string))
	if len(rest["notices"].([]any)) != 2 {
		t.Fatalf("rest = %v", rest)
	}
}

func TestWatchingIsOnlyForTheAppsOwnPlace(t *testing.T) {
	// A server of other people's has no such thing, whatever is sent.
	if code, _ := watch(t, newServerOn(t, dbtest.Open(t)), testWatchKey, ""); code != 404 {
		t.Fatalf("a server = %d", code)
	}
	// Nor has a place started without a watch key, as an app from before starts it.
	if code, _ := watch(t, localServer(t), testWatchKey, ""); code != 404 {
		t.Fatalf("no watch key = %d", code)
	}
}

// An agent on this computer works in a place on it as on a server: with an API
// token, through the MCP endpoint, under a bot's name. Nothing asks for a sign-in
// the window never had, and nothing is emailed, while the security log has it all.
func TestLocalModeOpensTokensBotsAndMCP(t *testing.T) {
	d := dbtest.Open(t)
	s := newServerLocal(t, d, testLocalKey, nil)
	if err := s.acc.EnsureLocalOwner(t.Context()); err != nil {
		t.Fatal(err)
	}
	window := s.browser(t)
	signInLocal(t, window, testLocalKey)
	_, me := window.do("GET", "/me", nil)

	// The window signed in long ago: here that is no reason to ask again.
	if _, err := d.ExecContext(t.Context(), "UPDATE sessions SET created_at = ?", time.Now().Add(-3*time.Hour).UTC()); err != nil {
		t.Fatal(err)
	}
	s.mail.mu.Lock()
	s.mail.last = ""
	s.mail.mu.Unlock()

	// Tokens: made, listed, grown and revoked.
	_, list := window.doList("GET", "/workspaces")
	personal := list[0]["id"].(string)
	resp, made := window.do("POST", "/me/tokens", map[string]any{"name": "Script", "canWrite": true, "workspaceIds": []string{personal}})
	if resp.StatusCode != 201 || !strings.HasPrefix(made["secret"].(string), accounts.TokenPrefix) {
		t.Fatalf("a token = %d %v", resp.StatusCode, made)
	}
	mine := made["token"].(map[string]any)["id"].(string)
	if resp, tokens := window.doList("GET", "/me/tokens"); resp.StatusCode != 200 || len(tokens) != 1 {
		t.Fatalf("tokens = %d %v", resp.StatusCode, tokens)
	}
	if code, _ := tokenCall(t, s, made["secret"].(string), "GET", "/workspaces/"+personal+"/tasks", "", nil); code != 200 {
		t.Fatalf("the token = %d", code)
	}

	// Bots: on, whatever the instance's setting says, which no admin can change
	// here; and one may join Personal, since nobody else is there.
	if err := s.st.SetInstanceSetting(t.Context(), "bots", "off"); err != nil {
		t.Fatal(err)
	}
	_, bots := window.do("GET", "/bots", nil)
	if bots["canMake"] != true {
		t.Fatalf("bots with Personal alone = %v", bots)
	}
	ws := personal
	if resp, made := window.do("POST", "/bots", map[string]any{"name": "Helper", "workspaces": []map[string]string{{"workspaceId": ws, "role": "guest"}}}); resp.StatusCode != 400 {
		t.Fatalf("a bot as a guest = %d %v", resp.StatusCode, made)
	}
	resp, bot := window.do("POST", "/bots", map[string]any{
		"name": "Helper", "workspaces": []map[string]string{{"workspaceId": ws, "role": "member"}}, "token": map[string]any{"canWrite": true},
	})
	if resp.StatusCode != 201 {
		t.Fatalf("a bot = %d %v", resp.StatusCode, bot)
	}
	botID := bot["bot"].(map[string]any)["id"].(string)
	secret := bot["token"].(map[string]any)["secret"].(string)
	if _, members := window.doList("GET", "/workspaces/"+ws+"/members"); len(members) != 2 {
		t.Fatalf("Personal's members = %v", members)
	}
	// And any other workspace, as a member.
	_, garden := window.do("POST", "/workspaces", map[string]string{"name": "Garden"})
	if resp, body := window.do("PUT", "/bots/"+botID+"/workspaces/"+garden["id"].(string), map[string]string{"role": "member"}); resp.StatusCode != 200 {
		t.Fatalf("into Garden = %d %v", resp.StatusCode, body)
	}
	resp, second := window.do("POST", "/bots/"+botID+"/tokens", map[string]any{"name": "Second", "canWrite": false, "workspaceIds": []string{ws}})
	if resp.StatusCode != 201 {
		t.Fatalf("a bot's token = %d %v", resp.StatusCode, second)
	}
	if resp, body := window.do("PATCH", "/bots/"+botID+"/tokens/"+second["token"].(map[string]any)["id"].(string), map[string]any{"workspaceIds": nil}); resp.StatusCode != 200 {
		t.Fatalf("a bot's token grown = %d %v", resp.StatusCode, body)
	}
	if resp, body := window.do("PATCH", "/me/tokens/"+mine, map[string]any{"workspaceIds": nil}); resp.StatusCode != 200 {
		t.Fatalf("a token grown = %d %v", resp.StatusCode, body)
	}
	if resp, _ := window.do("DELETE", "/me/tokens/"+mine, nil); resp.StatusCode != 204 {
		t.Fatalf("revoke = %d", resp.StatusCode)
	}
	if got := s.mail.lastText(); got != "" {
		t.Fatalf("emailed on this computer: %q", got)
	}

	// The bot works through the MCP endpoint, at the place's own address, as itself.
	cs, err := mcpOver(t, s, secret, "?workspace=Personal")
	if err != nil {
		t.Fatal(err)
	}
	out, failed := call(t, cs, "add_task", map[string]any{"title": "Water the beans"})
	if failed {
		t.Fatalf("add_task = %v", out)
	}
	task := named(out["task"], "id")
	_, events := window.doList("GET", "/workspaces/"+ws+"/tasks/"+task+"/activity")
	if len(events) == 0 || events[0]["actorName"] != "Helper" || events[0]["actorId"] == me["id"] {
		t.Fatalf("activity = %v", events)
	}
	// Still only under its own name: another Host is refused, token or no token.
	req, _ := http.NewRequest("POST", s.URL+mcpPath, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Host = "evil.example"
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if resp, err := http.DefaultClient.Do(req); err != nil {
		t.Fatal(err)
	} else if _ = resp.Body.Close(); resp.StatusCode != 403 {
		t.Fatalf("under another name = %d", resp.StatusCode)
	}
	// A web page can't send the token through the person's browser: no answer to
	// a preflight lets it, and a request from another site is refused anyway.
	req, _ = http.NewRequest("OPTIONS", s.URL+mcpPath, nil)
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "authorization, content-type")
	if resp, err := http.DefaultClient.Do(req); err != nil {
		t.Fatal(err)
	} else if _ = resp.Body.Close(); resp.Header.Get("Access-Control-Allow-Origin") != "" || resp.Header.Get("Access-Control-Allow-Headers") != "" {
		t.Fatalf("a preflight = %d %v", resp.StatusCode, resp.Header)
	}
	req, _ = http.NewRequest("POST", s.URL+mcpPath, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if resp, err := http.DefaultClient.Do(req); err != nil {
		t.Fatal(err)
	} else if _ = resp.Body.Close(); resp.StatusCode != 403 {
		t.Fatalf("from another site = %d", resp.StatusCode)
	}

	// The security log has what was done, in the person's own.
	_, page := window.do("GET", "/me/security-events?limit=50", nil)
	kinds := map[string]int{}
	for _, e := range page["events"].([]any) {
		kinds[e.(map[string]any)["kind"].(string)]++
	}
	for _, kind := range []string{accounts.EventTokenMade, accounts.EventTokenRevoked, accounts.EventBotMade, accounts.EventBotTokenMade} {
		if kinds[kind] == 0 {
			t.Errorf("no %s in %v", kind, kinds)
		}
	}
}

// The window's way in counts as recent in the desktop app's mode alone: a server
// asks for a recent sign-in whatever a session says it came from.
func TestOnlyTheLocalWindowSkipsTheRecentSignIn(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s := newServerOn(t, d)
		owner := s.browser(t)
		s.setup(t, owner)
		q := "UPDATE sessions SET created_at = ?, method = 'local'"
		if d.Dialect == db.Postgres {
			q = "UPDATE sessions SET created_at = $1, method = 'local'"
		}
		if _, err := d.ExecContext(t.Context(), q, time.Now().Add(-time.Hour).UTC()); err != nil {
			t.Fatal(err)
		}
		if resp, body := owner.do("POST", "/me/tokens", map[string]any{"name": "Script", "canWrite": true}); resp.StatusCode != 403 || body["error"] != "sign_in_again" {
			t.Fatalf("a token = %d %v", resp.StatusCode, body)
		}
	})
}

// On a server a bot never joins a Personal workspace, which is one person's
// alone, and someone with nothing else can't make one.
func TestOnServersABotNeverJoinsPersonal(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s := newServerOn(t, d)
		owner := s.browser(t)
		s.setup(t, owner)
		_, spaces := owner.doList("GET", "/workspaces")
		personal := spaces[0]["id"].(string)
		if _, bots := owner.do("GET", "/bots", nil); bots["canMake"] != false {
			t.Fatalf("with Personal alone = %v", bots)
		}
		owner.do("POST", "/workspaces", map[string]string{"name": "Team"})
		if resp, body := owner.do("POST", "/bots", map[string]any{"name": "Helper", "workspaces": []map[string]string{{"workspaceId": personal, "role": "member"}}}); resp.StatusCode != 400 {
			t.Fatalf("a bot into Personal = %d %v", resp.StatusCode, body)
		}
	})
}

// localWithToken is a place on this computer, its window signed in, and a token
// of the person's that can write.
func localWithToken(t *testing.T) (*testServer, *db.DB, *client, string, string) {
	t.Helper()
	d := dbtest.Open(t)
	s := newServerLocal(t, d, testLocalKey, nil)
	if err := s.acc.EnsureLocalOwner(t.Context()); err != nil {
		t.Fatal(err)
	}
	window := s.browser(t)
	signInLocal(t, window, testLocalKey)
	_, list := window.doList("GET", "/workspaces")
	ws := list[0]["id"].(string)
	resp, made := window.do("POST", "/me/tokens", map[string]any{"name": "Script", "canWrite": true})
	if resp.StatusCode != 201 {
		t.Fatalf("a token = %d %v", resp.StatusCode, made)
	}
	return s, d, window, ws, made["secret"].(string)
}

// The MCP endpoint's tools call the server as if from outside: what the mode
// closes stays closed to them.
func TestLocalModeClosesTheSameToTheMCPToolsCalls(t *testing.T) {
	s, _, _, ws, secret := localWithToken(t)
	outer, _ := http.NewRequest("POST", s.URL+mcpPath, nil)
	inside := &http.Client{Transport: inProcess{h: s.Config.Handler, outer: outer}}
	for _, c := range [][2]string{
		{"GET", "/workspaces/" + ws + "/webhooks"},
		{"PATCH", "/workspaces/" + ws + "/members/x"},
	} {
		req, _ := http.NewRequest(c[0], "http://mila.internal/api/v1"+c[1], strings.NewReader(`{"role":"member"}`))
		req.Header.Set("Authorization", "Bearer "+secret)
		req.Header.Set("Content-Type", "application/json")
		resp, err := inside.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&body)
		_ = resp.Body.Close()
		if resp.StatusCode != 403 || body["error"] != "forbidden" || !strings.Contains(body["message"].(string), "on this computer") {
			t.Errorf("%s %s from inside = %d %v", c[0], c[1], resp.StatusCode, body)
		}
	}
}

// Tokens are open here, but a token still manages no bots and no tokens.
func TestLocalModeTokensManageNoBotsOrTokens(t *testing.T) {
	s, _, _, _, secret := localWithToken(t)
	for _, c := range [][2]string{{"GET", "/bots"}, {"POST", "/bots"}, {"GET", "/me/tokens"}, {"POST", "/me/tokens"}} {
		if code, body := tokenCall(t, s, secret, c[0], c[1], "{}", nil); code != 403 || body["error"] != "token_not_allowed" {
			t.Errorf("%s %s with a token = %d %v", c[0], c[1], code, body)
		}
	}
}

// Only the window's own way in counts as recent: a session that came another
// way, were there one, meets the usual check.
func TestLocalModeAsksAnyOtherSessionForARecentSignIn(t *testing.T) {
	_, d, window, _, _ := localWithToken(t)
	if _, err := d.ExecContext(t.Context(), "UPDATE sessions SET created_at = ?, method = 'magic_link'", time.Now().Add(-time.Hour).UTC()); err != nil {
		t.Fatal(err)
	}
	if resp, body := window.do("POST", "/me/tokens", map[string]any{"name": "Another", "canWrite": true}); resp.StatusCode != 403 || body["error"] != "sign_in_again" {
		t.Fatalf("a token = %d %v", resp.StatusCode, body)
	}
}

// On a server, making a token, a person's or a bot's, emails its owner, and a
// bot made with a token wants a recent sign-in as any token does.
func TestOnServersTokensStillEmailAndBotsWantARecentSignIn(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s := newServerOn(t, d)
		owner := s.browser(t)
		s.setup(t, owner)
		_, team := owner.do("POST", "/workspaces", map[string]string{"name": "Team"})
		ws := team["id"].(string)

		if resp, _ := owner.do("POST", "/me/tokens", map[string]any{"name": "Script", "canWrite": true}); resp.StatusCode != 201 {
			t.Fatalf("a token = %d", resp.StatusCode)
		}
		if got := s.mail.lastText(); !strings.Contains(got, `An API token named "Script" was just made for your account`) {
			t.Fatalf("the email = %q", got)
		}
		resp, bot := owner.do("POST", "/bots", map[string]any{
			"name": "Helper", "workspaces": []map[string]string{{"workspaceId": ws, "role": "member"}}, "token": map[string]any{"canWrite": false},
		})
		if resp.StatusCode != 201 {
			t.Fatalf("a bot = %d %v", resp.StatusCode, bot)
		}
		if got := s.mail.lastText(); !strings.Contains(got, "was just made for your bot Helper") {
			t.Fatalf("the bot's email = %q", got)
		}

		q := "UPDATE sessions SET created_at = ?"
		if d.Dialect == db.Postgres {
			q = "UPDATE sessions SET created_at = $1"
		}
		if _, err := d.ExecContext(t.Context(), q, time.Now().Add(-time.Hour).UTC()); err != nil {
			t.Fatal(err)
		}
		if resp, body := owner.do("POST", "/bots", map[string]any{
			"name": "Later", "workspaces": []map[string]string{{"workspaceId": ws, "role": "member"}}, "token": map[string]any{"canWrite": false},
		}); resp.StatusCode != 403 || body["error"] != "sign_in_again" {
			t.Fatalf("a bot with a token, signed in long ago = %d %v", resp.StatusCode, body)
		}
	})
}
