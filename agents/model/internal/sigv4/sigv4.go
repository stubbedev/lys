// Package sigv4 signs requests to AWS with its Signature Version 4.
package sigv4

import (
	"cmp"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/authchallenge"
	"github.com/stubbedev/lys/lib/contentline"
)

const (
	algorithm   = "AWS4-HMAC-SHA256"
	termination = "aws4_request"
	amzPrefix   = "x-amz-"
	dateHeader  = "X-Amz-Date"
	tokenHeader = "X-Amz-Security-Token" //nolint:gosec // The name of a header.
	dayLength   = len("YYYYMMDD")
)

// Keys are the credentials of an identity of AWS.
type Keys struct {
	ID, Secret string
	// Session is the token of temporary credentials, "" for lasting ones.
	Session string
}

// Scope is what a signature holds for.
type Scope struct{ Region, Service string }

// Sign signs r, whose body is body, as of now. What it signs of the headers is
// the type of the body and those of AWS, which must not change after it.
func Sign(r *http.Request, body []byte, keys Keys, scope Scope, now time.Time) {
	moment := now.UTC().Format(contentline.StampLayout)
	r.Header.Set(dateHeader, moment)
	if keys.Session != "" {
		r.Header.Set(tokenHeader, keys.Session)
	}
	names, headers := signedHeaders(r)
	canonical := strings.Join([]string{r.Method, path(r.URL), query(r.URL), headers, names, digest(body)}, "\n")
	day := moment[:dayLength]
	within := strings.Join([]string{day, scope.Region, scope.Service, termination}, "/")
	key := []byte("AWS4" + keys.Secret)
	for _, part := range []string{day, scope.Region, scope.Service, termination, strings.Join([]string{algorithm, moment, within, digest([]byte(canonical))}, "\n")} {
		key = mac(key, part)
	}
	r.Header.Set(authchallenge.Answer, algorithm+" Credential="+keys.ID+"/"+within+", SignedHeaders="+names+", Signature="+hex.EncodeToString(key))
}

func mac(key []byte, text string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(text))
	return h.Sum(nil)
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// signedHeaders are the names of the headers that are signed, and a line for
// each.
func signedHeaders(r *http.Request) (names, lines string) {
	values := map[string]string{"host": cmp.Or(r.Host, r.URL.Host)}
	for name, all := range r.Header {
		if name = strings.ToLower(name); name == "content-type" || strings.HasPrefix(name, amzPrefix) {
			trimmed := make([]string, len(all))
			for i, value := range all {
				trimmed[i] = strings.Join(strings.Fields(value), " ")
			}
			values[name] = strings.Join(trimmed, ",")
		}
	}
	var sorted []string
	for name := range values {
		sorted = append(sorted, name)
	}
	slices.Sort(sorted)
	var out strings.Builder
	for _, name := range sorted {
		out.WriteString(name + ":" + values[name] + "\n")
	}
	return strings.Join(sorted, ";"), out.String()
}

// path is the path as it is sent, encoded once more, as every service but S3
// checks it.
func path(u *url.URL) string {
	return cmp.Or(encoded(u.EscapedPath(), "/"), "/")
}

func query(u *url.URL) string {
	var out []string
	for name, values := range u.Query() {
		for _, value := range values {
			out = append(out, encoded(name, "")+"="+encoded(value, ""))
		}
	}
	slices.Sort(out)
	return strings.Join(out, "&")
}

// encoded is text with every byte percent-encoded that is neither unreserved
// nor kept.
func encoded(text, kept string) string {
	const unreserved = "-._~"
	var out strings.Builder
	for i := range len(text) {
		c := text[i]
		if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte(unreserved, c) >= 0 || strings.IndexByte(kept, c) >= 0 {
			out.WriteByte(c)
			continue
		}
		fmt.Fprintf(&out, "%%%02X", c)
	}
	return out.String()
}
