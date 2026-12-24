// Package config is the operations on the desktop's settings: the
// config file, and the overrides on top of it that a program sets.
package config

import (
	"context"
	"encoding/json/jsontext"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/shell/schema"
)

// Noun is `lysctl config`. What is wrong with the config files goes to report.
func Noun(report config.DiagnosticSink) op.Noun { return noun(onFiles(report)) }

func noun(on op.Service[settings]) op.Noun {
	return op.Noun{
		Name:    "config",
		Area:    op.System,
		Summary: locale.Key("config-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{list(on), get(on), set(on), reset(on), resetAll(on), sections(on), defaults(on), schemaOf(on)}
		},
	}
}

type Setting struct {
	Path   string         `json:"path"`
	Value  config.Setting `json:"value"`
	Source string         `json:"source,omitempty"`
}

var settingFields = op.Fields[Setting]{
	{Label: "config-label-setting", Value: func(s Setting) op.Value { return op.Text(s.Path) }},
	{Label: "config-label-value", Value: func(s Setting) op.Value { return op.Text(s.Value.Inline()) }},
	{Label: "config-label-set-by", Value: func(s Setting) op.Value {
		if s.Source == config.SourceDefault.String() {
			return op.Text(s.Source).In(op.Muted)
		}
		return op.Text(s.Source)
	}},
}

type listParams struct{ Under string }

func list(on op.Service[settings]) op.Operation {
	return op.New(on, op.Spec[settings, listParams, []Setting]{
		Verb: "list", Effect: op.Read,
		Summary: locale.Key("config-list"),
		Help:    locale.Say("config-list-help", locale.Str("default", config.SourceDefault.String()), locale.Str("config", config.SourceConfig.String()), locale.Str("runtime", config.SourceRuntime.String())),
		Params: func(p *listParams) []op.Param {
			return []op.Param{op.OptionalArg("under", &p.Under, locale.Key("config-list-under")).Completing(sectionCandidates)}
		},
		Run:  func(ctx context.Context, s settings, p listParams) ([]Setting, error) { return s.List(ctx, p.Under) },
		View: settingFields.Table(locale.Key("config-list-empty"), nil),
	})
}

type pathParams struct{ Path string }

const pathHelp locale.Key = "config-param-path"

func get(on op.Service[settings]) op.Operation {
	return op.New(on, op.Spec[settings, pathParams, Setting]{
		Verb: "get", Effect: op.Read,
		Summary: locale.Key("config-get"),
		Help:    locale.Key("config-get-help"),
		Examples: []op.Example{
			{Args: "bar.location", Does: locale.Key("config-get-example-1")},
			{Args: "modules.clock", Does: locale.Key("config-get-example-2")},
		},
		Params: func(p *pathParams) []op.Param {
			return []op.Param{op.Arg("path", &p.Path, pathHelp).Completing(anyCandidates)}
		},
		Run: func(ctx context.Context, s settings, p pathParams) (Setting, error) {
			setting, err := s.Get(ctx, p.Path)
			if _, ok := op.ClientOf(ctx); ok {
				setting.Value = setting.Value.Masked()
			}
			return setting, err
		},
		View: func(s Setting) op.Document { return asText(s.Value) },
	})
}

func asText(s config.Setting) op.Document {
	return op.Document{op.Raw(strings.TrimSuffix(s.String(), "\n") + "\n")}
}

type setParams struct{ Path, Value string }

// Change is a setting that was changed, and what of the change had no effect.
type Change struct {
	Setting

	Problems []string `json:"problems,omitempty"`
}

func set(on op.Service[settings]) op.Operation {
	return op.New(on, op.Spec[settings, setParams, Change]{
		Verb: "set", Effect: op.Write,
		Summary: locale.Key("config-set"),
		Help:    locale.Key("config-set-help"),
		Examples: []op.Example{
			{Args: "bar.location bottom", Does: locale.Key("config-set-example-1")},
			{Args: "modules.clock -", Does: locale.Key("config-set-example-2")},
		},
		Params: func(p *setParams) []op.Param {
			return []op.Param{
				op.Arg("path", &p.Path, pathHelp).Completing(settingCandidates),
				op.Arg("value", &p.Value, locale.Key("config-set-value")).OrStdin().Completing(func(context.Context) ([]op.Candidate, error) {
					return valueCandidates(p.Path), nil
				}),
			}
		},
		Run: func(ctx context.Context, s settings, p setParams) (Change, error) {
			return s.Set(ctx, p.Path, strings.TrimSuffix(p.Value, "\n"))
		},
		View: func(c Change) op.Document { return settingAnswer(c.Setting) },
	})
}

func settingAnswer(s Setting) op.Document {
	return op.Answer(op.Text(s.Path), op.Text(s.Value.Inline()).In(op.Active))
}

type Reset struct {
	Change

	Cleared bool `json:"cleared"`
}

func reset(on op.Service[settings]) op.Operation {
	return op.New(on, op.Spec[settings, pathParams, Reset]{
		Verb: "reset", Effect: op.Write,
		Summary: locale.Key("config-reset"),
		Help:    locale.Key("config-reset-help"),
		Params: func(p *pathParams) []op.Param {
			return []op.Param{op.Arg("path", &p.Path, locale.Key("config-reset-path")).Completing(settingCandidates)}
		},
		Run: func(ctx context.Context, s settings, p pathParams) (Reset, error) { return s.Reset(ctx, p.Path) },
		View: func(r Reset) op.Document {
			switch {
			case !r.Cleared:
				return op.Answer(op.Text(r.Path), op.Message(locale.Key("config-not-overridden")).In(op.Muted))
			case !r.Value.IsSet():
				return op.Answer(op.Text(r.Path), op.Message(locale.Key("config-dropped")))
			}
			return settingAnswer(r.Setting)
		},
	})
}

type AllReset struct {
	Cleared bool `json:"cleared"`
}

func resetAll(on op.Service[settings]) op.Operation {
	return op.New(on, op.Spec[settings, op.None, AllReset]{
		Verb: "reset-all", Effect: op.Destructive, Public: true,
		Summary: locale.Key("config-reset-all"),
		Help:    locale.Key("config-reset-all-help"),
		Confirm: func(op.None) locale.Text { return locale.Key("config-reset-all-confirm") },
		Run: func(ctx context.Context, s settings, _ op.None) (AllReset, error) {
			return AllReset{Cleared: true}, s.ResetAll(ctx)
		},
		View: func(AllReset) op.Document {
			return op.Answer(op.Message(locale.Key("config-every-override")), op.Message(locale.Key("config-dropped")))
		},
	})
}

type Section struct {
	Path    string `json:"path"`
	Summary string `json:"summary"`
}

func sections(on op.Service[settings]) op.Operation {
	fields := op.Fields[Section]{
		{Label: "config-label-section", Value: func(s Section) op.Value { return op.Text(s.Path) }},
		{Label: "config-label-what-it-is", Value: func(s Section) op.Value { return op.Text(s.Summary) }},
	}
	return op.New(on, op.Spec[settings, op.None, []Section]{
		Verb: "sections", Effect: op.Read, Public: true,
		Summary: locale.Key("config-sections"),
		Run: func(context.Context, settings, op.None) ([]Section, error) {
			held := config.Sections()
			sections := make([]Section, len(held))
			for i, s := range held {
				sections[i] = Section(s)
			}
			return sections, nil
		},
		View: fields.Table(locale.Key("config-sections-empty"), nil),
	})
}

type Default struct {
	Path  string         `json:"path,omitempty"`
	Value config.Setting `json:"value"`
}

func defaults(on op.Service[settings]) op.Operation {
	return op.New(on, op.Spec[settings, pathParams, Default]{
		Verb: "default", Effect: op.Read, Public: true,
		Summary: locale.Key("config-default"),
		Help:    locale.Key("config-default-help"),
		Examples: []op.Example{
			{Args: "bar.location", Does: locale.Key("config-default-example-1")},
			{Args: "> config.yaml.example", Does: locale.Key("config-default-example-2")},
		},
		Params: func(p *pathParams) []op.Param {
			return []op.Param{op.OptionalArg("path", &p.Path, pathHelp).Completing(anyCandidates)}
		},
		Run: func(_ context.Context, _ settings, p pathParams) (Default, error) {
			if p.Path == "" {
				return Default{Value: config.DefaultSettings()}, nil
			}
			value, err := config.DefaultSetting(p.Path)
			if err != nil {
				return Default{}, err
			}
			if !value.IsSet() {
				return Default{}, locale.Fail("config-error-no-default", locale.Str("path", value.Path()))
			}
			return Default{Path: value.Path(), Value: value}, nil
		},
		View: func(d Default) op.Document { return asText(d.Value) },
	})
}

func schemaOf(on op.Service[settings]) op.Operation {
	return op.New(on, op.Spec[settings, op.None, jsontext.Value]{
		Verb: "schema", Effect: op.Read,
		Summary: locale.Key("config-schema"),
		Help:    locale.Key("config-schema-help"),
		Run: func(context.Context, settings, op.None) (jsontext.Value, error) {
			return jsontext.Value(schema.JSON()), nil
		},
		View: func(v jsontext.Value) op.Document { return op.Document{op.Raw(v)} },
	})
}

func sectionCandidates(context.Context) ([]op.Candidate, error) {
	sections := config.Sections()
	candidates := make([]op.Candidate, len(sections))
	for i, s := range sections {
		candidates[i] = op.Candidate{Value: s.Path, Help: locale.Verbatim(s.Summary)}
	}
	return candidates, nil
}

func settingCandidates(context.Context) ([]op.Candidate, error) {
	paths := config.LeafPaths()
	candidates := make([]op.Candidate, len(paths))
	for i, path := range paths {
		meta, _ := config.Field(path)
		candidates[i] = op.Candidate{Value: path, Help: locale.Verbatim(meta.Type)}
	}
	return candidates, nil
}

func anyCandidates(ctx context.Context) ([]op.Candidate, error) {
	sections, err := sectionCandidates(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := settingCandidates(ctx)
	return append(sections, settings...), err
}

func valueCandidates(path string) []op.Candidate {
	meta, _ := config.Field(path)
	values := meta.Variants
	if meta.Kind == config.FieldBool {
		values = []string{strconv.FormatBool(true), strconv.FormatBool(false)}
	}
	var candidates []op.Candidate
	for _, value := range values {
		if value != "" {
			candidates = append(candidates, op.Candidate{Value: value})
		}
	}
	return candidates
}
