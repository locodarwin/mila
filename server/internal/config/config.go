// Package config loads Mila's settings. Precedence, highest first:
// command-line flags, MILA_* environment variables, a TOML file, defaults.
package config

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// Config is every setting the server reads at startup.
type Config struct {
	Listen      string `toml:"listen"`
	BaseURL     string `toml:"base_url"`
	DataDir     string `toml:"data_dir"`
	DatabaseURL string `toml:"database_url"`
	LogFormat   string `toml:"log_format"`
	LogLevel    string `toml:"log_level"`
	SMTPURL     string `toml:"smtp_url"`
	MailFrom    string `toml:"mail_from"`
	// IMAPURL is the mailbox email to task reads; empty turns it off.
	IMAPURL string `toml:"imap_url"`
	// InboundAddress is what a person's address looks like, with {token} in it.
	InboundAddress string `toml:"inbound_address"`
	// IMAPPoll is how often the mailbox is checked, in seconds.
	IMAPPoll string `toml:"imap_poll"`
	// IMAPAfter says what becomes of mail once dealt with: keep or delete.
	IMAPAfter string `toml:"imap_after"`
	// IMAPAuth is how Mila signs in to the mailbox: password, or microsoft
	// for Outlook.com and Microsoft 365, which take no password over IMAP.
	IMAPAuth string `toml:"imap_auth"`
	// MicrosoftClientID and MicrosoftTenant name the app registered in
	// Microsoft Entra that Mila signs in to a Microsoft mailbox through.
	MicrosoftClientID string `toml:"microsoft_client_id"`
	MicrosoftTenant   string `toml:"microsoft_tenant"`
	// MicrosoftAuthority is where Microsoft's sign-in answers; for tests.
	MicrosoftAuthority string `toml:"microsoft_authority"`
	// Local is the desktop app's mode, on or off: one person on one computer, no
	// sign-in, nobody else and nothing leaving it.
	Local string `toml:"local"`
	// LocalKey signs the app's window in, once, as it starts. An environment
	// variable, as a flag would show in the list of processes.
	LocalKey string `toml:"local_key"`
	// LocalWatchKey lets the desktop app hear of new notifications while the
	// place's window is elsewhere; unlike LocalKey it lasts as long as the server.
	LocalWatchKey string `toml:"local_watch_key"`
	// ExitWithStdin stops the server when its input closes, on or off, so that it
	// can't outlive the desktop app that started it however that app ended.
	ExitWithStdin string `toml:"exit_with_stdin"`
	// TrustedProxies is a comma-separated list of addresses and CIDRs
	// whose X-Forwarded-For header is believed, such as Caddy's network.
	// An address alone is that one machine, as the log's warning names it.
	TrustedProxies string `toml:"trusted_proxies"`
	// SignInRate is how many sign-in attempts one address may make a
	// minute, after a burst of twice that.
	SignInRate string `toml:"sign_in_rate"`
	// InviteRate is how many invitations one person may send an hour,
	// after a burst of ten times that (at least 20).
	InviteRate string `toml:"invite_rate"`
	// WebhookAllowPrivate lets webhooks reach inside this server's network: on or off.
	WebhookAllowPrivate string `toml:"webhook_allow_private"`
	// OIDCAllowPrivate lets the organization sign-in reach a provider inside
	// this server's network, such as a self-hosted Keycloak: on or off.
	OIDCAllowPrivate string `toml:"oidc_allow_private"`
	// ForgetSealed lets Mila start when secret.key doesn't open what it
	// sealed in the database, giving those up: on or off.
	ForgetSealed string `toml:"forget_sealed"`
	// ImageLinkAllow lists addresses inside this server's network (IP and
	// port, separated by commas) that images put in by their link may be
	// fetched from all the same; any other inside address is refused.
	ImageLinkAllow string `toml:"image_link_allow"`
	// OAuth lets apps that sign in by OAuth, such as hosted assistants,
	// connect to the MCP endpoint once a person says yes: on or off.
	OAuth string `toml:"oauth"`
	// ImportMaxMB is the largest workspace export, in megabytes, that an
	// import accepts.
	ImportMaxMB string `toml:"import_max_mb"`
	// Backup turns the nightly backup on or off.
	Backup string `toml:"backup"`
	// BackupDir holds the backups; empty means <data_dir>/backups.
	BackupDir string `toml:"backup_dir"`
	// BackupHour is the hour, UTC, from which the nightly backup is due.
	BackupHour string `toml:"backup_hour"`
	// TLSDomain is the domain Mila gets its own HTTPS certificate for, from
	// Let's Encrypt; empty leaves HTTPS to a proxy in front of it.
	TLSDomain string `toml:"tls_domain"`
	// TLSEmail is told of the certificate's problems by Let's Encrypt; optional.
	TLSEmail string `toml:"tls_email"`
	// TLSCA is the ACME directory certificates come from; empty is Let's Encrypt's.
	TLSCA string `toml:"tls_ca"`
	// TLSListen is where HTTPS is served, and TLSHTTPListen where plain HTTP
	// answers the certificate's checks and sends everyone else to HTTPS.
	TLSListen     string `toml:"tls_listen"`
	TLSHTTPListen string `toml:"tls_http_listen"`
	// UpdateCheck asks GitHub once a day for the latest release, so Settings,
	// Admin can say when a newer Mila is out: on or off.
	UpdateCheck string `toml:"update_check"`
	// Editor is the in-browser editor for Word and Excel files: none,
	// wordcraft or collabora. Empty works it out from the editors' own
	// settings (EditorChoice).
	Editor string `toml:"editor"`
	// OfficeOrigin is the second address, on a host name of its own, that
	// serves the Word and Excel editors (mila office install), with editor
	// wordcraft.
	OfficeOrigin string `toml:"office_origin"`
	// OfficeListen is a second address Mila listens on that serves only the
	// editors, for an office_origin on a port of its own; empty serves them
	// on listen, to requests for office_origin's host.
	OfficeListen string `toml:"office_listen"`
	// CollaboraURL is the Collabora Online server Word and Excel files are
	// edited in, as browsers and Mila both reach it, with editor collabora.
	CollaboraURL string `toml:"collabora_url"`
}

// setting ties one field to its flag, environment variable and help text.
type setting struct {
	flag, env, help string
	field           func(*Config) *string
}

var settings = []setting{
	{"listen", "MILA_LISTEN", "address to listen on", func(c *Config) *string { return &c.Listen }},
	{"base-url", "MILA_BASE_URL", "public URL of this instance; a domain or subdomain, never a sub-path", func(c *Config) *string { return &c.BaseURL }},
	{"data-dir", "MILA_DATA_DIR", "directory for the SQLite database, attachments, exports and backups", func(c *Config) *string { return &c.DataDir }},
	{"database-url", "MILA_DATABASE_URL", "sqlite://<path> or postgres://...; defaults to SQLite in the data directory", func(c *Config) *string { return &c.DatabaseURL }},
	{"log-format", "MILA_LOG_FORMAT", "json or text", func(c *Config) *string { return &c.LogFormat }},
	{"log-level", "MILA_LOG_LEVEL", "debug, info, warn or error", func(c *Config) *string { return &c.LogLevel }},
	{"smtp-url", "MILA_SMTP_URL", "smtp://user:pass@host:587, smtps://...:465 or file:///dir; empty writes email to the log", func(c *Config) *string { return &c.SMTPURL }},
	{"mail-from", "MILA_MAIL_FROM", "sender address for email; defaults to mila@ the base URL's host", func(c *Config) *string { return &c.MailFrom }},
	{"imap-url", "MILA_IMAP_URL", "the mailbox email to task reads: imaps://user:pass@host:993/INBOX, imap://... for STARTTLS, or file:///dir; empty turns it off", func(c *Config) *string { return &c.IMAPURL }},
	{"inbound-address", "MILA_INBOUND_ADDRESS", "what a person's address looks like, such as mila+{token}@example.com or {token}@in.example.com", func(c *Config) *string { return &c.InboundAddress }},
	{"imap-poll", "MILA_IMAP_POLL", "how often to check the mailbox, in seconds", func(c *Config) *string { return &c.IMAPPoll }},
	{"imap-after", "MILA_IMAP_AFTER", "what becomes of mail once dealt with: keep or delete", func(c *Config) *string { return &c.IMAPAfter }},
	{"imap-auth", "MILA_IMAP_AUTH", "how Mila signs in to the mailbox: password, or microsoft for Outlook.com and Microsoft 365 (connected from Settings, Admin)", func(c *Config) *string { return &c.IMAPAuth }},
	{"microsoft-client-id", "MILA_MICROSOFT_CLIENT_ID", "the Application (client) ID of the app registered in Microsoft Entra, with imap_auth microsoft", func(c *Config) *string { return &c.MicrosoftClientID }},
	{"microsoft-tenant", "MILA_MICROSOFT_TENANT", "the Directory (tenant) ID of a Microsoft 365 organization, or consumers for Outlook.com, or common for both", func(c *Config) *string { return &c.MicrosoftTenant }},
	{"microsoft-authority", "MILA_MICROSOFT_AUTHORITY", "where Microsoft's sign-in answers; only for tests", func(c *Config) *string { return &c.MicrosoftAuthority }},
	{"local", "MILA_LOCAL", "the desktop app's mode, for one person on this computer: on or off", func(c *Config) *string { return &c.Local }},
	{"local-key", "MILA_LOCAL_KEY", "signs the desktop app's window in, once; set by the app, in the environment", func(c *Config) *string { return &c.LocalKey }},
	{"local-watch-key", "MILA_LOCAL_WATCH_KEY", "lets the desktop app hear of notifications while its window is elsewhere; set by the app, in the environment", func(c *Config) *string { return &c.LocalWatchKey }},
	{"exit-with-stdin", "MILA_EXIT_WITH_STDIN", "stop when standard input closes: on or off", func(c *Config) *string { return &c.ExitWithStdin }},
	{"sign-in-rate", "MILA_SIGN_IN_RATE", "sign-in attempts allowed per minute from one address", func(c *Config) *string { return &c.SignInRate }},
	{"invite-rate", "MILA_INVITE_RATE", "invitations one person may send an hour, after a burst of ten times as many (at least 20)", func(c *Config) *string { return &c.InviteRate }},
	{"import-max-mb", "MILA_IMPORT_MAX_MB", "largest JSON export, in megabytes, that an import accepts", func(c *Config) *string { return &c.ImportMaxMB }},
	{"backup", "MILA_BACKUP", "nightly backup of the database: on or off", func(c *Config) *string { return &c.Backup }},
	{"backup-dir", "MILA_BACKUP_DIR", "directory for backups; defaults to backups in the data directory", func(c *Config) *string { return &c.BackupDir }},
	{"backup-hour", "MILA_BACKUP_HOUR", "hour of the day, UTC, from 0 to 23, at which the nightly backup is made", func(c *Config) *string { return &c.BackupHour }},
	{"webhook-allow-private", "MILA_WEBHOOK_ALLOW_PRIVATE", "let webhooks reach addresses inside this server's network, and plain http: on or off", func(c *Config) *string { return &c.WebhookAllowPrivate }},
	{"oidc-allow-private", "MILA_OIDC_ALLOW_PRIVATE", "let the organization sign-in reach a provider inside this server's network, such as a self-hosted Keycloak or Authentik: on or off", func(c *Config) *string { return &c.OIDCAllowPrivate }},
	{"forget-sealed", "MILA_FORGET_SEALED", "start even though secret.key doesn't open what Mila sealed in the database, giving those secrets up; for one start, after losing the key: on or off", func(c *Config) *string { return &c.ForgetSealed }},
	{"image-link-allow", "MILA_IMAGE_LINK_ALLOW", "addresses inside this server's network, as IP:port separated by commas, that images put in by their link may still be fetched from", func(c *Config) *string { return &c.ImageLinkAllow }},
	{"oauth", "MILA_OAUTH", "let apps connect to the MCP endpoint by OAuth, once a person says yes: on or off", func(c *Config) *string { return &c.OAuth }},
	{"tls-domain", "MILA_TLS_DOMAIN", "a domain to get Mila's own HTTPS certificate for, from Let's Encrypt; empty leaves HTTPS to a proxy", func(c *Config) *string { return &c.TLSDomain }},
	{"tls-email", "MILA_TLS_EMAIL", "an address Let's Encrypt writes to about the certificate; optional", func(c *Config) *string { return &c.TLSEmail }},
	{"tls-ca", "MILA_TLS_CA", "the ACME directory certificates come from; empty is Let's Encrypt's", func(c *Config) *string { return &c.TLSCA }},
	{"tls-listen", "MILA_TLS_LISTEN", "where HTTPS is served, with tls_domain set", func(c *Config) *string { return &c.TLSListen }},
	{"tls-http-listen", "MILA_TLS_HTTP_LISTEN", "where plain HTTP answers the certificate's checks and sends people to HTTPS, with tls_domain set", func(c *Config) *string { return &c.TLSHTTPListen }},
	{"update-check", "MILA_UPDATE_CHECK", "ask GitHub once a day whether a newer Mila is out, sending nothing else: on or off", func(c *Config) *string { return &c.UpdateCheck }},
	{"editor", "MILA_EDITOR", "the in-browser editor for Word and Excel files: none, wordcraft (with office_origin) or collabora (with collabora_url); empty picks whichever of those two is set", func(c *Config) *string { return &c.Editor }},
	{"office-origin", "MILA_OFFICE_ORIGIN", "with editor wordcraft, a second address, on a host name or port of its own, that serves the Word and Excel editors installed by mila office install, such as https://office.mila.example.com", func(c *Config) *string { return &c.OfficeOrigin }},
	{"office-listen", "MILA_OFFICE_LISTEN", "a second address to listen on that serves only the Word and Excel editors, for an office_origin on a port of its own, such as :8081; empty serves them on listen", func(c *Config) *string { return &c.OfficeListen }},
	{"collabora-url", "MILA_COLLABORA_URL", "with editor collabora, the Collabora Online server to edit Word and Excel files in, such as https://office.example.com, as both browsers and Mila reach it", func(c *Config) *string { return &c.CollaboraURL }},
	{"trusted-proxies", "MILA_TRUSTED_PROXIES", "comma-separated addresses or CIDRs of reverse proxies whose X-Forwarded-For is trusted", func(c *Config) *string { return &c.TrustedProxies }},
}

// Defaults returns the settings used when nothing else sets them.
func Defaults() Config {
	return Config{
		Listen:              "127.0.0.1:8080",
		BaseURL:             "http://localhost:8080",
		DataDir:             "data",
		LogFormat:           "json",
		LogLevel:            "info",
		SignInRate:          "10",
		InviteRate:          "2",
		WebhookAllowPrivate: "off",
		OIDCAllowPrivate:    "off",
		ForgetSealed:        "off",
		OAuth:               "off",
		ImportMaxMB:         "256",
		IMAPPoll:            "60",
		Local:               "off",
		ExitWithStdin:       "off",
		IMAPAfter:           "keep",
		IMAPAuth:            "password",
		MicrosoftTenant:     "common",
		MicrosoftAuthority:  "https://login.microsoftonline.com",
		Backup:              "on",
		BackupHour:          "3",
		TLSListen:           ":443",
		TLSHTTPListen:       ":80",
		UpdateCheck:         "on",
	}
}

// Load parses args (without the program and subcommand names) and applies
// the environment and the config file named by --config or MILA_CONFIG.
func Load(name string, args []string, getenv func(string) string) (Config, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	configFile := fs.String("config", "", "path to a TOML config file (env MILA_CONFIG)")
	flagValues := make(map[string]*string, len(settings))
	for _, s := range settings {
		flagValues[s.flag] = fs.String(s.flag, "", fmt.Sprintf("%s (env %s)", s.help, s.env))
	}
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	if fs.NArg() > 0 {
		return Config{}, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}

	cfg := Defaults()

	path := *configFile
	if path == "" {
		path = getenv("MILA_CONFIG")
	}
	baseSet := false
	if path != "" {
		md, err := toml.DecodeFile(path, &cfg)
		baseSet = md.IsDefined("base_url")
		if err != nil {
			return Config{}, fmt.Errorf("config file %s: %w", path, err)
		}
		if undecoded := md.Undecoded(); len(undecoded) > 0 {
			return Config{}, fmt.Errorf("config file %s: unknown setting %q", path, undecoded[0].String())
		}
	}

	for _, s := range settings {
		if v := getenv(s.env); v != "" {
			*s.field(&cfg) = v
		}
	}

	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	baseSet = baseSet || given["base-url"] || getenv("MILA_BASE_URL") != ""
	for _, s := range settings {
		if given[s.flag] {
			*s.field(&cfg) = *flagValues[s.flag]
		}
	}

	// With Mila's own HTTPS, the address people use is the domain's.
	if cfg.TLSDomain != "" && !baseSet {
		cfg.BaseURL = "https://" + cfg.TLSDomain
	}
	if cfg.DatabaseURL == "" {
		cfg.DatabaseURL = "sqlite://" + filepath.Join(cfg.DataDir, "mila.db")
	}
	if cfg.BackupDir == "" {
		cfg.BackupDir = filepath.Join(cfg.DataDir, "backups")
	}
	if cfg.MailFrom == "" {
		if u, err := url.Parse(cfg.BaseURL); err == nil && u.Hostname() != "" {
			cfg.MailFrom = "Mila <mila@" + u.Hostname() + ">"
		}
	}
	return cfg, cfg.Validate()
}

// LoadFromOS is Load with the real environment.
func LoadFromOS(name string, args []string) (Config, error) {
	return Load(name, args, os.Getenv)
}

// validateLocal holds the desktop app's mode to what makes it safe: reachable from
// this computer alone, over the database that needs nothing else running.
func (c Config) validateLocal() error {
	switch c.ExitWithStdin {
	case "on", "off":
	default:
		return fmt.Errorf("exit_with_stdin: %q is not on or off", c.ExitWithStdin)
	}
	switch c.Local {
	case "off":
		return nil
	case "on":
	default:
		return fmt.Errorf("local: %q is not on or off", c.Local)
	}
	host, _, err := net.SplitHostPort(c.Listen)
	if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("local: listen must be on this computer alone, such as 127.0.0.1:8790, not %q", c.Listen)
	}
	base, err := url.Parse(c.BaseURL)
	if err != nil {
		return fmt.Errorf("base_url: %w", err)
	}
	if ip := net.ParseIP(base.Hostname()); ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("local: base_url must be on this computer alone, such as http://127.0.0.1:8790, not %q", c.BaseURL)
	}
	if len(c.LocalKey) < 32 {
		return errors.New("local: local_key must be at least 32 characters")
	}
	if c.LocalWatchKey != "" && len(c.LocalWatchKey) < 32 {
		return errors.New("local: local_watch_key must be at least 32 characters")
	}
	if !strings.HasPrefix(c.DatabaseURL, "sqlite://") {
		return errors.New("local: uses SQLite")
	}
	if c.SMTPURL != "" || c.IMAPURL != "" {
		return errors.New("local: nothing leaves this computer, so smtp_url and imap_url must be empty")
	}
	if c.TLSDomain != "" {
		return errors.New("local: nothing leaves this computer, so tls_domain must be empty")
	}
	if c.OAuth == "on" {
		return errors.New("local: no app connects to Mila on this computer, so oauth must be off")
	}
	if c.WebhookAllowPrivate == "on" {
		return errors.New("local: there are no webhooks on this computer, so webhook_allow_private must be off")
	}
	if c.OIDCAllowPrivate == "on" {
		return errors.New("local: nobody signs in with an organization on this computer, so oidc_allow_private must be off")
	}
	if c.OfficeOrigin != "" || c.OfficeListen != "" {
		return errors.New("local: the Word and Excel editors are not offered on this computer, so office_origin and office_listen must be empty")
	}
	return nil
}

// The in-browser editors for Word and Excel files, one per server
// (editor): WordCraft and GridCraft, served by Mila on an origin of their
// own (office_origin), or a Collabora Online server (collabora_url).
const (
	EditorNone      = "none"
	EditorWordCraft = "wordcraft"
	EditorCollabora = "collabora"
)

// EditorChoice is the editor this server offers: editor when set, else the
// one whose setting is there (office_origin for wordcraft, collabora_url
// for collabora), else none. Never one in the desktop app's mode.
func (c Config) EditorChoice() string {
	if c.Local == "on" {
		return EditorNone
	}
	switch c.Editor {
	case EditorNone, EditorWordCraft, EditorCollabora:
		return c.Editor
	case "":
		switch {
		case c.OfficeOrigin != "" && c.CollaboraURL == "":
			return EditorWordCraft
		case c.CollaboraURL != "" && c.OfficeOrigin == "":
			return EditorCollabora
		}
	}
	return EditorNone
}

// EditorSource is the setting that chose the editor, by its environment
// variable: MILA_EDITOR, MILA_OFFICE_ORIGIN or MILA_COLLABORA_URL; "" when
// it is none by default.
func (c Config) EditorSource() string {
	switch {
	case c.Local == "on":
		return ""
	case c.Editor != "":
		return "MILA_EDITOR"
	case c.EditorChoice() == EditorWordCraft:
		return "MILA_OFFICE_ORIGIN"
	case c.EditorChoice() == EditorCollabora:
		return "MILA_COLLABORA_URL"
	}
	return ""
}

// IgnoredEditorSettings are the other editors' settings left set while
// editor names one, by their environment variables: Mila doesn't use them.
func (c Config) IgnoredEditorSettings() []string {
	if c.Editor == "" {
		return nil
	}
	var out []string
	if c.Editor != EditorWordCraft {
		if c.OfficeOrigin != "" {
			out = append(out, "MILA_OFFICE_ORIGIN")
		}
		if c.OfficeListen != "" {
			out = append(out, "MILA_OFFICE_LISTEN")
		}
	}
	if c.Editor != EditorCollabora && c.CollaboraURL != "" {
		out = append(out, "MILA_COLLABORA_URL")
	}
	return out
}

// validateEditor holds editor to the three choices, each with the setting
// it needs, and refuses both editors' settings with nothing to choose
// between them.
func (c Config) validateEditor() error {
	switch c.Editor {
	case "":
		if c.OfficeOrigin != "" && c.CollaboraURL != "" {
			return errors.New("editor: office_origin (MILA_OFFICE_ORIGIN) and collabora_url (MILA_COLLABORA_URL) are both set, and Mila offers one editor at a time; set editor (MILA_EDITOR) to wordcraft or collabora, or remove the other one's setting")
		}
	case EditorNone:
	case EditorWordCraft:
		if c.OfficeOrigin == "" {
			return errors.New("editor: wordcraft needs office_origin (MILA_OFFICE_ORIGIN), the editors' own address, such as https://office.mila.example.com")
		}
	case EditorCollabora:
		if c.CollaboraURL == "" {
			return errors.New("editor: collabora needs collabora_url (MILA_COLLABORA_URL), the Collabora Online server's address, such as https://collabora.example.com")
		}
	default:
		return fmt.Errorf("editor: %q is not none, wordcraft or collabora", c.Editor)
	}
	if c.Local == "on" && c.Editor != "" && c.Editor != EditorNone {
		return errors.New("local: the Word and Excel editors are not offered on this computer, so editor must be none")
	}
	return nil
}

// validateOffice holds the editors' address apart from Mila's, another
// origin, so that nothing the editors run can reach Mila's pages or storage:
// a host name of its own, or a port of its own on Mila's (the browser then
// sends Mila's cookies there too, which the editors' side never reads); and
// the same scheme, so the page can frame it. Left alone while editor names
// another.
func (c Config) validateOffice() error {
	if c.Editor != "" && c.Editor != EditorWordCraft {
		return nil
	}
	if c.OfficeOrigin == "" {
		if c.OfficeListen != "" {
			return errors.New("office_listen: needs office_origin")
		}
		return nil
	}
	u, err := url.Parse(c.OfficeOrigin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("office_origin: %q is not an address of its own, such as https://office.mila.example.com, with no path", c.OfficeOrigin)
	}
	base, _ := url.Parse(c.BaseURL) // checked by Validate
	if u.Scheme != base.Scheme {
		return fmt.Errorf("office_origin: must be %s:// like base_url, not %q", base.Scheme, c.OfficeOrigin)
	}
	if originOf(u) == originOf(base) {
		return fmt.Errorf("office_origin: must differ from base_url: another host name, such as office.%s, or another port", base.Hostname())
	}
	if c.TLSDomain != "" && (!domainName.MatchString(u.Hostname()) || (u.Port() != "" && u.Port() != "443")) {
		return fmt.Errorf("office_origin: with tls_domain set, Mila gets its certificate too, so it must be https:// and a domain name in lower case with no port, not %q", c.OfficeOrigin)
	}
	if c.OfficeListen != "" {
		if c.TLSDomain != "" {
			return errors.New("office_listen: with tls_domain set, the editors are served on tls_listen, under office_origin's name")
		}
		if _, port, err := net.SplitHostPort(c.OfficeListen); err != nil || port == "" {
			return fmt.Errorf("office_listen: %q is not an address to listen on, such as :8081", c.OfficeListen)
		}
		if c.OfficeListen == c.Listen {
			return errors.New("office_listen: must not be the same as listen")
		}
	}
	return nil
}

// originOf is a URL's scheme and host as browsers compare them: lower case,
// without the scheme's default port.
func originOf(u *url.URL) string {
	host := strings.ToLower(u.Host)
	if (u.Scheme == "https" && u.Port() == "443") || (u.Scheme == "http" && u.Port() == "80") {
		host = strings.ToLower(u.Hostname())
	}
	return u.Scheme + "://" + host
}

// domainName is a name a certificate can be had for: labels of letters,
// digits and hyphens, ending in a top-level name of letters.
// microsoftName is a client or tenant ID as Entra shows it (a GUID), or one of
// the names a tenant may go by instead.
var microsoftName = regexp.MustCompile(`^([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}|common|consumers|organizations|[a-z0-9-]+(\.[a-z0-9-]+)+)$`)

var domainName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

// validateTLS holds Mila's own HTTPS to what can work: a domain that can
// have a certificate, the public address on it, and places to listen.
func (c Config) validateTLS() error {
	if c.TLSDomain == "" {
		return nil
	}
	u, _ := url.Parse(c.BaseURL) // checked by Validate
	if u.Scheme != "https" || u.Hostname() != c.TLSDomain || (u.Port() != "" && u.Port() != "443") {
		return fmt.Errorf("base_url: with tls_domain set it must be https://%s, or left out to be that, not %q", c.TLSDomain, c.BaseURL)
	}
	if c.TLSEmail != "" {
		local, domain, ok := strings.Cut(c.TLSEmail, "@")
		if !ok || local == "" || !strings.Contains(domain, ".") || strings.ContainsAny(c.TLSEmail, " \t<>,") {
			return fmt.Errorf("tls_email: %q is not an email address", c.TLSEmail)
		}
	}
	if c.TLSCA != "" {
		if ca, err := url.Parse(c.TLSCA); err != nil || ca.Scheme != "https" || ca.Host == "" {
			return fmt.Errorf("tls_ca: %q is not an https URL of an ACME directory", c.TLSCA)
		}
	}
	for name, addr := range map[string]string{"tls_listen": c.TLSListen, "tls_http_listen": c.TLSHTTPListen} {
		if _, port, err := net.SplitHostPort(addr); err != nil || port == "" {
			return fmt.Errorf("%s: %q is not an address to listen on, such as :443", name, addr)
		}
	}
	if c.TLSListen == c.TLSHTTPListen {
		return errors.New("tls_listen and tls_http_listen: must not be the same")
	}
	return nil
}

// validateIMAP holds the settings of email to task together: the mailbox and
// what its addresses look like only make sense as a pair.
func (c Config) validateIMAP() error {
	if n, err := strconv.Atoi(c.IMAPPoll); err != nil || n < 1 || n > 86400 {
		return fmt.Errorf("imap_poll: %q is not a whole number of seconds from 1 to 86400", c.IMAPPoll)
	}
	if c.IMAPAfter != "keep" && c.IMAPAfter != "delete" {
		return fmt.Errorf("imap_after: %q is not keep or delete", c.IMAPAfter)
	}
	if c.IMAPAuth != "password" && c.IMAPAuth != "microsoft" {
		return fmt.Errorf("imap_auth: %q is not password or microsoft", c.IMAPAuth)
	}
	if c.IMAPAuth == "microsoft" {
		if c.MicrosoftClientID == "" {
			return errors.New("microsoft_client_id: imap_auth microsoft needs the Application (client) ID of the app registered in Microsoft Entra")
		}
		if !microsoftName.MatchString(c.MicrosoftClientID) || !microsoftName.MatchString(c.MicrosoftTenant) {
			return errors.New("microsoft_client_id and microsoft_tenant: copy them from the app's Overview in Microsoft Entra")
		}
		if u, err := url.Parse(c.MicrosoftAuthority); err != nil || u.Host == "" || (u.Scheme != "https" && u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost") {
			return errors.New("microsoft_authority: must be an https:// address")
		}
	}
	if c.IMAPURL == "" && c.InboundAddress == "" {
		return nil
	}
	if c.IMAPURL == "" || c.InboundAddress == "" {
		return errors.New("imap_url and inbound_address: set both, or neither")
	}
	u, err := url.Parse(c.IMAPURL)
	if err != nil {
		// The parser's message would repeat the password.
		return errors.New("imap_url: is not a URL; a password with special characters must be percent-encoded")
	}
	switch u.Scheme {
	case "imaps", "imap":
		if u.Host == "" || u.User == nil {
			return errors.New("imap_url: needs a user and a host, as in imaps://user:pass@host:993/INBOX")
		}
		if _, has := u.User.Password(); has && c.IMAPAuth == "microsoft" {
			return errors.New("imap_url: with imap_auth microsoft, give the mailbox's address and no password, as in imaps://tasks%40example.com@outlook.office365.com:993/INBOX")
		}
		if u.Query().Get("tls") == "none" {
			if ip := net.ParseIP(u.Hostname()); u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
				return errors.New("imap_url: tls=none is only for a mailbox on this machine")
			}
		}
	case "file":
	default:
		return errors.New("imap_url: must start with imaps://, imap:// or file://")
	}
	local, domain, ok := strings.Cut(c.InboundAddress, "@")
	if !ok || domain == "" || strings.Contains(domain, "@") || strings.Count(local, "{token}") != 1 || strings.Contains(domain, "{token}") {
		return fmt.Errorf("inbound_address: %q must look like mila+{token}@example.com or {token}@in.example.com", c.InboundAddress)
	}
	return nil
}

// Validate reports the first setting that cannot work.
func (c Config) Validate() error {
	if c.Listen == "" {
		return errors.New("listen: must not be empty")
	}
	// Before the base URL, which is made from it.
	if c.TLSDomain != "" && (!domainName.MatchString(c.TLSDomain) || len(c.TLSDomain) > 253) {
		return fmt.Errorf("tls_domain: %q is not a domain name in lower case, such as mila.example.com, with no https:// or port", c.TLSDomain)
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("base_url: %q is not an absolute http or https URL", c.BaseURL)
	}
	if u.Path != "" && u.Path != "/" {
		return fmt.Errorf("base_url: %q has a path; Mila needs its own domain or subdomain", c.BaseURL)
	}
	if c.DataDir == "" {
		return errors.New("data_dir: must not be empty")
	}
	if !strings.HasPrefix(c.DatabaseURL, "sqlite://") &&
		!strings.HasPrefix(c.DatabaseURL, "postgres://") &&
		!strings.HasPrefix(c.DatabaseURL, "postgresql://") {
		return fmt.Errorf("database_url: must start with sqlite://, postgres:// or postgresql://")
	}
	if n, err := strconv.Atoi(c.SignInRate); err != nil || n < 1 {
		return fmt.Errorf("sign_in_rate: %q is not a positive whole number", c.SignInRate)
	}
	if n, err := strconv.Atoi(c.InviteRate); err != nil || n < 1 {
		return fmt.Errorf("invite_rate: %q is not a positive whole number", c.InviteRate)
	}
	if n, err := strconv.Atoi(c.ImportMaxMB); err != nil || n < 1 || n > 1<<20 {
		return fmt.Errorf("import_max_mb: %q is not a whole number of megabytes from 1 to 1048576", c.ImportMaxMB)
	}
	if err := c.validateIMAP(); err != nil {
		return err
	}
	if err := c.validateLocal(); err != nil {
		return err
	}
	if err := c.validateTLS(); err != nil {
		return err
	}
	if err := c.validateEditor(); err != nil {
		return err
	}
	if err := c.validateOffice(); err != nil {
		return err
	}
	switch c.WebhookAllowPrivate {
	case "on", "off":
	default:
		return fmt.Errorf("webhook_allow_private: %q is not on or off", c.WebhookAllowPrivate)
	}
	switch c.OIDCAllowPrivate {
	case "on", "off":
	default:
		return fmt.Errorf("oidc_allow_private: %q is not on or off", c.OIDCAllowPrivate)
	}
	switch c.ForgetSealed {
	case "on", "off":
	default:
		return fmt.Errorf("forget_sealed: %q is not on or off", c.ForgetSealed)
	}
	if _, err := c.ImageLinkAddresses(); err != nil {
		return err
	}
	switch c.OAuth {
	case "on", "off":
	default:
		return fmt.Errorf("oauth: %q is not on or off", c.OAuth)
	}
	switch c.UpdateCheck {
	case "on", "off":
	default:
		return fmt.Errorf("update_check: %q is not on or off", c.UpdateCheck)
	}
	switch c.Backup {
	case "on", "off":
	default:
		return fmt.Errorf("backup: %q is not on or off", c.Backup)
	}
	if n, err := strconv.Atoi(c.BackupHour); err != nil || n < 0 || n > 23 {
		return fmt.Errorf("backup_hour: %q is not an hour from 0 to 23", c.BackupHour)
	}
	if _, err := c.ProxyNets(); err != nil {
		return err
	}
	if err := c.validateCollabora(); err != nil {
		return err
	}
	switch c.LogFormat {
	case "json", "text":
	default:
		return fmt.Errorf("log_format: %q is not json or text", c.LogFormat)
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("log_level: %q is not debug, info, warn or error", c.LogLevel)
	}
	return nil
}

// validateCollabora holds collabora_url to an address of a server alone:
// http or https, a host, and no path, query or user. Left alone while
// editor names another.
func (c Config) validateCollabora() error {
	if c.CollaboraURL == "" || (c.Editor != "" && c.Editor != EditorCollabora) {
		return nil
	}
	u, err := url.Parse(c.CollaboraURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Hostname() == "" {
		return fmt.Errorf("collabora_url: %q is not an absolute http or https URL", c.CollaboraURL)
	}
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return fmt.Errorf("collabora_url: %q must be the server's address alone, such as https://office.example.com, with no path", c.CollaboraURL)
	}
	if c.Local == "on" {
		return errors.New("local: nothing leaves this computer, so collabora_url must be empty")
	}
	return nil
}

// CollaboraOrigin is the scheme and host of CollaboraURL, or "" when this
// server's editor isn't Collabora.
func (c Config) CollaboraOrigin() string {
	if c.CollaboraURL == "" || c.EditorChoice() != EditorCollabora {
		return ""
	}
	u, _ := url.Parse(c.CollaboraURL)
	return u.Scheme + "://" + u.Host
}

// IMAPPollEvery is how often to check the mailbox.
func (c Config) IMAPPollEvery() time.Duration {
	n, _ := strconv.Atoi(c.IMAPPoll)
	return time.Duration(n) * time.Second
}

// ProxyNets parses TrustedProxies.
func (c Config) ProxyNets() ([]*net.IPNet, error) {
	var nets []*net.IPNet
	for _, part := range strings.Split(c.TrustedProxies, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if ip := net.ParseIP(part); ip != nil {
			bits := 128
			if v4 := ip.To4(); v4 != nil {
				ip, bits = v4, 32
			}
			nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
			continue
		}
		_, n, err := net.ParseCIDR(part)
		if err != nil {
			return nil, fmt.Errorf("trusted_proxies: %q is neither an address nor a CIDR", part)
		}
		nets = append(nets, n)
	}
	return nets, nil
}

// SignInPerMinute is SignInRate as a number.
func (c Config) SignInPerMinute() int {
	n, _ := strconv.Atoi(c.SignInRate)
	return n
}

// InvitesPerHour is InviteRate as a number.
func (c Config) InvitesPerHour() int {
	n, _ := strconv.Atoi(c.InviteRate)
	return n
}

// ImportMax is ImportMaxMB in bytes.
func (c Config) ImportMax() int64 {
	n, _ := strconv.Atoi(c.ImportMaxMB)
	return int64(n) << 20
}

// NightlyBackup reports whether the nightly backup is on.
func (c Config) NightlyBackup() bool { return c.Backup == "on" }

// BackupAt is BackupHour as a number.
func (c Config) BackupAt() int {
	n, _ := strconv.Atoi(c.BackupHour)
	return n
}

// Origin is the scheme and host of BaseURL, as browsers send it.
func (c Config) Origin() string {
	u, _ := url.Parse(c.BaseURL)
	return u.Scheme + "://" + u.Host
}

// OfficeOriginURL is the editors' scheme and host, as browsers name it
// (without a default port), or "" when this server's editor isn't
// WordCraft and GridCraft.
func (c Config) OfficeOriginURL() string {
	if c.OfficeOrigin == "" || c.EditorChoice() != EditorWordCraft {
		return ""
	}
	u, err := url.Parse(c.OfficeOrigin)
	if err != nil {
		return ""
	}
	return originOf(u)
}

// OfficeDomain is the editors' host name when Mila gets its own certificate
// for it too, else "".
func (c Config) OfficeDomain() string {
	if c.TLSDomain == "" || c.OfficeOriginURL() == "" {
		return ""
	}
	u, _ := url.Parse(c.OfficeOrigin)
	return u.Hostname()
}

// ChecksForUpdates reports whether Mila asks for the latest release: never in
// the desktop app's mode, where nothing leaves the computer.
func (c Config) ChecksForUpdates() bool { return c.UpdateCheck == "on" && c.Local != "on" }

// OwnHTTPS reports whether Mila gets and serves its own certificate.
func (c Config) OwnHTTPS() bool { return c.TLSDomain != "" }

// HTTPS reports whether the public URL is https.
func (c Config) HTTPS() bool { return strings.HasPrefix(c.BaseURL, "https://") }

// Redacted returns the config with passwords hidden, for printing.
func (c Config) Redacted() Config {
	c.DatabaseURL = redactURL(c.DatabaseURL)
	c.SMTPURL = redactURL(c.SMTPURL)
	c.IMAPURL = redactURL(c.IMAPURL)
	if c.LocalKey != "" {
		c.LocalKey = "redacted"
	}
	if c.LocalWatchKey != "" {
		c.LocalWatchKey = "redacted"
	}
	return c
}

// redactURL hides a URL's user name as well as its password: some mail
// services (Postmark) take the same secret token as both.
func redactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		// Its password can't be told from the rest: a bare % in it is often what is wrong.
		return "not a valid URL"
	}
	if u.User != nil {
		if _, ok := u.User.Password(); ok {
			u.User = url.UserPassword("redacted", "redacted")
		} else {
			u.User = url.User("redacted")
		}
		return u.String()
	}
	return raw
}

// ImageLinkAddresses are the addresses inside this server's network that
// images put in by their link may be fetched from (image_link_allow).
func (c Config) ImageLinkAddresses() ([]netip.AddrPort, error) {
	var out []netip.AddrPort
	for _, part := range strings.Split(c.ImageLinkAllow, ",") {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		ap, err := netip.ParseAddrPort(part)
		if err != nil {
			return nil, fmt.Errorf("image_link_allow: %q is not an IP address and port, such as 192.168.1.10:443", part)
		}
		out = append(out, ap)
	}
	return out, nil
}
