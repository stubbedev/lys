package access

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/accounts/credential/credentialtest"
	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/copilot"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/urischeme"
)

// network is the network: what each address answers, one after the other, the last
// of them for ever.
type network struct {
	mu      sync.Mutex
	answers map[string][]string
	asked   []string
}

var errDown = errors.New("the network is down")

func (n *network) RoundTrip(r *http.Request) (*http.Response, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	body := ""
	if r.Body != nil {
		data, _ := io.ReadAll(r.Body)
		body = string(data)
	}
	at := r.Method + " " + r.URL.String()
	line := []string{at, r.Header.Get("Authorization"), r.Header.Get(openCodeOrg), body}
	n.asked = append(n.asked, strings.Join(strings.Fields(strings.Join(line, " ")), " "))
	all := n.answers[at]
	if len(all) == 0 {
		return nil, fmt.Errorf("nobody is at %s", at)
	}
	answer := all[0]
	if len(all) > 1 {
		n.answers[at] = all[1:]
	}
	if answer == "" {
		return nil, errDown
	}
	w := httptest.NewRecorder()
	status := http.StatusOK
	if _, err := fmt.Sscanf(answer, "%d ", &status); err == nil {
		_, answer, _ = strings.Cut(answer, " ")
	}
	w.WriteHeader(status)
	_, _ = w.WriteString(answer)
	return w.Result(), nil
}

func (n *network) took() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	asked := n.asked
	n.asked = nil
	return asked
}

const (
	exchangeAt = "GET https://api.github.com/copilot_internal/v2/token"
	codeAt     = "POST " + githubCode
	claimAt    = "POST " + githubToken
	aGrant     = `{"device_code":"dev","user_code":"AB-CD","verification_uri":"https://github.com/login/device","expires_in":900,"interval":5}`
	aToken     = `{"access_token":"gho_1","token_type":"bearer","scope":"read:user"}`
	pending    = `{"error":"authorization_pending"}`
)

var (
	copilotProvider  = config.LauncherAIProvider{Name: "copilot", Type: config.ProviderOpenAICompat, BaseURL: urischeme.HTTPS + copilot.Host}
	openCodeProvider = config.LauncherAIProvider{Name: "zen", Type: config.ProviderOpenAICompat, BaseURL: "https://opencode.ai/zen/v1"}
	vertexProvider   = config.LauncherAIProvider{Name: "cloud", Type: config.ProviderVertex, Project: "p", Location: "global"}
	keyProvider      = config.LauncherAIProvider{Name: "open", Type: config.ProviderOpenAI}
)

type user struct {
	*Access
	net  *network
	keys *credentialtest.Keyring
	home string
	env  map[string]string
}

func newUser(t *testing.T, answers map[string][]string) *user {
	t.Helper()
	home := t.TempDir()
	u := &user{net: &network{answers: answers}, keys: credentialtest.New(), home: home, env: map[string]string{"HOME": home}}
	u.Access = u.another()
	return u
}

// another is another process of lys.
func (u *user) another() *Access {
	return New(Effects{Keyring: u.keys, Over: u.net, Now: time.Now, Env: func(name string) string { return u.env[name] }})
}

func (u *user) write(t *testing.T, name, text string) {
	t.Helper()
	path := filepath.Join(u.home, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (u *user) given(t *testing.T, p config.LauncherAIProvider) agentsapi.SignInKind {
	t.Helper()
	way, err := u.Given(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	return way
}

func copilotToken(key string, lasts time.Duration) string {
	return fmt.Sprintf(`{"token":%q,"expires_at":%d}`, key, time.Now().Add(lasts).Unix())
}

func TestWays(t *testing.T) {
	for _, tc := range []struct {
		p    config.LauncherAIProvider
		want []agentsapi.SignInKind
	}{
		{keyProvider, []agentsapi.SignInKind{agentsapi.SignInKey}},
		{copilotProvider, []agentsapi.SignInKind{agentsapi.SignInDevice, agentsapi.SignInCopilot}},
		{config.LauncherAIProvider{Type: config.ProviderAnthropic, BaseURL: "https://api.business.githubcopilot.com"}, []agentsapi.SignInKind{agentsapi.SignInDevice, agentsapi.SignInCopilot}},
		{config.LauncherAIProvider{Type: config.ProviderOpenAICompat, BaseURL: "https://githubcopilot.com.example"}, []agentsapi.SignInKind{agentsapi.SignInKey}},
		{openCodeProvider, []agentsapi.SignInKind{agentsapi.SignInKey, agentsapi.SignInDevice}},
		{vertexProvider, []agentsapi.SignInKind{agentsapi.SignInElsewhere}},
		{config.LauncherAIProvider{Type: config.ProviderLMStudio}, []agentsapi.SignInKind{agentsapi.SignInKeyMaybe}},
		{config.LauncherAIProvider{Type: config.ProviderOllama}, nil},
	} {
		if got := Ways(tc.p); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s at %s is given access by %v, want %v", tc.p.Type, tc.p.BaseURL, got, tc.want)
		}
	}
}

func TestAKeyIsKeptAndForgotten(t *testing.T) {
	u := newUser(t, nil)
	ask := u.Source(keyProvider)
	if _, err := ask(t.Context(), ""); !errors.Is(err, model.ErrKeyMissing) || u.given(t, keyProvider) != "" {
		t.Errorf("without a key: %v", err)
	}
	if err := u.KeepKey(t.Context(), "open", " sk-1\n"); err != nil {
		t.Fatal(err)
	}
	if got, err := ask(t.Context(), ""); err != nil || got.Key != "sk-1" || u.given(t, keyProvider) != agentsapi.SignInKey {
		t.Errorf("the key is %+v, %v", got, err)
	}
	if err := u.KeepKey(t.Context(), "open", ""); err != nil || u.keys.Len() != 0 {
		t.Errorf("%d are kept of no key, %v", u.keys.Len(), err)
	}
	down := errors.New("no bus")
	u.keys.Fail(down)
	if _, err := ask(t.Context(), ""); !errors.Is(err, down) || errors.Is(err, model.ErrKeyMissing) {
		t.Errorf("a keyring that is not there: %v", err)
	}
	if u.Source(config.LauncherAIProvider{Type: config.ProviderOllama}) != nil {
		t.Error("Ollama is sent a key")
	}
}

func TestTheUserSignsInToCopilot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := newUser(t, map[string][]string{
			codeAt:     {aGrant},
			claimAt:    {pending, "", `{"error":"slow_down"}`, aToken},
			exchangeAt: {copilotToken("tid=1", 30*time.Minute), copilotToken("tid=2", time.Hour), "401 {}"},
		})
		if err := u.KeepKey(t.Context(), "copilot", "old"); err != nil {
			t.Fatal(err)
		}
		begun := time.Now()
		s, err := u.Begin(t.Context(), copilotProvider)
		if err != nil {
			t.Fatal(err)
		}
		if s.Code != "AB-CD" || s.Address != "https://github.com/login/device" || !s.Expires.Equal(begun.Add(15*time.Minute)) {
			t.Errorf("the user is told %q at %q until %v", s.Code, s.Address, s.Expires)
		}
		if _, err := u.Source(copilotProvider)(t.Context(), ""); !errors.Is(err, model.ErrKeyMissing) {
			t.Errorf("before the sign-in: %v", err)
		}
		gone, leave := context.WithTimeout(t.Context(), 6*time.Second)
		defer leave()
		if err := s.Wait(gone); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("who gives up is told %v", err)
		}
		again := time.Now()
		if err := s.Wait(t.Context()); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(again); took != 5*time.Second+10*time.Second+15*time.Second {
			t.Errorf("it took %v", took)
		}
		if err := s.Wait(t.Context()); err != nil {
			t.Errorf("a sign-in that is done: %v", err)
		}
		if u.given(t, copilotProvider) != agentsapi.SignInDevice || u.keys.Len() != 1 {
			t.Errorf("it is given by %q, with %d kept", u.given(t, copilotProvider), u.keys.Len())
		}
		u.net.took()
		ask := u.Source(copilotProvider)
		for range 2 {
			if got, err := ask(t.Context(), ""); err != nil || got.Key != "tid=1" {
				t.Fatalf("asked with %+v, %v", got, err)
			}
		}
		if asked := u.net.took(); !reflect.DeepEqual(asked, []string{exchangeAt + " Bearer gho_1"}) {
			t.Errorf("the token was brought with %q", asked)
		}
		time.Sleep(29*time.Minute + time.Second)
		if got, err := ask(t.Context(), ""); err != nil || got.Key != "tid=2" {
			t.Errorf("after it expired %+v, %v", got, err)
		}
		if _, err := ask(t.Context(), "tid=2"); !errors.Is(err, model.ErrKeyMissing) {
			t.Errorf("once GitHub takes it no longer: %v", err)
		}
	})
}

func TestASignInThatFails(t *testing.T) {
	for name, tc := range map[string]struct {
		grant, claim string
		begins       bool
		want         error
	}{
		"refused":           {aGrant, `{"error":"access_denied"}`, true, ErrRefused},
		"late there":        {aGrant, `{"error":"expired_token"}`, true, ErrLate},
		"late here":         {aGrant, pending, true, ErrLate},
		"never answered":    {aGrant, "", true, errDown},
		"no code":           {`{"device_code":"dev"}`, "", false, nil},
		"a page in clear":   {strings.Replace(aGrant, "https:", "http:", 1), "", false, nil},
		"a page of scripts": {strings.Replace(aGrant, urischeme.HTTPS, "javascript:", 1), "", false, nil},
		"an error":          {"500 {}", "", false, nil},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				u := newUser(t, map[string][]string{codeAt: {tc.grant}, claimAt: {tc.claim}})
				s, err := u.Begin(t.Context(), copilotProvider)
				if (err == nil) != tc.begins {
					t.Fatalf("it begins with %v", err)
				}
				if err != nil {
					return
				}
				if err := s.Wait(t.Context()); !errors.Is(err, tc.want) || u.keys.Len() != 0 {
					t.Errorf("it ends with %v, and %d kept", err, u.keys.Len())
				}
			})
		})
	}
	if _, err := newUser(t, nil).Begin(t.Context(), keyProvider); !errors.Is(err, ErrNoSignIn) {
		t.Errorf("OpenAI has a sign-in: %v", err)
	}
}

const (
	openCodeCodeAt  = "POST " + openCodeConsole + "/auth/device/code"
	openCodeTokenAt = "POST " + openCodeConsole + "/auth/device/token"
	orgsAt          = "GET " + openCodeConsole + "/api/orgs"
	configAt        = "GET " + openCodeConsole + "/api/config"
	openCodeGrant   = `{"device_code":"dev","user_code":"AB","verification_uri_complete":"/console/device?code=AB","expires_in":600,"interval":1}`
)

func openCodeTokens(access, refresh string) string {
	return fmt.Sprintf(`{"access_token":%q,"refresh_token":%q,"expires_in":3600}`, access, refresh)
}

func TestTheUserSignsInToOpenCode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := newUser(t, map[string][]string{
			openCodeCodeAt:  {openCodeGrant},
			openCodeTokenAt: {"400 " + pending, openCodeTokens("a1", "r1"), openCodeTokens("a2", "r2"), `400 {"error":"invalid_grant"}`},
			orgsAt:          {`[{"id":"2","name":"work"},{"id":"1","name":"home"}]`},
			configAt:        {`{"config":{"provider":{"opencode":{"options":{"headers":{"x-org-id":"1"}}},"opencode-go":{}}}}`},
		})
		s, err := u.Begin(t.Context(), openCodeProvider)
		if err != nil {
			t.Fatal(err)
		}
		if s.Address != "https://opencode.ai/console/device?code=AB" {
			t.Errorf("the page is %s", s.Address)
		}
		if err := s.Wait(t.Context()); err != nil {
			t.Fatal(err)
		}
		if asked := u.net.took(); asked[len(asked)-2] != orgsAt+" Bearer a1" || asked[len(asked)-1] != configAt+" Bearer a1 1" {
			t.Errorf("asked %q", asked)
		}
		headers := map[string]string{"x-org-id": "1"}
		ask, other := u.Source(openCodeProvider), u.another().Source(openCodeProvider)
		if got, err := ask(t.Context(), ""); err != nil || !reflect.DeepEqual(got, model.Credential{Key: "a1", Headers: headers}) {
			t.Fatalf("asked with %+v, %v", got, err)
		}
		time.Sleep(time.Hour)
		if got, err := other(t.Context(), ""); err != nil || got.Key != "a2" {
			t.Fatalf("another renews it to %+v, %v", got, err)
		}
		if got, err := ask(t.Context(), "a1"); err != nil || !reflect.DeepEqual(got, model.Credential{Key: "a2", Headers: headers}) {
			t.Errorf("after another renewed it %+v, %v", got, err)
		}
		if asked := u.net.took(); len(asked) != 1 || !strings.Contains(asked[0], `"refresh_token":"r1"`) {
			t.Errorf("it was renewed with %q", asked)
		}
		if _, err := ask(t.Context(), "a2"); !errors.Is(err, model.ErrKeyMissing) {
			t.Errorf("once it has ended: %v", err)
		}
		moved := openCodeProvider
		moved.BaseURL = urischeme.HTTPS + copilot.Host
		if _, err := u.Source(moved)(t.Context(), ""); !errors.Is(err, model.ErrKeyMissing) {
			t.Errorf("another service is given the sign-in: %v", err)
		}
		if err := u.KeepKey(t.Context(), "zen", "sk"); err != nil || u.given(t, openCodeProvider) != agentsapi.SignInKey || u.keys.Len() != 1 {
			t.Errorf("a key does not take its place: %v", err)
		}
	})
}

func TestTheGatewaysOfOpenCodeAreToldApart(t *testing.T) {
	for address, want := range map[string]string{
		"https://opencode.ai/zen/v1": "opencode", "https://opencode.ai/inference/openai/v1": "opencode",
		"https://opencode.ai/zen/go/v1": "opencode-go", "https://opencode.ai/inference/go/openai/v1": "opencode-go",
	} {
		at, err := url.Parse(address)
		if err != nil {
			t.Fatal(err)
		}
		if got := (openCode{}).gateway(at); got != want {
			t.Errorf("%s is %s, want %s", address, got, want)
		}
	}
}

func TestAnotherProcessRenewsASignInAtTheSameTime(t *testing.T) {
	u := newUser(t, nil)
	stale := held{Host: openCodeDomain, Way: agentsapi.SignInDevice, Lasting: "r1", Access: "a1"}
	if err := u.keep(t.Context(), "zen", stale); err != nil {
		t.Fatal(err)
	}
	fresh := stale
	fresh.Lasting, fresh.Access = "r2", "a2"
	u.Access = New(Effects{Keyring: u.keys, Now: time.Now, Env: u.fx.Env, Over: roundTrip(func(*http.Request) string {
		if err := u.keep(t.Context(), "zen", fresh); err != nil {
			t.Error(err)
		}
		return `400 {"error":"invalid_grant"}`
	})})
	if got, err := u.Source(openCodeProvider)(t.Context(), "a1"); err != nil || got.Key != "a2" {
		t.Errorf("it is asked with %+v, %v", got, err)
	}
}

type roundTrip func(*http.Request) string

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	at := r.Method + " " + r.URL.String()
	return (&network{answers: map[string][]string{at: {f(r)}}}).RoundTrip(r)
}

func TestOpenCodeThatCannotBeUsed(t *testing.T) {
	for name, tc := range map[string]struct{ orgs, config string }{
		"no organization": {`[]`, `{}`},
		"no gateway":      {`[{"id":"1"}]`, `{"config":{"provider":{"opencode-go":{}}}}`},
		"a variable":      {`[{"id":"1"}]`, `{"config":{"provider":{"opencode":{"options":{"headers":{"x-key":"{env:KEY}"}}}}}}`},
		"not allowed":     {`403 {}`, `{}`},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				u := newUser(t, map[string][]string{openCodeCodeAt: {openCodeGrant}, openCodeTokenAt: {openCodeTokens("a1", "r1")}, orgsAt: {tc.orgs}, configAt: {tc.config}})
				s, err := u.Begin(t.Context(), openCodeProvider)
				if err != nil {
					t.Fatal(err)
				}
				if err := s.Wait(t.Context()); err == nil || strings.Contains(err.Error(), "a1") || u.keys.Len() != 0 {
					t.Errorf("it ends with %v, and %d kept", err, u.keys.Len())
				}
			})
		})
	}
}

func TestTheSignInToCopilotOfAnotherProgramIsImported(t *testing.T) {
	const apps = ".config/github-copilot/apps.json"
	theirs := fmt.Sprintf(`{"github.com:%s":{"user":"me","oauth_token":"gho_2"},"github.com:other":{"oauth_token":"no"}}`, copilot.ClientID)
	for name, tc := range map[string]struct {
		file, exchange string
		provider       config.LauncherAIProvider
		want           error
	}{
		"signed in":       {theirs, copilotToken("tid=1", time.Hour), copilotProvider, nil},
		"nobody":          {"", "", copilotProvider, ErrNoImport},
		"another program": {`{"github.com:other":{"oauth_token":"no"}}`, "", copilotProvider, ErrNoImport},
		"signed out":      {theirs, "401 {}", copilotProvider, ErrNoImport},
		"no Copilot":      {theirs, "403 {}", copilotProvider, copilot.ErrUnavailable},
		"not Copilot":     {theirs, "", openCodeProvider, ErrNotCopilot},
	} {
		t.Run(name, func(t *testing.T) {
			u := newUser(t, map[string][]string{exchangeAt: {tc.exchange}})
			if tc.file != "" {
				u.write(t, apps, tc.file)
			}
			err := u.ImportCopilot(t.Context(), tc.provider)
			if !errors.Is(err, tc.want) || (err == nil) != (tc.want == nil) {
				t.Fatalf("it is imported with %v, want %v", err, tc.want)
			}
			if err != nil {
				if u.keys.Len() != 0 {
					t.Error("something is kept")
				}
				return
			}
			if got, err := u.Source(copilotProvider)(t.Context(), ""); err != nil || got.Key != "tid=1" || u.given(t, copilotProvider) != agentsapi.SignInCopilot {
				t.Errorf("asked with %+v, %v", got, err)
			}
		})
	}
}

const adc = ".config/gcloud/application_default_credentials.json"

func TestAUserOfGoogleCloud(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := newUser(t, map[string][]string{"POST " + googleToken: {
			`{"access_token":"ya1","expires_in":3600,"token_type":"Bearer"}`, `{"access_token":"ya2","expires_in":3600,"token_type":"Bearer"}`, `400 {"error":"invalid_grant"}`,
		}})
		ask := u.Source(vertexProvider)
		if _, err := ask(t.Context(), ""); !errors.Is(err, model.ErrKeyMissing) || u.given(t, vertexProvider) != "" {
			t.Errorf("without credentials: %v", err)
		}
		u.write(t, adc, `{"type":"authorized_user","client_id":"c","client_secret":"s","refresh_token":"r","quota_project_id":"q"}`)
		want := model.Credential{Key: "ya1", Headers: map[string]string{"x-goog-user-project": "q"}}
		for range 2 {
			if got, err := ask(t.Context(), ""); err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("asked with %+v, %v", got, err)
			}
		}
		if asked := u.net.took(); !reflect.DeepEqual(asked, []string{"POST " + googleToken + " client_id=c&client_secret=s&grant_type=refresh_token&refresh_token=r"}) {
			t.Errorf("Google is asked %q", asked)
		}
		if u.given(t, vertexProvider) != agentsapi.SignInElsewhere || u.keys.Len() != 0 {
			t.Error("it is not as signed in elsewhere")
		}
		if got, err := ask(t.Context(), "ya1"); err != nil || got.Key != "ya2" {
			t.Errorf("after a refusal %+v, %v", got, err)
		}
		time.Sleep(time.Hour)
		if _, err := ask(t.Context(), ""); !errors.Is(err, model.ErrKeyMissing) {
			t.Errorf("once it has ended: %v", err)
		}
	})
}

func TestAServiceAccountOfGoogleCloud(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	account := map[string]string{
		"type": "service_account", "client_email": "me@p.iam", "private_key_id": "k", "token_uri": "https://token.example/t",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
	}
	written := func(change, to string) string {
		out := maps.Clone(account)
		if change != "" {
			out[change] = to
		}
		data, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	u := newUser(t, map[string][]string{"POST https://token.example/t": {`{"access_token":"ya","expires_in":3600,"token_type":"Bearer"}`}})
	u.env[googleVariable] = filepath.Join(u.home, "account.json")
	for name, text := range map[string]string{
		"a key that is none": written("private_key", "x"), "an address in clear": written("token_uri", "http://token.example/t"),
		"another type": written("type", "external_account"), "no JSON": "x",
	} {
		u.write(t, "account.json", text)
		if _, err := u.Source(vertexProvider)(t.Context(), ""); err == nil || errors.Is(err, model.ErrKeyMissing) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if asked := u.net.took(); len(asked) != 0 {
		t.Errorf("Google is asked %q", asked)
	}
	u.write(t, "account.json", written("", ""))
	if got, err := u.Source(vertexProvider)(t.Context(), ""); err != nil || got.Key != "ya" || got.Headers != nil {
		t.Fatalf("asked with %+v, %v", got, err)
	}
	asked := u.net.took()
	_, assertion, _ := strings.Cut(asked[0], "assertion=")
	assertion, rest, _ := strings.Cut(assertion, "&")
	parts := strings.Split(assertion, ".")
	if len(parts) != 3 || !strings.HasPrefix(rest, "grant_type=urn%3Aietf%3Aparams%3Aoauth%3Agrant-type%3Ajwt-bearer") || strings.Contains(asked[0], "client_id") {
		t.Fatalf("it is asked with %q", asked)
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], signature); err != nil {
		t.Error(err)
	}
	claims, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || !strings.Contains(string(claims), `"iss":"me@p.iam"`) || !strings.Contains(string(claims), `"aud":"https://token.example/t"`) {
		t.Errorf("it claims %s, %v", claims, err)
	}
}
