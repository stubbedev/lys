package config

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/config"
)

type settings interface {
	List(ctx context.Context, under string) ([]Setting, error)
	Get(ctx context.Context, path string) (Setting, error)
	Set(ctx context.Context, path, value string) (Change, error)
	Reset(ctx context.Context, path string) (Reset, error)
	ResetAll(context.Context) error
}

func onFiles(report config.DiagnosticSink) op.Service[settings] {
	return op.Service[settings]{
		Name: locale.Key("config-service"),
		Dial: func(context.Context) (settings, error) {
			dir, err := config.Dir(os.Getenv)
			if err != nil {
				return nil, err
			}
			return load(dir, report), nil
		},
	}
}

type files struct {
	config *config.Service
	report config.DiagnosticSink
	// found is what the config service reports and report has not told yet.
	found []config.Diagnostic
}

// load reports what is wrong with the files.
func load(dir string, report config.DiagnosticSink) *files {
	f := &files{report: report}
	f.config = config.Load(dir, func(d config.Diagnostic) { f.found = append(f.found, d) })
	f.tell()
	return f
}

// tell reports what was found, and answers with it.
func (f *files) tell() []string {
	var problems []string
	for _, d := range f.found {
		f.report(d)
		problems = append(problems, d.Error())
	}
	f.found = nil
	return problems
}

func (f *files) at(path string) (Setting, error) {
	value, err := f.config.Setting(path)
	if err != nil {
		return Setting{}, err
	}
	return Setting{Path: value.Path(), Value: value, Source: f.config.Source(path).String()}, nil
}

func (f *files) shown(path string) (Setting, error) {
	s, err := f.at(path)
	s.Value = s.Value.Masked()
	return s, err
}

func (f *files) List(_ context.Context, under string) ([]Setting, error) {
	var settings []Setting
	for _, path := range config.LeafPaths() {
		if under != "" && path != under && !strings.HasPrefix(path, under+".") {
			continue
		}
		s, err := f.shown(path)
		if err != nil {
			return nil, err
		}
		settings = append(settings, s)
	}
	if len(settings) == 0 {
		return nil, locale.Fail("config-error-no-section", locale.Str("name", strconv.Quote(under)))
	}
	return settings, nil
}

func (f *files) Get(_ context.Context, path string) (Setting, error) {
	s, err := f.at(path)
	if err != nil {
		return Setting{}, err
	}
	if !s.Value.IsSet() {
		return Setting{}, locale.Fail("config-error-not-set", locale.Str("path", s.Path))
	}
	return s, nil
}

// Set reports what it left out of a section. Why a value is refused is the
// error, and is not reported as well.
func (f *files) Set(_ context.Context, path, value string) (Change, error) {
	if err := f.config.Override(path, config.ParseSetting(path, value)); err != nil {
		f.found = nil
		return Change{}, err
	}
	problems := f.tell()
	s, err := f.shown(path)
	return Change{Setting: s, Problems: problems}, err
}

func (f *files) Reset(_ context.Context, path string) (Reset, error) {
	cleared, err := f.config.DropOverride(path)
	if err != nil {
		return Reset{}, err
	}
	problems := f.tell()
	s, err := f.shown(path)
	if _, unknown := errors.AsType[*config.InvalidFieldError](err); cleared && unknown {
		return Reset{Path: path, Problems: problems, Cleared: true}, nil
	}
	return Reset{Setting: s, Problems: problems, Cleared: cleared}, err
}

func (f *files) ResetAll(context.Context) error { return f.config.ResetAllRuntime() }
