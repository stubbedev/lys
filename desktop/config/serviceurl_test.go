package config

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/urischeme"
)

func TestAServiceIsReachedSafely(t *testing.T) {
	for text, want := range map[string]string{
		"": "", " https://search.example/web/ ": "https://search.example/web/",
		"http://localhost:8080": "http://localhost:8080", "http://127.0.0.1": "http://127.0.0.1", "http://[::1]:80": "http://[::1]:80",
	} {
		var u ServiceURL
		if err := u.UnmarshalConfig(text); err != nil || u.MarshalConfig() != want || (u.URL() == nil) != (want == "") {
			t.Errorf("%q is %v, %v", text, u.MarshalConfig(), err)
		}
	}
	for text, why := range map[string]string{
		"search.example": "not an absolute URL", urischeme.HTTPS: "not an absolute URL", "https://:443": "not an absolute URL",
		"ftp://search.example": "must use http or https", "http://search.example": "not this machine", "http://192.168.1.3": "not this machine",
	} {
		if _, err := ParseServiceURL(text); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%q: %v, want %q", text, err, why)
		}
	}
	if err := new(ServiceURL).UnmarshalConfig(7); err == nil {
		t.Error("a number is an address")
	}
}
