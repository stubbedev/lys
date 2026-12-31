package oauth

import (
	"context"
)

// DeviceCode is an RFC 8628 device authorization: the code the user
// enters at VerificationURI, and the device code polled for the token.
type (
	DeviceCode struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURI string `json:"verification_uri"`
		ExpiresIn       int    `json:"expires_in"`
	}
)

// DeviceFlow is a provider's device authorization grant.
type (
	DeviceFlow interface {
		RequestDeviceCode(ctx context.Context) (*DeviceCode, error)
		PollForToken(ctx context.Context, dc *DeviceCode) (*Token, error)
	}
)
