// Package discovertest is a DNS and a web in memory.
package discovertest

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"

	"github.com/stubbedev/lys/accounts/discover"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/authchallenge"
)

// Answer is what one address of the web answers, 404 for none.
type Answer struct {
	Status   int
	Body     string
	Location string
}

// World is what is out there. The names of SRV are as in the DNS, such as
// _imaps._tcp.example.org, and those of Web a method and an address. Down is
// a failure of everything.
type World struct {
	MX   map[string][]string
	SRV  map[string]net.SRV
	TXT  map[string][]string
	Web  map[string]Answer
	Down error
}

// Finder looks for servers in w.
func (w World) Finder(table provider.Table) discover.Finder {
	return discover.Finder{Table: table, DNS: w, HTTP: w}
}

func (w World) missing(name string) error {
	if w.Down != nil {
		return w.Down
	}
	return &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
}

func (w World) LookupMX(_ context.Context, name string) ([]*net.MX, error) {
	hosts, ok := w.MX[name]
	if !ok || w.Down != nil {
		return nil, w.missing(name)
	}
	records := make([]*net.MX, len(hosts))
	for i, h := range hosts {
		records[i] = &net.MX{Host: h}
	}
	return records, nil
}

func (w World) LookupSRV(_ context.Context, service, proto, name string) (string, []*net.SRV, error) {
	name = "_" + service + "._" + proto + "." + name
	r, ok := w.SRV[name]
	if !ok || w.Down != nil {
		return "", nil, w.missing(name)
	}
	return name, []*net.SRV{&r}, nil
}

func (w World) LookupTXT(_ context.Context, name string) ([]string, error) {
	texts, ok := w.TXT[name]
	if !ok || w.Down != nil {
		return nil, w.missing(name)
	}
	return texts, nil
}

func (w World) RoundTrip(r *http.Request) (*http.Response, error) {
	if w.Down != nil {
		return nil, w.Down
	}
	a, ok := w.Web[r.Method+" "+r.URL.String()]
	if !ok {
		a.Status = http.StatusNotFound
	}
	h := http.Header{}
	if a.Location != "" {
		h.Set("Location", a.Location)
	}
	if a.Status == http.StatusUnauthorized {
		h.Set(authchallenge.Header, "Basic")
	}
	return &http.Response{StatusCode: a.Status, Header: h, Body: io.NopCloser(strings.NewReader(a.Body)), Request: r}, nil
}
