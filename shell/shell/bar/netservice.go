package bar

import (
	"context"

	"github.com/stubbedev/lys/desktop/service/network"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// startNetworkService brings up the NetworkManager service (the secret
// agent, answering from vault first, VPNs, wifi) on the shell's system-bus
// connection; stop ends its watchers.
func startNetworkService(life context.Context, conn *dbus.Conn, vault network.Vault) (*network.Service, func(), error) {
	ctx, cancel := context.WithCancel(life)
	svc, err := network.Start(ctx, conn, vault)
	if err != nil {
		cancel()
		return nil, nil, err
	}
	return svc, cancel, nil
}
