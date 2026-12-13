package app

import (
	"github.com/stubbedev/lys/lib/xdg"

	"github.com/stubbedev/lys/ui/internal/wlsession"
)

// Connect opens the Wayland session for an Application. The session
// type is unexported on purpose (consumers hold it opaquely and pass
// it to NewApplication); this constructor is the public way in. The
// session reads the process environment.
func Connect() (*wlsession.Session, error) {
	return wlsession.Connect(xdg.OS)
}
