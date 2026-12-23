package smb2

import (
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/third_party/smb2/internal/erref"
)

func TestImportingAllocatesNothing(t *testing.T) { testbuild.RequireInitWithin(t, 0) }

func TestTheRefusalCarriesTheServersMessage(t *testing.T) {
	if got, want := ErrRequestNotAccepted.Error(), erref.STATUS_REQUEST_NOT_ACCEPTED.Error(); got != want {
		t.Errorf("ErrRequestNotAccepted = %q, want %q", got, want)
	}
}
