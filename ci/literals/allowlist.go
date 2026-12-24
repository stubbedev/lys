package main

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

const allowlistFile = "ci/literals-allowlist.json"

// apart is why a value that several packages write out is another fact in each
// of them.
type apart struct {
	Packages []string `json:"packages"`
	Reason   string   `json:"reason"`
}

type allowlist map[string]apart

func parse(text []byte) (allowlist, error) {
	var out allowlist
	if err := json.Unmarshal(text, &out, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("parse %s: %w", allowlistFile, err)
	}
	return out, nil
}

func (l allowlist) check() error {
	var errs []error
	for _, value := range slices.Sorted(maps.Keys(l)) {
		if strings.TrimSpace(l[value].Reason) == "" {
			errs = append(errs, fmt.Errorf("%s: %q gives no reason", allowlistFile, value))
		}
		if len(l[value].Packages) == 0 {
			errs = append(errs, fmt.Errorf("%s: %q names no package", allowlistFile, value))
		}
	}
	return errors.Join(errs...)
}
