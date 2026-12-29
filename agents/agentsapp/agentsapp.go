// Package agentsapp says how the Agents window is started and reached.
package agentsapp

import "github.com/stubbedev/lys/lib/dbusx"

const (
	// AppID is the window's, as its desktop file is named.
	AppID        = "dev.stubbe.lys.agents"
	AppInterface = "dev.stubbe.lys.AgentsClient1"
)

// Address is where the window is asked, which starts it.
var Address = dbusx.Address{Name: AppInterface, Path: "/dev/stubbe/lys/AgentsClient", Interface: AppInterface, Activatable: true}
