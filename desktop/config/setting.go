package config

import (
	"errors"
	"slices"
	"strings"
	"sync"
)

// Setting is the value at a dot path as a person reads it: a float has
// no more digits than its field holds.
type Setting struct {
	path  string
	value any
}

// Setting is the value in effect at a dot path.
func (s *Service) Setting(path string) (Setting, error) { return settingAt(s.Config(), path) }

// DefaultSetting is the built-in default at a dot path.
func DefaultSetting(path string) (Setting, error) { return settingAt(defaultConfig(), path) }

// DefaultSettings is every built-in default.
func DefaultSettings() Setting { return Setting{value: encode(defaultConfig())} }

func settingAt(cfg *Config, path string) (Setting, error) {
	value, err := encodedAt(cfg, path)
	canonical, ok := canonicalPath(path)
	switch {
	case ok:
		return Setting{path: canonical, value: value}, nil
	case err != nil:
		return Setting{}, err
	default:
		return Setting{path: path, value: value}, nil
	}
}

// Path is the setting's dot path.
func (s Setting) Path() string { return s.path }

// IsSet is false for an optional setting without a value.
func (s Setting) IsSet() bool { return s.value != nil }

// MarshalJSON writes the value.
func (s Setting) MarshalJSON() ([]byte, error) {
	return []byte(marshalJSON(toJSONTree(shortenFloats(s.value)))), nil
}

// String is the value as text that ParseSetting reads back: a string
// bare, a section as a YAML document and a list on one line.
func (s Setting) String() string {
	if !s.IsSet() {
		return ""
	}
	if text, ok := s.value.(string); ok && ParseSetting(s.path, text) != text {
		return YAMLInline(text)
	}
	if isTable(s.value) && isEmptyTable(s.value) {
		return YAMLInline(s.value)
	}
	return FormatGetValue(s.value)
}

// Inline is the value on one line.
func (s Setting) Inline() string {
	if isTable(s.value) {
		return YAMLInline(s.value)
	}
	return s.String()
}

const (
	secretType   = "Secret"
	maskedSecret = "(hidden)"
)

// errMaskedSecret keeps a section that was read with Masked from putting the
// mask in the place of its secret.
var errMaskedSecret = errors.New(maskedSecret + " stands for the secret that is set; leave it out to keep that one")

var secretPaths = sync.OnceValue(func() []string {
	return slices.DeleteFunc(LeafPaths(), func(path string) bool {
		m, _ := Field(path)
		return m.Type != secretType
	})
})

// Masked is the setting to show where nobody asked for a secret: one
// written into the config is hidden, and the name of an environment
// variable that holds it is not.
func (s Setting) Masked() Setting {
	for _, path := range secretPaths() {
		if path == s.path {
			s.value = maskAt(s.value, nil)
		} else if below, ok := strings.CutPrefix(path, s.path+"."); ok {
			s.value = maskAt(s.value, strings.Split(below, "."))
		}
	}
	return s
}

func maskAt(v any, below []string) any {
	switch t := v.(type) {
	case string:
		if t != "" && !strings.HasPrefix(t, "$") {
			return maskedSecret
		}
	case *table:
		if child, ok := t.get(below[0]); ok {
			t = cloneTable(t)
			t.set(below[0], maskAt(child, below[1:]))
			return t
		}
	}
	return v
}

// ParseSetting reads text as a value for the setting at a dot path. A
// field that holds text takes it as it is, and any other as YAML. What
// is no YAML, or is empty or null, is left for the field to refuse.
func ParseSetting(path, text string) any {
	if m, ok := Field(path); ok && (m.Kind == FieldText || m.Kind == FieldEnum) {
		return text
	}
	if v, err := parseYAMLValue([]byte(text)); err == nil && v != nil {
		return v
	}
	return text
}

// Section is a part of the config that settings are grouped in.
type Section struct {
	Path    string
	Summary string
}

// Sections are the top-level sections and those of the bar's modules,
// in schema order.
func Sections() []Section {
	var out []Section
	for _, f := range fieldsOf(typeOf[Config]()) {
		switch {
		case f.nolayer:
		case f.typ == typeOf[ModulesConfig]():
			for _, module := range fieldsOf(f.typ) {
				out = append(out, sectionOf(module, f.key))
			}
		default:
			out = append(out, sectionOf(f, ""))
		}
	}
	return out
}

func sectionOf(f fieldInfo, parent string) Section {
	doc := schemaDoc(f.owner.Name() + "." + f.goName)
	if doc == "" {
		doc = typeDoc(f.typ)
	}
	summary, _, _ := strings.Cut(doc, "\n\n")
	return Section{Path: joinPath(parent, f.key), Summary: strings.ReplaceAll(summary, "\n", " ")}
}
