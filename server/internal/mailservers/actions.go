package mailservers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/authz"
	"github.com/locodarwin/mila/server/internal/inbound"
	mailer "github.com/locodarwin/mila/server/internal/mail"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// find is a profile an admin names: one of the server's or one kept.
func (s *Service) find(ctx context.Context, id string) (*stored, string, error) {
	switch id {
	case ServerSending:
		if !s.hasServer(Sending) {
			return nil, "", notFound()
		}
		return nil, Sending, nil
	case ServerReceiving:
		if !s.hasServer(Receiving) {
			return nil, "", notFound()
		}
		return nil, Receiving, nil
	}
	row, err := s.d.Store.GetEmailServer(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", notFound()
	}
	if err != nil {
		return nil, "", err
	}
	p, err := load(row)
	return &p, row.Kind, err
}

// failed is an error from a server, for the admin: fixed words for each
// step up to the server answering as a mail server, and after that its
// reply alone (mailer.Plainly), so that Check is no way to learn what
// answers at a host and port. The whole error goes in the server's log.
// The password is taken out of both, should the server have repeated it.
func (s *Service) failed(what string, err error, password string) error {
	scrub := func(msg string) string {
		if len(password) >= 4 {
			msg = strings.ReplaceAll(msg, password, "(the password)")
			msg = strings.ReplaceAll(msg, url.QueryEscape(password), "(the password)")
			msg = strings.ReplaceAll(msg, url.PathEscape(password), "(the password)")
		}
		return msg
	}
	s.d.Log.Info("email servers: "+what, "err", scrub(err.Error()))
	msg := scrub(mailer.Plainly(err))
	if utf8.RuneCountInString(msg) > 400 {
		msg = string([]rune(msg)[:400]) + "…"
	}
	return apperr.New(apperr.Unavailable, "%s: %s.", what, strings.TrimSuffix(msg, "."))
}

// Check connects to a profile's server and signs in, sending or reading
// nothing, and says what it found.
func (s *Service) Check(ctx context.Context, adminID, id string) (string, error) {
	if _, err := s.d.Accounts.Admin(ctx, adminID, authz.ManageEmailServers); err != nil {
		return "", err
	}
	p, kind, err := s.find(ctx, id)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	password := ""
	if p != nil {
		if what := needs(kind, p.settings, p.row.Secret); what == AuthPassword {
			return "", invalid("Enter the password first: it came without one.")
		} else if what == AuthMicrosoft {
			return "", invalid("Sign in to Microsoft first.")
		}
		if password, err = s.openPassword(*p); err != nil {
			return "", invalid("%s", "Mila can't use this profile: "+err.Error())
		}
	}
	if kind == Sending {
		sender := s.serverSender
		if p != nil {
			if sender, err = s.senderOf(*p); err != nil {
				return "", invalid("%s", err.Error())
			}
		}
		ok, what, err := mailer.CheckSender(ctx, sender)
		switch {
		case err != nil:
			return "", s.failed("The check failed", err, password)
		case !ok:
			return "", invalid("%s", what)
		}
		return what, nil
	}
	var u *url.URL
	var ms *inbound.Microsoft
	if p == nil {
		if u, err = url.Parse(s.cfg.IMAPURL); err != nil {
			return "", invalid("The server's imap_url is not a URL.")
		}
		ms = s.cfg.Microsoft
	} else if u, ms, err = s.mailboxOf(*p); err != nil {
		return "", invalid("%s", err.Error())
	}
	what, err := inbound.CheckMailboxAt(ctx, u, ms)
	if err != nil {
		return "", s.failed("The check failed", err, password)
	}
	return what, nil
}

// SendTest sends the admin an email through a sending profile, now, and says
// where it went.
func (s *Service) SendTest(ctx context.Context, adminID, id string) (string, error) {
	admin, err := s.d.Accounts.Admin(ctx, adminID, authz.ManageEmailServers)
	if err != nil {
		return "", err
	}
	p, kind, err := s.find(ctx, id)
	if err != nil {
		return "", err
	}
	if kind != Sending {
		return "", invalid("Only a sending profile sends a test email.")
	}
	sender, name, password := s.serverSender, ServerName, ""
	if p != nil {
		name = p.row.Name
		if needs(kind, p.settings, p.row.Secret) != "" {
			return "", invalid("Enter the password first: it came without one.")
		}
		if password, err = s.openPassword(*p); err != nil {
			return "", invalid("%s", "Mila can't use this profile: "+err.Error())
		}
		if sender, err = s.senderOf(*p); err != nil {
			return "", invalid("%s", err.Error())
		}
	}
	if mailer.ModeOf(sender) == mailer.ModeLog {
		return "", invalid("The server settings write email to the log, so nothing would be sent.")
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	m := mailer.Message{
		To:      admin.Email,
		Subject: "Mila: a test email",
		Text: fmt.Sprintf("This is a test email from Mila, sent through the email server profile %q from Settings, Admin, Email.\n\n"+
			"It arrived, so this profile sends email. Nothing more needs doing.\n", name),
	}
	if err := sender.Send(ctx, m); err != nil {
		return "", s.failed("The test email didn't go", err, password)
	}
	return admin.Email, nil
}

// microsoftProfile is a Microsoft mailbox profile's sign-in, for an admin
// changing it.
func (s *Service) microsoftProfile(ctx context.Context, id string) (*inbound.Microsoft, stored, error) {
	if id == ServerReceiving {
		return nil, stored{}, invalid("The server settings' mailbox signs in from Settings, Admin, General.")
	}
	p, _, err := s.find(ctx, id)
	if err != nil {
		return nil, stored{}, err
	}
	if p == nil || p.row.Kind != Receiving || p.settings.Auth != AuthMicrosoft || p.settings.Transport != TransportIMAP {
		return nil, stored{}, invalid("This profile's mailbox takes a password, not a Microsoft sign-in.")
	}
	return s.microsoftOf(*p), *p, nil
}

// ConnectMicrosoft asks Microsoft for a code to sign a profile's mailbox in
// with, and waits for it in the background.
func (s *Service) ConnectMicrosoft(ctx context.Context, adminID, id string, c accounts.Client) (inbound.MicrosoftState, error) {
	admin, err := s.d.Accounts.Admin(ctx, adminID, authz.ManageEmailServers)
	if err != nil {
		return inbound.MicrosoftState{}, err
	}
	m, p, err := s.microsoftProfile(ctx, id)
	if err != nil {
		return inbound.MicrosoftState{}, err
	}
	if s.cfg.Secrets == nil {
		return inbound.MicrosoftState{}, apperr.New(apperr.Unavailable, "This server has no key to seal the sign-in with.")
	}
	if err := s.cfg.Secrets.Check(); err != nil {
		return inbound.MicrosoftState{}, apperr.New(apperr.Unavailable, "The sign-in couldn't be kept: %s", err.Error())
	}
	st, err := m.Connect(ctx, admin.Name)
	if err != nil {
		s.d.Log.Warn("email servers: asking Microsoft for a code", "err", err)
		return inbound.MicrosoftState{}, apperr.New(apperr.Unavailable, "%s", err.Error())
	}
	// Noted once the code is asked for: what is signed in, and when, the
	// profile itself shows.
	ev := accounts.AdminEvent{Kind: accounts.EventEmailServerChanged, Method: accounts.EmailServerConnected, Detail: detail(Receiving, p.row.Name)}
	return st, s.d.Accounts.AdminChange(ctx, adminID, authz.ManageEmailServers, &ev, c, func(store.Queries, store.User) error { return nil })
}

// CancelMicrosoft stops waiting for a code to be entered.
func (s *Service) CancelMicrosoft(ctx context.Context, adminID, id string) error {
	if _, err := s.d.Accounts.Admin(ctx, adminID, authz.ManageEmailServers); err != nil {
		return err
	}
	m, _, err := s.microsoftProfile(ctx, id)
	if err != nil {
		return err
	}
	m.Cancel()
	return nil
}

// DisconnectMicrosoft forgets a profile's Microsoft sign-in.
func (s *Service) DisconnectMicrosoft(ctx context.Context, adminID, id string, c accounts.Client) error {
	if _, err := s.d.Accounts.Admin(ctx, adminID, authz.ManageEmailServers); err != nil {
		return err
	}
	m, p, err := s.microsoftProfile(ctx, id)
	if err != nil {
		return err
	}
	// As a change that leaves it without its sign-in is refused: the
	// mailbox in use would stop reading.
	if used, err := s.inUse(ctx, s.d.Store, Receiving); err != nil {
		return err
	} else if used == id {
		return invalid("%s is in use. Choose another mailbox first, or turn off email to task.", p.row.Name)
	}
	if err := m.Disconnect(ctx); err != nil {
		return err
	}
	ev := accounts.AdminEvent{Kind: accounts.EventEmailServerChanged, Method: accounts.EmailServerDisconnected, Detail: detail(Receiving, p.row.Name)}
	return s.d.Accounts.AdminChange(ctx, adminID, authz.ManageEmailServers, &ev, c, func(store.Queries, store.User) error { return nil })
}

// ExportVersion is the version of the export's format this Mila writes and
// reads.
const ExportVersion = 1

// exportKind marks a file as an export of email server profiles.
const exportKind = "mila-email-servers"

// maxImport is how large an import may be.
const maxImport = 1 << 20

// Export is the file an export writes: profiles with no secret in them.
type Export struct {
	Kind       string     `json:"kind"`
	Version    int        `json:"version"`
	ExportedAt time.Time  `json:"exportedAt"`
	Servers    []Exported `json:"servers"`
}

// Exported is one profile in an export.
type Exported struct {
	Kind     string   `json:"kind"`
	Name     string   `json:"name"`
	Settings Settings `json:"settings"`
}

// Export is one profile, or every one (id ""), the server's settings among
// them, as a file to import elsewhere. It holds no password or sign-in.
func (s *Service) Export(ctx context.Context, adminID, id string) (Export, error) {
	list, err := s.List(ctx, adminID)
	if err != nil {
		return Export{}, err
	}
	out := Export{Kind: exportKind, Version: ExportVersion, ExportedAt: store.Now(), Servers: []Exported{}}
	for _, p := range append(list.Sending, list.Receiving...) {
		if id != "" && p.ID != id {
			continue
		}
		out.Servers = append(out.Servers, Exported{Kind: p.Kind, Name: p.Name, Settings: p.Settings})
	}
	if id != "" && len(out.Servers) == 0 {
		return Export{}, notFound()
	}
	return out, nil
}

// ReadExport reads an export, refusing what this Mila can't read.
func ReadExport(text string) (Export, error) {
	bad := invalid("This file isn't an export of email server profiles from Mila.")
	if len(text) > maxImport {
		return Export{}, invalid("That file is too large to be an export of email server profiles.")
	}
	var head struct {
		Kind    string `json:"kind"`
		Version int    `json:"version"`
	}
	if err := json.Unmarshal([]byte(text), &head); err != nil || head.Kind != exportKind {
		return Export{}, bad
	}
	if head.Version != ExportVersion {
		return Export{}, invalid("This export is of version %d, which this Mila can't read. Update Mila, or export them again from a Mila of this version.", head.Version)
	}
	var e Export
	if err := json.Unmarshal([]byte(text), &e); err != nil {
		return Export{}, bad
	}
	if len(e.Servers) == 0 {
		return Export{}, invalid("This export holds no profiles.")
	}
	if len(e.Servers) > maxProfiles*2 {
		return Export{}, invalid("This export holds more profiles than Mila keeps.")
	}
	return e, nil
}

// Import adds the profiles of an export as new ones, their names made
// unique: a profile named as one already here never replaces it. Each
// needs its password, or a Microsoft sign-in, before it can be put in use.
// Either all of them come in or none does.
func (s *Service) Import(ctx context.Context, adminID, text string, c accounts.Client) ([]Profile, error) {
	if _, err := s.d.Accounts.Admin(ctx, adminID, authz.ManageEmailServers); err != nil {
		return nil, err
	}
	e, err := ReadExport(text)
	if err != nil {
		return nil, err
	}
	type made struct {
		kind, name string
		set        Settings
	}
	ready := make([]made, len(e.Servers))
	for i, x := range e.Servers {
		name, err := cleanName(x.Name)
		if err != nil {
			return nil, invalid("Profile %d of the file: %s", i+1, err.Error())
		}
		set, err := clean(x.Kind, x.Settings, s.options())
		if err != nil {
			return nil, invalid("%s: %s", name, err.Error())
		}
		ready[i] = made{x.Kind, name, set}
	}
	ids := make([]string, len(ready))
	ev := accounts.AdminEvent{Kind: accounts.EventEmailServerChanged, Method: accounts.EmailServersImported, Detail: fmt.Sprint(len(ready))}
	err = s.d.Accounts.AdminChange(ctx, adminID, authz.ManageEmailServers, &ev, c, func(q store.Queries, _ store.User) error {
		rows, err := q.ListEmailServers(ctx)
		if err != nil {
			return err
		}
		taken := map[string]bool{}
		count := map[string]int{}
		for _, r := range rows {
			taken[r.Kind+"\n"+strings.ToLower(r.Name)] = true
			count[r.Kind]++
		}
		now := store.Now()
		for i, m := range ready {
			if count[m.kind]++; count[m.kind] > maxProfiles {
				return invalid("Mila keeps %d %s profiles at most, so this import doesn't fit. Delete some first.", maxProfiles, m.kind)
			}
			name := freeName(m.name, func(n string) bool {
				return taken[m.kind+"\n"+strings.ToLower(n)] || strings.EqualFold(n, ServerName)
			})
			taken[m.kind+"\n"+strings.ToLower(name)] = true
			raw, err := json.Marshal(m.set)
			if err != nil {
				return err
			}
			ids[i] = uuid.Must(uuid.NewV7()).String()
			if err := q.InsertEmailServer(ctx, sqlitedb.InsertEmailServerParams{
				ID: ids[i], Kind: m.kind, Name: name, Settings: string(raw), Now: now,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := make([]Profile, len(ids))
	for i, id := range ids {
		if out[i], err = s.get(ctx, id); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// freeName is name, or name with a number after it, that taken refuses.
func freeName(name string, taken func(string) bool) string {
	if !taken(name) {
		return name
	}
	for n := 2; ; n++ {
		suffix := fmt.Sprintf(" (%d)", n)
		base := []rune(name)
		if len(base)+len([]rune(suffix)) > maxName {
			base = base[:maxName-len([]rune(suffix))]
		}
		if candidate := strings.TrimSpace(string(base)) + suffix; !taken(candidate) {
			return candidate
		}
	}
}
