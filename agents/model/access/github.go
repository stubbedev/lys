package access

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model/copilot"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/authcode"
	"github.com/stubbedev/lys/lib/mediatype"
)

const (
	githubCode  = "https://github.com/login/device/code"
	githubToken = "https://github.com/login/oauth/access_token" //nolint:gosec // an address, not a token
)

var (
	// ErrNotCopilot is a provider that is not GitHub Copilot.
	ErrNotCopilot = errors.New("this AI provider is not GitHub Copilot")
	// ErrNoImport is that no program of this machine is signed in to Copilot.
	ErrNoImport = errors.New("no other program is signed in to GitHub Copilot here")
)

// github signs in to Copilot. What lasts is a token of GitHub, and the requests
// have one of Copilot that is brought for it.
type github struct{}

func (github) of(at *url.URL) bool { return under(at.Hostname(), copilot.Domain) }

func (github) ways() []agentsapi.SignInKind {
	return []agentsapi.SignInKind{agentsapi.SignInDevice, agentsapi.SignInCopilot}
}

func (github) begin(ctx context.Context, a asker) (grant, error) {
	form := url.Values{"client_id": {copilot.ClientID}, "scope": {copilot.Scope}}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, githubCode, strings.NewReader(form.Encode()))
	if err != nil {
		return grant{}, err
	}
	r.Header.Set("Content-Type", mediatype.Form)
	r.Header.Set("Accept", mediatype.JSON)
	return a.grant(r, githubCode)
}

func (github) claim(ctx context.Context, a asker, _ *url.URL, device string) (held, error) {
	got, err := authcode.Request(ctx, a.http, githubToken, authcode.Client{ID: copilot.ClientID}, url.Values{"grant_type": {deviceGrant}, "device_code": {device}})
	if err != nil {
		return held{}, err
	}
	return held{Lasting: got.Access}, nil
}

func (github) renew(ctx context.Context, a asker, h held) (held, error) {
	token, err := copilot.Exchange(ctx, a.http, h.Lasting)
	if errors.Is(err, copilot.ErrSignedOut) {
		return held{}, errEnded
	}
	h.Access, h.Expiry = token.Key, token.Expires.UTC()
	return h, err
}

// ImportCopilot signs in to the provider, which is Copilot, as another program
// of this machine is.
func (a *Access) ImportCopilot(ctx context.Context, p config.LauncherAIProvider) error {
	at, err := hostOf(p)
	if err != nil {
		return err
	}
	service := github{}
	if !service.of(at) {
		return ErrNotCopilot
	}
	token, err := a.copilotOfOthers()
	if err != nil {
		return err
	}
	h, err := service.renew(ctx, a.asker, held{Host: at.Host, Way: agentsapi.SignInCopilot, Lasting: token})
	if errors.Is(err, errEnded) {
		return fmt.Errorf("%w: its sign-in has ended", ErrNoImport)
	}
	if err != nil {
		return err
	}
	return a.replace(ctx, p.Name, h)
}

// copilotOfOthers is the token of GitHub that the plugins of editors share.
func (a *Access) copilotOfOthers() (string, error) {
	dir, ok := a.fx.Env.ConfigHome()
	if !ok {
		return "", ErrNoImport
	}
	path := filepath.Join(dir, "github-copilot", "apps.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", ErrNoImport
	}
	if err != nil {
		return "", fmt.Errorf("read the sign-in to Copilot: %w", err)
	}
	defer clear(data)
	var apps map[string]struct {
		Token string `json:"oauth_token"`
	}
	if err := json.Unmarshal(data, &apps); err != nil {
		return "", fmt.Errorf("read the sign-in to Copilot in %s: it is not as expected", path)
	}
	token := apps["github.com:"+copilot.ClientID].Token
	if token == "" {
		return "", ErrNoImport
	}
	return token, nil
}
