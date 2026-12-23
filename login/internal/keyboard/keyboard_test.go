package keyboard_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/locale1"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/login/internal/keyboard"
	"github.com/stubbedev/lys/login/internal/keyboard/keyboardtest"
)

func sources(t *testing.T, localed func() (xkb.Names, error), xorg, vconsole string) keyboard.Sources {
	t.Helper()
	dir := t.TempDir()
	s := keyboard.Sources{Localed: localed, Xorg: filepath.Join(dir, "00-keyboard.conf"), Vconsole: filepath.Join(dir, "vconsole.conf")}
	for path, text := range map[string]string{s.Xorg: xorg, s.Vconsole: vconsole} {
		if text == "" {
			continue
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func noLocaledFailure(t *testing.T) func(error) {
	return func(err error) { t.Errorf("localed failed: %v", err) }
}

func TestLocaledWinsOverTheFiles(t *testing.T) {
	want := xkb.Names{Model: "pc105", Layout: "de,us", Variant: "nodeadkeys,", Options: "grp:alt_shift_toggle"}
	r, err := sources(t, keyboardtest.Localed(want), `Option "XkbLayout" "fr"`, "XKBLAYOUT=gb\n").Read(noLocaledFailure(t))
	if err != nil {
		t.Fatal(err)
	}
	if r.Names != want || r.From != locale1.BusName {
		t.Errorf("read %+v from %s, want %+v from localed", r.Names, r.From, want)
	}
}

func TestAnEmptyLocaledAnswerIsTheSystemsAnswer(t *testing.T) {
	r, err := sources(t, keyboardtest.Localed(xkb.Names{}), `Option "XkbLayout" "fr"`, "").Read(noLocaledFailure(t))
	if err != nil || r.Names != (xkb.Names{}) {
		t.Errorf("read %+v, %v; want no layout, as localed says", r.Names, err)
	}
}

func TestWithoutLocaledTheXorgFileComesFirst(t *testing.T) {
	xorg := "# written by systemd-localed\nSection \"InputClass\"\n        Identifier \"system-keyboard\"\n        MatchIsKeyboard \"on\"\n        Option \"XkbLayout\" \"de,us\"\n        Option \"XkbModel\" \"pc105\"\n        Option \"XkbVariant\" \"nodeadkeys,\"\n        Option \"XkbOptions\" \"grp:alt_shift_toggle\"\nEndSection\n"
	var failed []error
	r, err := sources(t, keyboardtest.NoLocaled, xorg, "XKBLAYOUT=gb\n").Read(func(err error) { failed = append(failed, err) })
	if err != nil {
		t.Fatal(err)
	}
	if want := (xkb.Names{Model: "pc105", Layout: "de,us", Variant: "nodeadkeys,", Options: "grp:alt_shift_toggle"}); r.Names != want {
		t.Errorf("read %+v, want %+v", r.Names, want)
	}
	if len(failed) != 1 {
		t.Errorf("localed's failure was reported %d times, want once", len(failed))
	}
}

func TestWithoutLocaledOrXorgFileVconsoleConfCounts(t *testing.T) {
	r, err := sources(t, keyboardtest.NoLocaled, "", "KEYMAP=de\nXKBLAYOUT=\"de\"\nXKBVARIANT='nodeadkeys'\n# XKBOPTIONS=ctrl:nocaps\n").Read(func(error) {})
	if err != nil {
		t.Fatal(err)
	}
	if want := (xkb.Names{Layout: "de", Variant: "nodeadkeys"}); r.Names != want {
		t.Errorf("read %+v, want %+v", r.Names, want)
	}
}

func TestNothingConfiguredReadsNoLayout(t *testing.T) {
	r, err := sources(t, keyboardtest.NoLocaled, "", "KEYMAP=us\n").Read(func(error) {})
	if err != nil || r.Names != (xkb.Names{}) {
		t.Errorf("read %+v, %v; want nothing", r.Names, err)
	}
}

func TestFromLocaledReadsLocale1sNames(t *testing.T) {
	want := xkb.Names{Model: "pc105", Layout: "de,us", Variant: "nodeadkeys,", Options: "grp:alt_shift_toggle"}
	keyboardtest.ServeLocale1(t, want)
	if got, err := keyboard.FromLocaled(); err != nil || got != want {
		t.Errorf("FromLocaled = %+v, %v; want %+v", got, err, want)
	}
}

func TestFromLocaledWithoutASystemBusFails(t *testing.T) {
	keyboardtest.NoSystemBus(t)
	if got, err := keyboard.FromLocaled(); err == nil {
		t.Errorf("FromLocaled without a bus = %+v", got)
	}
}

func TestCheckRefusesWhatLysWMWouldNotStartWith(t *testing.T) {
	keyboardtest.XKBData(t)
	for _, ok := range []xkb.Names{{}, {Layout: "de"}, {Layout: "us,de", Variant: ",nodeadkeys", Options: "grp:alt_shift_toggle"}} {
		if err := keyboard.Check(ok); err != nil {
			t.Errorf("Check(%+v) = %v", ok, err)
		}
	}
	for _, bad := range []xkb.Names{{Layout: "de, us"}, {Layout: "de us"}, {Layout: "de", Variant: "a,b"}, {Model: "pc105,pc104"}, {Layout: "no-such-layout"}} {
		if err := keyboard.Check(bad); err == nil {
			t.Errorf("Check(%+v) passed", bad)
		}
	}
}
