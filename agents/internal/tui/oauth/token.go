package oauth

import (
	"fmt"
	"log/slog"
	"time"
)

// Token represents an OAuth2 token.
type (
	Token struct {
		ExpiresIn int   `json:"expires_in"`
		ExpiresAt int64 `json:"expires_at"`
		// Headers are sent alongside the access token on every request the
		// credential authorizes.
		Headers map[string]string `json:"headers,omitempty"`
	}
)

// SetExpiresAt calculates and sets the ExpiresAt field based on the
// current time and ExpiresIn. If ExpiresIn is zero or negative and
// ExpiresAt is already set (e.g. from the provider response), it is
// left unchanged. If neither is usable, ExpiresAt is set to zero so
// IsExpired treats the token as immediately expired, forcing a refresh
// rather than guessing a lifetime.
func (t *Token) SetExpiresAt() {
	if t.ExpiresIn > 0 {
		t.ExpiresAt = time.Now().Add(time.Duration(t.ExpiresIn) * time.Second).Unix()
		return
	}
	// ExpiresIn is missing or invalid. If ExpiresAt was already
	// populated by the provider (some return exp directly), trust it.
	if t.ExpiresAt > 0 {
		slog.Warn("OAuth token has invalid expires_in but valid expires_at, using expires_at",
			"expires_in", t.ExpiresIn, "expires_at", t.ExpiresAt)
		return
	}
	// Neither field is usable. Mark as expired so the caller is forced
	// to refresh rather than operating with a fabricated lifetime.
	slog.Warn("OAuth token has no valid expiry information, marking as expired",
		"expires_in", t.ExpiresIn, "expires_at", t.ExpiresAt)
	t.ExpiresAt = 0
}

// SetExpiresIn calculates and sets the ExpiresIn field based on the ExpiresAt field.
func (t *Token) SetExpiresIn() {
	t.ExpiresIn = int(time.Until(time.Unix(t.ExpiresAt, 0)).Seconds())
}

// TokenExchangeError represents a failed OAuth token exchange. It carries
// the HTTP status code and response body so callers can distinguish between
// recoverable failures (e.g. temporary server error) and terminal ones
// (e.g. revoked refresh token).
type (
	TokenExchangeError struct {
		StatusCode int
		Body       string
	}
)

func (e *TokenExchangeError) Error() string {
	return fmt.Sprintf("token exchange failed: status %d body %q", e.StatusCode, e.Body)
}
