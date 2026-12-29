package signin

import (
	"net/url"
	"strings"
	"testing"
)

func TestStands(t *testing.T) {
	const at = "https://a.example/one/two?x=1"
	for resource, want := range map[string]bool{
		"https://a.example/one/two?x=1": true, "https://a.example/one/two": true, "https://a.example/one/two/": true, "https://a.example/one": true, "https://a.example": true, "https://A.example/": true,
		"https://a.example/one/tw": false, "https://a.example/one/two/three": false, "https://a.example/one/two?x=2": false, "http://a.example/one": false, "https://b.example/one": false,
		"https://a.example:444/one": false, "https://u@a.example/one": false, "https://a.example/one#x": false, "": false, "/one": false, "a.example": false,
	} {
		u, err := url.Parse(at)
		if err != nil {
			t.Fatal(err)
		}
		if got := stands(resource, u); got != want {
			t.Errorf("%q stands: %v", resource, got)
		}
	}
	if u, _ := url.Parse("https://a.example/one/../two"); stands("https://a.example/one", u) {
		t.Error("a path that leaves the resource is in it")
	}
}

func FuzzStands(f *testing.F) {
	f.Add("https://a.example/one", "https://a.example/one/two")
	f.Fuzz(func(t *testing.T, resource, address string) {
		at, err := url.Parse(address)
		if err != nil || !stands(resource, at) {
			return
		}
		r, err := url.Parse(resource)
		if err != nil || !strings.EqualFold(r.Host, at.Host) || !strings.EqualFold(r.Scheme, at.Scheme) || !strings.HasPrefix(strings.TrimSuffix(at.EscapedPath(), "/")+"/", strings.TrimSuffix(r.EscapedPath(), "/")+"/") {
			t.Errorf("%q stands for %q", resource, address)
		}
	})
}
