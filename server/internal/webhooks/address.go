package webhooks

import (
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/publicnet"
)

// Anyone who can add a webhook can make this server send a request, so unless
// the operator says otherwise it may only reach the public internet: a webhook
// must not be a way to probe what sits beside Mila on its network.

// errRefusedAddress is a delivery refused for an address inside the network.
var errRefusedAddress = publicnet.ErrRefused

// isPublic reports whether an address is one out on the internet.
func isPublic(ip netip.Addr) bool { return publicnet.IsPublic(ip) }

// checkURL reads a webhook's address, as it will be used.
func checkURL(raw string, allowPrivate bool) (string, error) {
	raw = strings.TrimSpace(raw)
	bad := func(msg string) (string, error) { return "", apperr.New(apperr.Invalid, "%s", msg) }
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || len(raw) > maxURL {
		return bad("That is not a web address.")
	}
	if u.User != nil {
		return bad("Leave the name and password out of the address.")
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !allowPrivate {
			return bad("The address must start with https://.")
		}
	default:
		return bad("The address must start with https://.")
	}
	if allowPrivate {
		return u.String(), nil
	}
	host := strings.ToLower(u.Hostname())
	inside := "The address must not point inside this server's network. The server's MILA_WEBHOOK_ALLOW_PRIVATE setting allows it."
	if publicnet.InsideName(host) {
		return bad(inside)
	}
	if ip, err := netip.ParseAddr(host); err == nil && !isPublic(ip) {
		return bad(inside)
	}
	return u.String(), nil
}

// newClient makes the client deliveries go through. The address is checked as
// the connection opens, after the name has been looked up, so a name that
// answers with an inside address is refused too; and redirects are not followed,
// so a public address cannot send a delivery somewhere that was never checked.
func newClient(allowPrivate bool) *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	if !allowPrivate {
		dialer.Control = publicnet.Control
	}
	return &http.Client{
		Transport: &http.Transport{
			DialContext:           dialer.DialContext,
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: sendTimeout,
			MaxIdleConns:          8,
			IdleConnTimeout:       30 * time.Second,
			DisableCompression:    true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
