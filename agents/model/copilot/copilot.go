// Package copilot is how GitHub Copilot is spoken to: who asks, and with which
// token. GitHub documents none of it, so lys asks as its extension for Visual
// Studio Code does.
package copilot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/stubbedev/lys/lib/authchallenge"
	"github.com/stubbedev/lys/lib/mediatype"
)

const (
	// ClientID is what the extension is known as where its users sign in.
	ClientID = "Iv1.b507a08c87ecfe98"
	// Scope is what it asks to be allowed there.
	Scope = "read:user"
	// Domain is that of where the models answer, and Host the usual one of it.
	Domain = "githubcopilot.com"
	Host   = "api." + Domain

	tokenAddress = "https://api.github.com/copilot_internal/v2/token" //nolint:gosec // an address, not a token
	maxAnswer    = 1 << 20
)

// Headers say who asks. A request without them is refused.
var Headers = map[string]string{
	"User-Agent":             "GitHubCopilotChat/0.32.4",
	"Editor-Version":         "vscode/1.105.1",
	"Editor-Plugin-Version":  "copilot-chat/0.32.4",
	"Copilot-Integration-Id": "vscode-chat",
}

var (
	// ErrUnavailable is a user of GitHub without Copilot.
	ErrUnavailable = errors.New("this GitHub account has no access to Copilot")
	// ErrSignedOut is a token that GitHub takes no longer.
	ErrSignedOut = errors.New("the sign-in to GitHub has ended")
)

// Token is what the models are asked with until it expires.
type Token struct {
	Key     string
	Expires time.Time
}

// Exchange brings a Token for a token of GitHub.
func Exchange(ctx context.Context, hc *http.Client, github string) (Token, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tokenAddress, nil)
	if err != nil {
		return Token{}, err
	}
	for name, value := range Headers {
		req.Header.Set(name, value)
	}
	req.Header.Set("Accept", mediatype.JSON)
	req.Header.Set(authchallenge.Answer, "Bearer "+github)
	resp, err := hc.Do(req)
	if err != nil {
		return Token{}, fmt.Errorf("ask GitHub for a token of Copilot: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return Token{}, ErrSignedOut
	case http.StatusForbidden, http.StatusNotFound:
		return Token{}, ErrUnavailable
	default:
		return Token{}, fmt.Errorf("ask GitHub for a token of Copilot: HTTP %d", resp.StatusCode)
	}
	var got struct {
		Token   string `json:"token"`
		Expires int64  `json:"expires_at"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&got); err != nil {
		return Token{}, fmt.Errorf("read the token of Copilot: %w", err)
	}
	if got.Token == "" || got.Expires <= 0 {
		return Token{}, errors.New("GitHub answered without a token of Copilot")
	}
	return Token{Key: got.Token, Expires: time.Unix(got.Expires, 0)}, nil
}
