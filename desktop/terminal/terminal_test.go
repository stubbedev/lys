package terminal

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func onlyOnPath(t *testing.T, programs ...string) string {
	t.Helper()
	bin := t.TempDir()
	for _, name := range programs {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return bin
}

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestDetectTakesTheConfiguredOneThenTheEnvironmentThenThePath(t *testing.T) {
	t.Parallel()
	bin := onlyOnPath(t, "konsole", "kitty")
	if got, err := Detect("", env(map[string]string{"PATH": bin})); err != nil || got != "kitty" {
		t.Errorf("on the path = %q, %v; want kitty, the first of the known terminals installed", got, err)
	}
	if got, err := Detect("", env(map[string]string{"PATH": onlyOnPath(t, "foot", "kitty", Default)})); err != nil || got != Default {
		t.Errorf("with every terminal installed = %q, %v; want %s", got, err, Default)
	}
	withTerminal := env(map[string]string{"PATH": bin, "TERMINAL": " myterm "})
	if got, err := Detect("", withTerminal); err != nil || got != "myterm" {
		t.Errorf("with $TERMINAL = %q, %v; want myterm", got, err)
	}
	if got, err := Detect("configured --flag", withTerminal); err != nil || got != "configured --flag" {
		t.Errorf("configured = %q, %v; want the configured command", got, err)
	}
}

func TestNoTerminalIsAnErrorNamingWhatWasLookedFor(t *testing.T) {
	t.Parallel()
	got, err := Detect(" ", env(map[string]string{"PATH": onlyOnPath(t, "not-a-terminal")}))
	none, ok := errors.AsType[*NotFoundError](err)
	if !ok || got != "" {
		t.Fatalf("with no terminal = %q, %v; want a NotFoundError and no command", got, err)
	}
	if !slices.Equal(none.Candidates, Fallbacks) {
		t.Errorf("candidates = %q, want the terminals looked for", none.Candidates)
	}
	for _, want := range []string{"launcher.terminal", "$TERMINAL", Default, "xterm", "$PATH"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("message %q does not name %s", err, want)
		}
	}
	bin := onlyOnPath(t, "xterm")
	if err := os.Mkdir(filepath.Join(bin, Default), 0o750); err != nil {
		t.Fatal(err)
	}
	if got, err := Detect("", env(map[string]string{"PATH": bin})); err != nil || got != "xterm" {
		t.Errorf("with xterm installed = %q, %v; want xterm, the directory named %s passed over", got, err, Default)
	}
}
