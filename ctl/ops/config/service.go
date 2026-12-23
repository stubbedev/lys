package config

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/config"
)

type settings interface {
	List(ctx context.Context, under string) ([]Setting, error)
	Get(ctx context.Context, path string) (Setting, error)
	Set(ctx context.Context, path, value string) (Setting, error)
	Reset(ctx context.Context, path string) (Reset, error)
	ResetAll(context.Context) error
}

func onFiles() op.Service[settings] {
	return op.Service[settings]{
		Name: "the config",
		Dial: func(context.Context) (settings, error) {
			dir, err := config.Dir(os.Getenv)
			if err != nil {
				return nil, err
			}
			return load(dir, config.StderrDiagnostics), nil
		},
	}
}

type files struct{ config *config.Service }

// load reports what is wrong with the files. What is wrong with a value
// set later is the error of setting it, and is not reported as well.
func load(dir string, report config.DiagnosticSink) files {
	loaded := config.Load(dir, func(d config.Diagnostic) { report(d) })
	report = config.DiscardDiagnostics
	return files{loaded}
}

func (f files) at(path string) (Setting, error) {
	value, err := f.config.Setting(path)
	if err != nil {
		return Setting{}, err
	}
	return Setting{Path: value.Path(), Value: value, Source: f.config.Source(path).String()}, nil
}

func (f files) shown(path string) (Setting, error) {
	s, err := f.at(path)
	s.Value = s.Value.Masked()
	return s, err
}

func (f files) List(_ context.Context, under string) ([]Setting, error) {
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
		return nil, fmt.Errorf("no section is called %q", under)
	}
	return settings, nil
}

func (f files) Get(_ context.Context, path string) (Setting, error) {
	s, err := f.at(path)
	if err != nil {
		return Setting{}, err
	}
	if !s.Value.IsSet() {
		return Setting{}, fmt.Errorf("%s is not set", s.Path)
	}
	return s, nil
}

func (f files) Set(_ context.Context, path, value string) (Setting, error) {
	if err := f.config.Override(path, config.ParseSetting(path, value)); err != nil {
		return Setting{}, err
	}
	return f.shown(path)
}

func (f files) Reset(_ context.Context, path string) (Reset, error) {
	cleared, err := f.config.DropOverride(path)
	if err != nil {
		return Reset{}, err
	}
	s, err := f.shown(path)
	return Reset{Setting: s, Cleared: cleared}, err
}

func (f files) ResetAll(context.Context) error { return f.config.ResetAllRuntime() }
