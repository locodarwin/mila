package linkimage

import "net/netip"

// AsInternet has the fetcher take these addresses for web sites on the
// internet, as a test's servers stand in for them.
func (f *Fetcher) AsInternet(aps ...netip.AddrPort) {
	for _, ap := range aps {
		f.internet[netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port())] = true
	}
}

// SetOwn replaces the server's own addresses.
func (f *Fetcher) SetOwn(addrs ...netip.Addr) { f.own = func() []netip.Addr { return addrs } }

// Allowed is allowed, for the tests.
func (f *Fetcher) Allowed(ip netip.Addr, port uint16, direct bool) bool {
	return f.allowed(ip, port, direct)
}
