package cli_test

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
)

func TestANounTakesTheOptionsOfTheProgramItStandsInFor(t *testing.T) {
	squeezed := func(out string) clitest.Outcome {
		return clitest.Outcome{Status: 17, Out: out, Err: "squeezed"}
	}
	for argv, want := range map[string]clitest.Outcome{
		"lysctl fruit -press hard --help": squeezed(`lysctl fruit ["-press" "hard" "--help"] pulp`),
		"lysctl fruit -help":              squeezed(`lysctl fruit ["-help"] pulp`),
		"juicer":                          squeezed(`juicer [] pulp`),
		"/home/me/bin/juicer list -h fig": squeezed(`juicer ["list" "-h" "fig"] pulp`),
		"/usr/bin/lysctl fruit add fig":   {Out: "1\n"},
		"blender fruit add fig --count 3": {Out: "3\tmany\n"},
		"lysctl fruit add -5":             {Out: "1\n"},
	} {
		if got := (clitest.Console{Words: fruitWords(), Input: "pulp"}).RunAs(demo(fullBasket()), strings.Fields(argv)...); got != want {
			t.Errorf("%s: got %+v, want %+v", argv, got, want)
		}
	}
}

func TestAnOptionOfTheNounIsNotTheOtherPrograms(t *testing.T) {
	alone := demo(fullBasket())
	alone.Compat = nil
	for _, tc := range []struct {
		args   string
		noun   bool
		status int
	}{
		{args: "fruit -h", noun: true},
		{args: "fruit --help", noun: true},
		{args: "fruit", noun: true},
		{args: "fruit -", noun: true, status: 2},
		{args: "nut -press", noun: true, status: 2},
		{args: "-press", noun: true, status: 2},
		{args: "fruit -press", status: 2},
	} {
		noun := alone
		if tc.noun {
			noun = demo(fullBasket())
		}
		if got := script().Run(noun, strings.Fields(tc.args)...); got.Status != tc.status || strings.Contains(got.Err, "squeezed") {
			t.Errorf("%s: %+v, want status %d of lysctl itself", tc.args, got, tc.status)
		}
	}
}
