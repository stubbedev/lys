// Package secret takes passwords, keys and tokens out of what the agents
// keep: those that the environment holds, and what looks like one.
package secret

import (
	"cmp"
	"os"
	"regexp"
	"slices"
	"strings"
)

// LeftOut stands where a secret was.
const LeftOut = "[secret left out]"

// shortest is how long a value must be to be taken for a secret: a shorter
// one stands in other words too.
const shortest = 8

// parts are the words in the name of a variable that holds a secret.
var parts = []string{
	"KEY", "APIKEY", "TOKEN", "SECRET", "SECRETS", "PASSWORD", "PASSWD", "PASS", "PASSPHRASE", "PAT", "AUTH", "CREDENTIAL", "CREDENTIALS", "COOKIE", "DSN",
}

// patterns are what secrets look like. What the first group holds stays.
var patterns = []*regexp.Regexp{
	regexp.MustCompile(`()-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?(?:-----END [A-Z ]*PRIVATE KEY-----|\z)`),
	regexp.MustCompile(`()\b(?:sk|rk|pk)[-_](?:[A-Za-z0-9]+[-_])*[A-Za-z0-9_-]{20,}`),
	regexp.MustCompile(`()\b(?:gh[opsur]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|glpat-[A-Za-z0-9_-]{16,}|xox[abeoprs]-[A-Za-z0-9-]{10,}|npm_[A-Za-z0-9]{30,}|hf_[A-Za-z0-9]{20,})`),
	regexp.MustCompile(`()\b(?:AKIA|ASIA)[A-Z0-9]{16}\b`),
	regexp.MustCompile(`()\bAIza[A-Za-z0-9_-]{30,}`),
	regexp.MustCompile(`()\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]*`),
	regexp.MustCompile(`(\b[a-z][a-z0-9+.-]*://[^\s/:@]*:)[^\s/@]+@`),
	regexp.MustCompile(`(?i)(\bbearer\s+)[A-Za-z0-9._~+/=-]{16,}`),
	regexp.MustCompile(`(?i)((?:password|passwd|passphrase|secret|token|api[_-]?key|access[_-]?key)["']?\s*[:=]\s*["']?)[^\s"',;]{8,}`),
}

// Scrubber takes secrets out of texts.
type Scrubber struct{ values []string }

// New knows the secrets that env holds.
func New(env []string) Scrubber {
	var s Scrubber
	for _, v := range env {
		name, value, _ := strings.Cut(v, "=")
		if len(value) < shortest || !slices.ContainsFunc(strings.Split(strings.ToUpper(name), "_"), func(part string) bool { return slices.Contains(parts, part) }) {
			continue
		}
		if _, err := os.Lstat(value); err == nil {
			continue
		}
		s.values = append(s.values, value)
	}
	slices.SortFunc(s.values, func(a, b string) int { return cmp.Or(cmp.Compare(len(b), len(a)), cmp.Compare(a, b)) })
	return s
}

// Scrub is text without its secrets, and whether it had any.
func (s Scrubber) Scrub(text string) (string, bool) {
	out := text
	for _, v := range s.values {
		out = strings.ReplaceAll(out, v, LeftOut)
	}
	for _, p := range patterns {
		out = p.ReplaceAllStringFunc(out, func(found string) string {
			kept := p.FindStringSubmatch(found)[1]
			if strings.HasPrefix(found[len(kept):], "[secret") {
				return found
			}
			if strings.HasSuffix(found, "@") && kept != "" && strings.Contains(kept, "://") {
				return kept + LeftOut + "@"
			}
			return kept + LeftOut
		})
	}
	return out, out != text
}

// Holds reports a text that has one of the secrets of the environment in it.
func (s Scrubber) Holds(text []byte) bool {
	return slices.ContainsFunc(s.values, func(v string) bool { return strings.Contains(string(text), v) })
}
