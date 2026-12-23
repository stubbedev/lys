package main

import (
	"context"
	"os"

	"github.com/stubbedev/lys/lib/logind"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/shell/internal/cli"
	"github.com/stubbedev/lys/shell/service/sessionctl"
)

// logoutCommand ends the user's session as the power menu's built-in
// Log out does, dialling the system bus only when logind ends it.
func logoutCommand() *cli.Command {
	return &cli.Command{
		Name:  "logout",
		About: "Log out of the session through lys-wm or logind",
		Run: func(*cli.Matches) error {
			ctx := context.Background()
			var conn *dbus.Conn
			defer func() {
				if conn != nil {
					_ = conn.Close()
				}
			}()
			session := sessionctl.Session{WM: wmclient.Session(os.Getenv), System: func(ctx context.Context) (*dbus.Conn, error) {
				c, err := logind.Dial(ctx)
				conn = c
				return c, err
			}}
			return session.Logout(ctx)
		},
	}
}
