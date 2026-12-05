package httpapi

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
)

// A bot's token reaches only where its owner could have put it, even if
// the bot were left there.
func TestBotTokenFollowsItsOwner(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s := newServerOn(t, d)
		owner := s.browser(t)
		s.setup(t, owner)
		_, w := owner.do("POST", "/workspaces", map[string]string{"name": "Team"})
		ws := w["id"].(string)
		ada := s.join(t, owner, ws, "ada@example.com", "Ada", "admin")
		_, made := ada.do("POST", "/bots", map[string]any{
			"name": "Ada's bot", "workspaces": []map[string]string{{"workspaceId": ws, "role": "member"}},
			"token": map[string]any{"canWrite": false},
		})
		secret := made["token"].(map[string]any)["secret"].(string)
		if code, _ := asToken(t, s, secret, "GET", "/workspaces/"+ws+"/tasks", ""); code != 200 {
			t.Fatalf("before = %d", code)
		}
		// Ada a member now, by hand, as if the bot had been left behind.
		if _, err := d.ExecContext(context.Background(), dollars(d, "UPDATE memberships SET role = 'member' WHERE user_id = ?"), ada.userID()); err != nil {
			t.Fatal(err)
		}
		if code, body := asToken(t, s, secret, "GET", "/workspaces/"+ws+"/tasks", ""); code != 403 || !strings.Contains(body, "owner") {
			t.Fatalf("after = %d %s", code, body)
		}
		if code, body := asToken(t, s, secret, "GET", "/workspaces", ""); code != 200 || strings.Contains(body, ws) {
			t.Fatalf("workspaces = %d %s", code, body)
		}
		// Through the API's own way: stepping down takes the bot out.
		if _, err := d.ExecContext(context.Background(), dollars(d, "UPDATE memberships SET role = 'admin' WHERE user_id = ?"), ada.userID()); err != nil {
			t.Fatal(err)
		}
		if resp, _ := owner.do("PATCH", "/workspaces/"+ws+"/members/"+ada.userID(), map[string]string{"role": "member"}); resp.StatusCode != 204 && resp.StatusCode != 200 {
			t.Fatalf("step down = %d", resp.StatusCode)
		}
		_, people := owner.doList("GET", "/workspaces/"+ws+"/people")
		for _, p := range people {
			if p["bot"] == true {
				t.Fatalf("the bot stayed: %v", people)
			}
		}
	})
}

// Widening a token's reach, giving a bot away and turning an account into a
// bot each ask for a recent sign-in; narrowing doesn't.
func TestBotChangesNeedARecentSignIn(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s := newServerOn(t, d)
		owner := s.browser(t)
		s.setup(t, owner)
		_, a := owner.do("POST", "/workspaces", map[string]string{"name": "A"})
		_, b := owner.do("POST", "/workspaces", map[string]string{"name": "B"})
		aID, bID := a["id"].(string), b["id"].(string)
		mia := s.join(t, owner, aID, "mia@example.com", "Mia", "admin")
		_, tok := owner.do("POST", "/me/tokens", map[string]any{"name": "Script", "canWrite": false, "workspaceIds": []string{aID, bID}})
		tokenID := tok["token"].(map[string]any)["id"].(string)
		_, bot := owner.do("POST", "/bots", map[string]any{"name": "Larry", "workspaces": []map[string]string{{"workspaceId": aID, "role": "member"}}})
		botID := bot["bot"].(map[string]any)["id"].(string)

		if _, err := d.ExecContext(context.Background(), dollars(d, "UPDATE sessions SET created_at = ?"), time.Now().Add(-11*time.Minute).UTC()); err != nil {
			t.Fatal(err)
		}
		if resp, body := owner.do("PATCH", "/me/tokens/"+tokenID, map[string]any{"workspaceIds": []string{aID}}); resp.StatusCode != 200 {
			t.Fatalf("narrowing = %d %v", resp.StatusCode, body)
		}
		for _, c := range []struct {
			method, path string
			body         any
		}{
			{"PATCH", "/me/tokens/" + tokenID, map[string]any{"workspaceIds": []string{aID, bID}}},
			{"PATCH", "/me/tokens/" + tokenID, map[string]any{"workspaceIds": []string{}}},
			{"PATCH", "/admin/bots/" + botID, map[string]string{"ownerId": mia.userID()}},
			{"POST", "/admin/users/" + mia.userID() + "/make-bot", map[string]string{"ownerId": owner.userID(), "confirmName": "Mia"}},
		} {
			if resp, body := owner.do(c.method, c.path, c.body); resp.StatusCode != 403 || body["error"] != "sign_in_again" {
				t.Errorf("%s %s with an old sign-in = %d %v", c.method, c.path, resp.StatusCode, body)
			}
		}
	})
}

// A bot's owner is named only to a workspace the owner is in.
func TestBotOwnerNamedOnlyInside(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s := newServerOn(t, d)
		owner := s.browser(t)
		s.setup(t, owner)
		_, w := owner.do("POST", "/workspaces", map[string]string{"name": "Team"})
		ws := w["id"].(string)
		_, made := owner.do("POST", "/bots", map[string]any{"name": "Larry", "workspaces": []map[string]string{{"workspaceId": ws, "role": "member"}}})
		botID := made["bot"].(map[string]any)["id"].(string)
		gus := s.join(t, owner, ws, "gus@example.com", "Gus", "guest")
		ownerOf := func(c *client, path string) any {
			t.Helper()
			_, list := c.doList("GET", path)
			for _, p := range list {
				if p["userId"] == botID {
					return p["owner"]
				}
			}
			t.Fatalf("no bot in %v", list)
			return nil
		}
		if ownerOf(gus, "/workspaces/"+ws+"/people") != "Shawn" || ownerOf(owner, "/workspaces/"+ws+"/members") != "Shawn" {
			t.Fatal("owner not named inside")
		}
		// Shawn out of Team (by hand: an owner can't leave a bot behind).
		if _, err := d.ExecContext(context.Background(), dollars(d, "DELETE FROM memberships WHERE user_id = ? AND workspace_id = ?"), owner.userID(), ws); err != nil {
			t.Fatal(err)
		}
		if got := ownerOf(gus, "/workspaces/"+ws+"/people"); got != nil {
			t.Fatalf("owner named outside: %v", got)
		}
	})
}
