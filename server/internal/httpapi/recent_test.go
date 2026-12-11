package httpapi

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
)

// What would let a stolen session outlast its theft needs a recent sign-in;
// signing in again on the same browser ends the session it replaces.
func TestRecentSignIn(t *testing.T) {
	d := dbtest.Open(t)
	s := newServerOn(t, d)
	owner := s.browser(t)
	s.setup(t, owner)

	q := "UPDATE sessions SET created_at = ?"
	if d.Dialect == db.Postgres {
		q = "UPDATE sessions SET created_at = $1"
	}
	if _, err := d.ExecContext(context.Background(), q, time.Now().Add(-11*time.Minute).UTC()); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		path string
		body any
	}{
		{"/me/passkeys/begin", nil},
		{"/me/email", map[string]string{"email": "new@example.com"}},
		{"/me/delete", map[string]string{"email": "shawn@example.com"}},
	} {
		resp, body := owner.do("POST", c.path, c.body)
		if resp.StatusCode != 403 || body["error"] != "sign_in_again" {
			t.Errorf("%s with an old sign-in = %d %v", c.path, resp.StatusCode, body)
		}
	}
	if _, list := owner.doList("GET", "/me/sessions"); len(list) != 1 {
		t.Fatalf("sessions before signing in again = %v", list)
	}

	if resp, _ := owner.do("POST", "/auth/magic-link", map[string]string{"email": "shawn@example.com"}); resp.StatusCode != 204 {
		t.Fatalf("magic link = %d", resp.StatusCode)
	}
	if resp, _ := owner.do("POST", "/auth/magic-link/verify", map[string]string{"token": s.mail.token(t)}); resp.StatusCode != 200 {
		t.Fatalf("verify = %d", resp.StatusCode)
	}
	if _, list := owner.doList("GET", "/me/sessions"); len(list) != 1 {
		t.Errorf("sessions after signing in again = %v, want the new one only", list)
	}
	if resp, body := owner.do("POST", "/me/email", map[string]string{"email": "new@example.com"}); resp.StatusCode != 204 {
		t.Errorf("email change after signing in again = %d %v", resp.StatusCode, body)
	}

	// With a passkey on the account, an email link is not enough.
	exec := func(sqlite, postgres string, args ...any) {
		t.Helper()
		q := sqlite
		if d.Dialect == db.Postgres {
			q = postgres
		}
		if _, err := d.ExecContext(context.Background(), q, args...); err != nil {
			t.Fatal(err)
		}
	}
	_, me := owner.do("GET", "/me", nil)
	exec("INSERT INTO passkeys (id, user_id, credential_id, credential, name, created_at) VALUES ('pk', ?, ?, '{}', 'Phone', ?)",
		"INSERT INTO passkeys (id, user_id, credential_id, credential, name, created_at) VALUES ('pk', $1, $2, '{}', 'Phone', $3)",
		me["id"], []byte{1, 2, 3}, time.Now().UTC())
	if resp, body := owner.do("POST", "/me/email", map[string]string{"email": "new@example.com"}); resp.StatusCode != 403 || body["error"] != "sign_in_again" {
		t.Errorf("email change by email link with a passkey on the account = %d %v", resp.StatusCode, body)
	}
	exec("UPDATE sessions SET method = 'passkey'", "UPDATE sessions SET method = 'passkey'")
	if resp, body := owner.do("POST", "/me/email", map[string]string{"email": "new@example.com"}); resp.StatusCode != 204 {
		t.Errorf("email change after a passkey sign-in = %d %v", resp.StatusCode, body)
	}

	// However often it is used, a session ends 90 days after signing in.
	exec("UPDATE sessions SET created_at = ?", "UPDATE sessions SET created_at = $1", time.Now().Add(-91*24*time.Hour).UTC())
	if resp, _ := owner.do("GET", "/me", nil); resp.StatusCode != 401 {
		t.Errorf("a session from 91 days ago = %d", resp.StatusCode)
	}
}

// Removing a passkey needs a recent sign-in, with a passkey while the
// account has one: otherwise an email link could remove every passkey and
// then do all a passkey sign-in guards, and any stolen session could
// remove them. The person is told by email.
func TestRemovingAPasskeyNeedsARecentSignIn(t *testing.T) {
	d := dbtest.Open(t)
	s := newServerOn(t, d)
	owner := s.browser(t)
	s.setup(t, owner)
	exec := func(sqlite, postgres string, args ...any) {
		t.Helper()
		q := sqlite
		if d.Dialect == db.Postgres {
			q = postgres
		}
		if _, err := d.ExecContext(context.Background(), q, args...); err != nil {
			t.Fatal(err)
		}
	}
	_, me := owner.do("GET", "/me", nil)
	exec("INSERT INTO passkeys (id, user_id, credential_id, credential, name, created_at) VALUES ('pk', ?, ?, '{}', 'Phone', ?)",
		"INSERT INTO passkeys (id, user_id, credential_id, credential, name, created_at) VALUES ('pk', $1, $2, '{}', 'Phone', $3)",
		me["id"], []byte{1, 2, 3}, time.Now().UTC())

	// A sign-in by email link a moment ago.
	exec("UPDATE sessions SET method = 'magic_link'", "UPDATE sessions SET method = 'magic_link'")
	if resp, body := owner.do("DELETE", "/me/passkeys/pk", nil); resp.StatusCode != 403 || body["error"] != "sign_in_again" {
		t.Errorf("removing a passkey after an email link = %d %v", resp.StatusCode, body)
	}
	if resp, body := owner.do("POST", "/me/email", map[string]string{"email": "new@example.com"}); resp.StatusCode != 403 {
		t.Errorf("an email change once the passkey should still be there = %d %v", resp.StatusCode, body)
	}

	// A passkey sign-in from 11 minutes ago.
	exec("UPDATE sessions SET method = 'passkey', created_at = ?", "UPDATE sessions SET method = 'passkey', created_at = $1", time.Now().Add(-11*time.Minute).UTC())
	if resp, body := owner.do("DELETE", "/me/passkeys/pk", nil); resp.StatusCode != 403 || body["error"] != "sign_in_again" {
		t.Errorf("removing a passkey after an old sign-in = %d %v", resp.StatusCode, body)
	}

	// A passkey sign-in a moment ago.
	exec("UPDATE sessions SET created_at = ?", "UPDATE sessions SET created_at = $1", time.Now().UTC())
	if resp, body := owner.do("DELETE", "/me/passkeys/pk", nil); resp.StatusCode != 204 {
		t.Fatalf("removing a passkey after a passkey sign-in = %d %v", resp.StatusCode, body)
	}
	if text := s.mail.lastText(); !strings.Contains(text, `"Phone"`) || !strings.Contains(text, "/settings/security") {
		t.Errorf("the email about the removed passkey reads %q", text)
	}
}

// After a reset, a recent email link is enough to set up a second step or
// a passkey, and to remove a passkey from before (the lost device's), while
// the person has passkeys from before, for the reset's days; nothing else
// it guards loosens. Reset can take the passkeys too.
func TestAResetLetsAnEmailLinkSetUp(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s := newServerOn(t, d)
		owner := s.browser(t)
		s.setup(t, owner)
		exec := func(q string, args ...any) {
			t.Helper()
			if _, err := d.ExecContext(context.Background(), rebindQ(d, q), args...); err != nil {
				t.Fatal(err)
			}
		}
		_, me := owner.do("GET", "/me", nil)
		addPasskey := func(id string) {
			t.Helper()
			exec("INSERT INTO passkeys (id, user_id, credential_id, credential, name, created_at) VALUES (?, ?, ?, '{}', 'Lost phone', ?)",
				id, me["id"], []byte(id), time.Now().Add(-30*24*time.Hour).UTC())
		}
		addPasskey("pk")
		emailLink := func() {
			t.Helper()
			if resp, _ := owner.do("POST", "/auth/magic-link", map[string]string{"email": "shawn@example.com"}); resp.StatusCode != 204 {
				t.Fatalf("magic link = %d", resp.StatusCode)
			}
			if resp, body := owner.do("POST", "/auth/magic-link/verify", map[string]string{"token": s.mail.token(t)}); resp.StatusCode != 200 {
				t.Fatalf("verify = %d %v", resp.StatusCode, body)
			}
		}
		setup := []struct{ method, path string }{
			{"POST", "/me/second-step/apps"},
			{"POST", "/me/second-step/keys/begin"},
			{"POST", "/me/passkeys/begin"},
		}
		emailLink()
		for _, c := range setup {
			if resp, body := owner.do(c.method, c.path, nil); resp.StatusCode != 403 || body["error"] != "sign_in_again" {
				t.Errorf("before a reset, %s = %d %v", c.path, resp.StatusCode, body)
			}
		}

		// The admin resets (as a passkey sign-in), keeping the passkeys.
		exec("UPDATE sessions SET method = 'passkey'")
		if resp, body := owner.do("POST", "/admin/users/"+me["id"].(string)+"/second-step/reset", nil); resp.StatusCode != 204 {
			t.Fatalf("reset = %d %v", resp.StatusCode, body)
		}
		emailLink()
		for _, c := range setup {
			if resp, body := owner.do(c.method, c.path, nil); resp.StatusCode != 200 {
				t.Errorf("after a reset, %s = %d %v", c.path, resp.StatusCode, body)
			}
		}
		for _, c := range []struct {
			path string
			body any
		}{
			{"/me/email", map[string]string{"email": "new@example.com"}},
			{"/me/tokens", map[string]any{"name": "Agent", "canWrite": true}},
		} {
			if resp, body := owner.do("POST", c.path, c.body); resp.StatusCode != 403 || body["error"] != "sign_in_again" {
				t.Errorf("after a reset, %s = %d %v", c.path, resp.StatusCode, body)
			}
		}
		// Only for its days: 14, where no second step is required.
		exec("UPDATE second_step_resets SET reset_at = ?, ends_at = ?", time.Now().Add(-15*24*time.Hour).UTC(), time.Now().Add(-24*time.Hour).UTC())
		for _, c := range setup {
			if resp, body := owner.do(c.method, c.path, nil); resp.StatusCode != 403 || body["error"] != "sign_in_again" {
				t.Errorf("15 days after a reset, %s = %d %v", c.path, resp.StatusCode, body)
			}
		}
		exec("UPDATE second_step_resets SET reset_at = ?, ends_at = ?", time.Now().Add(-13*24*time.Hour).UTC(), time.Now().Add(24*time.Hour).UTC())
		if resp, body := owner.do("DELETE", "/me/passkeys/pk", nil); resp.StatusCode != 204 {
			t.Fatalf("removing the lost phone's passkey = %d %v", resp.StatusCode, body)
		}

		// Reset with the passkeys.
		addPasskey("pk2")
		exec("UPDATE sessions SET method = 'passkey'")
		if resp, body := owner.do("POST", "/admin/users/"+me["id"].(string)+"/second-step/reset", map[string]bool{"removePasskeys": true}); resp.StatusCode != 204 {
			t.Fatalf("reset with passkeys = %d %v", resp.StatusCode, body)
		}
		if _, list := owner.doList("GET", "/me/passkeys"); len(list) != 0 {
			t.Fatalf("passkeys left = %v", list)
		}
		if text := s.mail.lastText(); !strings.Contains(text, "Your passkey was removed too") {
			t.Errorf("reset email = %q", text)
		}
	})
}

func rebindQ(d *db.DB, q string) string {
	if d.Dialect != db.Postgres {
		return q
	}
	var b strings.Builder
	n := 0
	for _, r := range q {
		if r == '?' {
			n++
			b.WriteString("$" + strconv.Itoa(n))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// A workspace's owner changes need a recent sign-in, as an instance admin's
// changes to people do: changing a role, removing someone, inviting an
// owner and deleting the workspace. A stolen owner session alone can't
// demote or remove the other owners, hand the workspace over, or delete
// it. Leaving, and inviting a member, need none.
func TestOwnerChangesNeedRecentSignIn(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s := newServerOn(t, d)
		owner := s.browser(t)
		s.setup(t, owner)
		_, made := owner.do("POST", "/workspaces", map[string]string{"name": "Team"})
		ws := "/workspaces/" + made["id"].(string)
		dana := s.join(t, owner, made["id"].(string), "dana@example.com", "Dana", "owner")
		eve := s.join(t, owner, made["id"].(string), "eve@example.com", "Eve", "member")
		danaID, eveID := dana.userID(), eve.userID()
		role := func(id string) string {
			t.Helper()
			_, members := owner.doList("GET", ws+"/members")
			for _, m := range members {
				if m["userId"] == id {
					return m["role"].(string)
				}
			}
			return ""
		}

		q := "UPDATE sessions SET created_at = ?"
		if d.Dialect == db.Postgres {
			q = "UPDATE sessions SET created_at = $1"
		}
		if _, err := d.ExecContext(context.Background(), q, time.Now().Add(-11*time.Minute).UTC()); err != nil {
			t.Fatal(err)
		}
		for _, c := range []struct {
			method, path string
			body         any
		}{
			{"PATCH", ws + "/members/" + danaID, map[string]string{"role": "member"}},
			{"PATCH", ws + "/members/" + eveID, map[string]string{"role": "admin"}},
			{"DELETE", ws + "/members/" + danaID, nil},
			{"POST", ws + "/invites", map[string]string{"email": "new@example.com", "role": "owner"}},
			{"DELETE", ws, nil},
		} {
			if resp, body := owner.do(c.method, c.path, c.body); resp.StatusCode != 403 || body["error"] != "sign_in_again" {
				t.Errorf("%s %s %v with an old sign-in = %d %v", c.method, c.path, c.body, resp.StatusCode, body)
			}
		}
		if role(danaID) != "owner" || role(eveID) != "member" {
			t.Fatalf("roles after refused changes: Dana %q, Eve %q", role(danaID), role(eveID))
		}
		if resp, _ := owner.do("GET", ws+"/members", nil); resp.StatusCode != 200 {
			t.Fatalf("the workspace after a refused delete = %d", resp.StatusCode)
		}

		// Inviting a member, and leaving, need no recent sign-in.
		if resp, body := owner.do("POST", ws+"/invites", map[string]string{"email": "member@example.com", "role": "member"}); resp.StatusCode != 201 {
			t.Errorf("invite a member with an old sign-in = %d %v", resp.StatusCode, body)
		}
		if resp, body := eve.do("DELETE", ws+"/members/"+eveID, nil); resp.StatusCode != 204 {
			t.Errorf("Eve leaving with an old sign-in = %d %v", resp.StatusCode, body)
		}

		// Signed in again, each goes through.
		if resp, _ := owner.do("POST", "/auth/magic-link", map[string]string{"email": "shawn@example.com"}); resp.StatusCode != 204 {
			t.Fatalf("magic link = %d", resp.StatusCode)
		}
		if resp, body := owner.do("POST", "/auth/magic-link/verify", map[string]string{"token": s.mail.token(t)}); resp.StatusCode != 200 {
			t.Fatalf("verify = %d %v", resp.StatusCode, body)
		}
		for _, c := range []struct {
			method, path string
			body         any
			want         int
		}{
			{"PATCH", ws + "/members/" + danaID, map[string]string{"role": "member"}, 204},
			{"DELETE", ws + "/members/" + danaID, nil, 204},
			{"POST", ws + "/invites", map[string]string{"email": "new@example.com", "role": "owner"}, 201},
			{"DELETE", ws, nil, 204},
		} {
			if resp, body := owner.do(c.method, c.path, c.body); resp.StatusCode != c.want {
				t.Errorf("%s %s %v signed in again = %d %v", c.method, c.path, c.body, resp.StatusCode, body)
			}
		}
	})
}

// Inviting someone as an owner or an admin asks for a recent sign-in, as
// making a member one does: an old session left somewhere must not be
// enough to invite an address of its holder's as an admin.
func TestInvitingAnAdminNeedsARecentSignIn(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s := newServerOn(t, d)
		owner := s.browser(t)
		s.setup(t, owner)
		_, ws := owner.do("POST", "/workspaces", map[string]string{"name": "Team"})
		path := "/workspaces/" + ws["id"].(string) + "/invites"
		if _, err := d.ExecContext(context.Background(), rebindQ(d, "UPDATE sessions SET created_at = ?"), time.Now().Add(-11*time.Minute).UTC()); err != nil {
			t.Fatal(err)
		}
		for _, role := range []string{"owner", "admin"} {
			if resp, body := owner.do("POST", path, map[string]string{"email": role + "@example.com", "role": role}); resp.StatusCode != 403 || body["error"] != "sign_in_again" {
				t.Errorf("inviting an %s with an old sign-in = %d %v", role, resp.StatusCode, body)
			}
		}
		for _, role := range []string{"member", "guest"} {
			if resp, body := owner.do("POST", path, map[string]string{"email": role + "@example.com", "role": role}); resp.StatusCode != 201 {
				t.Errorf("inviting a %s with an old sign-in = %d %v", role, resp.StatusCode, body)
			}
		}
	})
}

// A change-of-address link does nothing for a browser signed out, or
// signed in to another account: only the account that asked confirms it,
// on the link's page.
func TestEmailChangeLinkNeedsTheAccount(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s := newServerOn(t, d)
		owner := s.browser(t)
		s.setup(t, owner)
		if resp, body := owner.do("POST", "/me/email", map[string]string{"email": "new@example.com"}); resp.StatusCode != 204 {
			t.Fatalf("asking = %d %v", resp.StatusCode, body)
		}
		token := map[string]string{"token": s.mail.token(t)}
		stranger := s.browser(t)
		for _, path := range []string{"/auth/email/peek", "/auth/email/verify"} {
			if resp, body := stranger.do("POST", path, token); resp.StatusCode != 401 {
				t.Errorf("%s signed out = %d %v", path, resp.StatusCode, body)
			}
		}
		_, ws := owner.do("POST", "/workspaces", map[string]string{"name": "Team"})
		other := s.join(t, owner, ws["id"].(string), "other@example.com", "Other", "member")
		for _, path := range []string{"/auth/email/peek", "/auth/email/verify"} {
			if resp, body := other.do("POST", path, token); resp.StatusCode != 403 || body["error"] != "other_account" {
				t.Errorf("%s as another account = %d %v", path, resp.StatusCode, body)
			}
		}
		if resp, body := owner.do("POST", "/auth/email/peek", token); resp.StatusCode != 200 || body["email"] != "new@example.com" {
			t.Fatalf("peek = %d %v", resp.StatusCode, body)
		}
		if resp, body := owner.do("POST", "/auth/email/verify", token); resp.StatusCode != 200 || body["email"] != "new@example.com" {
			t.Fatalf("verify = %d %v", resp.StatusCode, body)
		}
	})
}
