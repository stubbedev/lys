// Package endpoint reads the address of a server the shell sends
// something private to: an address book's password, text to translate.
package endpoint

import (
	"fmt"
	"net"
	"net/url"
)

// Parse reads raw as a server's address the shell may send private
// data to: https, or http only to this machine, where nothing crosses
// the network in the clear.
func Parse(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%q: %w", raw, err)
	}
	switch {
	case u.Scheme == "https" && u.Host != "":
		return u, nil
	case u.Scheme == "http" && loopback(u.Hostname()):
		return u, nil
	}
	return nil, fmt.Errorf("%q: want an https:// URL (http:// only for this machine)", raw)
}

// loopback reports a host name that is this machine.
func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
