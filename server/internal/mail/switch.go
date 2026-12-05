package mail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
)

// Modes say how email goes out, for the admin page: through an SMTP
// server, into files (tests), or into the server's log.
const (
	ModeSMTP = "smtp"
	ModeFile = "file"
	ModeLog  = "log"
)

// ModeOf says how a sender sends.
func ModeOf(s Sender) string {
	switch s.(type) {
	case fileSender:
		return ModeFile
	case *smtpSender:
		return ModeSMTP
	}
	return ModeLog
}

// Switch is the sender in use, which an admin can change while Mila runs
// (Settings, Admin, Email). Every send uses whichever sender is in use as it
// starts; a send under way finishes on the one it began with.
type Switch struct {
	cur atomic.Pointer[switched]
}

type switched struct{ s Sender }

// NewSwitch starts with s in use.
func NewSwitch(s Sender) *Switch {
	w := &Switch{}
	w.Use(s)
	return w
}

// Use puts s in use from the next send.
func (w *Switch) Use(s Sender) { w.cur.Store(&switched{s}) }

// Current is the sender in use.
func (w *Switch) Current() Sender { return w.cur.Load().s }

// Send sends m through the sender in use.
func (w *Switch) Send(ctx context.Context, m Message) error { return w.Current().Send(ctx, m) }

// Mode says how the sender in use sends.
func (w *Switch) Mode() string { return ModeOf(w.Current()) }

// Sends says email really goes out (or into files, for tests), rather than
// into the log.
func (w *Switch) Sends() bool { return w.Mode() != ModeLog }

// Security is how a connection to an SMTP server is kept private.
const (
	// STARTTLS connects in plain text and upgrades, as port 587 does.
	STARTTLS = "starttls"
	// TLS is TLS from the start, as port 465 does.
	TLS = "tls"
	// NoTLS sends in plain text where the server offers no STARTTLS: for a
	// relay on a network trusted, as ?tls=none in a URL says.
	NoTLS = "none"
)

// Server is an SMTP server as a profile names it, its parts apart rather
// than in a URL, so that no part of the password can end up in an error.
type Server struct {
	Host     string
	Port     int
	Security string
	Username string
	Password string
	From     string
}

// NewServer returns the sender for an SMTP server's parts.
func NewServer(s Server) (Sender, error) {
	if _, err := mail.ParseAddress(s.From); err != nil {
		return nil, errors.New("the From address isn't an email address")
	}
	if s.Host == "" {
		return nil, errors.New("no host")
	}
	u := &url.URL{Scheme: "smtp", Host: s.Host}
	if s.Port != 0 {
		u.Host = net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
	}
	switch s.Security {
	case TLS:
		u.Scheme = "smtps"
	case NoTLS:
		u.RawQuery = "tls=none"
	case STARTTLS, "":
	default:
		return nil, fmt.Errorf("unknown security %q", s.Security)
	}
	if s.Username != "" {
		u.User = url.UserPassword(s.Username, s.Password)
	}
	return &smtpSender{u: u, from: s.From}, nil
}

// NewFolder returns the sender that writes each message as a file in dir,
// as a file:// URL does (tests).
func NewFolder(dir, from string) (Sender, error) {
	if _, err := mail.ParseAddress(from); err != nil {
		return nil, errors.New("the From address isn't an email address")
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	return fileSender{dir: dir, from: from}, nil
}

// NewLog returns the sender that writes messages to the log.
func NewLog(log *slog.Logger) Sender { return logSender{log} }

// FolderOf is the directory a file:// mail URL names, or "" for another URL.
func FolderOf(rawURL string) string {
	dir, ok := strings.CutPrefix(rawURL, "file://")
	if !ok {
		return ""
	}
	return fileDir(dir)
}

// PlainAllowed says mail to host may go without TLS without being told so:
// to a server on this computer.
func PlainAllowed(host string) bool {
	return plainAllowed(&url.URL{Host: host})
}
