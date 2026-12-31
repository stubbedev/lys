// Package notify defines domain notification types for agent events.
// These types are decoupled from UI concerns so the agent can publish
// events without importing UI packages.
package notify

import (
	"github.com/stubbedev/lys/agents/internal/tui/catalog"
)

// Type identifies the kind of agent notification.
type (
	Type string
)

const (
	// TypeAgentFinished indicates the agent has completed its turn.
	TypeAgentFinished Type = "agent_finished"
	// TypeReAuthenticate indicates the agent encountered an
	// authentication error and the user needs to re-authenticate.
	TypeReAuthenticate Type = "re_authenticate"
	// TypeAgentError indicates the agent's turn terminated with an
	// error. The error text is carried in Notification.Message.
	TypeAgentError Type = "error"
	// TypeAgentRetrying indicates a provider request failed and will
	// be retried after a backoff. The turn is still in flight: unlike
	// TypeAgentError this is not a busy-to-idle edge. Notification.Message
	// carries the human-readable retry status (reason, delay, attempt).
	TypeAgentRetrying Type = "agent_retrying"
	// TypeAWSSSOAuth indicates AWS SSO credentials have expired and the
	// coordinator is running the configured refresh command. It opens the
	// AWS SSO dialog; a follow-up with the same type carries the SSO URL
	// once it appears in the command output. AWSSOCommand carries the
	// command being run; AWSSOURL carries the verification URL when known.
	TypeAWSSSOAuth Type = "aws_sso_auth"
	// TypeAWSSSOAuthResult indicates the AWS SSO refresh command has
	// finished. Message carries the error text when it failed, empty on
	// success.
	TypeAWSSSOAuthResult Type = "aws_sso_auth_result"
	// TypePeerSessionStarted indicates a message from another agent
	// session started SessionID because no session was being viewed. A
	// client still on its landing screen opens it.
	TypePeerSessionStarted Type = "peer_session_started"
)

// Notification represents a domain event published by the agent.
type (
	Notification struct {
		SessionID    string
		SessionTitle string
		Type         Type
		ProviderID   catalog.InferenceProvider
		// RunID, when non-empty, is the caller-supplied correlator
		// (proto.AgentMessage.RunID) for the run that produced this
		// notification. It lets observers attribute a TypeAgentError to a
		// specific request rather than to any in-flight run on the
		// session. Empty when no caller set one.
		RunID string
		// Message carries the error text for TypeAgentError and the
		// retry status for TypeAgentRetrying. Other notification types
		// ignore it.
		Message string
		// AWSSOCommand carries the shell command for TypeAWSSSOAuth.
		AWSSOCommand string
		// AWSSOURL carries the SSO verification URL for TypeAWSSSOAuth once it
		// appears in the refresh command's output.
		AWSSOURL string
	}
)
