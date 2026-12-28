// Package endpoint reads the address of a server that is sent something
// private: a password, a calendar, text to translate.
package endpoint

import (
	"fmt"
	"net"
	"net/url"
)

// Parse reads raw as a server's address that private data may be
// sent to: https, or http only to this machine, where nothing crosses
// the network in the clear.
func Parse(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%q: %w", raw, err)
	}
	if err := Check(u); err != nil {
		return nil, err
	}
	return u, nil
}

// Check refuses an address that private data would cross the network in
// the clear to reach, as Parse does.
func Check(u *url.URL) error {
	if u.Scheme == "https" && u.Host != "" || u.Scheme == "http" && loopback(u.Hostname()) {
		return nil
	}
	return fmt.Errorf("%q: want an https:// URL (http:// only for this machine)", u.Redacted())
}

// loopback reports a host name that is this machine.
func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
