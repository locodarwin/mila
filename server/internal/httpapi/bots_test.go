package httpapi

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
)

// asTokenJSON is asToken with the answer read as an object.
func asTokenJSON(t *testing.T, s *testServer, secret, method, path, body string) (int, map[string]any) {
	t.Helper()
	code, text := asToken(t, s, secret, method, path, body)
	var out map[string]any
	_ = json.Unmarshal([]byte(text), &out)
	return code, out
}

// securityKinds lists the kinds in someone's security log, newest first.
func securityKinds(c *client) []string {
	c.t.Helper()
	_, page := c.do("GET", "/me/security-events?limit=100", nil)
	var out []string
	items, _ := page["events"].([]any)
	for _, it := range items {
		out = append(out, it.(map[string]any)["kind"].(string))
	}
	return out
}

func TestBots(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s := newServerOn(t, d)
		owner := s.browser(t)
		s.setup(t, owner)
		ws := map[string]string{}
		for _, name := range []string{"Team", "Other", "Third"} {
			_, w := owner.do("POST", "/workspaces", map[string]string{"name": name})
			ws[name] = w["id"].(string)
		}
		mia := s.join(t, owner, ws["Team"], "mia@example.com", "Mia", "member")

		// Making one, in two workspaces, with its first token.
		resp, made := owner.do("POST", "/bots", map[string]any{
			"name": "Larry",
			"workspaces": []map[string]string{
				{"workspaceId": ws["Team"], "role": "member"}, {"workspaceId": ws["Other"], "role": "member"},
				{"workspaceId": ws["Third"], "role": "guest"},
			},
			"token": map[string]any{"canWrite": true},
		})
		if resp.StatusCode != 201 {
			t.Fatalf("make = %d %v", resp.StatusCode, made)
		}
		bot := made["bot"].(map[string]any)
		botID := bot["id"].(string)
		secret := made["token"].(map[string]any)["secret"].(string)
		if bot["ownerName"] != "Shawn" || len(bot["workspaces"].([]any)) != 3 || bot["tokens"] != float64(1) {
			t.Fatalf("bot = %v", bot)
		}
		_, list := owner.do("GET", "/bots", nil)
		if list["canMake"] != true || len(list["bots"].([]any)) != 1 || list["max"] != float64(25) {
			t.Fatalf("list = %v", list)
		}

		// It shows as a bot, with its owner, and no address.
		_, people := owner.doList("GET", "/workspaces/"+ws["Team"]+"/people")
		found := false
		for _, p := range people {
			if p["userId"] == botID {
				found = p["bot"] == true && p["owner"] == "Shawn" && p["name"] == "Larry"
			}
		}
		_, members := owner.doList("GET", "/workspaces/"+ws["Team"]+"/members")
		for _, m := range members {
			if m["userId"] == botID && (m["email"] != "" || m["bot"] != true || m["role"] != "member") {
				t.Fatalf("member = %v", m)
			}
		}
		if !found {
			t.Fatalf("people = %v", people)
		}

		// Its token acts as it: a comment is the bot's.
		code, task := asTokenJSON(t, s, secret, "POST", "/workspaces/"+ws["Team"]+"/tasks", `{"title":"Run the checks"}`)
		if code != 201 {
			t.Fatalf("task = %d %v", code, task)
		}
		code, comment := asTokenJSON(t, s, secret, "POST", "/workspaces/"+ws["Team"]+"/comments", fmt.Sprintf(`{"task_id":%q,"body":"Checks pass."}`, task["id"]))
		if code != 201 || comment["author_id"] != botID {
			t.Fatalf("comment = %d %v", code, comment)
		}
		if code, me := asTokenJSON(t, s, secret, "GET", "/me", ""); code != 200 || me["bot"] != true || me["email"] != "" {
			t.Fatalf("me = %d %v", code, me)
		}

		// A bot's token manages no bots and no tokens.
		for _, c := range []struct{ method, path string }{
			{"GET", "/bots"}, {"POST", "/bots"}, {"GET", "/bots/" + botID}, {"POST", "/bots/" + botID + "/tokens"},
			{"GET", "/me/tokens"}, {"POST", "/me/tokens"}, {"GET", "/admin/bots"},
		} {
			if code, _ := asToken(t, s, secret, c.method, c.path, "{}"); code != 403 {
				t.Fatalf("%s %s with a bot's token = %d", c.method, c.path, code)
			}
		}

		// Someone else can't see or manage it.
		if resp, _ := mia.do("GET", "/bots/"+botID, nil); resp.StatusCode != 404 {
			t.Fatalf("Mia reads it = %d", resp.StatusCode)
		}
		if resp, _ := mia.do("DELETE", "/bots/"+botID, nil); resp.StatusCode != 404 {
			t.Fatalf("Mia deletes it = %d", resp.StatusCode)
		}
		// Mia, a member, may not add people to Team, so not a bot either.
		_, miaBot := mia.do("POST", "/bots", map[string]any{"name": "Mia's", "workspaces": []any{}})
		miaBotID := miaBot["bot"].(map[string]any)["id"].(string)
		if resp, body := mia.do("PUT", "/bots/"+miaBotID+"/workspaces/"+ws["Team"], map[string]string{"role": "member"}); resp.StatusCode != 403 {
			t.Fatalf("Mia adds her bot = %d %v", resp.StatusCode, body)
		}
		// Never an admin, nor in a Personal workspace.
		var personal string
		_, spaces := owner.doList("GET", "/workspaces")
		for _, w := range spaces {
			if w["isPersonal"] == true {
				personal = w["id"].(string)
			}
		}
		if resp, _ := owner.do("PUT", "/bots/"+botID+"/workspaces/"+personal, map[string]string{"role": "member"}); resp.StatusCode != 400 {
			t.Fatalf("into Personal = %d", resp.StatusCode)
		}
		if resp, _ := owner.do("PATCH", "/workspaces/"+ws["Team"]+"/members/"+botID, map[string]string{"role": "admin"}); resp.StatusCode != 400 {
			t.Fatalf("made admin = %d", resp.StatusCode)
		}

		// A token reaching two of its workspaces, changed without a new secret.
		resp, two := owner.do("POST", "/bots/"+botID+"/tokens", map[string]any{
			"name": "Reviews", "canWrite": false, "workspaceIds": []string{ws["Team"], ws["Other"]},
		})
		if resp.StatusCode != 201 {
			t.Fatalf("token = %d %v", resp.StatusCode, two)
		}
		reviews := two["secret"].(string)
		tokenID := two["token"].(map[string]any)["id"].(string)
		if ids := two["token"].(map[string]any)["workspaceIds"].([]any); len(ids) != 2 {
			t.Fatalf("reach = %v", two)
		}
		if code, _ := asToken(t, s, reviews, "GET", "/workspaces/"+ws["Third"]+"/tasks", ""); code != 403 {
			t.Fatalf("third = %d", code)
		}
		if code, body := asToken(t, s, reviews, "GET", "/workspaces", ""); code != 200 || strings.Contains(body, ws["Third"]) || !strings.Contains(body, ws["Other"]) {
			t.Fatalf("workspaces = %d %s", code, body)
		}
		if resp, body := owner.do("PATCH", "/bots/"+botID+"/tokens/"+tokenID, map[string]any{"workspaceIds": []string{ws["Third"]}}); resp.StatusCode != 200 || body["canWrite"] != false {
			t.Fatalf("change reach = %d %v", resp.StatusCode, body)
		}
		if code, _ := asToken(t, s, reviews, "GET", "/workspaces/"+ws["Third"]+"/tasks", ""); code != 200 {
			t.Fatalf("third after = %d", code)
		}
		if code, _ := asToken(t, s, reviews, "GET", "/workspaces/"+ws["Team"]+"/tasks", ""); code != 403 {
			t.Fatalf("team after = %d", code)
		}
		// Only workspaces it is in.
		if resp, _ := owner.do("PATCH", "/bots/"+botID+"/tokens/"+tokenID, map[string]any{"workspaceIds": []string{personal}}); resp.StatusCode != 404 {
			t.Fatalf("reach outside = %d", resp.StatusCode)
		}
		// All of them, now and later.
		if resp, body := owner.do("PATCH", "/bots/"+botID+"/tokens/"+tokenID, map[string]any{"workspaceIds": []string{}}); resp.StatusCode != 200 || body["workspaceIds"] != nil {
			t.Fatalf("all = %d %v", resp.StatusCode, body)
		}
		if code, _ := asToken(t, s, reviews, "GET", "/workspaces/"+ws["Team"]+"/tasks", ""); code != 200 {
			t.Fatalf("team with all = %d", code)
		}

		// Leaving a workspace takes it out of a token's reach; a token
		// left reaching none stops.
		resp, one := owner.do("POST", "/bots/"+botID+"/tokens", map[string]any{"name": "Other only", "canWrite": false, "workspaceIds": []string{ws["Other"]}})
		if resp.StatusCode != 201 {
			t.Fatalf("one = %d", resp.StatusCode)
		}
		if resp, _ := owner.do("DELETE", "/bots/"+botID+"/workspaces/"+ws["Other"], nil); resp.StatusCode != 200 {
			t.Fatalf("remove = %d", resp.StatusCode)
		}
		if code, _ := asToken(t, s, one["secret"].(string), "GET", "/workspaces", ""); code != 401 {
			t.Fatalf("token reaching only a workspace left = %d", code)
		}

		// The owner's security log has it all.
		kinds := strings.Join(securityKinds(owner), " ")
		for _, k := range []string{"bot_made", "bot_token_made", "bot_token_reach_changed"} {
			if !strings.Contains(kinds, k) {
				t.Fatalf("%s not in the owner's log: %s", k, kinds)
			}
		}
		if resp, _ := owner.do("DELETE", "/bots/"+botID+"/tokens/"+tokenID, nil); resp.StatusCode != 204 {
			t.Fatalf("revoke = %d", resp.StatusCode)
		}
		if code, _ := asToken(t, s, reviews, "GET", "/workspaces", ""); code != 401 {
			t.Fatalf("revoked = %d", code)
		}
		if !strings.Contains(strings.Join(securityKinds(owner), " "), "bot_token_revoked") {
			t.Fatal("revoke not in the owner's log")
		}

		// The admin's switch: off, no bots and no bots' tokens; people's
		// tokens go on.
		_, own := owner.do("POST", "/me/tokens", map[string]any{"name": "Mine", "canWrite": false})
		if resp, body := owner.do("PUT", "/admin/bots", map[string]bool{"allowed": false}); resp.StatusCode != 200 || body["allowed"] != false {
			t.Fatalf("off = %d %v", resp.StatusCode, body)
		}
		if code, _ := asToken(t, s, secret, "GET", "/workspaces", ""); code != 401 {
			t.Fatalf("bot's token while off = %d", code)
		}
		if code, _ := asToken(t, s, own["secret"].(string), "GET", "/workspaces", ""); code != 200 {
			t.Fatalf("own token while off = %d", code)
		}
		if resp, _ := owner.do("POST", "/bots", map[string]any{"name": "Another", "workspaces": []any{}}); resp.StatusCode != 403 {
			t.Fatalf("make while off = %d", resp.StatusCode)
		}
		if _, body := owner.do("GET", "/bots", nil); body["canMake"] != false || body["why"] == nil {
			t.Fatalf("list while off = %v", body)
		}
		if resp, _ := mia.do("PUT", "/admin/bots", map[string]bool{"allowed": true}); resp.StatusCode != 403 {
			t.Fatalf("Mia's switch = %d", resp.StatusCode)
		}
		owner.do("PUT", "/admin/bots", map[string]bool{"allowed": true})
		if code, _ := asToken(t, s, secret, "GET", "/workspaces", ""); code != 200 {
			t.Fatalf("bot's token on again = %d", code)
		}

		// Admin: every bot, and giving one to another owner.
		_, all := owner.do("GET", "/admin/bots", nil)
		if len(all["bots"].([]any)) != 2 {
			t.Fatalf("every bot = %v", all)
		}
		if resp, body := owner.do("PATCH", "/admin/bots/"+miaBotID, map[string]string{"ownerId": owner.userID()}); resp.StatusCode != 200 || body["ownerName"] != "Shawn" {
			t.Fatalf("give = %d %v", resp.StatusCode, body)
		}
		if !strings.Contains(strings.Join(securityKinds(mia), " "), "bot_given_away") || !strings.Contains(strings.Join(securityKinds(owner), " "), "bot_received") {
			t.Fatal("giving not in both logs")
		}
		if resp, _ := mia.do("GET", "/bots/"+miaBotID, nil); resp.StatusCode != 404 {
			t.Fatalf("Mia still has it = %d", resp.StatusCode)
		}

		// Deleting: the token stops, it leaves, and its comment keeps its name.
		if resp, _ := owner.do("DELETE", "/bots/"+botID, nil); resp.StatusCode != 204 {
			t.Fatalf("delete = %d", resp.StatusCode)
		}
		if code, _ := asToken(t, s, secret, "GET", "/workspaces", ""); code != 401 {
			t.Fatalf("token after delete = %d", code)
		}
		_, former := owner.doList("GET", "/workspaces/"+ws["Team"]+"/former-members")
		if len(former) != 1 || former[0]["name"] != "Larry" || former[0]["bot"] != true || former[0]["deleted"] != true {
			t.Fatalf("former = %v", former)
		}
		if !strings.Contains(strings.Join(securityKinds(owner), " "), "bot_deleted") {
			t.Fatal("delete not in the owner's log")
		}
	})
}

func TestBotLimit(t *testing.T) {
	s := newAuthServer(t)
	owner := s.browser(t)
	s.setup(t, owner)
	owner.do("POST", "/workspaces", map[string]string{"name": "Team"})
	for i := range 25 {
		if resp, body := owner.do("POST", "/bots", map[string]any{"name": fmt.Sprintf("Bot %d", i), "workspaces": []any{}}); resp.StatusCode != 201 {
			t.Fatalf("bot %d = %d %v", i, resp.StatusCode, body)
		}
	}
	if resp, _ := owner.do("POST", "/bots", map[string]any{"name": "One too many", "workspaces": []any{}}); resp.StatusCode != 409 {
		t.Fatalf("26th = %d", resp.StatusCode)
	}
	if _, body := owner.do("GET", "/bots", nil); body["canMake"] != false {
		t.Fatalf("list = %v", body)
	}
}

func TestTokenReachForPeople(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s := newServerOn(t, d)
		owner := s.browser(t)
		s.setup(t, owner)
		ids := map[string]string{}
		for _, name := range []string{"A", "B", "C"} {
			_, w := owner.do("POST", "/workspaces", map[string]string{"name": name})
			ids[name] = w["id"].(string)
		}
		resp, made := owner.do("POST", "/me/tokens", map[string]any{"name": "Two", "canWrite": true, "workspaceIds": []string{ids["A"], ids["B"]}})
		if resp.StatusCode != 201 {
			t.Fatalf("make = %d %v", resp.StatusCode, made)
		}
		secret, id := made["secret"].(string), made["token"].(map[string]any)["id"].(string)
		for name, want := range map[string]int{"A": 200, "B": 200, "C": 403} {
			if code, _ := asToken(t, s, secret, "GET", "/workspaces/"+ids[name]+"/tasks", ""); code != want {
				t.Fatalf("%s = %d, want %d", name, code, want)
			}
		}
		// The old field still makes a token for one.
		if resp, one := owner.do("POST", "/me/tokens", map[string]any{"name": "One", "canWrite": false, "workspaceId": ids["C"]}); resp.StatusCode != 201 || one["token"].(map[string]any)["workspaceId"] != ids["C"] {
			t.Fatalf("one = %d %v", resp.StatusCode, one)
		}
		// Changed, the secret stays and so does writing.
		if resp, body := owner.do("PATCH", "/me/tokens/"+id, map[string]any{"workspaceIds": []string{ids["C"]}}); resp.StatusCode != 200 || body["canWrite"] != true || body["workspaceId"] != ids["C"] {
			t.Fatalf("change = %d %v", resp.StatusCode, body)
		}
		for name, want := range map[string]int{"A": 403, "C": 200} {
			if code, _ := asToken(t, s, secret, "GET", "/workspaces/"+ids[name]+"/tasks", ""); code != want {
				t.Fatalf("%s after = %d, want %d", name, code, want)
			}
		}
		// A token can't change one.
		if code, _ := asToken(t, s, secret, "PATCH", "/me/tokens/"+id, `{"workspaceIds":[]}`); code != 403 {
			t.Fatalf("by a token = %d", code)
		}
		if !strings.Contains(strings.Join(securityKinds(owner), " "), "token_reach_changed") {
			t.Fatal("not in the security log")
		}
		_, list := owner.doList("GET", "/me/tokens")
		if len(list) != 2 || list[1]["workspaceIds"].([]any)[0] != ids["C"] {
			t.Fatalf("list = %v", list)
		}
	})
}

func TestBotNotifications(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s := newServerOn(t, d)
		owner := s.browser(t)
		s.setup(t, owner)
		_, w := owner.do("POST", "/workspaces", map[string]string{"name": "Team"})
		wsID := w["id"].(string)
		mia := s.join(t, owner, wsID, "mia@example.com", "Mia", "member")
		_, made := owner.do("POST", "/bots", map[string]any{"name": "Larry", "workspaces": []map[string]string{{"workspaceId": wsID, "role": "member"}}})
		botID := made["bot"].(map[string]any)["id"].(string)

		count := func(userID string) int {
			t.Helper()
			var n int
			if err := d.QueryRowContext(t.Context(), dollars(d, "SELECT COUNT(*) FROM notifications WHERE user_id = ?"), userID).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		assign := func(title string) {
			t.Helper()
			resp, task := mia.do("POST", "/workspaces/"+wsID+"/tasks", map[string]any{"title": title})
			if resp.StatusCode != 201 {
				t.Fatalf("task = %d %v", resp.StatusCode, task)
			}
			if resp, body := mia.do("POST", "/workspaces/"+wsID+"/task-assignees", map[string]any{"task_id": task["id"], "user_id": botID}); resp.StatusCode != 201 {
				t.Fatalf("assign = %d %v", resp.StatusCode, body)
			}
			if resp, body := mia.do("POST", "/workspaces/"+wsID+"/comments", map[string]any{"task_id": task["id"], "body": "Over to you, @[Larry](user:" + botID + ")"}); resp.StatusCode != 201 {
				t.Fatalf("comment = %d %v", resp.StatusCode, body)
			}
			for range 3 {
				if _, err := s.runner.RunDue(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
		}
		ownerBefore := count(owner.userID())

		// Off by default: neither the bot nor its owner hears.
		assign("First")
		// A bot has no notifications, so no email or push either.
		if count(botID) != 0 || count(owner.userID()) != ownerBefore {
			t.Fatalf("told: bot %d, owner %d (was %d)", count(botID), count(owner.userID()), ownerBefore)
		}

		// On, the owner hears of the assignment and the mention, by name.
		_, prefs := owner.do("GET", "/me/settings/notifications", nil)
		if prefs["bots"] != false {
			t.Fatalf("bots = %v", prefs["bots"])
		}
		prefs["bots"] = true
		if resp, body := owner.do("PUT", "/me/settings/notifications", prefs); resp.StatusCode != 200 || body["bots"] != true {
			t.Fatalf("save = %d %v", resp.StatusCode, body)
		}
		assign("Second")
		if count(botID) != 0 {
			t.Fatalf("the bot was told: %d", count(botID))
		}
		_, page := owner.do("GET", "/me/notifications", nil)
		var titles []string
		for _, it := range page["items"].([]any) {
			titles = append(titles, it.(map[string]any)["title"].(string))
		}
		joined := strings.Join(titles, "|")
		if !strings.Contains(joined, "Mia assigned Larry to Second") || !strings.Contains(joined, "Mia mentioned Larry in Second") || strings.Contains(joined, "First") {
			t.Fatalf("owner's notifications = %v", titles)
		}
	})
}
