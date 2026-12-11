// Package mailservers is Settings, Admin, Email: the profiles of the email
// servers Mila sends through (sending) and the mailboxes email to task
// reads (receiving), which one of each kind is in use, and changing it while
// Mila runs. The server's own settings (MILA_SMTP_URL, MILA_IMAP_URL and the
// rest) show as a read-only profile, "Server settings", in use until an
// admin chooses another.
//
// A profile's password, or its Microsoft sign-in, is sealed with the data
// directory's key (keyfile) and never given back. Exports carry no secret:
// an imported profile needs its password, or a Microsoft sign-in, before it
// can be put in use.
package mailservers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/authz"
	"github.com/locodarwin/mila/server/internal/inbound"
	"github.com/locodarwin/mila/server/internal/keyfile"
	mailer "github.com/locodarwin/mila/server/internal/mail"
	"github.com/locodarwin/mila/server/internal/msauth"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// Server IDs are the read-only profiles of the server's own settings.
const (
	ServerSending   = "server-sending"
	ServerReceiving = "server-receiving"
)

// ServerName is what the server's own settings are called in the lists.
const ServerName = "Server settings"

// none is the in-use setting for no profile: email to the log, or email to
// task off.
const none = "none"

// checkTimeout bounds a Check or a test email.
const checkTimeout = 20 * time.Second

// page is where the profiles are set up.
const page = "/settings/admin/email"

func inUseKey(kind string) string { return "email_" + kind + "_in_use" }

func serverID(kind string) string {
	if kind == Sending {
		return ServerSending
	}
	return ServerReceiving
}

// Config is what the server's own settings say.
type Config struct {
	// SMTPURL and MailFrom are the server's sending settings; an empty
	// SMTPURL writes email to the log.
	SMTPURL, MailFrom string
	// IMAPURL, InboundAddress, Poll, Delete and Microsoft are its mailbox for
	// email to task: none when IMAPURL is empty. Microsoft is how it signs
	// in to a Microsoft mailbox, or nil for a password.
	IMAPURL, InboundAddress string
	Poll                    time.Duration
	Delete                  bool
	Microsoft               *inbound.Microsoft
	// MicrosoftApp is the app in Microsoft Entra profiles sign in through
	// unless they name another; its authority is always the server's.
	MicrosoftApp msauth.Config
	BaseURL      string
	Secrets      *keyfile.Key
}

// Deps are what the service works with.
type Deps struct {
	Store    *store.Store
	Log      *slog.Logger
	Accounts *accounts.Service
	// Sender is the switch every email goes out through; Mailboxes the one
	// email to task reads through.
	Sender    *mailer.Switch
	Mailboxes *inbound.Switch
	// Inbound makes email to task's service for addresses that look like
	// a template.
	Inbound func(template string) *inbound.Service
	// Tell sends the admins an email through the queue (a Microsoft sign-in
	// lost).
	Tell func(context.Context, mailer.Message) error
}

// Service keeps the profiles and puts them in use.
type Service struct {
	d   Deps
	cfg Config

	serverSender mailer.Sender

	// applying keeps one change of what is in use at a time.
	applying sync.Mutex
	// reading is what the reader in use was made from, so that a change to
	// sending doesn't restart it.
	reading string
	address atomic.Pointer[string]
	auth    atomic.Pointer[string]

	mu       sync.Mutex
	problems map[string]string
	// microsoft are the Microsoft sign-ins kept in memory, by profile, each
	// with what it was made for (signInOf).
	microsoft map[string]kept
}

// kept is a profile's Microsoft sign-in in memory, and the mailbox and app
// it was made for.
type kept struct {
	m       *inbound.Microsoft
	madeFor string
}

// New makes the service. Start puts what is in use in place.
func New(d Deps, cfg Config) (*Service, error) {
	s := &Service{d: d, cfg: cfg, problems: map[string]string{}, microsoft: map[string]kept{}}
	var err error
	if s.serverSender, err = mailer.New(cfg.SMTPURL, cfg.MailFrom, d.Log); err != nil {
		return nil, err
	}
	empty := ""
	s.address.Store(&empty)
	s.auth.Store(&empty)
	return s, nil
}

// options are what this server lets profiles be.
func (s *Service) options() Options {
	return Options{
		SendFiles:    mailer.FolderOf(s.cfg.SMTPURL) != "",
		ReadFiles:    strings.HasPrefix(s.cfg.IMAPURL, "file:"),
		MicrosoftApp: s.cfg.MicrosoftApp.ClientID != "",
	}
}

// hasServer says the server's own settings name a server of kind.
func (s *Service) hasServer(kind string) bool {
	if kind == Sending {
		return s.cfg.SMTPURL != ""
	}
	return s.cfg.IMAPURL != ""
}

// Profile is a profile as the admin page shows it.
type Profile struct {
	ID, Kind, Name string
	// Server is the server's own settings, which only they change.
	Server   bool
	Settings Settings
	// PasswordSet says a password is kept; Needs is what it lacks before it
	// can be put in use: "", "password" or "microsoft".
	PasswordSet bool
	Needs       string
	// Microsoft is how its Microsoft sign-in stands, for such a mailbox.
	Microsoft *inbound.MicrosoftState
	CreatedAt time.Time
	UpdatedAt time.Time
}

// List is the admin page: both kinds of profile, and which is in use.
type List struct {
	Sending, Receiving []Profile
	// InUse is the ID in use of each kind, "" for none (email to the log,
	// or email to task off).
	InUse map[string]string
	// Problems says why a profile in use couldn't be, by kind.
	Problems map[string]string
	Options  Options
}

// stored is a profile as its row holds it.
type stored struct {
	row      sqlitedb.EmailServer
	settings Settings
}

func load(row sqlitedb.EmailServer) (stored, error) {
	var set Settings
	if err := json.Unmarshal([]byte(row.Settings), &set); err != nil {
		return stored{}, fmt.Errorf("email server %s: %w", row.ID, err)
	}
	return stored{row: row, settings: set}, nil
}

// needs says what a profile lacks before it can be put in use.
func needs(kind string, set Settings, secret string) string {
	if k := secretKind(kind, set); k != "" && secret == "" {
		return k
	}
	return ""
}

func (s *Service) profile(ctx context.Context, p stored) Profile {
	out := Profile{
		ID: p.row.ID, Kind: p.row.Kind, Name: p.row.Name, Settings: p.settings,
		CreatedAt: p.row.CreatedAt, UpdatedAt: p.row.UpdatedAt,
		Needs: needs(p.row.Kind, p.settings, p.row.Secret),
	}
	switch secretKind(p.row.Kind, p.settings) {
	case AuthPassword:
		out.PasswordSet = p.row.Secret != ""
	case AuthMicrosoft:
		st, err := s.microsoftOf(p).State(ctx)
		if err != nil {
			s.d.Log.Error("email servers: reading a Microsoft sign-in", "err", err)
			st = inbound.MicrosoftState{State: "lost", Problem: "Mila couldn't read the mailbox's sign-in; the server's log says why."}
		}
		out.Microsoft = &st
	}
	return out
}

// serverProfile is the server's own settings of kind as a profile, or false
// when they name no server.
func (s *Service) serverProfile(ctx context.Context, kind string) (Profile, bool) {
	if !s.hasServer(kind) {
		return Profile{}, false
	}
	p := Profile{ID: serverID(kind), Kind: kind, Name: ServerName, Server: true}
	if kind == Sending {
		p.Settings = Settings{From: s.cfg.MailFrom}
		if dir := mailer.FolderOf(s.cfg.SMTPURL); dir != "" {
			p.Settings.Transport = TransportFiles
			return p, true
		}
		p.Settings.Transport = TransportSMTP
		if u, err := url.Parse(s.cfg.SMTPURL); err == nil {
			p.Settings.Host = u.Hostname()
			p.Settings.Port, _ = strconv.Atoi(u.Port())
			p.Settings.Security = mailer.STARTTLS
			switch {
			case u.Scheme == "smtps":
				p.Settings.Security = mailer.TLS
			case u.Query().Get("tls") == "none":
				p.Settings.Security = mailer.NoTLS
			}
			if p.Settings.Port == 0 {
				p.Settings.Port = map[string]int{mailer.TLS: 465}[p.Settings.Security]
				if p.Settings.Port == 0 {
					p.Settings.Port = 587
				}
			}
			// The user name is left out: some services take the secret
			// token as both (Postmark), which is why the settings hide it.
			p.PasswordSet = u.User != nil
		}
		return p, true
	}
	p.Settings = Settings{Address: s.cfg.InboundAddress, Poll: int(s.cfg.Poll / time.Second), After: "keep", Auth: AuthPassword}
	if s.cfg.Delete {
		p.Settings.After = "delete"
	}
	u, err := url.Parse(s.cfg.IMAPURL)
	if err != nil {
		return p, true
	}
	if u.Scheme == "file" {
		p.Settings.Transport = TransportFiles
		return p, true
	}
	p.Settings.Transport = TransportIMAP
	p.Settings.Host = u.Hostname()
	p.Settings.Port, _ = strconv.Atoi(u.Port())
	p.Settings.Security = mailer.TLS
	switch {
	case u.Scheme == "imap" && u.Query().Get("tls") == "none":
		p.Settings.Security = mailer.NoTLS
	case u.Scheme == "imap":
		p.Settings.Security = mailer.STARTTLS
	}
	if p.Settings.Port == 0 {
		p.Settings.Port = map[bool]int{true: 993, false: 143}[u.Scheme == "imaps"]
	}
	if u.User != nil {
		p.Settings.Username = u.User.Username()
		_, p.PasswordSet = u.User.Password()
	}
	p.Settings.Mailbox = strings.TrimPrefix(u.Path, "/")
	if p.Settings.Mailbox == "" {
		p.Settings.Mailbox = "INBOX"
	}
	if s.cfg.Microsoft != nil {
		p.Settings.Auth = AuthMicrosoft
		st, err := s.cfg.Microsoft.State(ctx)
		if err != nil {
			s.d.Log.Error("email servers: reading the Microsoft sign-in", "err", err)
			st = inbound.MicrosoftState{State: "lost", Problem: "Mila couldn't read the mailbox's sign-in; the server's log says why."}
		}
		p.Microsoft = &st
	}
	return p, true
}

// inUse is the ID in use of kind: a profile's, the server's, or "" for none.
func (s *Service) inUse(ctx context.Context, q store.Queries, kind string) (string, error) {
	raw, err := q.GetInstanceSetting(ctx, inUseKey(kind))
	if errors.Is(err, sql.ErrNoRows) {
		if s.hasServer(kind) {
			return serverID(kind), nil
		}
		return "", nil
	}
	if err != nil || raw == none {
		return "", err
	}
	return raw, nil
}

// List is every profile, for an admin.
func (s *Service) List(ctx context.Context, adminID string) (List, error) {
	if _, err := s.d.Accounts.Admin(ctx, adminID, authz.ManageEmailServers); err != nil {
		return List{}, err
	}
	rows, err := s.d.Store.ListEmailServers(ctx)
	if err != nil {
		return List{}, err
	}
	out := List{Sending: []Profile{}, Receiving: []Profile{}, InUse: map[string]string{}, Problems: map[string]string{}, Options: s.options()}
	for _, kind := range []string{Sending, Receiving} {
		if out.InUse[kind], err = s.inUse(ctx, s.d.Store, kind); err != nil {
			return List{}, err
		}
		if p, ok := s.serverProfile(ctx, kind); ok {
			if kind == Sending {
				out.Sending = append(out.Sending, p)
			} else {
				out.Receiving = append(out.Receiving, p)
			}
		}
	}
	for _, row := range rows {
		p, err := load(row)
		if err != nil {
			return List{}, err
		}
		if row.Kind == Sending {
			out.Sending = append(out.Sending, s.profile(ctx, p))
		} else {
			out.Receiving = append(out.Receiving, s.profile(ctx, p))
		}
	}
	s.mu.Lock()
	for k, v := range s.problems {
		out.Problems[k] = v
	}
	s.mu.Unlock()
	return out, nil
}

// Input is a profile as an admin enters it. An empty Password keeps the
// one kept.
type Input struct {
	Kind, Name string
	Settings   Settings
	Password   string
}

func notFound() error {
	return apperr.New(apperr.NotFound, "That email server profile isn't there any more.")
}

func readOnly() error {
	return apperr.New(apperr.Invalid, "The server settings come from how Mila was started, and change only there. Export them to make a profile of your own.")
}

// purpose is what a profile's password is sealed for.
func purpose(id string) string { return "email_server." + id }

// SealedSample is one email server's password as sealed, to tell at start
// whether secret.key is the one that sealed it. found is false when there is
// none.
func SealedSample(ctx context.Context, st *store.Store) (keyfile.Sealed, bool, error) {
	rows, err := st.ListEmailServers(ctx)
	if err != nil {
		return keyfile.Sealed{}, false, err
	}
	for _, r := range rows {
		if keyfile.IsSealed(r.Secret) {
			return keyfile.Sealed{Value: r.Secret, Purpose: purpose(r.ID)}, true, nil
		}
	}
	return keyfile.Sealed{}, false, nil
}

// detail is a profile in the security log: its kind and name, a line each.
func detail(kind, name string) string { return kind + "\n" + name }

// uniqueName refuses a name another profile of the kind has already.
func uniqueName(ctx context.Context, q store.Queries, kind, name, except string) error {
	rows, err := q.ListEmailServers(ctx)
	if err != nil {
		return err
	}
	n := 0
	for _, r := range rows {
		if r.Kind != kind || r.ID == except {
			continue
		}
		n++
		if strings.EqualFold(r.Name, name) {
			return apperr.New(apperr.Conflict, "Another %s profile is called %s.", kind, name)
		}
	}
	if except == "" && n >= maxProfiles {
		return invalid("Mila keeps %d %s profiles at most. Delete one first.", maxProfiles, kind)
	}
	if strings.EqualFold(name, ServerName) {
		return apperr.New(apperr.Conflict, "%s names the server's own settings. Choose another name.", ServerName)
	}
	return nil
}

func (s *Service) seal(id, password string) (string, error) {
	if s.cfg.Secrets == nil {
		return "", apperr.New(apperr.Unavailable, "This server has no key to seal the password with.")
	}
	sealed, err := s.cfg.Secrets.Seal(password, purpose(id))
	if err != nil {
		return "", fmt.Errorf("sealing the password: %w", err)
	}
	return sealed, nil
}

func checkPassword(p string) error {
	if len(p) > maxPassword || strings.ContainsAny(p, "\r\n\x00") {
		return invalid("That password is too long, or holds line breaks.")
	}
	return nil
}

// Create adds a profile.
func (s *Service) Create(ctx context.Context, adminID string, in Input, c accounts.Client) (Profile, error) {
	// Someone who may not is refused before anything about what they sent.
	if _, err := s.d.Accounts.Admin(ctx, adminID, authz.ManageEmailServers); err != nil {
		return Profile{}, err
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return Profile{}, err
	}
	set, err := clean(in.Kind, in.Settings, s.options())
	if err != nil {
		return Profile{}, err
	}
	if err := checkPassword(in.Password); err != nil {
		return Profile{}, err
	}
	set = tokenAsBoth(in.Kind, set, in.Password)
	id := uuid.Must(uuid.NewV7()).String()
	secret := ""
	if secretKind(in.Kind, set) == AuthPassword && in.Password != "" {
		if secret, err = s.seal(id, in.Password); err != nil {
			return Profile{}, err
		}
	}
	raw, err := json.Marshal(set)
	if err != nil {
		return Profile{}, err
	}
	ev := accounts.AdminEvent{Kind: accounts.EventEmailServerChanged, Method: accounts.EmailServerAdded, Detail: detail(in.Kind, name)}
	err = s.d.Accounts.AdminChange(ctx, adminID, authz.ManageEmailServers, &ev, c, func(q store.Queries, _ store.User) error {
		if err := uniqueName(ctx, q, in.Kind, name, ""); err != nil {
			return err
		}
		return q.InsertEmailServer(ctx, sqlitedb.InsertEmailServerParams{
			ID: id, Kind: in.Kind, Name: name, Settings: string(raw), Secret: secret, Now: store.Now(),
		})
	})
	if err != nil {
		return Profile{}, err
	}
	return s.get(ctx, id)
}

func (s *Service) get(ctx context.Context, id string) (Profile, error) {
	row, err := s.d.Store.GetEmailServer(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Profile{}, notFound()
	}
	if err != nil {
		return Profile{}, err
	}
	p, err := load(row)
	if err != nil {
		return Profile{}, err
	}
	return s.profile(ctx, p), nil
}

// Update changes a profile. A password left empty is kept, but only for the
// host and user name it was saved with: otherwise it would go to another
// server. A Microsoft sign-in goes when the mailbox or the app changes.
func (s *Service) Update(ctx context.Context, adminID, id string, in Input, c accounts.Client) (Profile, error) {
	if _, err := s.d.Accounts.Admin(ctx, adminID, authz.ManageEmailServers); err != nil {
		return Profile{}, err
	}
	if id == ServerSending || id == ServerReceiving {
		return Profile{}, readOnly()
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return Profile{}, err
	}
	if err := checkPassword(in.Password); err != nil {
		return Profile{}, err
	}
	// A Microsoft sign-in kept in memory goes once the change is made, not
	// before: a change refused leaves it as it was.
	drop := false
	var kind string
	ev := accounts.AdminEvent{Kind: accounts.EventEmailServerChanged, Method: accounts.EmailServerChanged}
	err = s.d.Accounts.AdminChange(ctx, adminID, authz.ManageEmailServers, &ev, c, func(q store.Queries, _ store.User) error {
		row, err := q.GetEmailServer(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return notFound()
		}
		if err != nil {
			return err
		}
		was, err := load(row)
		if err != nil {
			return err
		}
		kind = row.Kind
		if in.Kind != "" && in.Kind != row.Kind {
			return invalid("A profile stays sending or receiving. Make a new one instead.")
		}
		set, err := clean(row.Kind, in.Settings, s.options())
		if err != nil {
			return err
		}
		set = tokenAsBoth(row.Kind, set, in.Password)
		if err := uniqueName(ctx, q, row.Kind, name, id); err != nil {
			return err
		}
		secret := row.Secret
		before, after := secretKind(row.Kind, was.settings), secretKind(row.Kind, set)
		switch {
		case after == "":
			secret = ""
		case after == AuthPassword && in.Password != "":
			if secret, err = s.seal(id, in.Password); err != nil {
				return err
			}
		case after == AuthPassword && before == AuthPassword && secret != "":
			if was.settings.Host != set.Host || was.settings.Username != set.Username ||
				was.settings.UsernameSecret != set.UsernameSecret || was.settings.Transport != set.Transport {
				return invalid("Enter the password again: the one kept goes only with the host and user name it was saved with.")
			}
		case after == AuthPassword:
			secret = ""
		case after == AuthMicrosoft && before == AuthMicrosoft:
			if signInOf(was.settings) != signInOf(set) {
				secret = ""
				drop = true
			}
		case after == AuthMicrosoft:
			secret = ""
		}
		if before == AuthMicrosoft && after != AuthMicrosoft {
			drop = true
		}
		if needs(row.Kind, set, secret) != "" {
			if used, err := s.inUse(ctx, q, row.Kind); err != nil {
				return err
			} else if used == id {
				return invalid("%s is in use, so it can't be left without its password or sign-in. Choose another profile first, or enter the password.", row.Name)
			}
		}
		raw, err := json.Marshal(set)
		if err != nil {
			return err
		}
		ev.Detail = detail(row.Kind, name)
		_, err = q.UpdateEmailServer(ctx, sqlitedb.UpdateEmailServerParams{ID: id, Name: name, Settings: string(raw), Secret: secret, Now: store.Now()})
		return err
	})
	if err != nil {
		return Profile{}, err
	}
	if drop {
		if m := s.forget(id); m != nil {
			m.Cancel()
		}
	}
	// A profile in use takes its new settings at once.
	if used, err := s.inUse(ctx, s.d.Store, kind); err == nil && used == id {
		s.apply(ctx)
	}
	return s.get(ctx, id)
}

// forget drops a profile's Microsoft sign-in kept in memory (one waiting for
// a code), to be made again from its settings; the caller cancels it.
func (s *Service) forget(id string) *inbound.Microsoft {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.microsoft[id]
	delete(s.microsoft, id)
	return k.m
}

// Delete removes a profile, unless it is in use.
func (s *Service) Delete(ctx context.Context, adminID, id string, c accounts.Client) error {
	if _, err := s.d.Accounts.Admin(ctx, adminID, authz.ManageEmailServers); err != nil {
		return err
	}
	if id == ServerSending || id == ServerReceiving {
		return readOnly()
	}
	ev := accounts.AdminEvent{Kind: accounts.EventEmailServerChanged, Method: accounts.EmailServerRemoved}
	err := s.d.Accounts.AdminChange(ctx, adminID, authz.ManageEmailServers, &ev, c, func(q store.Queries, _ store.User) error {
		row, err := q.GetEmailServer(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return notFound()
		}
		if err != nil {
			return err
		}
		used, err := s.inUse(ctx, q, row.Kind)
		if err != nil {
			return err
		}
		if used == id {
			return apperr.New(apperr.Conflict, "%s is in use. Choose another profile first.", row.Name)
		}
		ev.Detail = detail(row.Kind, row.Name)
		if _, err := q.DeleteEmailServer(ctx, id); err != nil {
			return err
		}
		return q.DeleteInstanceSetting(ctx, inbound.PositionKey+"."+id)
	})
	if err != nil {
		return err
	}
	if m := s.forget(id); m != nil {
		m.Cancel()
	}
	return nil
}

// Use puts a profile of kind in use at once: a profile's ID, the server's
// own settings, or "" for none (email to the log, or email to task off).
func (s *Service) Use(ctx context.Context, adminID, kind, id string, c accounts.Client) error {
	if _, err := s.d.Accounts.Admin(ctx, adminID, authz.ManageEmailServers); err != nil {
		return err
	}
	if kind != Sending && kind != Receiving {
		return invalid("A profile is for sending or receiving.")
	}
	name := "none"
	ev := accounts.AdminEvent{Kind: accounts.EventEmailServerChanged, Method: accounts.EmailServerChosen}
	err := s.d.Accounts.AdminChange(ctx, adminID, authz.ManageEmailServers, &ev, c, func(q store.Queries, _ store.User) error {
		value := id
		switch id {
		case "":
			value = none
		case serverID(kind):
			if !s.hasServer(kind) {
				return notFound()
			}
			name = ServerName
			// Following the server's settings, as when nothing was chosen.
			ev.Detail = detail(kind, name)
			return q.DeleteInstanceSetting(ctx, inUseKey(kind))
		default:
			row, err := q.GetEmailServer(ctx, id)
			if errors.Is(err, sql.ErrNoRows) || err == nil && row.Kind != kind {
				return notFound()
			}
			if err != nil {
				return err
			}
			p, err := load(row)
			if err != nil {
				return err
			}
			switch needs(kind, p.settings, row.Secret) {
			case AuthPassword:
				return invalid("Enter %s's password first: it came without one.", row.Name)
			case AuthMicrosoft:
				return invalid("Sign %s in to Microsoft first.", row.Name)
			}
			name = row.Name
		}
		ev.Detail = detail(kind, name)
		return q.UpsertInstanceSetting(ctx, sqlitedb.UpsertInstanceSettingParams{Key: inUseKey(kind), Value: value, UpdatedAt: store.Now()})
	})
	if err != nil {
		return err
	}
	s.apply(ctx)
	return nil
}

// Start puts in use what the admin chose, or the server's settings.
func (s *Service) Start(ctx context.Context) { s.apply(ctx) }

// apply puts in place the sender and the mailbox reader in use, as the
// database says now. A profile that can't be made (its password won't open
// here) leaves the server's own settings in use, and says why.
func (s *Service) apply(ctx context.Context) {
	s.applying.Lock()
	defer s.applying.Unlock()
	ctx = context.WithoutCancel(ctx)
	sender, problem := s.sendingNow(ctx)
	s.d.Sender.Use(sender)
	s.setProblem(Sending, problem)

	reader, key, address, auth, problem := s.readingNow(ctx)
	s.setProblem(Receiving, problem)
	if key != s.reading {
		s.reading = key
		s.address.Store(&address)
		s.auth.Store(&auth)
		if s.d.Mailboxes != nil {
			s.d.Mailboxes.Use(reader)
		}
	}
}

func (s *Service) setProblem(kind, problem string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if problem == "" {
		delete(s.problems, kind)
		return
	}
	s.problems[kind] = problem
	s.d.Log.Warn("email servers: the profile in use can't be used", "kind", kind, "why", problem)
}

// chosen is the profile in use of kind, or false for the server's or none
// (id says which).
func (s *Service) chosen(ctx context.Context, kind string) (string, *stored, error) {
	id, err := s.inUse(ctx, s.d.Store, kind)
	if err != nil || id == "" || id == serverID(kind) {
		return id, nil, err
	}
	row, err := s.d.Store.GetEmailServer(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		// Gone without being taken out of use (a restore, say): the
		// server's settings, as before anything was chosen.
		if s.hasServer(kind) {
			return serverID(kind), nil, nil
		}
		return "", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	p, err := load(row)
	return id, &p, err
}

func (s *Service) sendingNow(ctx context.Context) (mailer.Sender, string) {
	_, p, err := s.chosen(ctx, Sending)
	if err != nil {
		return s.serverSender, "Mila couldn't read which profile is in use: " + err.Error()
	}
	if p == nil {
		if id, _ := s.inUse(ctx, s.d.Store, Sending); id == "" {
			return mailer.NewLog(s.d.Log), ""
		}
		return s.serverSender, ""
	}
	sender, err := s.senderOf(*p)
	if err != nil {
		return s.serverSender, fmt.Sprintf("%s can't be used, so the server settings are: %s", p.row.Name, err.Error())
	}
	return sender, ""
}

// openPassword is a profile's password, opened.
func (s *Service) openPassword(p stored) (string, error) {
	if p.row.Secret == "" {
		return "", nil
	}
	if s.cfg.Secrets == nil {
		return "", errors.New("this server has no key to open its password with")
	}
	plain, err := s.cfg.Secrets.Open(p.row.Secret, purpose(p.row.ID))
	if err != nil {
		if errors.Is(err, keyfile.ErrUnreadable) {
			return "", errors.New("its password was sealed with a key this Mila does not have (" + keyfile.Name + " in its data directory), as when the database is restored on another server; enter it again")
		}
		return "", errors.New("the key its password was sealed with, " + keyfile.Name + " in the data directory, can't be read")
	}
	return plain, nil
}

// senderOf makes a profile's sender.
func (s *Service) senderOf(p stored) (mailer.Sender, error) {
	if p.settings.Transport == TransportFiles {
		dir := mailer.FolderOf(s.cfg.SMTPURL)
		if dir == "" {
			return nil, errors.New("this server doesn't write email to files")
		}
		return mailer.NewFolder(dir, p.settings.From)
	}
	password, err := s.openPassword(p)
	if err != nil {
		return nil, err
	}
	user := p.settings.Username
	if p.settings.UsernameSecret {
		user = password
	}
	return mailer.NewServer(mailer.Server{
		Host: p.settings.Host, Port: p.settings.Port, Security: p.settings.Security,
		Username: user, Password: password, From: p.settings.From,
	})
}

// readingNow is the reader in use, what it was made from, the address
// template and how it signs in, and why the profile chosen couldn't be.
func (s *Service) readingNow(ctx context.Context) (*inbound.Reader, string, string, string, string) {
	id, p, err := s.chosen(ctx, Receiving)
	if err != nil {
		return nil, "", "", "", "Mila couldn't read which profile is in use: " + err.Error()
	}
	server := func(problem string) (*inbound.Reader, string, string, string, string) {
		if !s.hasServer(Receiving) {
			return nil, "", "", "", problem
		}
		r, err := inbound.NewReader(s.d.Inbound(s.cfg.InboundAddress), s.cfg.IMAPURL, s.cfg.Poll, s.cfg.Delete, s.cfg.Microsoft)
		if err != nil {
			return nil, "", "", "", err.Error()
		}
		auth := AuthPassword
		if s.cfg.Microsoft != nil {
			auth = AuthMicrosoft
		}
		return r, ServerReceiving, s.cfg.InboundAddress, auth, problem
	}
	if p == nil {
		if id == "" {
			return nil, "", "", "", ""
		}
		return server("")
	}
	u, ms, err := s.mailboxOf(*p)
	if err != nil {
		return server(fmt.Sprintf("%s can't be used, so the server settings are: %s", p.row.Name, err.Error()))
	}
	r := inbound.NewReaderAt(s.d.Inbound(p.settings.Address), u, time.Duration(p.settings.Poll)*time.Second,
		p.settings.After == "delete", ms, inbound.PositionKey+"."+p.row.ID)
	return r, p.row.ID + "@" + p.row.UpdatedAt.Format(time.RFC3339Nano), p.settings.Address, p.settings.Auth, ""
}

// mailboxOf is where a receiving profile's mail is, and how it signs in to
// Microsoft, if it does.
func (s *Service) mailboxOf(p stored) (*url.URL, *inbound.Microsoft, error) {
	set := p.settings
	if set.Transport == TransportFiles {
		if !strings.HasPrefix(s.cfg.IMAPURL, "file:") {
			return nil, nil, errors.New("this server doesn't read email from files")
		}
		u, err := url.Parse(s.cfg.IMAPURL)
		return u, nil, err
	}
	u := &url.URL{Scheme: "imaps", Host: net.JoinHostPort(set.Host, strconv.Itoa(set.Port)), Path: "/" + set.Mailbox}
	switch set.Security {
	case mailer.STARTTLS:
		u.Scheme = "imap"
	case mailer.NoTLS:
		u.Scheme, u.RawQuery = "imap", "tls=none"
	}
	if set.Auth == AuthMicrosoft {
		u.User = url.User(set.Username)
		return u, s.microsoftOf(p), nil
	}
	password, err := s.openPassword(p)
	if err != nil {
		return nil, nil, err
	}
	u.User = url.UserPassword(set.Username, password)
	return u, nil, nil
}

// rowStore keeps a profile's Microsoft sign-in in its row, for the mailbox
// and app it was made for (signInOf): a sign-in that comes back after the
// profile was changed to another is not kept.
type rowStore struct {
	st      *store.Store
	id      string
	madeFor string
}

// errProfileChanged is a sign-in made for a mailbox or app the profile no
// longer names.
var errProfileChanged = errors.New("the profile's mailbox or app changed while it signed in, so the sign-in wasn't kept; connect again")

func (r rowStore) Get(ctx context.Context) (string, error) {
	row, err := r.st.GetEmailServer(ctx, r.id)
	if err != nil {
		return "", err
	}
	if row.Secret == "" {
		return "", sql.ErrNoRows
	}
	return row.Secret, nil
}

// Put keeps a new sign-in while the profile still names what it was made
// for: the write holds only if the settings are still those read.
func (r rowStore) Put(ctx context.Context, raw string) error {
	for range 3 {
		row, err := r.st.GetEmailServer(ctx, r.id)
		if err != nil {
			return err
		}
		p, err := load(row)
		if err != nil {
			return err
		}
		if signInOf(p.settings) != r.madeFor {
			return errProfileChanged
		}
		n, err := r.st.SetEmailServerSecretIf(ctx, sqlitedb.SetEmailServerSecretIfParams{ID: r.id, Secret: raw, Now: store.Now(), Settings: row.Settings})
		if err != nil || n == 1 {
			return err
		}
		// Changed meanwhile: read it again.
	}
	return errProfileChanged
}

func (r rowStore) Replace(ctx context.Context, was, raw string) (int64, error) {
	return r.st.ReplaceEmailServerSecret(ctx, sqlitedb.ReplaceEmailServerSecretParams{ID: r.id, Secret: raw, Now: store.Now(), Was: was})
}

func (r rowStore) Delete(ctx context.Context) error {
	_, err := r.st.SetEmailServerSecret(ctx, sqlitedb.SetEmailServerSecretParams{ID: r.id, Secret: "", Now: store.Now()})
	return err
}

// signInOf is what a Microsoft sign-in is made for: the mailbox's host and
// address, and the app it signs in through. Another of any of them needs
// a sign-in of its own.
func signInOf(set Settings) string {
	return strings.Join([]string{set.Auth, set.Transport, set.Host, strings.ToLower(set.Username), set.ClientID, set.Tenant}, "\n")
}

// microsoftOf is a Microsoft mailbox profile's sign-in, kept in memory so
// that a code waiting to be entered outlasts the request that asked for it.
// One kept for settings the profile no longer has is made again.
func (s *Service) microsoftOf(p stored) *inbound.Microsoft {
	what := signInOf(p.settings)
	s.mu.Lock()
	k, ok := s.microsoft[p.row.ID]
	if ok && k.madeFor == what {
		s.mu.Unlock()
		return k.m
	}
	app := s.cfg.MicrosoftApp
	if p.settings.ClientID != "" {
		app.ClientID = p.settings.ClientID
		app.Tenant = "common"
	}
	if p.settings.Tenant != "" {
		app.Tenant = p.settings.Tenant
	}
	if app.Tenant == "" {
		app.Tenant = "common"
	}
	m := inbound.NewMicrosoft(app, p.settings.Username, s.d.Store, s.cfg.Secrets, s.d.Log, s.d.Tell, s.cfg.BaseURL).
		KeptIn(rowStore{s.d.Store, p.row.ID, what}, purpose(p.row.ID)+".microsoft", page)
	s.microsoft[p.row.ID] = kept{m, what}
	s.mu.Unlock()
	if ok {
		// A code asked for the old settings is no use for the new ones.
		k.m.Cancel()
	}
	return m
}

// Mode says how email goes out now: smtp, file or log.
func (s *Service) Mode() string { return s.d.Sender.Mode() }

// InboundAddress is what a person's address for email to task looks like
// now, or "" while email to task is off.
func (s *Service) InboundAddress() string { return *s.address.Load() }

// EmailIn says how email to task is reading: whether it is on, how it signs
// in, how its last check went, and the server's own Microsoft mailbox when
// that is the one in use.
func (s *Service) EmailIn() (on bool, auth string, st inbound.Status, server *inbound.Microsoft) {
	if s.d.Mailboxes == nil {
		return false, "", inbound.Status{}, nil
	}
	st, on = s.d.Mailboxes.Status()
	if !on {
		return false, "", st, nil
	}
	if r := s.d.Mailboxes.Current(); r != nil && r.Microsoft() != nil && r.Microsoft() == s.cfg.Microsoft {
		server = s.cfg.Microsoft
	}
	return true, *s.auth.Load(), st, server
}
