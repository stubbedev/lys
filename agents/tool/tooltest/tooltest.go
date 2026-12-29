// Package tooltest is what the tests of the tools give them of a session.
package tooltest

import (
	"context"

	"github.com/stubbedev/lys/agents/tool"
)

// Consents remembers in memory what was let start.
type Consents map[string]string

var _ tool.Consents = Consents{}

// Consented implements tool.Consents.
func (c Consents) Consented(_ context.Context, to, digest string) (bool, error) {
	return c[to] == digest, nil
}

// Consent implements tool.Consents.
func (c Consents) Consent(_ context.Context, to, digest string) error {
	c[to] = digest
	return nil
}
