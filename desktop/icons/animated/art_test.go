package animated

import (
	"bytes"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/gpa"
	"github.com/stubbedev/lys/lib/render"
)

func TestCommittedArtExportsAreStampedWithTheirSources(t *testing.T) {
	if err := checkArtExports(artDir, artExports); err != nil {
		t.Fatalf("%v\n(run just desktop::icon-art)", err)
	}
}

// copyArt is the committed art: its sources in a directory of their own
// and its exports and stamps in a map the test may edit.
func copyArt(t *testing.T) (string, fstest.MapFS) {
	t.Helper()
	dir := t.TempDir()
	exports := fstest.MapFS{}
	for _, a := range artFiles() {
		source, err := a.source(artDir)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, a.name+".svg"), source, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range append([]string{artStamps}, artExportNames(t)...) {
		file := path.Join(artDir, artExportDir, name)
		data, err := fs.ReadFile(artExports, file)
		if err != nil {
			t.Fatal(err)
		}
		exports[file] = &fstest.MapFile{Data: data}
	}
	return dir, exports
}

func artExportNames(t *testing.T) []string {
	t.Helper()
	names := make([]string, 0, len(artFiles()))
	for _, a := range artFiles() {
		names = append(names, a.name+".svg")
	}
	return names
}

func TestArtExportStampsCatch(t *testing.T) {
	stampsFile := path.Join(artDir, artExportDir, artStamps)
	exportFile := path.Join(artDir, artExportDir, "vpn-lock.svg")
	for name, tc := range map[string]struct {
		edit func(t *testing.T, dir string, exports fstest.MapFS)
		want string
	}{
		"an edited source": {
			edit: func(t *testing.T, dir string, _ fstest.MapFS) {
				src := filepath.Join(dir, "vpn-lock.svg")
				data, err := os.ReadFile(src)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(src, append(data, '\n'), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			want: "the export of vpn-lock was made from another source or other actions",
		},
		"an edited export": {
			edit: func(_ *testing.T, _ string, exports fstest.MapFS) {
				exports[exportFile].Data = append(slices.Clone(exports[exportFile].Data), ' ')
			},
			want: "the export of vpn-lock is not what inkscape wrote",
		},
		"an export left out": {
			edit: func(_ *testing.T, _ string, exports fstest.MapFS) { delete(exports, exportFile) },
			want: "the export of vpn-lock is not committed",
		},
		"an art file not stamped": {
			edit: func(_ *testing.T, _ string, exports fstest.MapFS) {
				var kept []string
				for line := range strings.Lines(string(exports[stampsFile].Data)) {
					if !strings.HasPrefix(line, "vpn-lock ") {
						kept = append(kept, line)
					}
				}
				exports[stampsFile].Data = []byte(strings.Join(kept, ""))
			},
			want: "the export of vpn-lock is not stamped",
		},
		"a stamp for no art": {
			edit: func(_ *testing.T, _ string, exports fstest.MapFS) {
				exports[stampsFile].Data = append(slices.Clone(exports[stampsFile].Data), "gone 00 00\n"...)
			},
			want: "the stamps name gone, which is no art file",
		},
		"a malformed stamp": {
			edit: func(_ *testing.T, _ string, exports fstest.MapFS) {
				exports[stampsFile].Data = append(slices.Clone(exports[stampsFile].Data), "gone 00\n"...)
			},
			want: "is not a name and two digests",
		},
		"a stamp given twice": {
			edit: func(_ *testing.T, _ string, exports fstest.MapFS) {
				data := exports[stampsFile].Data
				exports[stampsFile].Data = slices.Concat(data, data)
			},
			want: "is stamped twice",
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir, exports := copyArt(t)
			if err := checkArtExports(dir, exports); err != nil {
				t.Fatalf("the committed art before the edit: %v", err)
			}
			tc.edit(t, dir, exports)
			err := checkArtExports(dir, exports)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("checkArtExports = %v, want an error saying %q", err, tc.want)
			}
		})
	}
}

func TestEveryArtSourceIsExported(t *testing.T) {
	sources, err := filepath.Glob(filepath.Join(artDir, "*.svg"))
	if err != nil {
		t.Fatal(err)
	}
	exported := map[string]bool{}
	for _, a := range artFiles() {
		exported[a.name] = true
	}
	for _, src := range sources {
		if name := strings.TrimSuffix(filepath.Base(src), ".svg"); !exported[name] {
			t.Errorf("%s is art no export reads: list it in artFiles", src)
		}
	}
	if len(sources) != len(exported) {
		t.Errorf("%d art sources, %d exported", len(sources), len(exported))
	}
}

func TestArtActionsClearEachWeightsPen(t *testing.T) {
	a := artFile{name: "x", clearances: []clearance{{name: "lock", shapes: []string{"body", "shackle"}}}}
	got := a.actions(map[string]bool{"body": true, "shackle": true, "shackle.bold": true})
	for _, want := range []string{
		"select-all:all;object-to-path",
		"select-by-id:body,shackle;duplicate;object-set-property:stroke-width,7;object-stroke-to-path;selection-ungroup;path-union;object-set-attribute:id,lock-clearance-regular",
		"select-by-id:body,shackle.bold;duplicate;object-set-property:stroke-width,9;object-stroke-to-path;selection-ungroup;path-union;object-set-attribute:id,lock-clearance-bold",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("actions %q lack %q", got, want)
		}
	}
}

const testArt = `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">
  <g id="strokes" fill="none" stroke="#000" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
    <path id="bar" d="M 6,3 V 21"/>
    <path id="bar-right" d="M 18,3 V 21"/>
    <path id="bar.bold" d="M 6,6 V 18"/>
    <path id="hook" d="M 3,12 H 12 V 21"/>
  </g>
  <g id="tone" fill="#000" stroke="none">
    <path id="pad" d="M 3,3 H 21 V 21 H 3 Z"/>
  </g>
</svg>`

func TestArtShapesReadEachPathOnTheIconGrid(t *testing.T) {
	src := testSources(map[string]string{"art:t": testArt})
	bar, err := src.artShape("t", "bar", render.StrokeRegular)
	if err != nil {
		t.Fatal(err)
	}
	if bar.d != "M4.00 2.00L4.00 14.00" || bar.width != "1.33" || bar.cap != "round" || bar.filled() {
		t.Errorf("bar = %+v, want the 24-pixel stroke on the 16-pixel grid", bar)
	}
	bold, err := src.artShape("t", "bar", render.StrokeBold)
	if err != nil {
		t.Fatal(err)
	}
	if bold.d != "M4.00 4.00L4.00 12.00" {
		t.Errorf("bar at bold = %q, want its .bold redrawing", bold.d)
	}
	right, _ := src.artShape("t", "bar-right", render.StrokeBold)
	if right.d != "M12.00 2.00L12.00 14.00" {
		t.Errorf("a shape without a bold redrawing at bold = %q, want the shape itself", right.d)
	}
	pad, err := src.artShape("t", "pad", render.StrokeRegular)
	if err != nil {
		t.Fatal(err)
	}
	if !pad.filled() || !strings.HasPrefix(pad.d, "M2.00 2.00L14.00 2.00") {
		t.Errorf("pad = %+v, want a fill", pad)
	}
	for id, want := range map[string]bool{"bar": true, "bar-right": false, "pad": false} {
		if got, err := src.weighted("t", id); err != nil || got != want {
			t.Errorf("weighted(%s) = %v, %v, want %v", id, got, err, want)
		}
	}
}

func TestArtShapesRejects(t *testing.T) {
	for _, tc := range []struct{ name, art, id, want string }{
		{"missing shape", testArt, "nope", "has no shape #nope"},
		{"transformed group", strings.Replace(testArt, `<g id="tone"`, `<g id="tone" transform="scale(2)"`, 1), "pad", "a group is transformed"},
		{"transformed path", strings.Replace(testArt, `<path id="hook"`, `<path id="hook" transform="scale(2)"`, 1), "hook", "#hook: transformed"},
		{"path without id", strings.Replace(testArt, ` id="hook"`, ``, 1), "bar", "a path has no id"},
		{"no export", "", "bar", "read the art export"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{}
			if tc.art != "" {
				files["art:t"] = tc.art
			}
			_, err := testSources(files).artShape("t", tc.id, render.StrokeRegular)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestRenderWritesPosesFillsAndWeights(t *testing.T) {
	on, both := []config.IconState{"on"}, []config.IconState{"off", "on"}
	f := Family{
		Name: "lys-test-animated-symbolic", States: both, Initial: "off",
		Layers: []Layer{
			{Stroke: a("t", "pad"), States: both, Dim: true},
			{Stroke: a("t", "bar"), States: both, Pose: &Pose{States: on, Shape: a("t", "bar-right"), Blend: Blend{Duration: 300 * time.Millisecond, Easing: EaseInOut}}},
			{Stroke: a("t", "hook"), States: both, Pose: &Pose{States: on, Keep: 1, Blend: Blend{Duration: 200 * time.Millisecond, Delay: 50 * time.Millisecond}}},
		},
	}
	got, err := f.Render(testSources(map[string]string{"art:t": testArt}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"xmlns:lys='" + gpa.LysNamespace + "'",
		"fill='rgb(0,0,0)' stroke='none' fill-opacity='0.2'",
		"gpa:states='off on' lys:weight='regular'\n        lys:pose-states='on' lys:pose-duration='300ms' lys:pose-easing='ease-in-out'\n        lys:pose-d='M12.00 2.00L12.00 14.00'",
		"<path d='M4.00 4.00L4.00 12.00'",
		"lys:weight='bold'\n        lys:pose-states='on' lys:pose-duration='300ms' lys:pose-easing='ease-in-out'\n        lys:pose-d='M12.00 2.00L12.00 14.00'",
		"lys:pose-states='on' lys:pose-duration='200ms' lys:pose-easing='linear' lys:pose-delay='50ms' lys:pose-trim='0 0.5000'",
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
	if n := strings.Count(string(got), "<path "); n != 4 {
		t.Errorf("%d paths, want 4: the pad, the bar at each weight and the hook", n)
	}
	for _, w := range render.StrokeWeights() {
		if _, err := render.LoadStatefulSVG(got, 16, 16, w); err != nil {
			t.Errorf("the output does not load at %s: %v", w, err)
		}
	}
}

func TestRenderRejectsPoses(t *testing.T) {
	on, both := []config.IconState{"on"}, []config.IconState{"off", "on"}
	blend := Blend{Duration: time.Second}
	other := strings.Replace(testArt, `<path id="bar-right" d="M 18,3 V 21"/>`, `<path id="bar-right" d="M 18,3 V 21" stroke-width="3"/>`, 1)
	for _, tc := range []struct {
		name  string
		art   string
		layer Layer
		want  string
	}{
		{"pose where the stroke hides", testArt, Layer{Stroke: a("t", "bar"), States: on, Pose: &Pose{States: []config.IconState{"off"}, Keep: 1, Blend: blend}}, `pose is in state "off", where the stroke does not show`},
		{"pose changing nothing", testArt, Layer{Stroke: a("t", "bar"), States: both, Pose: &Pose{States: on, Blend: blend}}, "changes nothing"},
		{"pose in no time", testArt, Layer{Stroke: a("t", "bar"), States: both, Pose: &Pose{States: on, Keep: 1}}, "blends in no time"},
		{"posed loop", testArt, Layer{Stroke: a("t", "bar"), States: both, Loop: pulse, Pose: &Pose{States: on, Keep: 1, Blend: blend}}, "cannot also loop"},
		{"pose of another pen", other, Layer{Stroke: a("t", "bar"), States: both, Pose: &Pose{States: on, Shape: a("t", "bar-right"), Blend: blend}}, "not drawn with the stroke's pen"},
		{"keeping every segment", testArt, Layer{Stroke: a("t", "hook"), States: both, Pose: &Pose{States: on, Keep: 2, Blend: blend}}, "has 2 drawing segments, not more than 2"},
		{"drawing a fill", testArt, Layer{Stroke: a("t", "pad"), States: on, Motion: drawn(FromStart, 0)}, "a fill has no stroke to draw on"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := Family{Name: "x", States: both, Initial: "off", Layers: []Layer{{Stroke: a("t", "bar-right"), States: both}, tc.layer}}
			_, err := f.Render(testSources(map[string]string{"art:t": tc.art}))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestKeptLength(t *testing.T) {
	got, err := keptLength("M0 0L3 0L3 1C3 1 3 2 3 3", 2)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got-4.0/6) > 1e-6 {
		t.Fatalf("kept = %v, want 4/6 of the length", got)
	}
	if _, err := keptLength("M0 0A1 1 0 0 1 2 2", 1); err == nil {
		t.Fatal("an arc command was measured")
	}
}

func TestArtSourcesStayOnTheGrid(t *testing.T) {
	for _, a := range artFiles() {
		data, err := os.ReadFile(filepath.Join(artDir, a.name+".svg"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(data, []byte(`viewBox="0 0 24 24"`)) {
			t.Errorf("%s is not drawn on the 24-pixel grid", a.name)
		}
	}
}
