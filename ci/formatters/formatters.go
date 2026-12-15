package main

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"go.yaml.in/yaml/v3"
)

type config struct {
	Formatters map[string]any `yaml:"formatters"`
}

func disagreement(configs map[string][]byte) error {
	if len(configs) == 0 {
		return errors.New("no " + configName)
	}
	names := slices.Sorted(maps.Keys(configs))
	shared := make(map[string]map[string]any, len(names))
	var errs []error
	for _, name := range names {
		section, err := formatters(configs[name])
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
			continue
		}
		shared[name] = section
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	first := names[0]
	for _, name := range names[1:] {
		if reflect.DeepEqual(shared[first], shared[name]) {
			continue
		}
		errs = append(errs, differs(name, shared[name], first, shared[first]))
	}
	return errors.Join(errs...)
}

func formatters(src []byte) (map[string]any, error) {
	var c config
	if err := yaml.Unmarshal(src, &c); err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	if c.Formatters == nil {
		return nil, errors.New("has no formatters section")
	}
	return c.Formatters, nil
}

func differs(name string, section map[string]any, reference string, referenceSection map[string]any) error {
	got, err := yaml.Marshal(section)
	if err != nil {
		return fmt.Errorf("render %s's formatters: %w", name, err)
	}
	want, err := yaml.Marshal(referenceSection)
	if err != nil {
		return fmt.Errorf("render %s's formatters: %w", reference, err)
	}
	return fmt.Errorf("%s formats differently from %s, so golangci-lint fmt answers differently depending on the directory it runs from; %s has\n%s%s has\n%s",
		name, reference, name, got, reference, want)
}
