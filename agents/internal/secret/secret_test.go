package secret

import (
	"strings"
	"testing"
)

func TestScrub(t *testing.T) {
	s := New([]string{"MY_API_KEY=correct horse", "DB_PASSWORD=abc", "EDITOR=longeditorname", "SSH_AUTH_SOCK=/dev/null", "MONKEYS=notasecretvalue", "A_TOKEN=correct horse battery", "BROKEN"})
	const x = LeftOut
	for in, want := range map[string]string{
		"it is correct horse battery, or correct horse.":                            "it is " + x + ", or " + x + ".",
		"abc longeditorname /dev/null notasecretvalue":                              "abc longeditorname /dev/null notasecretvalue",
		"key sk-ant-api03-" + strings.Repeat("a", 30):                               "key " + x,
		"ghp_" + strings.Repeat("a", 36) + " here":                                  x + " here",
		"AKIAABCDEFGHIJKLMNOP":                                                      x,
		"https://me:hunter2hunter2@host/x":                                          "https://me:" + x + "@host/x",
		"Authorization: Bearer abcdefghijklmnopqrst":                                "Authorization: Bearer " + x,
		`password = "hunter2hunter2"`:                                               `password = "` + x + `"`,
		"a\n-----BEGIN RSA PRIVATE KEY-----\nabc\n-----END RSA PRIVATE KEY-----\nb": "a\n" + x + "\nb",
		"-----BEGIN PRIVATE KEY-----\ncut off":                                      x,
		"the token is read from the keyring":                                        "the token is read from the keyring",
		"run task-management-tool-with-options":                                     "run task-management-tool-with-options",
		"see https://host/a:b@c":                                                    "see https://host/a:b@c",
	} {
		got, had := s.Scrub(in)
		if got != want || had != (in != want) {
			t.Errorf("%q became %q, %v, want %q", in, got, had, want)
		}
		if again, _ := s.Scrub(got); again != got {
			t.Errorf("%q became %q the second time", got, again)
		}
	}
	if !s.Holds([]byte("x correct horse y")) || s.Holds([]byte("password=hunter2hunter2")) {
		t.Error("the environment's secrets are not told from others")
	}
}
