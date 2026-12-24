package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const testScriptPath = "../../" + testScript

func TestTheTestScriptRunsWhatTheVariablesChoose(t *testing.T) {
	bin := stub(t, map[string]string{"go": `printf '%s\n' "$@"`})
	for _, tc := range []struct {
		name string
		env  []string
		args []string
		want []string
	}{
		{"nothing chosen", nil, nil, []string{"test", "-run", "", "-skip", "", "-shuffle=on", "./..."}},
		{
			"every variable",
			[]string{testPackages + "=./a ./b/...", testRun + "=^(TestA|TestB)$", testSkip + "=TestC", testArgs + "=-v -count=1"},
			[]string{"-race"},
			[]string{"test", "-run", "^(TestA|TestB)$", "-skip", "TestC", "-v", "-count=1", "./a", "./b/...", "-race"},
		},
		{"no flags", []string{testArgs + "="}, nil, []string{"test", "-run", "", "-skip", "", "./..."}},
		{"a pattern the shell could expand", []string{testRun + "=Test*", testArgs + "=-bench=*"}, nil, []string{"test", "-run", "Test*", "-skip", "", "-bench=*", "./..."}},
		{"the recipe's own flags", nil, []string{"--default", "-count=1", "-timeout", "20m"}, []string{"test", "-run", "", "-skip", "", "-count=1", "./...", "-timeout", "20m"}},
		{"no flags of the recipe's own", nil, []string{"--default", ""}, []string{"test", "-run", "", "-skip", "", "./..."}},
		{"what the recipe always skips", nil, []string{"--skip", "OnHardware|OnASeat"}, []string{"test", "-run", "", "-skip", "OnHardware|OnASeat", "-shuffle=on", "./..."}},
		{"a skip beside it", []string{testSkip + "=TestC"}, []string{"--skip", "OnASeat"}, []string{"test", "-run", "", "-skip", "OnASeat|TestC", "-shuffle=on", "./..."}},
	} {
		run := exec.Command("bash", append([]string{testScriptPath}, tc.args...)...)
		run.Env = append(tc.env, "PATH="+bin+":"+os.Getenv("PATH"))
		out, err := run.CombinedOutput()
		if got := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n"); err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: go gets %q (%v), want %q", tc.name, got, err, tc.want)
		}
	}
	for _, option := range []string{"--skip", "--default"} {
		if out, err := exec.Command("bash", testScriptPath, option).CombinedOutput(); err == nil || !strings.Contains(string(out), "usage: "+filepath.Base(testScript)) {
			t.Errorf("%s without a value: %v, %s", option, err, out)
		}
	}
}
