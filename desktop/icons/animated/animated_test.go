package animated

import (
	"bytes"
	"image"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources"
	"github.com/stubbedev/lys/lib/gpa"
	"github.com/stubbedev/lys/lib/icons/iconname"
	"github.com/stubbedev/lys/lib/render"
)

func TestCommittedIconsAreAFreshRun(t *testing.T) {
	src := BundledSources()
	for _, f := range Families() {
		want, err := f.Render(src)
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join("..", "..", "resources", resources.IconsDir, f.FileName()))
		if err != nil {
			t.Fatalf("%s is not committed: %v (run just desktop::generate)", f.FileName(), err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s differs from a fresh run of its recipe: run just desktop::generate", f.FileName())
		}
	}
}

func TestRenderIsDeterministic(t *testing.T) {
	for _, f := range Families() {
		a, err := f.Render(BundledSources())
		if err != nil {
			t.Fatal(err)
		}
		b, _ := f.Render(BundledSources())
		if !bytes.Equal(a, b) {
			t.Errorf("%s renders differently twice", f.Name)
		}
	}
}

func coverage(img *image.RGBA) []byte {
	out := make([]byte, 0, len(img.Pix)/4)
	for i := 3; i < len(img.Pix); i += 4 {
		out = append(out, img.Pix[i])
	}
	return out
}

func TestEveryStateDrawsItsOwnPicture(t *testing.T) {
	const px = 32
	for _, f := range Families() {
		t.Run(f.Name, func(t *testing.T) {
			data, err := f.Render(BundledSources())
			if err != nil {
				t.Fatal(err)
			}
			if !gpa.IsStateful(data) {
				t.Fatal("not a stateful GTK icon")
			}
			for _, w := range render.StrokeWeights() {
				everyStateDrawsItsOwnPicture(t, f, data, px, w)
			}
		})
	}
}

func everyStateDrawsItsOwnPicture(t *testing.T, f Family, data []byte, px int, w render.StrokeWeight) {
	t.Helper()
	ic, err := render.LoadStatefulSVG(data, px, px, w)
	if err != nil {
		t.Fatal(err)
	}
	st := ic.Stateful()
	if got := st.States(); !slices.Equal(got, stateNames(f.States)) {
		t.Fatalf("declared states = %v, want %v", got, f.States)
	}
	p := render.NewIconPlayer(st, 0)
	p.SetSettled(true)
	dst := image.NewRGBA(image.Rect(0, 0, px, px))
	var pictures [][]byte
	for i, s := range f.States {
		n, err := st.StateNamed(string(s))
		if err != nil {
			t.Fatal(err)
		}
		p.SetState(st, n, time.Duration(i+1))
		p.Draw(st, dst, 0, render.RGBA(255, 255, 255, 255))
		pic := coverage(dst)
		if !slices.ContainsFunc(pic, func(a byte) bool { return a > 0 }) {
			t.Errorf("state %s draws nothing", s)
		}
		for j, prev := range pictures {
			if visiblyDiffering(prev, pic) < minVisibleDifference {
				t.Errorf("%s: states %s and %s draw the same picture", w, f.States[j], s)
			}
		}
		pictures = append(pictures, pic)
	}
}

const minVisibleDifference = 6

func visiblyDiffering(a, b []byte) int {
	n := 0
	for i := range a {
		if d := int(a[i]) - int(b[i]); d > 64 || d < -64 {
			n++
		}
	}
	return n
}

func stateNames(in []config.IconState) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = string(s)
	}
	return out
}

func TestOnlyPassingStatesLoop(t *testing.T) {
	passing := []config.IconState{config.WifiAcquiring, config.WiredAcquiring, config.BluetoothSearching, config.TreemanPreparing, config.TreemanTearingDown, config.TreemanTearingDownPreparing, config.TreemanFailedPreparing, config.TreemanFailedTearingDown, config.TreemanFailedTearingDownPreparing}
	for _, s := range config.VpnMarkable {
		passing = append(passing, s.MarkedBy(config.VpnMarkConnecting))
	}
	for _, f := range Families() {
		for i, l := range f.Layers {
			if l.Loop == nil {
				continue
			}
			for _, s := range l.States {
				if !slices.Contains(passing, s) {
					t.Errorf("%s layer %d loops in %q, a state that can last: it would repaint every frame", f.Name, i, s)
				}
			}
		}
	}
}

const testSource = `<?lys-format 4?>
<svg width='16' height='16' xmlns:gpa='https://www.gtk.org/grappa' gpa:version='1'>
  <metadata>
    <svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 16 16'>
      <path d='M8.00 2.00L8.00 6.00' fill='none' stroke='rgb(0,0,0)' stroke-width='1.33' stroke-linecap='round' stroke-linejoin='round' stroke-miterlimit='4.00'/>
      <path d='M2.00 2.00L14.00 2.00L14.00 14.00Z' fill='none' stroke='rgb(0,0,0)' stroke-width='1.33' stroke-linecap='round' stroke-linejoin='round' stroke-miterlimit='4.00'/>
    </svg>
  </metadata>
</svg>`

func testSources(files map[string]string) *Sources {
	fsys, art := fstest.MapFS{}, fstest.MapFS{}
	for name, body := range files {
		if name, ok := strings.CutPrefix(name, "art:"); ok {
			art[path.Join(artDir, artExportDir, name+".svg")] = &fstest.MapFile{Data: []byte(body)}
			continue
		}
		fsys["icons/"+iconname.Symbolic(sourcePrefix+name)+".svg"] = &fstest.MapFile{Data: []byte(body)}
	}
	return &Sources{fsys: fsys, dir: "icons", cache: map[string][]sourceStroke{}, artFS: art, art: map[string]map[string]sourceStroke{}}
}

func TestRenderWritesTheRecipe(t *testing.T) {
	f := Family{
		Name: "ld-test-animated-symbolic", States: []config.IconState{"off", "on"}, Initial: "off",
		Layers: []Layer{
			track(s("ray", 0), []config.IconState{"off", "on"}),
			lit(s("ray", 0), []config.IconState{"on"}, drawn(FromHub, stagger)),
			looping(s("ray", 0), []config.IconState{"on"}, pulse),
		},
	}
	got, err := f.Render(testSources(map[string]string{"ray": testSource}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"gpa:version='1'", "gpa:state-names='off on' gpa:state='off'",
		"stroke-opacity='0.35'",
		"gpa:transition-type='animate' gpa:transition-duration='260ms' gpa:transition-easing='ease-out' gpa:transition-delay='70ms' gpa:origin='1'",
		"gpa:animation-type='automatic' gpa:animation-direction='in-out' gpa:animation-duration='550ms' gpa:animation-repeat='indefinite'",
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
	if _, err := render.LoadStatefulSVG(got, 16, 16, render.StrokeRegular); err != nil {
		t.Fatalf("the output does not load: %v", err)
	}
}

func TestRenderWritesOpaqueOnlyOnOpaqueLayers(t *testing.T) {
	on := []config.IconState{"on"}
	f := Family{
		Name: "ld-test-animated-symbolic", States: on, Initial: "on",
		Layers: []Layer{
			cut(s("ray", 0), on),
			{Stroke: s("ray", 1), States: on, Dim: true, Opaque: true},
		},
	}
	got, err := f.Render(testSources(map[string]string{"ray": testSource}))
	if err != nil {
		t.Fatal(err)
	}
	paths := strings.Split(string(got), "<path ")[1:]
	if len(paths) != 2 || strings.Contains(paths[0], "lys:opaque") || !strings.Contains(paths[1], "stroke-opacity='0.35'\n        gpa:stroke='foreground' gpa:states='on' lys:opaque='true'") {
		t.Fatalf("want only the second path opaque:\n%s", got)
	}
	if _, err := render.LoadStatefulSVG(got, 16, 16, render.StrokeRegular); err != nil {
		t.Fatalf("the output does not load: %v", err)
	}
}

func TestRenderRejects(t *testing.T) {
	on := []config.IconState{"on"}
	src := testSources(map[string]string{"ray": testSource, "filled": strings.Replace(testSource, " stroke-width='1.33'", "", 1)})
	for _, tc := range []struct {
		name string
		f    Family
		want string
	}{
		{"initial not declared", Family{Name: "x", States: on, Initial: "off", Layers: []Layer{cut(s("ray", 0), on)}}, `initial state "off"`},
		{"unknown layer state", Family{Name: "x", States: on, Initial: "on", Layers: []Layer{cut(s("ray", 0), []config.IconState{"off"})}}, `state "off", which the family does not declare`},
		{"state shows nothing", Family{Name: "x", States: []config.IconState{"on", "off"}, Initial: "on", Layers: []Layer{cut(s("ray", 0), on)}}, `state "off" shows no stroke`},
		{"duplicate state", Family{Name: "x", States: []config.IconState{"on", "on"}, Initial: "on", Layers: []Layer{cut(s("ray", 0), on)}}, `declared twice`},
		{"layer in no state", Family{Name: "x", States: on, Initial: "on", Layers: []Layer{cut(s("ray", 0), on), cut(s("ray", 0), nil)}}, `layer 1 is in no state`},
		{"loop without duration", Family{Name: "x", States: on, Initial: "on", Layers: []Layer{looping(s("ray", 0), on, &Loop{Direction: InOut})}}, `loops with no duration`},
		{"missing icon", Family{Name: "x", States: on, Initial: "on", Layers: []Layer{cut(s("nope", 0), on)}}, `ld-nope-symbolic.svg`},
		{"stroke out of range", Family{Name: "x", States: on, Initial: "on", Layers: []Layer{cut(s("ray", 2), on)}}, `ray has 2 strokes, no stroke 2`},
		{"filled source", Family{Name: "x", States: on, Initial: "on", Layers: []Layer{cut(s("filled", 0), on)}}, `path 0 is filled, not stroked`},
		{"hub of a closed path", Family{Name: "x", States: on, Initial: "on", Layers: []Layer{lit(s("ray", 1), on, drawn(FromHub, 0))}}, `no two ends to grow from`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.f.Render(src)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}
