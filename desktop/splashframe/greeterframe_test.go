package splashframe

import (
	"errors"
	"image"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// frame is a picture of size filled with c, standing in for one output's
// frame of the greeter's screen.
func frame(size image.Point, c color.RGBA) image.Image {
	img := image.NewRGBA(image.Rectangle{Max: size})
	for y := range size.Y {
		for x := range size.X {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

var (
	red   = color.RGBA{R: 0xff, A: 0xff}
	green = color.RGBA{G: 0xff, A: 0xff}
	blue  = color.RGBA{B: 0xff, A: 0xff}
)

func handedOver() time.Time {
	return time.Date(2026, 9, 12, 10, 0, 0, 0, time.UTC)
}

func greeterFrameOf(t *testing.T, outputs ...GreeterOutput) GreeterFrame {
	t.Helper()
	return GreeterFrame{Written: handedOver(), Outputs: outputs}
}

func greeterOutput(name string, size image.Point, scale int, c color.RGBA) GreeterOutput {
	return GreeterOutput{Name: name, Size: size, Scale: scale, Picture: frame(size, c)}
}

// samePicture reports whether got holds want's pixels, which a round trip
// through PNG has to keep exactly.
func samePicture(got, want image.Image) bool {
	size := want.Bounds().Size()
	if got.Bounds().Size() != size {
		return false
	}
	for y := range size.Y {
		for x := range size.X {
			g, w := color.NRGBAModel.Convert(got.At(x, y)).(color.NRGBA), color.NRGBAModel.Convert(want.At(x, y)).(color.NRGBA)
			if g != w {
				return false
			}
		}
	}
	return true
}

func TestAGreeterFrameRoundTripsWithEveryOutputsPicture(t *testing.T) {
	t.Parallel()
	want := greeterFrameOf(t,
		greeterOutput("eDP-1", image.Pt(8, 6), 2, red),
		greeterOutput("HDMI-A-1", image.Pt(5, 4), 1, blue),
	)
	path := filepath.Join(t.TempDir(), "run", "greeter-frame.json")
	if err := SaveGreeterFrame(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadGreeterFrame(path, handedOver().Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Written.Equal(want.Written) || len(got.Outputs) != len(want.Outputs) {
		t.Fatalf("LoadGreeterFrame = %+v, want %+v", got, want)
	}
	for i, o := range got.Outputs {
		w := want.Outputs[i]
		if o.Name != w.Name || o.Size != w.Size || o.Scale != w.Scale || !samePicture(o.Picture, w.Picture) {
			t.Errorf("output %d = %s %v at scale %d, want %s %v at scale %d and its picture", i, o.Name, o.Size, o.Scale, w.Name, w.Size, w.Scale)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Errorf("the record is %v, want readable by the session's user", info.Mode().Perm())
	}
}

func TestAGreeterFrameIsRecordedWithAPicturePerOutput(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "greeter-frame.json")
	if err := SaveGreeterFrame(path, greeterFrameOf(t,
		greeterOutput("DP-1", image.Pt(4, 3), 1, red),
		greeterOutput("DP-2", image.Pt(4, 3), 1, green),
	)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"greeter-frame-0.png", "greeter-frame-1.png"} {
		if _, err := os.Stat(filepath.Join(filepath.Dir(path), want)); err != nil {
			t.Errorf("the record's picture %s: %v", want, err)
		}
	}
}

func TestNoGreeterFrameIsNotExist(t *testing.T) {
	t.Parallel()
	if _, err := LoadGreeterFrame(filepath.Join(t.TempDir(), "greeter-frame.json"), handedOver()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing frame read as %v, want fs.ErrNotExist", err)
	}
}

func TestAGreeterFrameFromAnEarlierLoginIsRejected(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "greeter-frame.json")
	if err := SaveGreeterFrame(path, greeterFrameOf(t, greeterOutput("DP-1", image.Pt(4, 3), 1, red))); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadGreeterFrame(path, handedOver().Add(HandOverMargin+time.Second)); err == nil || !strings.Contains(err.Error(), "earlier login") || !strings.Contains(err.Error(), path) {
		t.Errorf("a frame written %v before the session started read as %v, want an earlier login's, naming %s", HandOverMargin, err, path)
	}
	if _, err := LoadGreeterFrame(path, handedOver().Add(HandOverMargin)); err != nil {
		t.Errorf("a frame written just before the session started read as %v", err)
	}
}

func TestTheSessionReadsAFrameItCannotRemove(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root removes from a read-only directory")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "greeter-frame.json")
	if err := SaveGreeterFrame(path, greeterFrameOf(t,
		greeterOutput("DP-1", image.Pt(4, 3), 1, red),
		greeterOutput("DP-2", image.Pt(4, 3), 1, green),
	)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o555); err != nil { //nolint:gosec // the greeter's directory as the session's user sees it
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) }) //nolint:gosec // so the test's directory can be removed
	for range 2 {
		got, err := LoadGreeterFrame(path, handedOver().Add(time.Second))
		if err != nil || len(got.Outputs) != 2 {
			t.Fatalf("LoadGreeterFrame = %+v, %v; want both outputs from a directory the reader cannot write", got, err)
		}
	}
}

func TestAFrameThatIsNotThisLoginsIsRefused(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "greeter-frame.json")
	if err := SaveGreeterFrame(path, greeterFrameOf(t, greeterOutput("DP-1", image.Pt(4, 3), 1, red))); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadGreeterFrame(path, handedOver().Add(HandOverMargin+time.Second)); err == nil {
		t.Fatal("an earlier login's frame was read as this one's")
	}
}

func TestASecondLoginReplacesTheFrameAndItsPictures(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "greeter-frame.json")
	if err := SaveGreeterFrame(path, greeterFrameOf(t,
		greeterOutput("DP-1", image.Pt(4, 3), 1, red),
		greeterOutput("DP-2", image.Pt(4, 3), 1, green),
	)); err != nil {
		t.Fatal(err)
	}
	second := GreeterFrame{Written: handedOver().Add(time.Minute), Outputs: []GreeterOutput{
		greeterOutput("HDMI-A-1", image.Pt(6, 5), 2, blue),
	}}
	if err := SaveGreeterFrame(path, second); err != nil {
		t.Fatal(err)
	}
	got, err := LoadGreeterFrame(path, second.Written.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Written.Equal(second.Written) || len(got.Outputs) != 1 || got.Outputs[0].Name != "HDMI-A-1" || got.Outputs[0].Size != image.Pt(6, 5) {
		t.Errorf("the second login's frame read as %+v, want one output HDMI-A-1 of 6x5", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "greeter-frame-1.png")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the first login's second picture is still there: %v", err)
	}
}

func TestABadGreeterFrameFailsNamingTheField(t *testing.T) {
	t.Parallel()
	good := `"written":"2026-09-12T10:00:00Z","outputs":[{"name":"Virtual-1","width":4,"height":3,"scale":1,"picture":"greeter-frame-0.png"}]`
	tests := map[string]string{
		`{` + strings.Replace(good, `"2026-09-12T10:00:00Z"`, `"noon"`, 1) + `}`:                "written",
		`{"outputs":[{"name":"Virtual-1","width":4,"height":3,"scale":1,"picture":"a.png"}]}`:   "written",
		`{` + strings.Replace(good, `"Virtual-1"`, `""`, 1) + `}`:                               "outputs",
		`{` + strings.Replace(good, `"scale":1`, `"scale":0`, 1) + `}`:                          "outputs",
		`{` + strings.Replace(good, `"width":4`, `"width":0`, 1) + `}`:                          "outputs",
		`{` + strings.Replace(good, `"picture":"greeter-frame-0.png"`, `"picture":""`, 1) + `}`: "outputs",
		`{` + strings.Replace(good, `"greeter-frame-0.png"`, `"../../etc/shadow"`, 1) + `}`:     "outputs",
		`{"written":"2026-09-12T10:00:00Z","outputs":[]}`:                                       "outputs",
		`{` + good + `,"logo":"lys"}`:                                                           "logo",
		`not json`:                                                                              "invalid",
	}
	for doc, want := range tests {
		path := filepath.Join(t.TempDir(), "greeter-frame.json")
		if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := LoadGreeterFrame(path, handedOver())
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), path) {
			t.Errorf("LoadGreeterFrame(%s) = %v, want an error naming %s and %s", doc, err, want, path)
		}
	}
}

func TestAPictureThatIsMissingOrNotAPictureFails(t *testing.T) {
	t.Parallel()
	for name, edit := range map[string]func(t *testing.T, dir string){
		"missing": func(t *testing.T, dir string) { t.Helper(); _ = os.Remove(filepath.Join(dir, "greeter-frame-0.png")) },
		"not a picture": func(t *testing.T, dir string) {
			if err := os.WriteFile(filepath.Join(dir, "greeter-frame-0.png"), []byte("not a png"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, "greeter-frame.json")
		if err := SaveGreeterFrame(path, greeterFrameOf(t, greeterOutput("DP-1", image.Pt(4, 3), 1, red))); err != nil {
			t.Fatal(err)
		}
		edit(t, dir)
		if _, err := LoadGreeterFrame(path, handedOver()); err == nil || !strings.Contains(err.Error(), "picture") || !strings.Contains(err.Error(), "DP-1") {
			t.Errorf("a picture %s read as %v, want an error naming it and its output", name, err)
		}
	}
}

func TestAGreeterFrameRefusesWhatItCannotRecord(t *testing.T) {
	t.Parallel()
	tests := map[string]GreeterFrame{
		"no time":     {Outputs: []GreeterOutput{greeterOutput("DP-1", image.Pt(4, 3), 1, red)}},
		"no outputs":  {Written: handedOver()},
		"nameless":    greeterFrameOf(t, greeterOutput("", image.Pt(4, 3), 1, red)),
		"no size":     greeterFrameOf(t, greeterOutput("DP-1", image.Point{}, 1, red)),
		"no scale":    greeterFrameOf(t, greeterOutput("DP-1", image.Pt(4, 3), 0, red)),
		"no picture":  greeterFrameOf(t, GreeterOutput{Name: "DP-1", Size: image.Pt(4, 3), Scale: 1}),
		"odd picture": greeterFrameOf(t, GreeterOutput{Name: "DP-1", Size: image.Pt(5, 3), Scale: 1, Picture: frame(image.Pt(4, 3), red)}),
		"same output": greeterFrameOf(t, greeterOutput("DP-1", image.Pt(4, 3), 1, red), greeterOutput("DP-1", image.Pt(4, 3), 1, green)),
	}
	for name, f := range tests {
		path := filepath.Join(t.TempDir(), "greeter-frame.json")
		if err := SaveGreeterFrame(path, f); err == nil {
			t.Errorf("%s recorded", name)
		}
		if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s left a record at %s", name, path)
		}
	}
}
