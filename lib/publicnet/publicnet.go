// Package publicnet keeps connections off the machine and the network of the
// user: an address that a stranger wrote may name, or resolve to, a service
// that only trusts who can reach it.
package publicnet

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"syscall"
)

// ErrRefused is an address that a policy keeps off.
var ErrRefused = errors.New("the address is not on the public internet")

// Policy reports whether an address may be connected to.
type Policy func(netip.Addr) bool

// special are ranges that IsGlobalUnicast holds for though they are not the
// public internet, or lead to an IPv4 address that need not be.
var special = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("fec0::/10"),
}

// Public reports an address of the public internet.
func Public(a netip.Addr) bool {
	a = a.Unmap().WithZone("")
	return a.IsGlobalUnicast() && !a.IsPrivate() && !slices.ContainsFunc(special, func(p netip.Prefix) bool { return p.Contains(a) })
}

// Control is a net.Dialer's Control that holds each connection to allow. It
// sees the address a name was resolved to, so no name gets around it.
func Control(allow Policy) func(network, address string, _ syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		at, err := netip.ParseAddrPort(address)
		if err != nil {
			return fmt.Errorf("connect to %s: %w", address, err)
		}
		if !allow(at.Addr()) {
			return fmt.Errorf("connect to %s: %w", address, ErrRefused)
		}
		return nil
	}
}
