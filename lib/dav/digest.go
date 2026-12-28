package dav

import (
	"context"
	"crypto/md5" //nolint:gosec // RFC 7616 servers that know nothing newer ask for it
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
)

const (
	schemeBasic  = "Basic"
	schemeDigest = "Digest"
	qopAuth      = "auth"
	sessSuffix   = "-SESS"
)

// digestHashes are the hashes Digest signs in with, the strongest first.
var digestHashes = [...]struct {
	name string
	make func() hash.Hash
}{
	{"SHA-256", sha256.New},
	{"MD5", md5.New},
}

// errDigest is a server that asks for a Digest this package cannot
// answer.
var errDigest = errors.New("the server asks for a digest of a kind that is not known")

// Digest signs in with a digest of the password (RFC 7616), so that the
// password itself is never sent. The first request goes without, to be
// challenged.
type Digest struct {
	username string
	password Secret
	random   io.Reader

	mu    sync.Mutex
	asked *digestChallenge
	count uint32
}

// digestChallenge is what a server asks to be answered.
type digestChallenge struct {
	realm, nonce, opaque string
	// algorithm is as the server wrote it, "" when it did not.
	algorithm string
	hash      func() hash.Hash
	session   bool
	// counted is a server that has requests counted, with qop=auth.
	counted bool
}

// NewDigest signs username in with password, and takes its nonces from
// random.
func NewDigest(username string, password Secret, random io.Reader) *Digest {
	return &Digest{username: username, password: password, random: random}
}

// Refused implements Authorizer: it remembers the strongest challenge.
func (d *Digest) Refused(_ context.Context, challenges []string) (bool, error) {
	asked, err := strongest(parseChallenges(challenges))
	if asked == nil || err != nil {
		return false, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.asked, d.count = asked, 0
	return true, nil
}

// strongest is the Digest challenge with the strongest hash, nil when
// there is no Digest challenge.
func strongest(challenges []challenge) (*digestChallenge, error) {
	var best *digestChallenge
	rank, offered := len(digestHashes), false
	for _, c := range challenges {
		if !strings.EqualFold(c.scheme, schemeDigest) {
			continue
		}
		offered = true
		name, session := strings.CutSuffix(strings.ToUpper(c.params["algorithm"]), sessSuffix)
		if name == "" {
			name = "MD5"
		}
		qop, stated := c.params["qop"]
		counted := slices.ContainsFunc(strings.Split(qop, ","), func(q string) bool { return strings.EqualFold(strings.TrimSpace(q), qopAuth) })
		if stated && !counted {
			continue
		}
		for i, h := range digestHashes[:rank] {
			if h.name == name {
				rank = i
				best = &digestChallenge{
					realm: c.params["realm"], nonce: c.params["nonce"], opaque: c.params["opaque"],
					algorithm: c.params["algorithm"], hash: h.make, session: session, counted: counted,
				}
				break
			}
		}
	}
	if offered && best == nil {
		return nil, errDigest
	}
	return best, nil
}

// Authorize implements Authorizer.
func (d *Digest) Authorize(req *http.Request) error {
	d.mu.Lock()
	asked := d.asked
	d.count++
	count := d.count
	d.mu.Unlock()
	if asked == nil {
		return nil
	}
	password, err := d.password(req.Context())
	if err != nil {
		return fmt.Errorf("the password of %s: %w", d.username, err)
	}
	defer clear(password)
	nonce := make([]byte, 16)
	if _, err := io.ReadFull(d.random, nonce); err != nil {
		return fmt.Errorf("a nonce for %s: %w", d.username, err)
	}
	req.Header.Set("Authorization", asked.answer(digestAnswer{
		username: d.username, password: password, method: req.Method, uri: req.URL.RequestURI(),
		nonce: hex.EncodeToString(nonce), count: count,
	}))
	return nil
}

// digestAnswer is what an answer to a challenge is made from.
type digestAnswer struct {
	username    string
	password    []byte
	method, uri string
	nonce       string
	count       uint32
}

// answer is the Authorization header that answers c.
func (c *digestChallenge) answer(a digestAnswer) string {
	sum := func(parts ...string) string {
		h := c.hash()
		for i, p := range parts {
			if i > 0 {
				_, _ = io.WriteString(h, ":")
			}
			_, _ = io.WriteString(h, p)
		}
		return hex.EncodeToString(h.Sum(nil))
	}
	secret := sum(a.username, c.realm, string(a.password))
	if c.session {
		secret = sum(secret, c.nonce, a.nonce)
	}
	request := sum(a.method, a.uri)
	count := fmt.Sprintf("%08x", a.count)
	response := sum(secret, c.nonce, request)
	if c.counted {
		response = sum(secret, c.nonce, count, a.nonce, qopAuth, request)
	}
	var b strings.Builder
	b.WriteString(schemeDigest + " username=" + quote(a.username) + ", realm=" + quote(c.realm) + ", nonce=" + quote(c.nonce) +
		", uri=" + quote(a.uri) + ", response=" + quote(response))
	if c.algorithm != "" {
		b.WriteString(", algorithm=" + c.algorithm)
	}
	if c.opaque != "" {
		b.WriteString(", opaque=" + quote(c.opaque))
	}
	if c.counted {
		b.WriteString(", qop=" + qopAuth + ", nc=" + count)
	}
	if c.counted || c.session {
		b.WriteString(", cnonce=" + quote(a.nonce))
	}
	return b.String()
}

// quote is s as a quoted string of an HTTP header.
func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// challenge is one way to sign in that a server offers.
type challenge struct {
	scheme string
	params map[string]string
}

// parseChallenges reads WWW-Authenticate headers, each of which may hold
// several challenges (RFC 9110 section 11.6.1).
func parseChallenges(headers []string) []challenge {
	var out []challenge
	for _, h := range headers {
		for rest := h; ; {
			rest = strings.TrimLeft(rest, " \t,")
			word, after := token(rest)
			if word == "" {
				break
			}
			value, isParam := strings.CutPrefix(strings.TrimLeft(after, " \t"), "=")
			if !isParam || len(out) == 0 {
				out = append(out, challenge{scheme: word, params: map[string]string{}})
				rest = after
				continue
			}
			var text string
			text, rest = paramValue(strings.TrimLeft(value, " \t"))
			out[len(out)-1].params[strings.ToLower(word)] = text
		}
	}
	return out
}

// token splits off the word s begins with.
func token(s string) (word, rest string) {
	end := strings.IndexAny(s, " \t,=\"")
	if end < 0 {
		end = len(s)
	}
	return s[:end], s[end:]
}

// paramValue splits off the value s begins with, a word or a quoted
// string.
func paramValue(s string) (value, rest string) {
	quoted, ok := strings.CutPrefix(s, `"`)
	if !ok {
		end := strings.IndexAny(s, " \t,")
		if end < 0 {
			end = len(s)
		}
		return s[:end], s[end:]
	}
	var b strings.Builder
	for i := 0; i < len(quoted); i++ {
		switch c := quoted[i]; c {
		case '"':
			return b.String(), quoted[i+1:]
		case '\\':
			if i++; i < len(quoted) {
				b.WriteByte(quoted[i])
			}
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), ""
}
