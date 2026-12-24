package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const containerScript = "../../scripts/container.sh"

// The variables that choose tests.
const (
	testPackages = "LYS_TEST_PACKAGES"
	testRun      = "LYS_TEST_RUN"
	testSkip     = "LYS_TEST_SKIP"
	testArgs     = "LYS_TEST_ARGS"
)

// stub is a directory with a script for each program in bodies.
func stub(t *testing.T, bodies map[string]string) string {
	t.Helper()
	bin := t.TempDir()
	for name, body := range bodies {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return bin
}

// dockerArgs is what container.sh hands docker to run a recipe under env,
// with git, nix and docker stubbed.
func dockerArgs(t *testing.T, env []string, args ...string) []string {
	t.Helper()
	asked := filepath.Join(t.TempDir(), "asked")
	bin := stub(t, map[string]string{
		"git":    `echo /src`,
		"nix":    `echo /nix/store/x`,
		"docker": `printf '%s\n' "$@" > "$ASKED"`,
	})
	run := exec.Command("bash", append([]string{containerScript}, args...)...)
	run.Env = append(env, "PATH="+bin+":"+os.Getenv("PATH"), "TMPDIR="+t.TempDir(), "ASKED="+asked)
	if out, err := run.CombinedOutput(); err != nil {
		t.Fatalf("container.sh %v: %v\n%s", args, err, out)
	}
	text, err := os.ReadFile(asked)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(text)), "\n")
}

func forwards(args []string, name string) bool {
	at := slices.Index(args, name)
	return at > 0 && args[at-1] == "-e"
}

func TestAContainerGetsTheChoiceOfTests(t *testing.T) {
	names := []string{testPackages, testRun, testSkip, testArgs}
	var env []string
	for _, name := range names {
		env = append(env, name+"=x")
	}
	set := dockerArgs(t, append(env, "LYS_FRAMECOST=1", "LYS_OTHER=1"), "--forward", "LYS_FRAMECOST", "wm", "test", "1g")
	unset := dockerArgs(t, nil, "--forward", "LYS_FRAMECOST", "wm", "test", "1g")
	for _, name := range append(names, "LYS_FRAMECOST") {
		if !forwards(set, name) {
			t.Errorf("a container does not get $%s: %q", name, set)
		}
		if slices.Contains(unset, name) {
			t.Errorf("a container gets $%s, which is not set: %q", name, unset)
		}
	}
	if slices.Contains(set, "LYS_OTHER") {
		t.Errorf("a container gets $LYS_OTHER, which nothing forwards: %q", set)
	}
}
