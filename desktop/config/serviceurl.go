package config

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/stubbedev/lys/lib/jsontype"
)

// ServiceURL is where a service is that the user names.
//
// The address of a service: https, or http on this machine. Empty for none.
type ServiceURL struct{ at *url.URL }

// ParseServiceURL reads the address of a service, none for "". Without https
// only one on this machine is taken.
func ParseServiceURL(text string) (ServiceURL, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return ServiceURL{}, nil
	}
	at, err := url.Parse(text)
	switch {
	case err != nil || at.Scheme == "" || at.Hostname() == "":
		return ServiceURL{}, fmt.Errorf("%q is not an absolute URL", text)
	case at.Scheme != "http" && at.Scheme != "https":
		return ServiceURL{}, fmt.Errorf("%q must use http or https", text)
	case at.Scheme == "http" && !isLocalHost(at.Hostname()):
		return ServiceURL{}, fmt.Errorf("%q uses http for a host that is not this machine", text)
	}
	return ServiceURL{at}, nil
}

func isLocalHost(host string) bool {
	switch strings.ToLower(host) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

// URL is the address, nil for none.
func (u ServiceURL) URL() *url.URL {
	if u.at == nil {
		return nil
	}
	at := *u.at
	return &at
}

// UnmarshalConfig implements Unmarshaler.
func (u *ServiceURL) UnmarshalConfig(v any) error {
	text, ok := v.(string)
	if !ok {
		return invalidType(v, "a string")
	}
	parsed, err := ParseServiceURL(text)
	if err != nil {
		return err
	}
	*u = parsed
	return nil
}

// MarshalConfig implements Marshaler.
func (u ServiceURL) MarshalConfig() any {
	if u.at == nil {
		return ""
	}
	return u.at.String()
}

func (ServiceURL) configSchema(*schemaGen) Schema {
	return Schema{Type: jsontype.String, Description: typeDoc(typeOf[ServiceURL]())}
}
