package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/inbound"
	"github.com/locodarwin/mila/server/internal/keyfile"
	"github.com/locodarwin/mila/server/internal/mail"
	"github.com/locodarwin/mila/server/internal/mailservers"
	"github.com/locodarwin/mila/server/internal/store"
)

// emailServersOn is a server with Settings, Admin, Email, whose own settings
// write email to a folder.
func emailServersOn(t *testing.T, d *db.DB) *testServer {
	t.Helper()
	dir := t.TempDir()
	return newServerWith(t, d, func(deps *Deps) {
		log := slog.New(slog.NewTextHandler(io.Discard, nil))
		server, err := mail.New("file://"+dir, "Mila <mila@example.com>", log)
		if err != nil {
			t.Fatal(err)
		}
		svc, err := mailservers.New(mailservers.Deps{
			Store: store.New(d), Log: log, Accounts: deps.Accounts, Sender: mail.NewSwitch(server),
			Inbound: func(string) *inbound.Service { return nil },
			Tell:    func(context.Context, mail.Message) error { return nil },
		}, mailservers.Config{SMTPURL: "file://" + dir, MailFrom: "Mila <mila@example.com>", Secrets: keyfile.At(t.TempDir())})
		if err != nil {
			t.Fatal(err)
		}
		svc.Start(context.Background())
		deps.EmailServers = svc
	})
}

func TestEmailServersEndpoints(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s := emailServersOn(t, d)
		owner := s.browser(t)
		s.setup(t, owner)

		resp, list := owner.do("GET", "/admin/email-servers", nil)
		if resp.StatusCode != 200 || list["inUse"].(map[string]any)["sending"] != mailservers.ServerSending {
			t.Fatalf("list = %d %v", resp.StatusCode, list)
		}
		profile := map[string]any{"kind": "sending", "name": "Relay", "password": "Pass-Word-77",
			"settings": map[string]any{"transport": "smtp", "host": "smtp.example.com", "username": "mila", "from": "Mila <mila@example.com>"}}
		resp, made := owner.do("POST", "/admin/email-servers", profile)
		if resp.StatusCode != 201 || made["passwordSet"] != true {
			t.Fatalf("create = %d %v", resp.StatusCode, made)
		}
		id := made["id"].(string)

		// No answer gives the password back.
		for _, path := range []string{"/admin/email-servers", "/admin/email-servers/export", "/admin/email-servers/export?id=" + id} {
			req, _ := http.NewRequest("GET", s.URL+"/api/v1"+path, nil)
			res, err := owner.http.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := io.ReadAll(res.Body)
			_ = res.Body.Close()
			if res.StatusCode != 200 || strings.Contains(string(raw), "Pass-Word-77") || strings.Contains(string(raw), "mila1.") {
				t.Fatalf("%s = %d %s", path, res.StatusCode, raw)
			}
			if strings.HasPrefix(path, "/admin/email-servers/export") && !strings.Contains(res.Header.Get("Content-Disposition"), "attachment") {
				t.Fatalf("%s is no file: %v", path, res.Header)
			}
		}
		if resp, body := owner.do("PUT", "/admin/email-servers/in-use", map[string]any{"kind": "sending", "id": id}); resp.StatusCode != 200 ||
			body["inUse"].(map[string]any)["sending"] != id {
			t.Fatalf("use = %d %v", resp.StatusCode, body)
		}
		if resp, body := owner.do("DELETE", "/admin/email-servers/"+id, nil); resp.StatusCode != 409 {
			t.Fatalf("delete in use = %d %v", resp.StatusCode, body)
		}
		if resp, body := owner.do("GET", "/admin/status", nil); resp.StatusCode != 200 || body["emailMode"] != "smtp" {
			t.Fatalf("status = %d %v", resp.StatusCode, body)
		}
		if resp, body := owner.do("PUT", "/admin/email-servers/in-use", map[string]any{"kind": "sending", "id": mailservers.ServerSending}); resp.StatusCode != 200 {
			t.Fatalf("use = %d %v", resp.StatusCode, body)
		}
		if resp, body := owner.do("POST", "/admin/email-servers/"+mailservers.ServerSending+"/test", nil); resp.StatusCode != 200 || body["to"] != "shawn@example.com" {
			t.Fatalf("test = %d %v", resp.StatusCode, body)
		}

		// API tokens never reach it, however strong.
		_, tok := owner.do("POST", "/me/tokens", map[string]any{"name": "Strong", "canWrite": true})
		strong := tok["secret"].(string)
		for _, c := range [][2]string{
			{"GET", "/admin/email-servers"}, {"POST", "/admin/email-servers"}, {"PUT", "/admin/email-servers/in-use"},
			{"GET", "/admin/email-servers/export"}, {"POST", "/admin/email-servers/import"}, {"PATCH", "/admin/email-servers/" + id},
			{"DELETE", "/admin/email-servers/" + id}, {"POST", "/admin/email-servers/" + id + "/check"},
			{"POST", "/admin/email-servers/" + id + "/test"}, {"POST", "/admin/email-servers/" + id + "/microsoft"},
		} {
			if code, body := asToken(t, s, strong, c[0], c[1], "{}"); code != 403 || !strings.Contains(body, "token_not_allowed") {
				t.Errorf("token %s %s = %d %s", c[0], c[1], code, body)
			}
		}

		// Someone who isn't an admin of this Mila is refused.
		_, ws := owner.do("POST", "/workspaces", map[string]string{"name": "Team"})
		member := s.join(t, owner, ws["id"].(string), "dana@example.com", "Dana", "admin")
		for _, c := range [][2]string{{"GET", "/admin/email-servers"}, {"POST", "/admin/email-servers/" + id + "/check"}, {"GET", "/admin/email-servers/export"}} {
			if resp, body := member.do(c[0], c[1], nil); resp.StatusCode != 403 {
				t.Errorf("member %s %s = %d %v", c[0], c[1], resp.StatusCode, body)
			}
		}
		if resp, body := member.do("POST", "/admin/email-servers", profile); resp.StatusCode != 403 {
			t.Errorf("member create = %d %v", resp.StatusCode, body)
		}

		// Every change wants a recent sign-in; reading and trying don't.
		q := "UPDATE sessions SET created_at = ?"
		if d.Dialect == db.Postgres {
			q = "UPDATE sessions SET created_at = $1"
		}
		if _, err := d.ExecContext(context.Background(), q, time.Now().Add(-11*time.Minute).UTC()); err != nil {
			t.Fatal(err)
		}
		profile["name"] = "Another"
		for _, c := range []struct {
			method, path string
			body         any
		}{
			{"POST", "/admin/email-servers", profile},
			{"PATCH", "/admin/email-servers/" + id, profile},
			{"DELETE", "/admin/email-servers/" + id, nil},
			{"PUT", "/admin/email-servers/in-use", map[string]any{"kind": "sending", "id": id}},
			{"POST", "/admin/email-servers/import", map[string]any{"text": "{}"}},
			{"POST", "/admin/email-servers/" + id + "/microsoft", nil},
			{"DELETE", "/admin/email-servers/" + id + "/microsoft", nil},
		} {
			if resp, body := owner.do(c.method, c.path, c.body); resp.StatusCode != 403 || body["error"] != "sign_in_again" {
				t.Errorf("%s %s with an old sign-in = %d %v", c.method, c.path, resp.StatusCode, body)
			}
		}
		for _, c := range [][2]string{{"GET", "/admin/email-servers"}, {"GET", "/admin/email-servers/export"}, {"POST", "/admin/email-servers/" + mailservers.ServerSending + "/check"}} {
			if resp, body := owner.do(c[0], c[1], nil); resp.StatusCode != 200 {
				t.Errorf("%s %s with an old sign-in = %d %v", c[0], c[1], resp.StatusCode, body)
			}
		}
	})
}

// Without the service (a server that has none), the endpoints say so.
func TestEmailServersUnavailable(t *testing.T) {
	s := newAuthServer(t)
	owner := s.browser(t)
	s.setup(t, owner)
	if resp, _ := owner.do("GET", "/admin/email-servers", nil); resp.StatusCode != 503 {
		t.Fatalf("list = %d", resp.StatusCode)
	}
}

// Checks and test emails, each a connection to a host and port an admin
// names, are limited for each admin: ten at once, then ten a minute.
func TestEmailServerChecksAreLimited(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s := emailServersOn(t, d)
		owner := s.browser(t)
		s.setup(t, owner)
		for i := range 10 {
			path := "/admin/email-servers/" + mailservers.ServerSending + "/check"
			if i%2 == 1 {
				path = "/admin/email-servers/" + mailservers.ServerSending + "/test"
			}
			if resp, body := owner.do("POST", path, nil); resp.StatusCode != 200 {
				t.Fatalf("%d: %s = %d %v", i, path, resp.StatusCode, body)
			}
		}
		for _, what := range []string{"check", "test"} {
			resp, body := owner.do("POST", "/admin/email-servers/"+mailservers.ServerSending+"/"+what, nil)
			if resp.StatusCode != 429 || body["error"] != "rate_limited" || resp.Header.Get("Retry-After") == "" {
				t.Errorf("one %s too many = %d %v", what, resp.StatusCode, body)
			}
		}
	})
}
