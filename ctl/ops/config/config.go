// Package config is the operations on the desktop's settings: the
// config file, and the overrides on top of it that a program sets.
package config

import (
	"context"
	"encoding/json/jsontext"
	"fmt"
	"strconv"
	"strings"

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
		Summary: "The settings of the desktop",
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
	{Label: "Setting", Value: func(s Setting) op.Value { return op.Text(s.Path) }},
	{Label: "Value", Value: func(s Setting) op.Value { return op.Text(s.Value.Inline()) }},
	{Label: "Set by", Value: func(s Setting) op.Value {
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
		Summary: "List the settings with their values and what set them",
		Help:    "A setting is as the desktop ships it (default), set by the config file (config), or overridden on top of it (runtime). API keys and the header values of an AI provider are hidden.",
		Params: func(p *listParams) []op.Param {
			return []op.Param{op.OptionalArg("under", &p.Under, "Only the settings of this section").Completing(sectionCandidates)}
		},
		Run:  func(ctx context.Context, s settings, p listParams) ([]Setting, error) { return s.List(ctx, p.Under) },
		View: settingFields.Table("There are no such settings.", nil),
	})
}

type pathParams struct{ Path string }

func get(on op.Service[settings]) op.Operation {
	return op.New(on, op.Spec[settings, pathParams, Setting]{
		Verb: "get", Effect: op.Read,
		Summary: "Print the value of a setting or of a whole section",
		Help:    "What it prints, config set takes back.",
		Examples: []op.Example{
			{Args: "bar.location", Does: "print where the bar is"},
			{Args: "modules.clock", Does: "print all of the clock's settings"},
		},
		Params: func(p *pathParams) []op.Param {
			return []op.Param{op.Arg("path", &p.Path, "The setting or the section").Completing(anyCandidates)}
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
		Summary: "Override a setting on top of the config file",
		Help:    "A setting that holds text takes the value as it is, and any other takes it as YAML. A running shell follows at once.",
		Examples: []op.Example{
			{Args: "bar.location bottom", Does: "move the bar"},
			{Args: "modules.clock -", Does: "set the section that standard input holds"},
		},
		Params: func(p *setParams) []op.Param {
			return []op.Param{
				op.Arg("path", &p.Path, "The setting or the section").Completing(settingCandidates),
				op.Arg("value", &p.Value, "The value, as get prints it").OrStdin().Completing(func(context.Context) ([]op.Candidate, error) {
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
		Summary: "Drop the override of a setting",
		Help:    "What the config file says applies again, or else the default.",
		Params: func(p *pathParams) []op.Param {
			return []op.Param{op.Arg("path", &p.Path, "The setting").Completing(settingCandidates)}
		},
		Run: func(ctx context.Context, s settings, p pathParams) (Reset, error) { return s.Reset(ctx, p.Path) },
		View: func(r Reset) op.Document {
			switch {
			case !r.Cleared:
				return op.Answer(op.Text(r.Path), op.Text("not overridden").In(op.Muted))
			case !r.Value.IsSet():
				return op.Answer(op.Text(r.Path), op.Text("dropped"))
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
		Summary: "Drop every override",
		Help:    "The config file is left as it is.",
		Confirm: func(op.None) string { return "Drop every setting that was changed outside the config file?" },
		Run: func(ctx context.Context, s settings, _ op.None) (AllReset, error) {
			return AllReset{Cleared: true}, s.ResetAll(ctx)
		},
		View: func(AllReset) op.Document { return op.Answer(op.Text("Every override"), op.Text("dropped")) },
	})
}

type Section struct {
	Path    string `json:"path"`
	Summary string `json:"summary"`
}

func sections(on op.Service[settings]) op.Operation {
	fields := op.Fields[Section]{
		{Label: "Section", Value: func(s Section) op.Value { return op.Text(s.Path) }},
		{Label: "What it is", Value: func(s Section) op.Value { return op.Text(s.Summary) }},
	}
	return op.New(on, op.Spec[settings, op.None, []Section]{
		Verb: "sections", Effect: op.Read, Public: true,
		Summary: "List the sections that the settings are in",
		Run: func(context.Context, settings, op.None) ([]Section, error) {
			held := config.Sections()
			sections := make([]Section, len(held))
			for i, s := range held {
				sections[i] = Section(s)
			}
			return sections, nil
		},
		View: fields.Table("There are no sections.", nil),
	})
}

type Default struct {
	Path  string         `json:"path,omitempty"`
	Value config.Setting `json:"value"`
}

func defaults(on op.Service[settings]) op.Operation {
	return op.New(on, op.Spec[settings, pathParams, Default]{
		Verb: "default", Effect: op.Read, Public: true,
		Summary: "Print what a setting is until it is set",
		Help:    "Without PATH it is every setting, as a config file that changes nothing.",
		Examples: []op.Example{
			{Args: "bar.location", Does: "print where the bar is until it is moved"},
			{Args: "> config.yaml.example", Does: "keep every setting with its default in a file"},
		},
		Params: func(p *pathParams) []op.Param {
			return []op.Param{op.OptionalArg("path", &p.Path, "The setting or the section").Completing(anyCandidates)}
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
				return Default{}, fmt.Errorf("%s has no default", value.Path())
			}
			return Default{Path: value.Path(), Value: value}, nil
		},
		View: func(d Default) op.Document { return asText(d.Value) },
	})
}

func schemaOf(on op.Service[settings]) op.Operation {
	return op.New(on, op.Spec[settings, op.None, jsontext.Value]{
		Verb: "schema", Effect: op.Read,
		Summary: "Print the JSON Schema of the config file",
		Help:    "An editor checks and completes the file with it. The shell keeps a copy beside the file, as schema.json.",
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
		candidates[i] = op.Candidate{Value: s.Path, Help: s.Summary}
	}
	return candidates, nil
}

func settingCandidates(context.Context) ([]op.Candidate, error) {
	paths := config.LeafPaths()
	candidates := make([]op.Candidate, len(paths))
	for i, path := range paths {
		meta, _ := config.Field(path)
		candidates[i] = op.Candidate{Value: path, Help: meta.Type}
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
