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
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/lib/authcode"
	"github.com/stubbedev/lys/lib/endpoint"
	"github.com/stubbedev/lys/lib/xdg"
)

// What Google Cloud documents of its application default credentials.
const (
	googleVariable = "GOOGLE_APPLICATION_CREDENTIALS"
	googleToken    = "https://oauth2.googleapis.com/token" //nolint:gosec // an address, not a token
	googleScope    = "https://www.googleapis.com/auth/cloud-platform"
	googleProject  = "x-goog-user-project"
	googleUser     = "authorized_user"
	googleService  = "service_account"
	jwtGrant       = "urn:ietf:params:oauth:grant-type:jwt-bearer"
	// jwtLifetime is the longest that Google lets an assertion be good for.
	jwtLifetime = time.Hour
)

// google is the access that the user has to Google Cloud on this machine.
type google struct {
	env   xdg.Env
	asker asker
	gate  gate
	token googleTokens
}

// googleTokens is the token that was brought last, for the file it came from.
type googleTokens struct {
	of   googleFile
	last model.Credential
	ends time.Time
}

// googleFile is what the file of the credentials holds.
type googleFile struct {
	Type         string `json:"type"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	RefreshToken string `json:"refresh_token"`
	Project      string `json:"quota_project_id"`
	Email        string `json:"client_email"`
	KeyID        string `json:"private_key_id"`
	Key          string `json:"private_key"`
	TokenAddress string `json:"token_uri"`
}

// read is the file of the credentials. Its error is model.ErrKeyMissing when
// there is none.
func (g *google) read() (googleFile, error) {
	missing := fmt.Errorf("%w: sign in to Google Cloud with `gcloud auth application-default login`", model.ErrKeyMissing)
	path := g.env(googleVariable)
	if path == "" {
		home, ok := g.env.Home()
		if !ok {
			return googleFile{}, missing
		}
		path = filepath.Join(home, ".config", "gcloud", "application_default_credentials.json")
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return googleFile{}, missing
	}
	if err != nil {
		return googleFile{}, fmt.Errorf("read the credentials of Google Cloud: %w", err)
	}
	defer clear(data)
	var f googleFile
	if err := json.Unmarshal(data, &f); err != nil {
		return googleFile{}, fmt.Errorf("read the credentials of Google Cloud in %s: they are not as expected", path)
	}
	if f.Type != googleUser && f.Type != googleService {
		return googleFile{}, fmt.Errorf("the credentials of Google Cloud in %s are of type %q, and lys knows %s and %s", path, f.Type, googleUser, googleService)
	}
	return f, nil
}

// credential is a model.CredentialSource.
func (g *google) credential(ctx context.Context, refused string) (model.Credential, error) {
	leave, err := g.gate.enter(ctx)
	if err != nil {
		return model.Credential{}, err
	}
	defer leave()
	f, err := g.read()
	if err != nil {
		return model.Credential{}, err
	}
	if t := &g.token; t.of == f && t.last.Key != "" && t.last.Key != refused && g.asker.now().Add(margin).Before(t.ends) {
		return t.last, nil
	}
	got, err := g.bring(ctx, f)
	if err != nil {
		if err = ended(err); errors.Is(err, errEnded) {
			return model.Credential{}, fmt.Errorf("%w: Google Cloud: %w", model.ErrKeyMissing, err)
		}
		return model.Credential{}, fmt.Errorf("ask Google Cloud for a token: %w", err)
	}
	with := model.Credential{Key: got.Access}
	if f.Project != "" {
		with.Headers = map[string]string{googleProject: f.Project}
	}
	g.token = googleTokens{of: f, last: with, ends: g.asker.expiry(got.Lifetime)}
	return with, nil
}

func (g *google) bring(ctx context.Context, f googleFile) (authcode.Tokens, error) {
	if f.Type == googleUser {
		return authcode.Request(ctx, g.asker.http, googleToken, authcode.Client{ID: f.ClientID, Secret: f.ClientSecret}, authcode.Refresh(f.RefreshToken))
	}
	if _, err := endpoint.Parse(f.TokenAddress); err != nil {
		return authcode.Tokens{}, err
	}
	assertion, err := f.assertion(g.asker.now())
	if err != nil {
		return authcode.Tokens{}, err
	}
	return authcode.Request(ctx, g.asker.http, f.TokenAddress, authcode.Client{}, url.Values{"grant_type": {jwtGrant}, "assertion": {assertion}})
}

// assertion is what a service account asks for a token with, signed with its key.
func (f googleFile) assertion(now time.Time) (string, error) {
	block, _ := pem.Decode([]byte(f.Key))
	if block == nil {
		return "", errors.New("the service account has no private key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return "", fmt.Errorf("read the private key of the service account: %w", err)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return "", errors.New("the private key of the service account is not one of RSA")
	}
	header, err := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": f.KeyID})
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(map[string]any{
		"iss": f.Email, "scope": googleScope, "aud": f.TokenAddress, "iat": now.Unix(), "exp": now.Add(jwtLifetime).Unix(),
	})
	if err != nil {
		return "", err
	}
	text := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(claims)
	sum := sha256.Sum256([]byte(text))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", fmt.Errorf("sign with the key of the service account: %w", err)
	}
	return text + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}
