// Package translate asks a LibreTranslate server to translate text: one
// POST to its /translate endpoint, as its API documents it, sent only
// when asked and only to an address nothing crosses in the clear.
package translate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/shell/service/endpoint"
)

// Limits on what is sent and read back.
const (
	// MaxTextBytes bounds the text sent: a launcher query, or a
	// selection, is short.
	MaxTextBytes = 16 << 10
	// maxReplyBytes bounds a reply read: a translation of MaxTextBytes
	// with room for the JSON around it.
	maxReplyBytes = 256 << 10
	// requestTimeout stops a server that does not answer.
	requestTimeout = 20 * time.Second
)

// Language is a language code the server translates into: ISO 639 (`de`),
// with a region or script (`pt-BR`, `zh-Hans`).
type Language string

var languagePattern = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z]{2,4})?$`)

// ParseLanguage reads code as a Language.
func ParseLanguage(code string) (Language, bool) {
	if !languagePattern.MatchString(code) {
		return "", false
	}
	return Language(code), true
}

// Translation is a translated text and the language the server took the
// original for, "" when it did not say.
type Translation struct {
	Text     string
	Detected string
}

// Client is a LibreTranslate server.
type Client struct {
	endpoint *url.URL
	apiKey   string
	http     *http.Client
}

// New is the server at address, https or http on this machine, asked
// with apiKey ("" for none) through client.
func New(address, apiKey string, client *http.Client) (*Client, error) {
	base, err := endpoint.Parse(address)
	if err != nil {
		return nil, fmt.Errorf("translation server: %w", err)
	}
	return &Client{endpoint: base.JoinPath("translate"), apiKey: apiKey, http: client}, nil
}

// request is the /translate request's JSON body.
type request struct {
	Q      string `json:"q"`
	Source string `json:"source"`
	Target string `json:"target"`
	Format string `json:"format"`
	APIKey string `json:"api_key,omitempty"`
}

// reply is a /translate reply's JSON body: the translation, or the
// error the server names.
type reply struct {
	TranslatedText   *string `json:"translatedText"`
	DetectedLanguage *struct {
		Language string `json:"language"`
	} `json:"detectedLanguage"`
	Error string `json:"error"`
}

// Translate translates text into target, the source language detected
// by the server.
func (c *Client) Translate(ctx context.Context, text string, target Language) (Translation, error) {
	if text == "" {
		return Translation{}, errors.New("translate: no text")
	}
	if len(text) > MaxTextBytes {
		return Translation{}, fmt.Errorf("translate: %d bytes of text, at most %d are sent", len(text), MaxTextBytes)
	}
	body, err := json.Marshal(request{Q: text, Source: "auto", Target: string(target), Format: "text", APIKey: c.apiKey}) //nolint:gosec // the API takes its key in the body, sent only to an https or local server
	if err != nil {
		return Translation{}, fmt.Errorf("translate: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint.String(), bytes.NewReader(body))
	if err != nil {
		return Translation{}, fmt.Errorf("translate through %s: %w", c.endpoint.Redacted(), err)
	}
	req.Header.Set("Content-Type", mediatype.JSON)
	req.Header.Set("Accept", mediatype.JSON)
	resp, err := c.http.Do(req)
	if err != nil {
		return Translation{}, fmt.Errorf("translate through %s: %w", c.endpoint.Redacted(), err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxReplyBytes+1))
	if err != nil {
		return Translation{}, fmt.Errorf("translate through %s: read the reply: %w", c.endpoint.Redacted(), err)
	}
	if len(raw) > maxReplyBytes {
		return Translation{}, fmt.Errorf("translate through %s: a reply past %d bytes", c.endpoint.Redacted(), maxReplyBytes)
	}
	return parseReply(c.endpoint.Redacted(), resp.StatusCode, raw)
}

// parseReply reads a reply with status: the translation, or what the
// server said went wrong.
func parseReply(server string, status int, raw []byte) (Translation, error) {
	var r reply
	if err := json.Unmarshal(raw, &r); err != nil {
		return Translation{}, fmt.Errorf("translate through %s: %s, and a reply that is no JSON: %w", server, http.StatusText(status), err)
	}
	if status != http.StatusOK {
		if r.Error == "" {
			r.Error = http.StatusText(status)
		}
		return Translation{}, fmt.Errorf("translate through %s: %d: %s", server, status, r.Error)
	}
	if r.TranslatedText == nil {
		return Translation{}, fmt.Errorf("translate through %s: a reply without translatedText", server)
	}
	t := Translation{Text: *r.TranslatedText}
	if r.DetectedLanguage != nil {
		t.Detected = r.DetectedLanguage.Language
	}
	return t, nil
}
