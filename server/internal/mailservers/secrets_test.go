package mailservers_test

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/mail"
	"github.com/locodarwin/mila/server/internal/mailservers"
	"github.com/locodarwin/mila/server/internal/msauth"
	"github.com/locodarwin/mila/server/internal/msauth/mstest"
)

// signIns is an SMTP server that takes every sign-in, noting the user
// names it was given.
func signIns(t *testing.T) (string, func() []string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	t.Cleanup(func() { _ = l.Close() })
	var mu sync.Mutex
	var users []string
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				r := bufio.NewReader(c)
				say := func(s string) { _, _ = io.WriteString(c, s+"\r\n") }
				say("220 test ESMTP")
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					switch strings.ToUpper(strings.Fields(line + " x")[0]) {
					case "EHLO", "HELO":
						say("250-test\r\n250 AUTH PLAIN")
					case "AUTH":
						f := strings.Fields(line)
						raw, _ := base64.StdEncoding.DecodeString(f[len(f)-1])
						parts := strings.Split(string(raw), "\x00")
						mu.Lock()
						users = append(users, parts[1])
						mu.Unlock()
						say("235 ok")
					case "QUIT":
						say("221 bye")
						return
					default:
						say("250 ok")
					}
				}
			}()
		}
	}()
	return l.Addr().String(), func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), users...)
	}
}

// A service that takes one token as both user name and password never
// shows it: not in the list, the settings kept, or an export; an import
// asks for it again, and sending signs in with it as both.
func TestATokenAsBothIsNeverShown(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		const token = "pm-Token-1234-5678"
		addr, users := signIns(t)
		host, port, _ := net.SplitHostPort(addr)
		in := smtpProfile("Postmark", host, token, token)
		in.Settings.Security, in.Settings.Port = mail.NoTLS, atoi(port)
		p := w.create(in)
		if p.Settings.Username != "" || !p.Settings.UsernameSecret || !p.PasswordSet || p.Needs != "" {
			t.Fatalf("made %+v", p)
		}
		if strings.Contains(w.row(p.ID).Settings, token) {
			t.Fatalf("the settings kept hold the token: %s", w.row(p.ID).Settings)
		}
		list, err := w.svc.List(w.ctx, w.admin)
		must(t, err)
		e, err := w.svc.Export(w.ctx, w.admin, "")
		must(t, err)
		for what, v := range map[string]any{"the list": list, "the export": e} {
			raw, err := json.Marshal(v)
			must(t, err)
			if strings.Contains(string(raw), token) {
				t.Errorf("%s holds the token: %s", what, raw)
			}
		}
		what, err := w.svc.Check(w.ctx, w.admin, p.ID)
		must(t, err)
		if got := users(); len(got) != 1 || got[0] != token || strings.Contains(what, token) {
			t.Fatalf("signed in as %q, said %q", got, what)
		}

		// Kept as it is when left so; a user name typed in wants the
		// password again, as any change of user name does.
		same := mailservers.Input{Name: p.Name, Settings: p.Settings}
		up, err := w.svc.Update(w.ctx, w.admin, p.ID, same, w.client)
		must(t, err)
		if !up.PasswordSet || !up.Settings.UsernameSecret {
			t.Fatalf("kept %+v", up)
		}
		typed := same
		typed.Settings.Username, typed.Settings.UsernameSecret = "someone", false
		_, err = w.svc.Update(w.ctx, w.admin, p.ID, typed, w.client)
		wantKind(t, err, apperr.Invalid)
		// A new token replaces both.
		same.Password = "pm-Token-0000-1111"
		_, err = w.svc.Update(w.ctx, w.admin, p.ID, same, w.client)
		must(t, err)
		_, err = w.svc.Check(w.ctx, w.admin, p.ID)
		must(t, err)
		if got := users(); got[len(got)-1] != "pm-Token-0000-1111" {
			t.Fatalf("signed in as %q", got)
		}

		raw, err := json.Marshal(e)
		must(t, err)
		made, err := w.svc.Import(w.ctx, w.admin, string(raw), w.client)
		must(t, err)
		for _, m := range made {
			if m.Settings.UsernameSecret && (m.Needs != "password" || m.PasswordSet) {
				t.Errorf("imported %+v", m)
			}
		}
	})
}

// What Check and Send a test say of a server comes in fixed words until a
// mail server answers: nothing else that answers at a host and port shows
// through.
func TestChecksSayNoMoreThanTheyMust(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		// Nothing listens here.
		l, err := net.Listen("tcp", "127.0.0.1:0")
		must(t, err)
		closed := l.Addr().String()
		_ = l.Close()
		// Something that is no mail server answers here.
		banner, err := net.Listen("tcp", "127.0.0.1:0")
		must(t, err)
		t.Cleanup(func() { _ = banner.Close() })
		go func() {
			for {
				c, err := banner.Accept()
				if err != nil {
					return
				}
				_, _ = io.WriteString(c, "SSH-2.0-OpenSSH_9.6 Secret-Banner\r\n")
				_ = c.Close()
			}
		}()
		for i, c := range []struct {
			addr, want string
		}{{closed, "Mila couldn't reach " + closed}, {banner.Addr().String(), banner.Addr().String() + " didn't answer as a mail server"}} {
			host, port, _ := net.SplitHostPort(c.addr)
			send := smtpProfile("Sending "+string(rune('A'+i)), host, "", "")
			send.Settings.Security, send.Settings.Port = mail.NoTLS, atoi(port)
			receive := imapProfile("Receiving "+string(rune('A'+i)), host, "mila@example.com", "s3cret-pass")
			receive.Settings.Security, receive.Settings.Port = mail.NoTLS, atoi(port)
			s, r := w.create(send), w.create(receive)
			_, checked := w.svc.Check(w.ctx, w.admin, s.ID)
			_, tested := w.svc.SendTest(w.ctx, w.admin, s.ID)
			_, read := w.svc.Check(w.ctx, w.admin, r.ID)
			for what, err := range map[string]error{"check": checked, "test": tested, "mailbox check": read} {
				msg := ""
				if err != nil {
					msg = err.Error()
				}
				if err == nil || !strings.Contains(msg, c.want) || strings.Contains(msg, "OpenSSH") ||
					strings.Contains(msg, "dial") || strings.Contains(msg, "refused") {
					t.Errorf("%s at %s said %q, want %q", what, c.addr, msg, c.want)
				}
			}
		}
	})
}

// microsoftWorld is a world whose server names an app in Microsoft Entra,
// at the stand-in.
func microsoftWorld(t *testing.T, d *db.DB) (*world, *mstest.Microsoft) {
	ms := mstest.New(t, "tasks@contoso.com")
	return newWorld(t, d, func(c *mailservers.Config) {
		c.MicrosoftApp = msauth.Config{ClientID: "3f2a0000-0000-0000-0000-000000009c1e", Tenant: "common", Authority: ms.URL}
	}), ms
}

func microsoftProfile(name, user string) mailservers.Input {
	in := imapProfile(name, "127.0.0.1", user, "")
	in.Settings.Auth, in.Settings.Port = mailservers.AuthMicrosoft, 1
	return in
}

// state is a profile's Microsoft sign-in as the list says, once it says
// want (or after a while, whatever it says).
func (w *world) state(id, want string) string {
	w.t.Helper()
	got := ""
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		list, err := w.svc.List(w.ctx, w.admin)
		must(w.t, err)
		for _, p := range list.Receiving {
			if p.ID == id && p.Microsoft != nil {
				got = p.Microsoft.State
			}
		}
		if got == want {
			break
		}
	}
	return got
}

// A Microsoft sign-in is for the mailbox and app it was made for: one that
// comes back after the profile was changed to another is not kept, and a
// change that is refused leaves a sign-in on its way as it was. The
// mailbox in use is never disconnected.
func TestASignInGoesOnlyWithItsMailbox(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w, ms := microsoftWorld(t, d)
		p := w.create(microsoftProfile("Tasks", "tasks@contoso.com"))
		_, err := w.svc.ConnectMicrosoft(w.ctx, w.admin, p.ID, w.client)
		must(t, err)
		ms.Approve()
		if got := w.state(p.ID, "connected"); got != "connected" {
			t.Fatalf("signing in: %s", got)
		}
		must(t, w.svc.Use(w.ctx, w.admin, mailservers.Receiving, p.ID, w.client))

		// The mailbox in use keeps its sign-in.
		wantKind(t, w.svc.DisconnectMicrosoft(w.ctx, w.admin, p.ID, w.client), apperr.Invalid)
		if got := w.state(p.ID, "connected"); got != "connected" {
			t.Fatalf("after a refused disconnect: %s", got)
		}

		// A change refused (it would leave the mailbox in use without its
		// sign-in) leaves a new sign-in on its way.
		_, err = w.svc.ConnectMicrosoft(w.ctx, w.admin, p.ID, w.client)
		must(t, err)
		other := microsoftProfile("Tasks", "other@contoso.com")
		_, err = w.svc.Update(w.ctx, w.admin, p.ID, other, w.client)
		wantKind(t, err, apperr.Invalid)
		if got := w.state(p.ID, "signing-in"); got != "signing-in" {
			t.Fatalf("after a refused change: %s", got)
		}
		must(t, w.svc.Use(w.ctx, w.admin, mailservers.Receiving, mailservers.ServerReceiving, w.client))
		must(t, w.svc.CancelMicrosoft(w.ctx, w.admin, p.ID))

		// Signed in for one mailbox, then changed to another: the sign-in
		// that comes back is not kept for the new one.
		q := w.create(microsoftProfile("Second", "tasks@contoso.com"))
		_, err = w.svc.ConnectMicrosoft(w.ctx, w.admin, q.ID, w.client)
		must(t, err)
		other.Name = "Second"
		up, err := w.svc.Update(w.ctx, w.admin, q.ID, other, w.client)
		must(t, err)
		if up.Microsoft == nil || up.Microsoft.State != "not-connected" {
			t.Fatalf("after changing the mailbox: %+v", up.Microsoft)
		}
		ms.Approve()
		time.Sleep(2500 * time.Millisecond)
		if secret := w.row(q.ID).Secret; secret != "" {
			t.Fatalf("a sign-in made for the old mailbox was kept: %q", secret)
		}
		if got := w.state(q.ID, "not-connected"); got != "not-connected" {
			t.Fatalf("after the old sign-in came back: %s", got)
		}
	})
}
