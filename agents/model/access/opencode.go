package access

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/authchallenge"
	"github.com/stubbedev/lys/lib/authcode"
	"github.com/stubbedev/lys/lib/mediatype"
)

const (
	openCodeDomain  = "opencode.ai"
	openCodeConsole = "https://opencode.ai/console"
	openCodeClient  = "opencode-cli"
	// openCodeOrg names the organization that a request is made in.
	openCodeOrg = "x-org-id"
	// openCodeGo is in the address of the gateway at a flat rate.
	openCodeGo = "/go/"
)

// openCode signs in to the gateways of OpenCode, Zen and Go, with an account of
// its console.
type openCode struct{}

func (openCode) of(at *url.URL) bool { return at.Hostname() == openCodeDomain }

func (openCode) ways() []agentsapi.SignInKind {
	return []agentsapi.SignInKind{agentsapi.SignInKey, agentsapi.SignInDevice}
}

// gateway is what the console calls the gateway at an address.
func (openCode) gateway(at *url.URL) string {
	if strings.Contains(at.Path+"/", openCodeGo) {
		return "opencode-go"
	}
	return "opencode"
}

func (openCode) post(ctx context.Context, path string, body map[string]string) (*http.Request, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, openCodeConsole+path, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", mediatype.JSON)
	r.Header.Set("Accept", mediatype.JSON)
	return r, nil
}

func (o openCode) begin(ctx context.Context, a asker) (grant, error) {
	r, err := o.post(ctx, "/auth/device/code", map[string]string{"client_id": openCodeClient})
	if err != nil {
		return grant{}, err
	}
	return a.grant(r, openCodeConsole+"/")
}

// tokens asks for an Access with body, and has it in h.
func (o openCode) tokens(ctx context.Context, a asker, h held, body map[string]string) (held, error) {
	body["client_id"] = openCodeClient
	var got struct {
		Access      string `json:"access_token"`
		Refresh     string `json:"refresh_token"`
		Expires     int64  `json:"expires_in"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	r, err := o.post(ctx, "/auth/device/token", body)
	if err != nil {
		return held{}, err
	}
	status, err := a.ask(r, &got)
	switch {
	case err != nil:
		return held{}, err
	case got.Error != "" || status != http.StatusOK:
		return held{}, &authcode.Refusal{Status: status, Code: got.Error, Description: got.Description}
	case got.Access == "" || got.Expires < 0:
		return held{}, errors.New("OpenCode answers without a token")
	}
	h.Access, h.Lasting, h.Expiry = got.Access, cmp.Or(got.Refresh, h.Lasting), a.expiry(seconds(got.Expires))
	return h, nil
}

func (o openCode) renew(ctx context.Context, a asker, h held) (held, error) {
	h, err := o.tokens(ctx, a, h, map[string]string{"grant_type": "refresh_token", "refresh_token": h.Lasting})
	if err != nil {
		return held{}, ended(err)
	}
	return h, nil
}

func (o openCode) claim(ctx context.Context, a asker, at *url.URL, device string) (held, error) {
	h, err := o.tokens(ctx, a, held{}, map[string]string{"grant_type": deviceGrant, "device_code": device})
	if err != nil {
		return held{}, err
	}
	if h.Headers, err = o.headers(ctx, a, h.Access, o.gateway(at)); err != nil {
		return held{}, bare(err)
	}
	return h, nil
}

// get asks the console for what is at path, as the account with token.
func (openCode) get(ctx context.Context, a asker, token, org, path string, out any) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, openCodeConsole+path, nil)
	if err != nil {
		return err
	}
	r.Header.Set("Accept", mediatype.JSON)
	r.Header.Set(authchallenge.Answer, "Bearer "+token)
	if org != "" {
		r.Header.Set(openCodeOrg, org)
	}
	status, err := a.ask(r, out)
	if err == nil && status != http.StatusOK {
		err = fmt.Errorf("OpenCode answers HTTP %d to %s", status, path)
	}
	return err
}

// headers are those that the console sets up a gateway with. They name the
// organization that pays, the first of the account's by its name.
func (o openCode) headers(ctx context.Context, a asker, token, gateway string) (map[string]string, error) {
	type org struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	var orgs []org
	if err := o.get(ctx, a, token, "", "/api/orgs", &orgs); err != nil {
		return nil, err
	}
	if len(orgs) == 0 {
		return nil, errors.New("this OpenCode account has no organization")
	}
	first := slices.MinFunc(orgs, func(a, b org) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID))
	})
	var got struct {
		Config struct {
			Provider map[string]struct {
				Options struct {
					Headers map[string]string `json:"headers"`
				} `json:"options"`
			} `json:"provider"`
		} `json:"config"`
	}
	if err := o.get(ctx, a, token, first.ID, "/api/config", &got); err != nil {
		return nil, err
	}
	set, ok := got.Config.Provider[gateway]
	if !ok {
		return nil, fmt.Errorf("the organization %s of OpenCode has no %s", first.Name, gateway)
	}
	headers := set.Options.Headers
	for name, value := range headers {
		if strings.Contains(value, "{env:") {
			return nil, fmt.Errorf("OpenCode's header %s wants a variable, which lys does not fill in", name)
		}
	}
	return headers, nil
}
