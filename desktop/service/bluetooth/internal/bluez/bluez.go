// Package bluez holds the names BlueZ goes by on the system bus.
package bluez

// The service, its fixed objects and the interfaces of the others.
const (
	BusName       = "org.bluez"
	Root          = "/org/bluez"
	ObjectManager = "/"
	Adapter       = BusName + ".Adapter1"
	Device        = BusName + ".Device1"
	Battery       = BusName + ".Battery1"
	Agent         = BusName + ".Agent1"
	AgentManager  = BusName + ".AgentManager1"
)

// The errors an agent refuses a request with.
const (
	ErrRejected = errorPrefix + "Rejected"
	ErrCanceled = errorPrefix + "Canceled"
)

// The errors BlueZ fails a call with.
const (
	ErrAlreadyExists           = errorPrefix + "AlreadyExists"
	ErrAuthenticationCanceled  = errorPrefix + "AuthenticationCanceled"
	ErrAuthenticationFailed    = errorPrefix + "AuthenticationFailed"
	ErrAuthenticationRejected  = errorPrefix + "AuthenticationRejected"
	ErrAuthenticationTimeout   = errorPrefix + "AuthenticationTimeout"
	ErrConnectionAttemptFailed = errorPrefix + "ConnectionAttemptFailed"
	ErrDoesNotExist            = errorPrefix + "DoesNotExist"
	ErrFailed                  = errorPrefix + "Failed"
	ErrInProgress              = errorPrefix + "InProgress"
	ErrNotReady                = errorPrefix + "NotReady"

	errorPrefix = BusName + ".Error."
)

// The reasons a device's Disconnected gives.
const (
	ReasonTimeout        = reasonPrefix + "Timeout"
	ReasonLocal          = reasonPrefix + "Local"
	ReasonRemote         = reasonPrefix + "Remote"
	ReasonAuthentication = reasonPrefix + "Authentication"
	ReasonSuspend        = reasonPrefix + "Suspend"

	reasonPrefix = BusName + ".Reason."
)
