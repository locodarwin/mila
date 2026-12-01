package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // RFC 6238
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
)

// appCode is the code an authenticator app shows at t for a key as setting
// one up gives it.
func appCode(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ReplaceAll(secret, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(at.Unix()/30))
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := (uint32(sum[off])&0x7f)<<24 | uint32(sum[off+1])<<16 | uint32(sum[off+2])<<8 | uint32(sum[off+3])
	return fmt.Sprintf("%06d", v%1_000_000)
}

func TestSecondStepOverHTTP(t *testing.T) {
	s := newAuthServer(t)
	owner := s.browser(t)
	s.setup(t, owner)

	resp, setup := owner.do("POST", "/me/second-step/apps", nil)
	if resp.StatusCode != 200 || setup["setupId"] == nil || len(setup["qr"].([]any)) < 21 {
		t.Fatalf("begin = %d %v", resp.StatusCode, setup)
	}
	secret := setup["secret"].(string)
	resp, added := owner.do("POST", "/me/second-step/apps/"+setup["setupId"].(string), map[string]string{
		"code": appCode(t, secret, time.Now()), "name": "Phone",
	})
	if resp.StatusCode != 200 || len(added["recoveryCodes"].([]any)) != 10 {
		t.Fatalf("finish = %d %v", resp.StatusCode, added)
	}

	// A browser signing in by email link stops at the second step.
	phone := s.browser(t)
	if resp, _ := phone.do("POST", "/auth/magic-link", map[string]string{"email": "shawn@example.com"}); resp.StatusCode != 204 {
		t.Fatalf("magic link = %d", resp.StatusCode)
	}
	resp, need := phone.do("POST", "/auth/magic-link/verify", map[string]string{"token": s.mail.token(t)})
	if resp.StatusCode != 202 || fmt.Sprint(need["methods"]) != "[app recovery]" {
		t.Fatalf("verify = %d %v", resp.StatusCode, need)
	}
	var step string
	for _, c := range resp.Cookies() {
		if c.Name == cookieName {
			t.Fatal("a session cookie came with the second step")
		}
		if c.Name == cookieName+"_step" {
			step = c.Value
			if c.Path != "/api/v1/auth/second-step" || !c.HttpOnly {
				t.Errorf("step cookie = %+v", c)
			}
		}
	}
	if step == "" {
		t.Fatal("no step cookie")
	}
	if resp, _ := phone.do("GET", "/me", nil); resp.StatusCode != 401 {
		t.Fatalf("/me at the second step = %d", resp.StatusCode)
	}
	if resp, body := phone.do("GET", "/auth/second-step", nil); resp.StatusCode != 200 || body["email"] != "shawn@example.com" {
		t.Fatalf("pending = %d %v", resp.StatusCode, body)
	}
	// Another browser without the cookie gets nowhere.
	if resp, _ := s.browser(t).do("POST", "/auth/second-step/code", map[string]string{"code": "123456"}); resp.StatusCode != 401 {
		t.Fatalf("without the cookie = %d", resp.StatusCode)
	}
	resp, me := phone.do("POST", "/auth/second-step/code", map[string]string{"code": appCode(t, secret, time.Now().Add(30*time.Second))})
	if resp.StatusCode != 200 || me["email"] != "shawn@example.com" {
		t.Fatalf("code = %d %v", resp.StatusCode, me)
	}
	if resp, _ := phone.do("GET", "/me", nil); resp.StatusCode != 200 {
		t.Fatalf("/me after = %d", resp.StatusCode)
	}
	_, st := phone.do("GET", "/me/second-step", nil)
	if steps := st["steps"].([]any); len(steps) != 1 || st["recoveryLeft"] != float64(10) {
		t.Fatalf("status = %v", st)
	}
	// Signed in with a second step, the session may change how it signs in.
	if resp, _ := phone.do("POST", "/me/second-step/recovery-codes", nil); resp.StatusCode != 200 {
		t.Fatalf("new codes = %d", resp.StatusCode)
	}

	// Admin: the rule and the people.
	if resp, body := owner.do("PUT", "/admin/second-step", map[string]any{"who": "everyone", "days": 7}); resp.StatusCode != 200 || body["days"] != float64(7) {
		t.Fatalf("rule = %d %v", resp.StatusCode, body)
	}
	resp, list := owner.do("GET", "/admin/second-step", nil)
	if resp.StatusCode != 200 || len(list["people"].([]any)) != 1 {
		t.Fatalf("people = %d %v", resp.StatusCode, list)
	}
	id := list["people"].([]any)[0].(map[string]any)["id"].(string)
	if resp, _ := owner.do("POST", "/admin/users/"+id+"/second-step/reset", nil); resp.StatusCode != 204 {
		t.Fatalf("reset = %d", resp.StatusCode)
	}
}

// Signing in with an address and an app's code over HTTP: wrong codes and
// unknown addresses get the same answer, the right code a session that
// counts as recent and strong, as an email link and a second step would.
func TestSignInWithAppCodeOverHTTP(t *testing.T) {
	d := dbtest.Open(t)
	s := newServerOn(t, d)
	owner := s.browser(t)
	s.setup(t, owner)
	_, setup := owner.do("POST", "/me/second-step/apps", nil)
	secret := setup["secret"].(string)
	if resp, _ := owner.do("POST", "/me/second-step/apps/"+setup["setupId"].(string), map[string]string{
		"code": appCode(t, secret, time.Now()), "name": "Phone",
	}); resp.StatusCode != 200 {
		t.Fatalf("finish = %d", resp.StatusCode)
	}
	_, me := owner.do("GET", "/me", nil)
	sent := s.mail.lastText()

	laptop := s.browser(t)
	wrong := "000000"
	if appCode(t, secret, time.Now()) == wrong {
		wrong = "000001"
	}
	resp, refused := laptop.do("POST", "/auth/app-code", map[string]string{"email": "shawn@example.com", "code": wrong})
	if resp.StatusCode != 400 || refused["message"] != "That code didn't work. Check the app, or use the email link." {
		t.Fatalf("wrong code = %d %v", resp.StatusCode, refused)
	}
	resp, nobody := laptop.do("POST", "/auth/app-code", map[string]string{"email": "nobody@example.com", "code": wrong})
	if resp.StatusCode != 400 || fmt.Sprint(nobody) != fmt.Sprint(refused) {
		t.Fatalf("no account = %d %v, want %v", resp.StatusCode, nobody, refused)
	}
	resp, body := laptop.do("POST", "/auth/app-code", map[string]string{"email": "shawn@example.com", "code": appCode(t, secret, time.Now().Add(30*time.Second))})
	if resp.StatusCode != 200 || body["email"] != "shawn@example.com" {
		t.Fatalf("right code = %d %v", resp.StatusCode, body)
	}
	if resp, _ := laptop.do("GET", "/me", nil); resp.StatusCode != 200 {
		t.Fatalf("/me after = %d", resp.StatusCode)
	}
	if s.mail.lastText() != sent {
		t.Errorf("an email was sent: %q", s.mail.lastText())
	}
	_, list := laptop.doList("GET", "/me/sessions")
	if len(list) != 2 {
		t.Errorf("sessions = %v", list)
	}
	_, log := laptop.do("GET", "/me/security-events", nil)
	if ev := log["events"].([]any)[0].(map[string]any); ev["kind"] != "sign_in" || ev["method"] != "totp" || ev["detail"] != "Phone" {
		t.Errorf("logged as %v", ev)
	}

	// A passkey on the account doesn't outrank it.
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
	exec("INSERT INTO passkeys (id, user_id, credential_id, credential, name, created_at) VALUES ('pk', ?, ?, '{}', 'Phone', ?)",
		"INSERT INTO passkeys (id, user_id, credential_id, credential, name, created_at) VALUES ('pk', $1, $2, '{}', 'Phone', $3)",
		me["id"], []byte{1, 2, 3}, time.Now().UTC())
	if resp, body := laptop.do("POST", "/me/second-step/recovery-codes", nil); resp.StatusCode != 200 {
		t.Errorf("new recovery codes (recent, for setup) = %d %v", resp.StatusCode, body)
	}
	if resp, body := laptop.do("POST", "/me/email", map[string]string{"email": "new@example.com"}); resp.StatusCode != 204 {
		t.Errorf("email change (recent) = %d %v", resp.StatusCode, body)
	}
	// The owner's own session, by setup, is no match for the passkey.
	if resp, body := owner.do("POST", "/me/email", map[string]string{"email": "new@example.com"}); resp.StatusCode != 403 || body["error"] != "sign_in_again" {
		t.Errorf("email change from the setup's session = %d %v", resp.StatusCode, body)
	}
	// Like any sign-in, it stops being recent after 10 minutes.
	exec("UPDATE sessions SET created_at = ? WHERE method = 'totp'", "UPDATE sessions SET created_at = $1 WHERE method = 'totp'", time.Now().Add(-11*time.Minute).UTC())
	if resp, body := laptop.do("POST", "/me/email", map[string]string{"email": "new@example.com"}); resp.StatusCode != 403 || body["error"] != "sign_in_again" {
		t.Errorf("email change 11 minutes on = %d %v", resp.StatusCode, body)
	}
}
