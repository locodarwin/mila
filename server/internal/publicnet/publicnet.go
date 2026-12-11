// Package publicnet tells the public internet from the inside of a network,
// for the requests Mila sends where someone other than the person running it
// chose the address: webhooks, images fetched by link and the organization
// sign-in's provider. Unless the operator says otherwise, none of them may
// be a way to probe what sits beside Mila on its network.
package publicnet

import (
	"errors"
	"net/netip"
	"strings"
	"syscall"
)

// ErrRefused is a connection refused for an address inside a network.
var ErrRefused = errors.New("refused address")

// notPublic are the ranges no public server has, beyond what netip names.
var notPublic = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT, and Tailscale
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001:db8::/32"),
}

var (
	globalIPv6 = netip.MustParsePrefix("2000::/3")
	teredo     = netip.MustParsePrefix("2001::/32")
	sixToFour  = netip.MustParsePrefix("2002::/16")
)

// IsPublic reports whether an address is one out on the internet.
func IsPublic(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	// IPv6 has one range of global addresses. Anything else, and the two ranges in it
	// that tunnel to an IPv4 address, could lead back inside.
	if ip.Is6() && (!globalIPv6.Contains(ip) || teredo.Contains(ip) || sixToFour.Contains(ip)) {
		return false
	}
	for _, p := range notPublic {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// InsideName reports whether a host's name says it is inside a network
// (localhost, .local, .internal), whatever it would be looked up as.
func InsideName(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	return host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal")
}

// InsideHost reports whether a host, as an address names it, is inside a
// network by its name or as an IP address written out. A name that is
// looked up to an inside address is caught only as the connection opens
// (Control).
func InsideHost(host string) bool {
	host = strings.Trim(strings.ToLower(host), "[]")
	if InsideName(host) {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && !IsPublic(ip)
}

// Control is a net.Dialer's Control that lets a connection open only to a
// public address. It sees the address after the name was looked up, so a
// name that answers with an inside address is refused too.
func Control(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil || !IsPublic(ap.Addr()) {
		return ErrRefused
	}
	return nil
}
