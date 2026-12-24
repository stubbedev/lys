package audio

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/desktop/i18n"
)

func inGerman(t *testing.T) clitest.Console {
	t.Helper()
	l, err := i18n.Select(locale.Assets(), []i18n.LangID{i18n.MustLangID("de")})
	if err != nil {
		t.Fatal(err)
	}
	return clitest.Console{Words: l}
}

func TestAGermanLocaleSpeaksGerman(t *testing.T) {
	german := inGerman(t)
	run := func(args ...string) clitest.Outcome {
		return german.Run(noun(clitest.Service[sound](newFakeSound())), args...)
	}
	help := run("audio", "volume", "--help")
	for _, want := range []string{"Die Lautstärke ausgeben oder einstellen", "Aufruf:", "Argumente", "Die Stufe von 0 bis 100", "Beispiele", "den Ausgang auf 50 % stellen", "Das Ergebnis als JSON ausgeben"} {
		if !strings.Contains(help.Out, want) {
			t.Errorf("the German help has no %q:\n%s", want, help.Out)
		}
	}
	if strings.Contains(help.Out, "Print or set the volume") {
		t.Errorf("the German help is in English:\n%s", help.Out)
	}
	if got, want := run("audio", "use", "Nowhere"), (clitest.Outcome{Status: 1, Err: "lysctl audio use: the fake service: kein Ausgang heißt \"Nowhere\"\n"}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got, want := run("audio", "volume", "loud"), "lysctl audio volume: LEVEL: \"loud\" ist weder eine Stufe von 0 bis 100 noch ein Schritt wie +5 oder -10\nMit „lysctl audio volume --help“ erfahren Sie, wie er verwendet wird.\n"; got.Err != want || got.Status != 2 {
		t.Errorf("got %+v, want status 2 and %q", got, want)
	}
}

func TestJSONIsTheSameInEveryLanguage(t *testing.T) {
	german := inGerman(t)
	for _, args := range [][]string{{"audio", "status", "--json"}, {"audio", "list", "--json"}, {"audio", "apps", "--json"}, {"audio", "mute", "--json"}} {
		english := clitest.Run(noun(clitest.Service[sound](newFakeSound())), args...)
		translated := german.Run(noun(clitest.Service[sound](newFakeSound())), args...)
		if english != translated || english.Out == "" {
			t.Errorf("%q: English %+v, German %+v", args, english, translated)
		}
	}
	english := clitest.Run(noun(clitest.Service[sound](newFakeSound())), "audio", "status")
	translated := german.Run(noun(clitest.Service[sound](newFakeSound())), "audio", "status")
	if english.Out == translated.Out {
		t.Errorf("what a person reads is the same in German: %q", translated.Out)
	}
}
