package sigv4

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/mediatype"
)

var (
	suiteKeys  = Keys{ID: "AKIDEXAMPLE", Secret: "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY"}
	suiteScope = Scope{Region: "us-east-1", Service: "service"}
	suiteTime  = time.Date(2015, 8, 30, 12, 36, 0, 0, time.UTC)
)

func request(t *testing.T, method, url, body string) *http.Request {
	t.Helper()
	r, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestTheSignaturesAreThoseOfTheSuite signs requests of AWS's own test suite of
// Signature Version 4.
func TestTheSignaturesAreThoseOfTheSuite(t *testing.T) {
	for name, tc := range map[string]struct {
		method, url, contentType, body string
		want                           string
	}{
		"get-vanilla":                      {method: http.MethodGet, url: "https://example.amazonaws.com/", want: "SignedHeaders=host;x-amz-date, Signature=5fa00fa31553b73ebf1942676e86291e8372ff2a2260956d9b8aae1d763fbf31"},
		"get-vanilla-query-order-key-case": {method: http.MethodGet, url: "https://example.amazonaws.com/?Param2=value2&Param1=value1", want: "SignedHeaders=host;x-amz-date, Signature=b97d918cfa904a5beff61c982a1b6f458b799221646efd99d3219ec94cdf2500"},
		"post-x-www-form-urlencoded": {
			method: http.MethodPost, url: "https://example.amazonaws.com/", contentType: mediatype.Form, body: "Param1=value1",
			want: "SignedHeaders=content-type;host;x-amz-date, Signature=ff11897932ad3f4e8b18135d722051e5ac45fc38421b1da7b9d196a0fe09473a",
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := request(t, tc.method, tc.url, tc.body)
			if tc.contentType != "" {
				r.Header.Set("Content-Type", tc.contentType)
			}
			Sign(r, []byte(tc.body), suiteKeys, suiteScope, suiteTime)
			if got, want := r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20150830/us-east-1/service/aws4_request, "+tc.want; got != want {
				t.Errorf("signed\n%s\nwant\n%s", got, want)
			}
		})
	}
}

func TestAPathIsSignedAsItIsSentAndEncodedOnceMore(t *testing.T) {
	r := request(t, http.MethodPost, "https://example.amazonaws.com/model/arn%3Aaws:x%2Fclaude-v1:0/converse-stream", "")
	if got, want := path(r.URL), "/model/arn%253Aaws%3Ax%252Fclaude-v1%3A0/converse-stream"; got != want {
		t.Errorf("the path is signed as %s, want %s", got, want)
	}
}

func TestASessionTokenIsSentAndSigned(t *testing.T) {
	r := request(t, http.MethodGet, "https://example.amazonaws.com/", "")
	r.Header.Set("X-Other", "not signed")
	keys := suiteKeys
	keys.Session = "token"
	Sign(r, nil, keys, suiteScope, suiteTime)
	if r.Header.Get("X-Amz-Security-Token") != "token" || !strings.Contains(r.Header.Get("Authorization"), "SignedHeaders=host;x-amz-date;x-amz-security-token,") {
		t.Errorf("signed %v", r.Header)
	}
}
