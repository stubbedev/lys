package dav

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// The example of RFC 7616 section 3.9.1, whose cnonce is the only thing
// that is not told by the server.
func TestADigestIsTheOneOfTheRFC(t *testing.T) {
	const (
		nonce  = "7ypf/xlj9XXwfDPEoM4URrv/xwf94BcCAzFZH4GiTo0v"
		cnonce = "f2/wE4q74E6zIJEtWaHKaf5wv/H5QzzpXusqGemxURZJ"
		realm  = "http-auth@example.org"
	)
	header := `Digest realm="` + realm + `", qop="auth, auth-int", algorithm=ALG, nonce="` + nonce + `", opaque="FQhe/qaU925kfnzjCev0ciny7QMkPqMAFRtzCUYo5tdS"`
	for algorithm, want := range map[string]string{
		"SHA-256": "753927fa0e85d155564e2e272a28d1802ca10daf4496794697cf8db5856cb6c1",
		"MD5":     "8ca523f5e9506fed4657c9700eebdbec",
	} {
		asked, err := strongest(parseChallenges([]string{strings.Replace(header, "ALG", algorithm, 1)}))
		if err != nil {
			t.Fatal(err)
		}
		got := asked.answer(digestAnswer{username: "Mufasa", password: []byte("Circle of Life"), method: http.MethodGet, uri: "/dir/index.html", nonce: cnonce, count: 1})
		for _, part := range []string{`response="` + want + `"`, "algorithm=" + algorithm, "nc=00000001", "qop=auth", `username="Mufasa"`} {
			if !strings.Contains(got, part) {
				t.Errorf("%s: %s, want %s in it", algorithm, got, part)
			}
		}
	}
}

func TestTheStrongestChallengeIsAnswered(t *testing.T) {
	const md5, sha, sess = `Digest realm="r", nonce="1", algorithm=MD5`, `Digest realm="r", nonce="2", algorithm=SHA-256`, `Digest realm="r", nonce="3", algorithm=md5-sess, qop="auth"`
	for _, tc := range []struct {
		name    string
		headers []string
		nonce   string
		err     error
	}{
		{"none", nil, "", nil},
		{"basic alone", []string{`Basic realm="r"`}, "", nil},
		{"one", []string{md5}, "1", nil},
		{"two headers", []string{md5, sha}, "2", nil},
		{"two in one header", []string{sha + ", " + md5}, "2", nil},
		{"a session", []string{sess}, "3", nil},
		{"no algorithm", []string{`Digest realm="r", nonce="4"`}, "4", nil},
		{"an unknown algorithm", []string{`Digest realm="r", nonce="5", algorithm=SHA-1`}, "", errDigest},
		{"an unknown protection", []string{`Digest realm="r", nonce="6", qop="auth-int"`}, "", errDigest},
	} {
		got, err := strongest(parseChallenges(tc.headers))
		nonce := ""
		if got != nil {
			nonce = got.nonce
		}
		if nonce != tc.nonce || !errors.Is(err, tc.err) {
			t.Errorf("%s: the challenge %q, %v; want %q, %v", tc.name, nonce, err, tc.nonce, tc.err)
		}
	}
}

func TestChallengesAreParsed(t *testing.T) {
	for in, want := range map[string][]challenge{
		"":      nil,
		"Basic": {{"Basic", map[string]string{}}},
		`Basic realm="a, \"b\"" , Digest nonce = x,qop="auth"`: {
			{"Basic", map[string]string{"realm": `a, "b"`}}, {"Digest", map[string]string{"nonce": "x", "qop": "auth"}},
		},
		`Digest realm="cut`: {{"Digest", map[string]string{"realm": "cut"}}},
	} {
		if got := parseChallenges([]string{in}); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %v, want %v", in, got, want)
		}
	}
}

func FuzzParseChallenges(f *testing.F) {
	for _, s := range []string{`Basic realm="a"`, `Digest a=b, c="d\`, "=", `"`, ",,x=,="} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for _, c := range parseChallenges([]string{s}) {
			if c.scheme == "" || c.params == nil {
				t.Fatalf("%q: %+v", s, c)
			}
		}
	})
}

// A password goes to a server that asks for a digest once as Basic, over
// a connection it may cross, and never again.
func TestAPasswordTurnsToDigestWhenBasicIsNotOffered(t *testing.T) {
	secret := func(context.Context) ([]byte, error) { return []byte("pw"), nil }
	scheme := func(a Authorizer) string {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://dav.example.org/", nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Authorize(req); err != nil {
			t.Fatal(err)
		}
		return req.Header.Get("Authorization")
	}
	p := NewPassword("ada", secret, bytes.NewReader(make([]byte, 64)))
	if got, want := scheme(p), "Basic "+base64.StdEncoding.EncodeToString([]byte("ada:pw")); got != want {
		t.Fatalf("at first %q, want %q", got, want)
	}
	if again, err := p.Refused(t.Context(), []string{`Basic realm="r"`, `Digest realm="r", nonce="n"`}); again || err != nil {
		t.Fatalf("a password Basic was refused for is tried again: %v %v", again, err)
	}
	if again, err := p.Refused(t.Context(), []string{`Digest realm="r", nonce="n"`}); !again || err != nil {
		t.Fatalf("a digest is not tried: %v %v", again, err)
	}
	if got := scheme(p); !strings.HasPrefix(got, "Digest ") || strings.Contains(got, "pw") {
		t.Fatalf("after the challenge %q", got)
	}
}
