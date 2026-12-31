package settings

import (
	"regexp"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/authchallenge"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// secretText is a secret that the config file names by the variable that holds
// it, after the scheme of a header that has one.
var secretText = regexp.MustCompile(`^([A-Za-z]+ )?\$\{([A-Za-z_][A-Za-z0-9_]*)\}$`)

const bearer = "Bearer "

func variableText(scheme, name string) string { return scheme + "${" + name + "}" }

// variables are the names of the variables of the session, never what they hold.
func (h host) variables() []string {
	var out []string
	for _, pair := range h.environ() {
		if name, _, ok := strings.Cut(pair, "="); ok && validVariableName(name) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// secretChoice has a secret come from a variable. What the config file holds as
// plain text is kept, and only said to be there.
type secretChoice struct {
	*choiceControl
	scheme func() string
}

// newSecretChoice edits the secret at s, which a header with a scheme gives
// after it.
func newSecretChoice(k *kit, s slot[string], scheme func() string) *secretChoice {
	c := &secretChoice{scheme: scheme}
	c.choiceControl = newChoiceControl(k, unsetWhileEmpty(s), closedChoice{unset: locale.T().Get("settings-agents-secret-none"), options: c.offers(k, s.shown()), live: true})
	c.root.claim(c)
	return c
}

func (c *secretChoice) offers(k *kit, held string) []choice {
	scheme := c.scheme()
	names := k.host.variables()
	was := secretText.FindStringSubmatch(held)
	if was != nil {
		scheme = was[1]
	}
	out := make([]choice, 0, len(names)+1)
	switch {
	case held == "":
	case was == nil:
		out = append(out, choice{value: held, label: locale.T().Get("settings-agents-secret-hidden")})
	case !slices.Contains(names, was[2]):
		out = append(out, choice{value: held, label: was[2]})
	}
	for _, name := range names {
		out = append(out, choice{value: variableText(scheme, name), label: name})
	}
	return out
}

func (c *secretChoice) refresh() { c.setOptions(c.offers(c.k, c.slot.shown())) }

// unsetWhileEmpty is s with no text read as no value.
func unsetWhileEmpty(s slot[string]) slot[string] {
	out := s
	out.read = func() (string, bool, error) {
		text, set, err := s.lookup()
		return text, set && text != "", err
	}
	return out
}

// secretPairs are secrets by names that are not: the variables of a program, or
// the headers of an address.
type secretPairs struct {
	addKey, nameKey string
	names           func(k *kit) []string
	valid           func(name string) bool
	scheme          func(name string) string
	// value is the secret that a name just given suggests, "" for none.
	value func(k *kit, name string) string
}

var programVariables = secretPairs{
	addKey: "settings-agents-env-add", nameKey: "settings-agents-env-name",
	names: func(k *kit) []string { return k.host.variables() }, valid: validVariableName, scheme: func(string) string { return "" },
	value: func(k *kit, name string) string {
		if slices.Contains(k.host.variables(), name) {
			return variableText("", name)
		}
		return ""
	},
}

var addressHeaders = secretPairs{
	addKey: "settings-agents-header-add", nameKey: "settings-agents-header-name",
	names: func(*kit) []string { return []string{authchallenge.Answer, "X-API-Key"} }, valid: regexp.MustCompile("^[A-Za-z0-9_-]+$").MatchString,
	scheme: func(name string) string {
		if strings.EqualFold(name, authchallenge.Answer) {
			return bearer
		}
		return ""
	},
	value: func(*kit, string) string { return "" },
}

func (s secretPairs) spec() listSpec[pair] {
	spec := mapSpec(func(k *kit, p pair, changed func() error) listItem[pair] { return newSecretItem(k, s, p, changed) }, s.valid)
	spec.addKey = s.addKey
	spec.encode = encodePairs(func(p pair) bool { return s.valid(p[0]) && p[1] != "" })
	return spec
}

// secretNameW is the room the name of a secret has beside where it comes from,
// which stands under it where there is less.
const secretNameW = 160

type secretItem struct {
	onBox
	name, value string
	names       *choiceEditor
	secret      *secretChoice
}

func (i *secretItem) itemValue() pair { return pair{i.name, i.value} }

func newSecretItem(k *kit, spec secretPairs, p pair, changed func() error) *secretItem {
	t := locale.T()
	i := &secretItem{name: p[0], value: p[1]}
	i.root = rootBox{gapBox(widget.Column), owned{i}}
	i.names = newChoiceEditor(k, stringSlot(&i.name, func() error {
		if i.value == "" {
			i.value = spec.value(k, i.name)
		}
		err := changed()
		i.secret.refresh()
		return err
	}), choiceSpec{list: fixed(spec.names(k)...), free: true})
	i.names.entry.root.SetPlaceholder(t.Get(spec.nameKey))
	i.names.entry.root.SetAccessibleName(t.Get(spec.nameKey))
	i.names.root.SetSizeRequest(k.px(secretNameW), 0)
	i.secret = newSecretChoice(k, stringSlot(&i.value, changed), func() string { return spec.scheme(i.name) })
	i.secret.filling()
	i.secret.SetAccessibleName(t.Get("settings-agents-secret-from"))
	i.root.Append(newReflow(widget.Current().Spacing).add(&i.names.root, true, widget.AlignCenter).add(&i.secret.root, true, widget.AlignCenter), false)
	return i
}
