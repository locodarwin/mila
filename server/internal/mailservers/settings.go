package mailservers

import (
	"net"
	"net/mail"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/locodarwin/mila/server/internal/apperr"
	mailer "github.com/locodarwin/mila/server/internal/mail"
)

// Kinds of profile.
const (
	// Sending is a server Mila sends email through.
	Sending = "sending"
	// Receiving is a mailbox email to task reads.
	Receiving = "receiving"
)

// How a profile reaches its server.
const (
	TransportSMTP = "smtp"
	TransportIMAP = "imap"
	// TransportFiles writes or reads .eml files in the folder the server's
	// own settings name, as a file:// URL does: for tests, and offered only
	// where the server itself runs so.
	TransportFiles = "files"
)

// How a receiving profile signs in.
const (
	AuthPassword  = "password"
	AuthMicrosoft = "microsoft"
)

// Limits.
const (
	maxName     = 100
	maxHost     = 253
	maxUser     = 254
	maxAddress  = 320
	maxMailbox  = 200
	maxPassword = 1000
	maxClientID = 100
	// maxProfiles is how many profiles of each kind one Mila keeps.
	maxProfiles = 50
	defaultPoll = 60
)

// Settings are a profile's settings, everything but its secret: what is
// kept as JSON, exported, and imported. Sending profiles use From; receiving
// ones Auth and what follows it.
type Settings struct {
	Transport string `json:"transport"`
	Host      string `json:"host,omitempty"`
	Port      int    `json:"port,omitempty"`
	// Security is starttls, tls or none.
	Security string `json:"security,omitempty"`
	Username string `json:"username,omitempty"`
	// UsernameSecret says a sending profile's user name is its password,
	// as with a service that takes one token as both (Postmark): Username
	// is then empty, and the token is kept sealed as the password, never
	// shown or exported.
	UsernameSecret bool   `json:"usernameSecret,omitempty"`
	From           string `json:"from,omitempty"`
	Auth           string `json:"auth,omitempty"`
	// Mailbox is the folder read, INBOX unless said.
	Mailbox string `json:"mailbox,omitempty"`
	// Address is what a person's address for email to task looks like, with
	// {token} in it.
	Address string `json:"address,omitempty"`
	// Poll is how often the mailbox is checked, in seconds.
	Poll int `json:"poll,omitempty"`
	// After is what becomes of mail dealt with: keep or delete.
	After string `json:"after,omitempty"`
	// ClientID and Tenant name the app registered in Microsoft Entra; empty
	// takes the server's own settings.
	ClientID string `json:"clientId,omitempty"`
	Tenant   string `json:"tenant,omitempty"`
}

func invalid(format string, args ...any) error { return apperr.New(apperr.Invalid, format, args...) }

// hostName is a DNS name: labels of letters, digits and hyphens.
var hostName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)

// microsoftName is a client or tenant ID as Entra shows it (a GUID), or one
// of the names a tenant may go by instead, as the server's settings take.
var microsoftName = regexp.MustCompile(`^([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}|common|consumers|organizations|[a-z0-9-]+(\.[a-z0-9-]+)+)$`)

func hasControl(s string) bool { return strings.ContainsFunc(s, unicode.IsControl) }

// cleanName is a profile's name, trimmed, or why it can't be one.
func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", invalid("Give the profile a name.")
	case utf8.RuneCountInString(name) > maxName:
		return "", invalid("A profile's name can be %d characters at most.", maxName)
	case hasControl(name) || !utf8.ValidString(name):
		return "", invalid("A profile's name can't hold line breaks or tabs.")
	}
	return name, nil
}

// local says host is this computer.
func local(host string) bool { return mailer.PlainAllowed(host) }

// cleanHost is a host name or IP address, lowercased.
func cleanHost(host string) (string, error) {
	host = strings.ToLower(strings.TrimSpace(host))
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	switch {
	case host == "":
		return "", invalid("Enter the server's host name, such as smtp.example.com.")
	case len(host) > maxHost:
		return "", invalid("That host name is too long.")
	case net.ParseIP(host) != nil, hostName.MatchString(host):
		return host, nil
	}
	return "", invalid("Enter only the server's host name, such as smtp.example.com, with no smtp:// or port.")
}

// Options are what the server allows beyond the plain settings.
type Options struct {
	// SendFiles and ReadFiles say the server's own settings are folders,
	// so profiles may be too (tests).
	SendFiles, ReadFiles bool
	// MicrosoftApp says the server's settings name an app in Microsoft
	// Entra, which profiles may leave out.
	MicrosoftApp bool
}

// clean checks a profile's settings for kind and fills in the defaults,
// dropping what the kind doesn't use.
func clean(kind string, in Settings, o Options) (Settings, error) {
	switch kind {
	case Sending:
		return cleanSending(in, o)
	case Receiving:
		return cleanReceiving(in, o)
	}
	return Settings{}, invalid("A profile is for sending or receiving.")
}

func cleanUser(user string) (string, error) {
	user = strings.TrimSpace(user)
	if len(user) > maxUser || hasControl(user) {
		return "", invalid("That user name is too long, or holds line breaks.")
	}
	return user, nil
}

func cleanPort(port, otherwise int) (int, error) {
	if port == 0 {
		return otherwise, nil
	}
	if port < 1 || port > 65535 {
		return 0, invalid("A port is a number from 1 to 65535.")
	}
	return port, nil
}

func cleanSending(in Settings, o Options) (Settings, error) {
	out := Settings{Transport: in.Transport}
	from := strings.TrimSpace(in.From)
	if a, err := mail.ParseAddress(from); err != nil || len(from) > maxAddress || hasControl(from) || !strings.Contains(a.Address, "@") {
		return out, invalid("Enter the From address, such as Mila <mila@example.com>.")
	}
	out.From = from
	switch in.Transport {
	case TransportFiles:
		if !o.SendFiles {
			return out, invalid("Writing email to files is only for a Mila whose own settings do so (tests).")
		}
		return out, nil
	case TransportSMTP, "":
		out.Transport = TransportSMTP
	default:
		return out, invalid("A sending profile uses SMTP.")
	}
	var err error
	if out.Host, err = cleanHost(in.Host); err != nil {
		return out, err
	}
	if out.Username, err = cleanUser(in.Username); err != nil {
		return out, err
	}
	// A user name typed in takes the place of one that was the password.
	out.UsernameSecret = in.UsernameSecret && out.Username == ""
	out.Security = in.Security
	switch in.Security {
	case "", mailer.STARTTLS:
		out.Security = mailer.STARTTLS
		out.Port, err = cleanPort(in.Port, 587)
	case mailer.TLS:
		out.Port, err = cleanPort(in.Port, 465)
	case mailer.NoTLS:
		// As ?tls=none in the server's URL: for a relay on a network
		// trusted. A password still goes only over TLS, or to this
		// computer, as SMTP's PLAIN sign-in requires.
		if (out.Username != "" || out.UsernameSecret) && !local(out.Host) {
			return out, invalid("Without TLS, Mila signs in only to a server on this computer. Use STARTTLS or TLS, or leave the user name empty for a relay that asks no sign-in.")
		}
		out.Port, err = cleanPort(in.Port, 25)
	default:
		return out, invalid("Security is STARTTLS, TLS or none.")
	}
	return out, err
}

func cleanReceiving(in Settings, o Options) (Settings, error) {
	out := Settings{Transport: in.Transport, Auth: AuthPassword}
	address := strings.TrimSpace(in.Address)
	localPart, domain, ok := strings.Cut(address, "@")
	if !ok || domain == "" || strings.Contains(domain, "@") || strings.Count(localPart, "{token}") != 1 ||
		strings.Contains(domain, "{token}") || len(address) > maxAddress || strings.ContainsAny(address, " \t\r\n<>,;\"") {
		return out, invalid("The address for email to task must look like mila+{token}@example.com or {token}@in.example.com.")
	}
	out.Address = address
	out.Poll = in.Poll
	if out.Poll == 0 {
		out.Poll = defaultPoll
	}
	if out.Poll < 1 || out.Poll > 86400 {
		return out, invalid("Check the mailbox every 1 to 86400 seconds.")
	}
	switch in.After {
	case "", "keep":
		out.After = "keep"
	case "delete":
		out.After = "delete"
	default:
		return out, invalid("Mail dealt with is kept or deleted.")
	}
	switch in.Transport {
	case TransportFiles:
		if !o.ReadFiles {
			return out, invalid("Reading email from files is only for a Mila whose own settings do so (tests).")
		}
		return out, nil
	case TransportIMAP, "":
		out.Transport = TransportIMAP
	default:
		return out, invalid("A receiving profile uses IMAP.")
	}
	var err error
	if out.Host, err = cleanHost(in.Host); err != nil {
		return out, err
	}
	if out.Username, err = cleanUser(in.Username); err != nil {
		return out, err
	}
	if out.Username == "" {
		return out, invalid("Enter the user name the mailbox signs in with, often its address.")
	}
	out.Mailbox = strings.TrimSpace(in.Mailbox)
	if out.Mailbox == "" {
		out.Mailbox = "INBOX"
	}
	if len(out.Mailbox) > maxMailbox || hasControl(out.Mailbox) {
		return out, invalid("That folder name is too long, or holds line breaks.")
	}
	out.Security = in.Security
	switch in.Security {
	case "", mailer.TLS:
		out.Security = mailer.TLS
		out.Port, err = cleanPort(in.Port, 993)
	case mailer.STARTTLS:
		out.Port, err = cleanPort(in.Port, 143)
	case mailer.NoTLS:
		if !local(out.Host) {
			return out, invalid("Without TLS, Mila reads only a mailbox on this computer. Use TLS or STARTTLS.")
		}
		out.Port, err = cleanPort(in.Port, 143)
	default:
		return out, invalid("Security is TLS, STARTTLS or none.")
	}
	if err != nil {
		return out, err
	}
	switch in.Auth {
	case "", AuthPassword:
	case AuthMicrosoft:
		out.Auth = AuthMicrosoft
		if a, err := mail.ParseAddress(out.Username); err != nil || a.Address != out.Username {
			return out, invalid("For a Microsoft mailbox, the user name is the mailbox's address.")
		}
		out.ClientID, out.Tenant = strings.TrimSpace(in.ClientID), strings.TrimSpace(in.Tenant)
		if out.ClientID == "" && !o.MicrosoftApp {
			return out, invalid("Enter the Application (client) ID of the app registered in Microsoft Entra.")
		}
		for _, v := range []string{out.ClientID, out.Tenant} {
			if v != "" && (len(v) > maxClientID || !microsoftName.MatchString(v)) {
				return out, invalid("Copy the client and tenant IDs from the app's Overview in Microsoft Entra.")
			}
		}
	default:
		return out, invalid("A mailbox signs in with a password or with Microsoft.")
	}
	return out, nil
}

// secretKind is what a profile's secret holds: a password, a Microsoft
// sign-in, or nothing.
func secretKind(kind string, s Settings) string {
	switch {
	case s.Transport == TransportFiles:
		return ""
	case kind == Receiving && s.Auth == AuthMicrosoft:
		return AuthMicrosoft
	case s.Username == "" && !s.UsernameSecret:
		return ""
	}
	return AuthPassword
}

// tokenAsBoth is a sending profile's settings with a user name that is its
// password taken out and marked, so that it is kept sealed with the
// password rather than in the settings, which the list and exports show.
func tokenAsBoth(kind string, set Settings, password string) Settings {
	if kind == Sending && password != "" && set.Username == password {
		set.Username, set.UsernameSecret = "", true
	}
	return set
}
