package sysfont

import (
	"context"
	"os"
	"os/exec"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font/opentype"
	"github.com/stubbedev/lys/lib/third_party/typesetting/fontscan"
	"github.com/stubbedev/lys/ui/internal/uifont"
)

// A variable face the store matched at its default instance serves a
// requested weight through its wght axis; an already-matching weight
// and a static face come back unchanged.
func TestInstantiateVariable(t *testing.T) {
	data, err := os.ReadFile("testdata/Quicksand-VF.ttf")
	if err != nil {
		t.Fatal(err)
	}
	vf, err := render.LoadFont(data)
	if err != nil {
		t.Fatal(err)
	}
	def := vf.Describe().Aspect.Weight
	bold := instantiate(vf, font.Aspect{Style: font.StyleNormal, Weight: font.WeightBold})
	if bold == vf || len(bold.Variations()) != 1 || bold.Variations()[0].Value != 700 {
		t.Errorf("bold = %v", bold.Variations())
	}
	if same := instantiate(vf, font.Aspect{Style: font.StyleNormal, Weight: def}); same != vf {
		t.Error("the described weight made an instance")
	}
	static, _ := render.NewFixtureTypeface()
	if instantiate(static, font.Aspect{Weight: font.WeightBold}) != static {
		t.Error("a static face was instanced")
	}
}

// The embedded UI faces resolve by name with nothing installed, and as
// variable fonts serve every weight through the wght axis (#194).
func TestEmbeddedUIFaces(t *testing.T) {
	for _, tc := range []struct {
		name string
		get  func() (*render.Typeface, error)
		want string
	}{{"UI", UI, uifont.Family}, {"UIMono", UIMono, uifont.MonoFamily}} {
		tf, err := tc.get()
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if tf.Family() != tc.want || !tf.HasAxis("wght") {
			t.Errorf("%s = %s (wght axis %v), want the variable %s", tc.name, tf.Family(), tf.HasAxis("wght"), tc.want)
		}
		byName, err := Best(tc.want, 14)
		if err != nil || byName != tf {
			t.Errorf("Best(%q) = %v, %v; want the embedded face", tc.want, byName, err)
		}
		medium, err := Weighted(tc.want, 14, 500, false)
		if err != nil {
			t.Fatal(err)
		}
		if vs := medium.Variations(); len(vs) != 1 || vs[0].Tag != "wght" || vs[0].Value != 500 {
			t.Errorf("%s at 500 = %v, want the wght 500 instance", tc.name, vs)
		}
	}
}

func TestTheDefaultLookScansNoFontDirectory(t *testing.T) {
	if os.Getenv("LYS_UI_SYSFONT_PROBE") == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestTheDefaultLookScansNoFontDirectory$")
		cmd.Env = append(os.Environ(), "LYS_UI_SYSFONT_PROBE=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("probe: %v\n%s", err, out)
		}
		return
	}
	face, err := UI()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UIMono(); err != nil {
		t.Fatal(err)
	}
	if _, err := Variant(face, true, false); err != nil {
		t.Fatal(err)
	}
	if _, err := Weighted(uifont.MonoFamily, 14, 500, false); err != nil {
		t.Fatal(err)
	}
	system.initMu.Lock()
	built := system.db.fm != nil
	system.initMu.Unlock()
	if built {
		t.Error("resolving the embedded families built the system font store")
	}
}

// variableStore is a store with one face installed, a variable one whose
// default weight is light.
func variableStore(t *testing.T) *store {
	t.Helper()
	data, err := os.ReadFile("testdata/Quicksand-VF.ttf")
	if err != nil {
		t.Fatal(err)
	}
	return newStore(func(context.Context) (scanned, error) {
		db := scanned{fm: fontscan.NewFontMap(quietLogger{})}
		return db, db.fm.AddFont(opentype.NewMapped(data), "testdata/Quicksand-VF.ttf", "Quicksand")
	}, func(context.Context) ([]fontscan.Footprint, error) { return nil, nil })
}

func wght(tf *render.Typeface) float32 {
	for _, v := range tf.Variations() {
		if v.Tag == "wght" {
			return v.Value
		}
	}
	return float32(tf.Describe().Aspect.Weight)
}

func TestAVariableFaceIsDrawnAtTheWeightAsked(t *testing.T) {
	s := variableStore(t)
	for _, weight := range []font.Weight{font.WeightNormal, font.WeightBold} {
		aspect := font.Aspect{Style: font.StyleNormal, Weight: weight}
		byName, err := s.lookup("Quicksand", aspect)
		if err != nil {
			t.Fatal(err)
		}
		forRune, err := s.fallbackFace([]string{"Not Installed"}, "a", aspect)
		if err != nil {
			t.Fatal(err)
		}
		for how, tf := range map[string]*render.Typeface{"by name": byName, "for a character": forRune} {
			if got := wght(tf); got != float32(weight) {
				t.Errorf("the family found %s at weight %v is drawn at %v", how, weight, got)
			}
		}
	}
}

func TestAFallbackIsDrawnAtTheWeightOfTheTextBesideIt(t *testing.T) {
	hebrew, err := os.ReadFile("../../../lib/render/testdata/NotoSansHebrew-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	base, err := render.LoadFont(hebrew)
	if err != nil {
		t.Fatal(err)
	}
	if got := wght(variableStore(t).fallback(base, nil).Face("a")); got != 400 {
		t.Errorf("beside regular text it is drawn at %v", got)
	}
}
