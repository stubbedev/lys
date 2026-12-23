// Package bluez holds the names BlueZ goes by on the system bus.
package bluez

// The service, its fixed objects and the interfaces of the others.
const (
	BusName       = "org.bluez"
	Root          = "/org/bluez"
	ObjectManager = "/"
	Adapter       = "org.bluez.Adapter1"
	Device        = "org.bluez.Device1"
	Battery       = "org.bluez.Battery1"
	Agent         = "org.bluez.Agent1"
	AgentManager  = "org.bluez.AgentManager1"
)

// The errors an agent refuses a request with.
const (
	ErrRejected = "org.bluez.Error.Rejected"
	ErrCanceled = "org.bluez.Error.Canceled"
)
