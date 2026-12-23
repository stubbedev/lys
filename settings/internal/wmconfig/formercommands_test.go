package wmconfig

import (
	"reflect"
	"testing"
)

const (
	formerBinds = `# mine
gaps:
  inner: 2 # small
binds:
  - {chord: SUPER + Print, action: exec lys-shell screenshot region}
  - {chord: SUPER + V, action: exec lys-shell media next spotify, description: lys-shell logout}
submaps:
  shots:
    - {chord: O, action: exec lys-shell screenshot output}
`
	currentBinds = `# mine
gaps:
  inner: 3 # small
binds:
  - action: exec lysctl capture region
    chord: SUPER + Print
  - action: exec lys-shell media next spotify
    chord: SUPER + V
    description: lys-shell logout
submaps:
  shots:
    - action: exec lysctl capture output
      chord: O
`
)

func TestTheOverridesAreReadWithWhatTookOverAFormerCommand(t *testing.T) {
	f, config, runtime := openIn(t, &tools{})
	write(t, config, formerBinds, 0o644)
	write(t, runtime, formerBinds, 0o644)
	got, err := f.Overrides()
	if err != nil {
		t.Fatal(err)
	}
	want, err := Tree([]byte(currentBinds))
	if err != nil {
		t.Fatal(err)
	}
	want["gaps"] = map[string]any{"inner": 2}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("read %v, want %v", got, want)
	}
	if got := read(t, runtime); got != formerBinds {
		t.Errorf("reading wrote %q", got)
	}
	person, err := Tree([]byte(formerBinds))
	if err != nil {
		t.Fatal(err)
	}
	if tree, _, err := f.Read(); err != nil || !reflect.DeepEqual(tree, person) {
		t.Errorf("the config file reads as %v %v, want what is in it", tree, err)
	}
}

func TestTheNextChangeWritesWhatTookOverAFormerCommand(t *testing.T) {
	s := &tools{}
	f, config, runtime := openIn(t, s)
	write(t, config, formerBinds, 0o644)
	write(t, runtime, formerBinds, 0o644)
	if _, err := f.Apply(setGaps); err != nil {
		t.Fatal(err)
	}
	if got := read(t, runtime); got != currentBinds {
		t.Errorf("wrote %q, want %q", got, currentBinds)
	}
	if got := read(t, config); got != formerBinds {
		t.Errorf("the config file changed: %q", got)
	}
	if len(s.checked) != 1 || s.checked[0] != currentBinds || s.reloads != 1 {
		t.Errorf("checked %q and reloaded %d times, want one of each", s.checked, s.reloads)
	}
}

func TestNoFormerCommandIsWritten(t *testing.T) {
	f, _, runtime := openIn(t, &tools{})
	if _, err := f.Apply([]Edit{{Path: []string{"binds"}, Value: []any{map[string]any{"chord": "O", "action": "exec lys-shell screenshot output"}}}}); err != nil {
		t.Fatal(err)
	}
	if got, want := read(t, runtime), "binds:\n  - action: exec lysctl capture output\n    chord: O\n"; got != want {
		t.Errorf("wrote %q, want %q", got, want)
	}
}
