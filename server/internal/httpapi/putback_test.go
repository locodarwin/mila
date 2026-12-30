package httpapi

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
)

// Someone who took an account and changed its address loses it as an admin puts the address back.
func TestAnAdminPutsAnAddressBack(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s := newServerOn(t, d)
		owner := s.browser(t)
		s.setup(t, owner)
		_, ws := owner.do("POST", "/workspaces", map[string]any{"name": "Tidewater"})
		dana := s.join(t, owner, ws["id"].(string), "dana@example.com", "Dana", "member")
		id := dana.userID()
		dana.do("POST", "/me/email", map[string]string{"email": "eve@example.org"})
		if resp, out := dana.do("POST", "/auth/email/verify", map[string]string{"token": s.mail.token(t)}); resp.StatusCode != 200 {
			t.Fatal(resp.StatusCode, out)
		}
		resp, raw := owner.request("GET", "/admin/users", nil)
		var users []struct {
			ID, Email    string
			FormerEmails []string
		}
		if err := json.Unmarshal(raw, &users); err != nil || resp.StatusCode != 200 {
			t.Fatal(resp.StatusCode, err)
		}
		for _, u := range users {
			if want := map[bool]string{true: "dana@example.com"}[u.ID == id]; strings.Join(u.FormerEmails, ",") != want {
				t.Errorf("%s had %v", u.Email, u.FormerEmails)
			}
		}
		if resp, out := owner.do("POST", "/admin/users/"+id+"/sign-out", map[string]string{"email": "other@example.org"}); resp.StatusCode != 422 && resp.StatusCode != 400 {
			t.Errorf("an address it never had: %d %v", resp.StatusCode, out)
		}
		eve := s.browser(t)
		eve.do("POST", "/auth/magic-link", map[string]string{"email": "eve@example.org"})
		link := s.mail.token(t)
		if resp, out := owner.do("POST", "/admin/users/"+id+"/sign-out", map[string]string{"email": "dana@example.com"}); resp.StatusCode != 200 {
			t.Fatal(resp.StatusCode, out)
		}
		if resp, out := eve.do("POST", "/auth/magic-link/verify", map[string]string{"token": link}); resp.StatusCode != 403 {
			t.Errorf("a link sent before: %d %v", resp.StatusCode, out)
		}
		if said := s.mail.lastText(); !strings.Contains(said, "has this email address again") {
			t.Errorf("the notice says %q", said)
		}
		before := s.mail.lastText()
		s.browser(t).do("POST", "/auth/magic-link", map[string]string{"email": "eve@example.org"})
		if s.mail.lastText() != before {
			t.Error("the other address still gets a link")
		}
		back := s.browser(t)
		back.do("POST", "/auth/magic-link", map[string]string{"email": "dana@example.com"})
		if _, me := back.do("POST", "/auth/magic-link/verify", map[string]string{"token": s.mail.token(t)}); me["id"] != id {
			t.Errorf("its owner signs in to %v", me["id"])
		}
	})
}
