package main

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	ownSection    = "prefix(<component>)"
	upstreamPaths = "third_party/"
)

type config struct {
	Formatters map[string]any `yaml:"formatters"`
}

func disagreement(module string, configs map[string][]byte) error {
	if len(configs) == 0 {
		return errors.New("no component carries a " + configName)
	}
	components := slices.Sorted(maps.Keys(configs))
	shared := make(map[string]map[string]any, len(components))
	var errs []error
	for _, component := range components {
		section, err := normalized(module, component, configs[component])
		if err != nil {
			errs = append(errs, fmt.Errorf("%s/%s: %w", component, configName, err))
			continue
		}
		shared[component] = section
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	first := components[0]
	for _, component := range components[1:] {
		if reflect.DeepEqual(shared[first], shared[component]) {
			continue
		}
		errs = append(errs, differs(component, shared[component], first, shared[first]))
	}
	return errors.Join(errs...)
}

func normalized(module, component string, src []byte) (map[string]any, error) {
	var c config
	if err := yaml.Unmarshal(src, &c); err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	if c.Formatters == nil {
		return nil, errors.New("has no formatters section")
	}
	if err := replaceOwnSection(c.Formatters, "prefix("+module+"/"+component+")"); err != nil {
		return nil, err
	}
	if err := dropUpstreamPaths(c.Formatters); err != nil {
		return nil, err
	}
	return c.Formatters, nil
}

func replaceOwnSection(section map[string]any, own string) error {
	settings, _ := section["settings"].(map[string]any)
	gci, _ := settings["gci"].(map[string]any)
	sections, _ := gci["sections"].([]any)
	i := slices.Index(sections, any(own))
	if i < 0 {
		return fmt.Errorf("gci's sections %v have no %s, the component's own imports", sections, own)
	}
	sections[i] = ownSection
	return nil
}

func dropUpstreamPaths(section map[string]any) error {
	exclusions, _ := section["exclusions"].(map[string]any)
	paths, _ := exclusions["paths"].([]any)
	for _, p := range paths {
		if s, ok := p.(string); !ok || !strings.HasPrefix(s, upstreamPaths) {
			return fmt.Errorf("formatters exclude %v, which is no upstream code under %s", p, upstreamPaths)
		}
	}
	delete(exclusions, "paths")
	return nil
}

func differs(component string, section map[string]any, reference string, referenceSection map[string]any) error {
	got, err := yaml.Marshal(section)
	if err != nil {
		return fmt.Errorf("render %s/%s's formatters: %w", component, configName, err)
	}
	want, err := yaml.Marshal(referenceSection)
	if err != nil {
		return fmt.Errorf("render %s/%s's formatters: %w", reference, configName, err)
	}
	return fmt.Errorf("%s/%s formats differently from %s/%s beyond its own gci prefix and its %s exclusions, so golangci-lint fmt answers differently depending on the directory it runs from; with the prefix as %s and those exclusions dropped, %s has\n%s%s has\n%s",
		component, configName, reference, configName, upstreamPaths, ownSection, component, got, reference, want)
}
