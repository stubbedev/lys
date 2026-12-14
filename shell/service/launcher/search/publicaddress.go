package search

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

// PublicAddressURL answers a GET with the address the request came
// from, as plain text.
const PublicAddressURL = "https://api.ipify.org"

// The bounds of a public address lookup: how long it may take, and how
// much of the answer is read.
const (
	publicAddressTimeout = 5 * time.Second
	publicAddressMaxBody = 64
)

// PublicAddressLookup asks a web service which address this machine
// reaches the internet from, one request each time it is asked and
// never otherwise.
type PublicAddressLookup struct {
	client *http.Client
	url    string
}

// NewPublicAddressLookup asks url through client.
func NewPublicAddressLookup(client *http.Client, url string) *PublicAddressLookup {
	return &PublicAddressLookup{client: client, url: url}
}

// Public implements PublicAddresses: the answer, once it parses as an
// IP address.
func (l *PublicAddressLookup) Public(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, publicAddressTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.url, nil)
	if err != nil {
		return "", fmt.Errorf("public address from %s: %w", l.url, err)
	}
	resp, err := l.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("public address from %s: %w", l.url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("public address from %s: %s", l.url, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, publicAddressMaxBody))
	if err != nil {
		return "", fmt.Errorf("public address from %s: %w", l.url, err)
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(string(body)))
	if err != nil {
		return "", fmt.Errorf("public address from %s: the answer is no address: %w", l.url, err)
	}
	return addr.String(), nil
}
