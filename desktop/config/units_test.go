package config

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n/settingslocale"
)

// formerLengths sets each length of time by the key it had before its name
// said the unit.
const formerLengths = `animations:
  duration: 210
  enter-duration: 220
  exit-duration: 230
  interaction-duration: 240
  ui-duration: 250
  osd: {enter-duration: 260, exit-duration: 270}
osd:
  duration: 1500
wallpaper:
  cycling-interval-mins: 42
modules:
  bitwarden: {clipboard-clear: 11}
  idle-inhibit: {startup-duration: 12}
  nightlight: {transition-duration: 13}
  notifications: {popup-duration: 1400}
`

var lengthsNow = map[string]int64{
	"animations.duration-ms":                    210,
	"animations.enter-duration-ms":              220,
	"animations.exit-duration-ms":               230,
	"animations.interaction-duration-ms":        240,
	"animations.ui-duration-ms":                 250,
	"animations.osd.enter-duration-ms":          260,
	"animations.osd.exit-duration-ms":           270,
	"osd.duration-ms":                           1500,
	"wallpaper.cycling-interval-minutes":        42,
	"modules.bitwarden.clipboard-clear-seconds": 11,
	"modules.idle-inhibit.startup-minutes":      12,
	"modules.nightlight.transition-minutes":     13,
	"modules.notifications.popup-duration-ms":   1400,
}

func TestALengthOfTimeIsStillReadByItsFormerKey(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "config.yaml", formerLengths)
	var svc *Service
	out := logged(t, func() { svc = Load(dir, DiscardDiagnostics) })
	for path, want := range lengthsNow {
		if got, ok := PathValue(svc.Value(), path); !ok || got != want {
			t.Errorf("%s = %v, want %d", path, got, want)
		}
	}
	if !strings.Contains(out, "deprecated config key osd.duration; replace with canonical osd.duration-ms") {
		t.Errorf("log = %q, want the new name of osd.duration", out)
	}
}

func TestSettingALengthOfTimeReplacesItsFormerKey(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "config.yaml", "osd:\n  duration: 1500\n")
	overlay := writeFile(t, dir, "runtime.yaml", "osd:\n  duration: 1600\n")
	svc := Load(dir, DiscardDiagnostics)
	if got, _ := PathValue(svc.Value(), "osd.duration-ms"); got != int64(1600) {
		t.Fatalf("osd.duration-ms = %v, want what runtime.yaml has under the former key", got)
	}
	if err := svc.SetByPath("osd.duration-ms", int64(1700)); err != nil {
		t.Fatal(err)
	}
	if got, _ := PathValue(svc.Value(), "osd.duration-ms"); got != int64(1700) {
		t.Errorf("osd.duration-ms = %v after it was set to 1700", got)
	}
	if err := svc.Save(); err != nil {
		t.Fatal(err)
	}
	if text, err := os.ReadFile(overlay); err != nil || strings.Contains(string(text), "duration:") {
		t.Errorf("runtime.yaml = %q, %v; want the former key gone", text, err)
	}
	if _, err := svc.ResetByPath("osd.duration-ms"); err != nil {
		t.Fatal(err)
	}
	if got, _ := PathValue(svc.Value(), "osd.duration-ms"); got != int64(1500) {
		t.Errorf("osd.duration-ms = %v once unset, want the config file's", got)
	}
}

// lengthOfTime is a description of a number that counts units of time.
var lengthOfTime = regexp.MustCompile(`(?i)\b(in (milliseconds|ms|seconds|minutes)|duration in ms|how many (seconds|minutes)|after this many seconds)\b`)

var timeUnits = []string{"ms", "seconds", "minutes", "hours", "days"}

func TestTheKeyOfALengthOfTimeNamesItsUnit(t *testing.T) {
	var schema struct {
		Defs map[string]struct {
			Properties map[string]struct {
				Description string `json:"description"`
			} `json:"properties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal([]byte(GenerateSchema(settingslocale.English)), &schema); err != nil {
		t.Fatal(err)
	}
	lengths := 0
	for name, def := range schema.Defs {
		for key, property := range def.Properties {
			doc := property.Description
			if first, _, _ := strings.Cut(doc, "\n\n"); !lengthOfTime.MatchString(first) {
				continue
			}
			lengths++
			if unit := key[strings.LastIndex(key, "-")+1:]; !slices.Contains(timeUnits, unit) {
				t.Errorf("%s.%s is a length of time (%q) without its unit", name, key, doc)
			}
		}
	}
	if lengths < len(lengthsNow) {
		t.Errorf("found %d lengths of time in the schema, fewer than the test knows", lengths)
	}
}
