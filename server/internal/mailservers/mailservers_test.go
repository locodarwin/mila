package mailservers_test

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/files"
	"github.com/locodarwin/mila/server/internal/inbound"
	"github.com/locodarwin/mila/server/internal/keyfile"
	"github.com/locodarwin/mila/server/internal/mail"
	"github.com/locodarwin/mila/server/internal/mailservers"
	"github.com/locodarwin/mila/server/internal/notify"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
	"github.com/locodarwin/mila/server/internal/syncer"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type quiet struct{}

func (quiet) Send(context.Context, ...notify.Notice) error { return nil }

// world is a Mila whose own settings write email to a folder and read email
// to task from another, as the browser tests' does.
type world struct {
	t       *testing.T
	ctx     context.Context
	st      *store.Store
	acc     *accounts.Service
	svc     *mailservers.Service
	sender  *mail.Switch
	boxes   *inbound.Switch
	secrets *keyfile.Key
	admin   string
	other   string
	ws      string
	mailDir string
	inbox   string
	client  accounts.Client
}

func newWorld(t *testing.T, d *db.DB, with ...func(*mailservers.Config)) *world {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	st := store.New(d)
	w := &world{t: t, ctx: ctx, st: st, mailDir: t.TempDir(), inbox: t.TempDir(), secrets: keyfile.At(t.TempDir()),
		client: accounts.Client{IP: "192.0.2.1", UserAgent: "test"}}
	server, err := mail.New("file://"+w.mailDir, "Mila <mila@example.test>", log)
	must(t, err)
	w.sender = mail.NewSwitch(server)
	w.acc, err = accounts.New(st, w.sender, log, accounts.Config{BaseURL: "http://mila.test", Origin: "http://mila.test", RPID: "mila.test", Secrets: w.secrets})
	must(t, err)
	sync := syncer.New(st, log, nil)
	fs, err := files.New(t.TempDir())
	must(t, err)
	w.boxes = inbound.NewSwitch(nil)
	cfg := mailservers.Config{
		SMTPURL: "file://" + w.mailDir, MailFrom: "Mila <mila@example.test>",
		IMAPURL: "file://" + w.inbox, InboundAddress: "mila+{token}@example.test", Poll: time.Second,
		BaseURL: "http://mila.test", Secrets: w.secrets,
	}
	for _, f := range with {
		f(&cfg)
	}
	w.svc, err = mailservers.New(mailservers.Deps{
		Store: st, Log: log, Accounts: w.acc, Sender: w.sender, Mailboxes: w.boxes,
		Inbound: func(template string) *inbound.Service { return inbound.New(st, log, sync, fs, quiet{}, template) },
		Tell:    func(context.Context, mail.Message) error { return nil },
	}, cfg)
	must(t, err)
	w.svc.Start(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.boxes.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	now := store.Now()
	w.admin, w.other, w.ws = uuid.NewString(), uuid.NewString(), uuid.NewString()
	must(t, st.CreateUser(ctx, sqlitedb.CreateUserParams{ID: w.admin, Email: "admin@example.test", Name: "Ada", IsInstanceAdmin: true, Now: now}))
	must(t, st.CreateUser(ctx, sqlitedb.CreateUserParams{ID: w.other, Email: "other@example.test", Name: "Otto", Now: now}))
	must(t, st.CreateWorkspace(ctx, sqlitedb.CreateWorkspaceParams{ID: w.ws, Name: "Team", Slug: "team-" + w.ws[:8], Now: now}))
	must(t, st.CreateMembership(ctx, sqlitedb.CreateMembershipParams{WorkspaceID: w.ws, UserID: w.admin, Role: "owner", Now: now}))
	return w
}

func smtpProfile(name, host, user, password string) mailservers.Input {
	return mailservers.Input{Kind: mailservers.Sending, Name: name, Password: password, Settings: mailservers.Settings{
		Transport: mailservers.TransportSMTP, Host: host, Security: mail.STARTTLS, Username: user, From: "Mila <mila@example.com>",
	}}
}

func imapProfile(name, host, user, password string) mailservers.Input {
	return mailservers.Input{Kind: mailservers.Receiving, Name: name, Password: password, Settings: mailservers.Settings{
		Transport: mailservers.TransportIMAP, Host: host, Username: user, Address: "tasks+{token}@example.com",
	}}
}

func (w *world) create(in mailservers.Input) mailservers.Profile {
	w.t.Helper()
	p, err := w.svc.Create(w.ctx, w.admin, in, w.client)
	must(w.t, err)
	return p
}

func (w *world) row(id string) sqlitedb.EmailServer {
	w.t.Helper()
	r, err := w.st.GetEmailServer(w.ctx, id)
	must(w.t, err)
	return r
}

func wantKind(t *testing.T, err error, k apperr.Kind) {
	t.Helper()
	if apperr.KindOf(err) != k {
		t.Fatalf("err = %v (kind %d), want kind %d", err, apperr.KindOf(err), k)
	}
}

func TestProfiles(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		p := w.create(smtpProfile("Office relay", "SMTP.Example.com", "mila", "hunter2-pass"))
		if p.Settings.Host != "smtp.example.com" || p.Settings.Port != 587 || !p.PasswordSet || p.Needs != "" {
			t.Fatalf("made %+v", p)
		}
		if r := w.row(p.ID); r.Secret == "" || strings.Contains(r.Secret, "hunter2") || !keyfile.IsSealed(r.Secret) {
			t.Fatalf("secret kept as %q", r.Secret)
		}
		// The same name, in any case, is another profile's.
		_, err := w.svc.Create(w.ctx, w.admin, smtpProfile("office RELAY", "smtp.example.com", "", ""), w.client)
		wantKind(t, err, apperr.Conflict)
		// What can't work is refused, plainly.
		for _, in := range []mailservers.Input{
			smtpProfile("", "smtp.example.com", "", ""),
			smtpProfile("Bad host", "smtp://smtp.example.com", "", ""),
			{Kind: mailservers.Sending, Name: "No from", Settings: mailservers.Settings{Host: "smtp.example.com"}},
			{Kind: mailservers.Sending, Name: "Plain far", Settings: mailservers.Settings{Host: "smtp.example.com", Security: mail.NoTLS, Username: "u", From: "a@b.c"}},
			{Kind: mailservers.Receiving, Name: "Plain far", Settings: mailservers.Settings{Host: "imap.example.com", Security: mail.NoTLS, Username: "u", Address: "a+{token}@b.c"}},
			{Kind: mailservers.Receiving, Name: "No token", Settings: mailservers.Settings{Host: "imap.example.com", Username: "u", Address: "a@b.c"}},
			{Kind: mailservers.Receiving, Name: "No app", Settings: mailservers.Settings{Host: "outlook.office365.com", Username: "t@example.com", Auth: mailservers.AuthMicrosoft, Address: "a+{token}@b.c"}},
		} {
			if _, err := w.svc.Create(w.ctx, w.admin, in, w.client); apperr.KindOf(err) != apperr.Invalid {
				t.Errorf("%q: err = %v, want invalid", in.Name, err)
			}
		}

		// An empty password keeps the one kept, for the same host and user.
		in := smtpProfile("Office relay", "smtp.example.com", "mila", "")
		in.Settings.Port = 2525
		up, err := w.svc.Update(w.ctx, w.admin, p.ID, in, w.client)
		must(t, err)
		if !up.PasswordSet || up.Settings.Port != 2525 {
			t.Fatalf("updated %+v", up)
		}
		kept := w.row(p.ID).Secret
		if kept == "" {
			t.Fatal("the password went")
		}
		// Never to another host or user, where it would go to someone else.
		_, err = w.svc.Update(w.ctx, w.admin, p.ID, smtpProfile("Office relay", "smtp.elsewhere.example", "mila", ""), w.client)
		wantKind(t, err, apperr.Invalid)
		_, err = w.svc.Update(w.ctx, w.admin, p.ID, smtpProfile("Office relay", "smtp.example.com", "someone", ""), w.client)
		wantKind(t, err, apperr.Invalid)
		if w.row(p.ID).Secret != kept {
			t.Fatal("a refused change changed the password")
		}
		// With the password given again, it may.
		moved, err := w.svc.Update(w.ctx, w.admin, p.ID, smtpProfile("Office relay", "smtp.elsewhere.example", "mila", "new-pass-1"), w.client)
		must(t, err)
		if moved.Settings.Host != "smtp.elsewhere.example" || w.row(p.ID).Secret == kept {
			t.Fatalf("moved %+v", moved)
		}
		// No user name: no password.
		bare, err := w.svc.Update(w.ctx, w.admin, p.ID, smtpProfile("Office relay", "smtp.elsewhere.example", "", ""), w.client)
		must(t, err)
		if bare.PasswordSet || w.row(p.ID).Secret != "" {
			t.Fatal("a profile without a user name kept a password")
		}

		// The server's own settings change only at the server.
		_, err = w.svc.Update(w.ctx, w.admin, mailservers.ServerSending, smtpProfile("x", "smtp.example.com", "", ""), w.client)
		wantKind(t, err, apperr.Invalid)
		wantKind(t, w.svc.Delete(w.ctx, w.admin, mailservers.ServerSending, w.client), apperr.Invalid)

		list, err := w.svc.List(w.ctx, w.admin)
		must(t, err)
		if len(list.Sending) != 2 || !list.Sending[0].Server || list.Sending[0].Settings.Transport != mailservers.TransportFiles ||
			list.InUse[mailservers.Sending] != mailservers.ServerSending || list.InUse[mailservers.Receiving] != mailservers.ServerReceiving {
			t.Fatalf("list %+v", list)
		}

		// A profile in use can't be deleted; another can.
		must(t, w.svc.Use(w.ctx, w.admin, mailservers.Sending, p.ID, w.client))
		wantKind(t, w.svc.Delete(w.ctx, w.admin, p.ID, w.client), apperr.Conflict)
		must(t, w.svc.Use(w.ctx, w.admin, mailservers.Sending, mailservers.ServerSending, w.client))
		must(t, w.svc.Delete(w.ctx, w.admin, p.ID, w.client))
		if _, err := w.st.GetEmailServer(w.ctx, p.ID); err == nil {
			t.Fatal("still there")
		}
	})
}

// newest is the newest message written to dir.
func newest(t *testing.T, dir string) string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(dir, "[0-9]*.eml"))
	must(t, err)
	if len(names) == 0 {
		t.Fatal("no mail written")
	}
	slices.Sort(names)
	raw, err := os.ReadFile(names[len(names)-1])
	must(t, err)
	return string(raw)
}

// sent is the message written to dir with subject.
func sent(t *testing.T, dir, subject string) string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(dir, "[0-9]*.eml"))
	must(t, err)
	for _, name := range names {
		raw, err := os.ReadFile(name)
		must(t, err)
		if strings.Contains(string(raw), "Subject: "+subject+"\r\n") {
			return string(raw)
		}
	}
	t.Fatalf("no mail about %s", subject)
	return ""
}

func TestSenderSwapsWithoutARestart(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		send := func() string {
			t.Helper()
			subject := uuid.NewString()
			must(t, w.sender.Send(w.ctx, mail.Message{To: "a@example.test", Subject: subject, Text: "Hello"}))
			return sent(t, w.mailDir, subject)
		}
		if got := send(); !strings.Contains(got, "From: Mila <mila@example.test>") {
			t.Fatalf("server settings sent %q", got)
		}
		p := w.create(mailservers.Input{Kind: mailservers.Sending, Name: "Folder", Settings: mailservers.Settings{
			Transport: mailservers.TransportFiles, From: "Other <other@example.test>",
		}})
		must(t, w.svc.Use(w.ctx, w.admin, mailservers.Sending, p.ID, w.client))
		if got := send(); !strings.Contains(got, "From: Other <other@example.test>") {
			t.Fatalf("the profile sent %q", got)
		}
		// Sends under way while it changes all go, through one or the other.
		var wg sync.WaitGroup
		errs := make(chan error, 40)
		for range 20 {
			wg.Go(func() { errs <- w.sender.Send(w.ctx, mail.Message{To: "b@example.test", Subject: "Busy", Text: "x"}) })
		}
		must(t, w.svc.Use(w.ctx, w.admin, mailservers.Sending, mailservers.ServerSending, w.client))
		wg.Wait()
		close(errs)
		for err := range errs {
			must(t, err)
		}
		if got := send(); !strings.Contains(got, "From: Mila <mila@example.test>") {
			t.Fatalf("back on the server settings, sent %q", got)
		}
		// None writes to the log.
		must(t, w.svc.Use(w.ctx, w.admin, mailservers.Sending, "", w.client))
		if w.svc.Mode() != mail.ModeLog || w.sender.Sends() {
			t.Fatalf("mode %s", w.svc.Mode())
		}
		// A change to the profile in use takes effect at once.
		must(t, w.svc.Use(w.ctx, w.admin, mailservers.Sending, p.ID, w.client))
		_, err := w.svc.Update(w.ctx, w.admin, p.ID, mailservers.Input{Name: "Folder", Settings: mailservers.Settings{
			Transport: mailservers.TransportFiles, From: "Renamed <renamed@example.test>",
		}}, w.client)
		must(t, err)
		if got := send(); !strings.Contains(got, "From: Renamed <renamed@example.test>") {
			t.Fatalf("after the change, sent %q", got)
		}
	})
}

// deliver puts a message to addr in the folder the mailbox reads.
func (w *world) deliver(addr, subject string) {
	w.t.Helper()
	raw := "From: Ada <admin@example.test>\r\nTo: " + addr + "\r\nSubject: " + subject + "\r\nMessage-ID: <" + uuid.NewString() +
		"@example.test>\r\nDate: Tue, 3 Nov 2026 09:12:00 -0800\r\nAuthentication-Results: mx.example.test; dkim=pass header.d=example.test; spf=pass smtp.mailfrom=example.test; dmarc=pass header.from=example.test\r\n\r\nBody\r\n"
	name := filepath.Join(w.inbox, uuid.NewString())
	must(w.t, os.WriteFile(name+".tmp", []byte(raw), 0o600))
	must(w.t, os.Rename(name+".tmp", name+".eml"))
}

// read waits for the mailbox to have read everything delivered, and says
// what became of mail to the address.
func (w *world) read(address string) []string {
	w.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		left, _ := filepath.Glob(filepath.Join(w.inbox, "*.eml"))
		if len(left) == 0 {
			break
		}
		if time.Now().After(deadline) {
			w.t.Fatalf("the mailbox wasn't read: %v", left)
		}
		time.Sleep(20 * time.Millisecond)
	}
	made, err := w.st.ListInboundMailMade(w.ctx, sqlitedb.ListInboundMailMadeParams{UserID: w.admin, WorkspaceID: w.ws})
	must(w.t, err)
	out := []string{}
	for _, m := range made {
		if m.AddressID == address {
			out = append(out, m.Subject)
		}
	}
	slices.Sort(out)
	return out
}

func TestReaderSwapsWithoutARestart(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		token := strings.Repeat("b", 26)
		addr := uuid.NewString()
		must(t, w.st.InsertInboundAddress(w.ctx, sqlitedb.InsertInboundAddressParams{
			ID: addr, UserID: w.admin, WorkspaceID: w.ws, Token: token, Senders: "[]", Now: store.Now(),
		}))
		if w.svc.InboundAddress() != "mila+{token}@example.test" {
			t.Fatalf("address %q", w.svc.InboundAddress())
		}
		w.deliver("mila+"+token+"@example.test", "One")
		w.deliver("other+"+token+"@example.test", "Not yet")
		if got := w.read(addr); !slices.Equal(got, []string{"One"}) {
			t.Fatalf("read %v", got)
		}

		p := w.create(mailservers.Input{Kind: mailservers.Receiving, Name: "Folder", Settings: mailservers.Settings{
			Transport: mailservers.TransportFiles, Address: "other+{token}@example.test", Poll: 1,
		}})
		must(t, w.svc.Use(w.ctx, w.admin, mailservers.Receiving, p.ID, w.client))
		if w.svc.InboundAddress() != "other+{token}@example.test" || w.boxes.Current() == nil {
			t.Fatalf("address %q", w.svc.InboundAddress())
		}
		w.deliver("other+"+token+"@example.test", "Two")
		if got := w.read(addr); !slices.Equal(got, []string{"One", "Two"}) {
			t.Fatalf("read %v", got)
		}

		// None turns email to task off.
		must(t, w.svc.Use(w.ctx, w.admin, mailservers.Receiving, "", w.client))
		if w.svc.InboundAddress() != "" || w.boxes.Current() != nil {
			t.Fatal("email to task still on")
		}
		if on, _, _, _ := w.svc.EmailIn(); on {
			t.Fatal("email in still on")
		}
		// And the server's settings come back.
		must(t, w.svc.Use(w.ctx, w.admin, mailservers.Receiving, mailservers.ServerReceiving, w.client))
		w.deliver("mila+"+token+"@example.test", "Three")
		if got := w.read(addr); !slices.Equal(got, []string{"One", "Three", "Two"}) {
			t.Fatalf("read %v", got)
		}
	})
}

func TestExportHoldsNoSecret(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		a := w.create(smtpProfile("Relay", "smtp.example.com", "mila@example.com", "Sup3r-Secret-Pw!"))
		b := w.create(imapProfile("Tasks", "imap.example.com", "tasks@example.com", "An0ther-Secret"))
		e, err := w.svc.Export(w.ctx, w.admin, "")
		must(t, err)
		raw, err := json.Marshal(e)
		must(t, err)
		for _, secret := range []string{"Sup3r-Secret-Pw!", "An0ther-Secret", w.row(a.ID).Secret, w.row(b.ID).Secret, "password\":", "secret"} {
			if strings.Contains(strings.ToLower(string(raw)), strings.ToLower(secret)) {
				t.Errorf("the export holds %q: %s", secret, raw)
			}
		}
		if len(e.Servers) != 4 || e.Version != mailservers.ExportVersion {
			t.Fatalf("exported %s", raw)
		}
		one, err := w.svc.Export(w.ctx, w.admin, b.ID)
		must(t, err)
		if len(one.Servers) != 1 || one.Servers[0].Name != "Tasks" || one.Servers[0].Settings.Username != "tasks@example.com" {
			t.Fatalf("exported %+v", one)
		}
	})
}

func TestImport(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		w.create(smtpProfile("Relay", "smtp.example.com", "mila@example.com", "pass-word-1"))
		w.create(imapProfile("Tasks", "imap.example.com", "tasks@example.com", "pass-word-2"))
		e, err := w.svc.Export(w.ctx, w.admin, "")
		must(t, err)
		raw, err := json.Marshal(e)
		must(t, err)

		made, err := w.svc.Import(w.ctx, w.admin, string(raw), w.client)
		must(t, err)
		names := []string{}
		for _, p := range made {
			names = append(names, p.Name)
		}
		// Same-named profiles come in beside, never over, those here.
		if !slices.Equal(names, []string{"Server settings (2)", "Relay (2)", "Server settings (2)", "Tasks (2)"}) {
			t.Fatalf("imported %v", names)
		}
		relay := made[1]
		if relay.Needs != "password" || relay.PasswordSet {
			t.Fatalf("imported %+v", relay)
		}
		// Not in use until it has its password.
		wantKind(t, w.svc.Use(w.ctx, w.admin, mailservers.Sending, relay.ID, w.client), apperr.Invalid)
		up, err := w.svc.Update(w.ctx, w.admin, relay.ID, mailservers.Input{Name: relay.Name, Settings: relay.Settings, Password: "pass-word-3"}, w.client)
		must(t, err)
		if up.Needs != "" {
			t.Fatalf("still needs %q", up.Needs)
		}
		must(t, w.svc.Use(w.ctx, w.admin, mailservers.Sending, relay.ID, w.client))
		// A folder profile needs nothing.
		if made[0].Needs != "" {
			t.Fatalf("imported %+v", made[0])
		}

		// What can't be read is refused, and nothing comes in.
		before, err := w.st.ListEmailServers(w.ctx)
		must(t, err)
		for _, text := range []string{
			"not json",
			`{"kind":"something-else","version":1,"servers":[]}`,
			`{"kind":"mila-email-servers","version":2,"servers":[{"kind":"sending","name":"x","settings":{"transport":"smtp"}}]}`,
			`{"kind":"mila-email-servers","version":1,"servers":[]}`,
			`{"kind":"mila-email-servers","version":1,"servers":[{"kind":"sending","name":"Fine","settings":{"transport":"smtp","host":"a.example","from":"a@example.com"}},{"kind":"sending","name":"Broken","settings":{"transport":"smtp","host":"nope://"}}]}`,
		} {
			_, err := w.svc.Import(w.ctx, w.admin, text, w.client)
			wantKind(t, err, apperr.Invalid)
		}
		after, err := w.st.ListEmailServers(w.ctx)
		must(t, err)
		if len(after) != len(before) {
			t.Fatalf("%d profiles, want %d", len(after), len(before))
		}
	})
}

func TestOnlyAdmins(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		p := w.create(smtpProfile("Relay", "smtp.example.com", "", ""))
		_, err := w.svc.List(w.ctx, w.other)
		wantKind(t, err, apperr.Forbidden)
		_, err = w.svc.Create(w.ctx, w.other, smtpProfile("Mine", "smtp.example.com", "", ""), w.client)
		wantKind(t, err, apperr.Forbidden)
		_, err = w.svc.Update(w.ctx, w.other, p.ID, smtpProfile("Mine", "smtp.example.com", "", ""), w.client)
		wantKind(t, err, apperr.Forbidden)
		wantKind(t, w.svc.Use(w.ctx, w.other, mailservers.Sending, p.ID, w.client), apperr.Forbidden)
		wantKind(t, w.svc.Delete(w.ctx, w.other, p.ID, w.client), apperr.Forbidden)
		_, err = w.svc.Export(w.ctx, w.other, "")
		wantKind(t, err, apperr.Forbidden)
		_, err = w.svc.Import(w.ctx, w.other, `{"kind":"mila-email-servers","version":1,"servers":[{"kind":"sending","name":"x","settings":{"transport":"smtp","host":"a.example","from":"a@example.com"}}]}`, w.client)
		wantKind(t, err, apperr.Forbidden)
		_, err = w.svc.Check(w.ctx, w.other, p.ID)
		wantKind(t, err, apperr.Forbidden)
		_, err = w.svc.SendTest(w.ctx, w.other, p.ID)
		wantKind(t, err, apperr.Forbidden)
		if w.row(p.ID).Name != "Relay" {
			t.Fatal("changed")
		}
	})
}

func TestSecurityLog(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		p := w.create(smtpProfile("Relay", "smtp.example.com", "", ""))
		_, err := w.svc.Update(w.ctx, w.admin, p.ID, smtpProfile("Relay two", "smtp.example.com", "", ""), w.client)
		must(t, err)
		must(t, w.svc.Use(w.ctx, w.admin, mailservers.Sending, p.ID, w.client))
		must(t, w.svc.Use(w.ctx, w.admin, mailservers.Sending, mailservers.ServerSending, w.client))
		must(t, w.svc.Delete(w.ctx, w.admin, p.ID, w.client))
		e, err := w.svc.Export(w.ctx, w.admin, mailservers.ServerSending)
		must(t, err)
		raw, _ := json.Marshal(e)
		_, err = w.svc.Import(w.ctx, w.admin, string(raw), w.client)
		must(t, err)
		// A refused change leaves nothing.
		_, _ = w.svc.Create(w.ctx, w.admin, smtpProfile("", "smtp.example.com", "", ""), w.client)

		events, err := w.st.ListSecurityEvents(w.ctx, sqlitedb.ListSecurityEventsParams{UserID: w.admin, MaxRows: 50})
		must(t, err)
		got := []string{}
		for i := len(events) - 1; i >= 0; i-- {
			ev := events[i]
			if ev.Kind != accounts.EventEmailServerChanged || ev.Ip != "192.0.2.1" {
				t.Fatalf("event %+v", ev)
			}
			got = append(got, ev.Method+": "+strings.ReplaceAll(ev.Detail, "\n", "/"))
		}
		want := []string{
			"added: sending/Relay", "changed: sending/Relay two", "chosen: sending/Relay two",
			"chosen: sending/Server settings", "removed: sending/Relay two", "imported: 1",
		}
		if !slices.Equal(got, want) {
			t.Fatalf("log\n%v\nwant\n%v", got, want)
		}
	})
}

// smtpServer is an SMTP server that refuses every sign-in, quoting the
// password it was given, as a careless one might.
func smtpServer(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	t.Cleanup(func() { _ = l.Close() })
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
					cmd := strings.ToUpper(strings.Fields(line + " x")[0])
					switch cmd {
					case "EHLO", "HELO":
						say("250-test\r\n250 AUTH PLAIN")
					case "AUTH":
						f := strings.Fields(line)
						raw, _ := base64.StdEncoding.DecodeString(f[len(f)-1])
						parts := strings.Split(string(raw), "\x00")
						say("535 5.7.8 The password " + parts[len(parts)-1] + " is wrong")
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
	return l.Addr().String()
}

func TestCheckAndTest(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		// The server's settings, a folder here.
		what, err := w.svc.Check(w.ctx, w.admin, mailservers.ServerSending)
		must(t, err)
		if !strings.Contains(what, "files") {
			t.Fatalf("check said %q", what)
		}
		to, err := w.svc.SendTest(w.ctx, w.admin, mailservers.ServerSending)
		must(t, err)
		if to != "admin@example.test" || !strings.Contains(newest(t, w.mailDir), "Subject: Mila: a test email") {
			t.Fatalf("sent to %q", to)
		}
		folder := w.create(mailservers.Input{Kind: mailservers.Sending, Name: "Folder", Settings: mailservers.Settings{
			Transport: mailservers.TransportFiles, From: "Other <other@example.test>",
		}})
		_, err = w.svc.SendTest(w.ctx, w.admin, folder.ID)
		must(t, err)
		if got := newest(t, w.mailDir); !strings.Contains(got, "From: Other <other@example.test>") || !strings.Contains(got, "To: admin@example.test") {
			t.Fatalf("sent %q", got)
		}

		// A server that repeats the password never gets it into an error.
		host, port, _ := net.SplitHostPort(smtpServer(t))
		in := smtpProfile("Careless", host, "mila", "Hunter2-Secret")
		in.Settings.Security = mail.NoTLS
		in.Settings.Port = atoi(port)
		bad := w.create(in)
		_, err = w.svc.Check(w.ctx, w.admin, bad.ID)
		if err == nil || strings.Contains(err.Error(), "Hunter2-Secret") || !strings.Contains(err.Error(), "535") {
			t.Fatalf("check said %v", err)
		}
		_, err = w.svc.SendTest(w.ctx, w.admin, bad.ID)
		if err == nil || strings.Contains(err.Error(), "Hunter2-Secret") {
			t.Fatalf("test said %v", err)
		}

		// A mailbox: the right password opens it, a wrong one says so.
		addr := imapServer(t)
		host, port, _ = net.SplitHostPort(addr)
		good := imapProfile("Mailbox", host, "mila@example.com", "s3cret-pass")
		good.Settings.Security, good.Settings.Port = mail.NoTLS, atoi(port)
		ok := w.create(good)
		what, err = w.svc.Check(w.ctx, w.admin, ok.ID)
		must(t, err)
		if !strings.Contains(what, "INBOX") {
			t.Fatalf("check said %q", what)
		}
		good.Name, good.Password = "Wrong", "Wrong-Password-9"
		wrong := w.create(good)
		_, err = w.svc.Check(w.ctx, w.admin, wrong.ID)
		if err == nil || strings.Contains(err.Error(), "Wrong-Password-9") || !strings.Contains(err.Error(), "refused the sign-in") {
			t.Fatalf("check said %v", err)
		}
		_, err = w.svc.SendTest(w.ctx, w.admin, ok.ID)
		wantKind(t, err, apperr.Invalid)
	})
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return n
}

// imapServer is a real IMAP server, in this process, whose one mailbox is
// mila@example.com with the password s3cret-pass.
func imapServer(t *testing.T) string {
	t.Helper()
	mem := imapmemserver.New()
	user := imapmemserver.NewUser("mila@example.com", "s3cret-pass")
	must(t, user.Create("INBOX", nil))
	mem.AddUser(user)
	server := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return mem.NewSession(), nil, nil
		},
		Caps:         imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapUIDPlus: {}},
		InsecureAuth: true,
	})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	go func() { _ = server.Serve(l) }()
	t.Cleanup(func() { _ = server.Close() })
	return l.Addr().String()
}
