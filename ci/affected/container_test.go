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

// dockerArgs is what container.sh hands docker to run a recipe under env,
// with git, nix and docker stubbed.
func dockerArgs(t *testing.T, env []string, args ...string) []string {
	t.Helper()
	bin, asked := t.TempDir(), filepath.Join(t.TempDir(), "asked")
	for name, body := range map[string]string{
		"git":    `echo /src`,
		"nix":    `echo /nix/store/x`,
		"docker": `printf '%s\n' "$@" > "$ASKED"`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil { //nolint:gosec // a stub to run
			t.Fatal(err)
		}
	}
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
	names := []string{testPackages, testRun, testSkip, "LYS_TEST_ARGS"}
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
