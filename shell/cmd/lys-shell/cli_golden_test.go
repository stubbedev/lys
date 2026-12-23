package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/buildinfo"
	"github.com/stubbedev/lys/shell/internal/cli"
)

func runCaptured(t *testing.T, color bool, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(args, cli.Output{
		Stdout: &out, Stderr: &errOut, StdoutColor: color, StderrColor: color,
	})
	return out.String(), errOut.String(), code
}

func TestHelpMatchesGoldens(t *testing.T) {
	files, err := filepath.Glob("testdata/cli/help/*.txt")
	if err != nil || len(files) == 0 {
		t.Fatalf("no help goldens: %v", err)
	}
	for _, file := range files {
		base := strings.TrimSuffix(filepath.Base(file), ".txt")
		mode, path, _ := strings.Cut(base, "_")
		var args []string
		if path != "ROOT" {
			args = strings.Split(path, "_")
		}
		flag := "--help"
		if mode == "short" {
			flag = "-h"
		}
		t.Run(base, func(t *testing.T) {
			want, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			stdout, stderr, code := runCaptured(t, false, append(args, flag)...)
			if code != 0 || stderr != "" {
				t.Fatalf("code %d stderr %q", code, stderr)
			}
			if stdout != string(want) {
				t.Errorf("lys-shell %s %s\n--- got\n%s\n--- want\n%s", path, flag, stdout, want)
			}
		})
	}
}

// golden is one captured invocation: its args, exit code, and streams.
type golden struct {
	args           []string
	code           int
	stdout, stderr string
}

func readGolden(t *testing.T, file string) golden {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(raw), "{{ version }}", buildinfo.Version())
	head, rest, _ := strings.Cut(text, "\n")
	g := golden{args: strings.Fields(strings.TrimPrefix(head, "args:"))}
	codeLine, rest, _ := strings.Cut(rest, "\n")
	g.code, err = strconv.Atoi(strings.TrimPrefix(codeLine, "code: "))
	if err != nil {
		t.Fatalf("%s: code line %q", file, codeLine)
	}
	rest = strings.TrimPrefix(rest, "--- stdout\n")
	g.stdout, g.stderr, _ = strings.Cut(rest, "--- stderr\n")
	return g
}

func TestParseErrorsMatchGoldens(t *testing.T) {
	files, err := filepath.Glob("testdata/cli/errors/*.txt")
	if err != nil || len(files) == 0 {
		t.Fatalf("no error goldens: %v", err)
	}
	for _, file := range files {
		g := readGolden(t, file)
		t.Run(strings.Join(g.args, " "), func(t *testing.T) {
			stdout, stderr, code := runCaptured(t, false, g.args...)
			if code != g.code {
				t.Errorf("exit code %d, want %d", code, g.code)
			}
			if stdout != g.stdout {
				t.Errorf("stdout\n--- got\n%s\n--- want\n%s", stdout, g.stdout)
			}
			if stderr != g.stderr {
				t.Errorf("stderr\n--- got\n%s\n--- want\n%s", stderr, g.stderr)
			}
		})
	}
}

func TestColoredOutputMatchesGoldens(t *testing.T) {
	files, err := filepath.Glob("testdata/cli/tty/*.txt")
	if err != nil || len(files) == 0 {
		t.Fatalf("no tty goldens: %v", err)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		head, want, _ := strings.Cut(string(raw), "\n")
		args := strings.Fields(strings.TrimPrefix(head, "args:"))
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			stdout, stderr, _ := runCaptured(t, true, args...)
			if got := stdout + stderr; got != want {
				t.Errorf("--- got\n%q\n--- want\n%q", got, want)
			}
		})
	}
}
