package main

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

const (
	allowlistFile = "ci/literals-allowlist.json"
	backlogFile   = "ci/literals-backlog.json"
)

// apart is why a value that several packages write out is another fact in each
// of them.
type apart struct {
	Packages []string `json:"packages"`
	Reason   string   `json:"reason"`
}

type allowlist map[string]apart

// backlog is how often each package still writes out a value that it should
// import. It only shrinks.
type backlog map[string]map[string]int

func parse[T any](name string, text []byte) (T, error) {
	var out T
	if err := json.Unmarshal(text, &out, json.RejectUnknownMembers(true)); err != nil {
		return out, fmt.Errorf("parse %s: %w", name, err)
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

// owed is findings without the packages that l keeps apart.
func (l allowlist) owed(findings map[string]finding) map[string]finding {
	out := make(map[string]finding, len(findings))
	for value, f := range findings {
		at := maps.Clone(f.at)
		for _, dir := range l[value].Packages {
			delete(at, dir)
		}
		out[value] = finding{value: f.value, owners: f.owners, at: at}
	}
	return out
}

// shrunk is b without what the tree no longer owes. What it writes out anew
// stays out of it.
func (b backlog) shrunk(owed map[string]finding) backlog {
	out := backlog{}
	for value, packages := range b {
		for dir, listed := range packages {
			left := min(listed, len(owed[value].at[dir]))
			if left == 0 {
				continue
			}
			if out[value] == nil {
				out[value] = map[string]int{}
			}
			out[value][dir] = left
		}
	}
	return out
}

// text is b as its file holds it, a value on each line.
func (b backlog) text() ([]byte, error) {
	var out bytes.Buffer
	out.WriteString("{")
	for i, value := range slices.Sorted(maps.Keys(b)) {
		if i > 0 {
			out.WriteString(",")
		}
		key, err := json.Marshal(value)
		if err != nil {
			return nil, fmt.Errorf("write %q: %w", value, err)
		}
		packages, err := json.Marshal(b[value], json.Deterministic(true), jsontext.SpaceAfterColon(true), jsontext.SpaceAfterComma(true))
		if err != nil {
			return nil, fmt.Errorf("write the packages of %q: %w", value, err)
		}
		fmt.Fprintf(&out, "\n  %s: %s", key, packages)
	}
	out.WriteString("\n}\n")
	return out.Bytes(), nil
}
