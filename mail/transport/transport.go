package transport

import "strings"

type Security string

const (
	TLS      Security = "tls"
	StartTLS Security = "starttls"
)

func Securities() []Security { return []Security{TLS, StartTLS} }

func Names() string {
	all := Securities()
	names := make([]string, len(all))
	for i, s := range all {
		names[i] = string(s)
	}
	return strings.Join(names, " or ")
}
