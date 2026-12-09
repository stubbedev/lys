package main

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/lib/render"
)

func greeterPicture(size image.Point) image.Image {
	img := image.NewRGBA(image.Rectangle{Max: size})
	c := uint32(render.RGB(0x20, 0x60, 0xd0))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = byte(c>>16), byte(c>>8), byte(c), 0xff
	}
	return img
}

func writtenGreeterFrame(t *testing.T, written time.Time) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "greeter-frame.json")
	f := splashframe.GreeterFrame{Written: written, Outputs: []splashframe.GreeterOutput{
		{Name: "eDP-1", Size: image.Pt(8, 4), Scale: 1, Picture: greeterPicture(image.Pt(8, 4))},
	}}
	if err := splashframe.SaveGreeterFrame(path, f); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTheGreetersFrameIsTakenOnceAndOnlyWhileItIsThisLogins(t *testing.T) {
	t.Parallel()
	started := time.Now()
	path := writtenGreeterFrame(t, started)
	var said []error
	f := takeGreeterFrame(path, started, func(err error) { said = append(said, err) })
	if f == nil || len(f.Outputs) != 1 || f.Outputs[0].Name != "eDP-1" {
		t.Fatalf("takeGreeterFrame = %+v, want the greeter's frame with its picture on eDP-1", f)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the record is still there after the session took it: %v", err)
	}
	if len(said) != 0 {
		t.Errorf("a frame of this login's was complained about %v", said)
	}
	if f := takeGreeterFrame(path, started, func(err error) { said = append(said, err) }); f != nil {
		t.Errorf("a second start took %+v, want no frame the second time", f)
	}
}

func TestAnEarlierLoginsFrameIsIgnored(t *testing.T) {
	t.Parallel()
	started := time.Now()
	path := writtenGreeterFrame(t, started.Add(-time.Hour))
	var said []error
	if f := takeGreeterFrame(path, started, func(err error) { said = append(said, err) }); f != nil {
		t.Fatalf("takeGreeterFrame = %+v, want no frame written an hour before the session started", f)
	}
	if len(said) != 1 || !strings.Contains(said[0].Error(), "the desktop shows at once") || !strings.Contains(said[0].Error(), "earlier login") {
		t.Errorf("an earlier login's frame was complained about %v, want one line saying it is an earlier login's and the desktop shows at once", said)
	}
}

func TestNoFrameAtAllIsReadWithoutComplaint(t *testing.T) {
	t.Parallel()
	var said []error
	path := filepath.Join(t.TempDir(), "greeter-frame.json")
	if f := takeGreeterFrame(path, time.Now(), func(err error) { said = append(said, err) }); f != nil {
		t.Fatalf("takeGreeterFrame = %+v, want no frame where the greeter left none", f)
	}
	if len(said) != 0 {
		t.Errorf("a missing hand-over frame was complained about %v", said)
	}
}

func TestAFrameThatIsNotOneIsComplainedAboutOnce(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "greeter-frame.json")
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	var said []error
	if f := takeGreeterFrame(path, time.Now(), func(err error) { said = append(said, err) }); f != nil {
		t.Fatalf("takeGreeterFrame = %+v, want no frame from a record that is not one", f)
	}
	if len(said) != 1 || !strings.Contains(said[0].Error(), "the desktop shows at once") {
		t.Errorf("an unreadable hand-over record was complained about %v, want one line saying the desktop shows at once", said)
	}
}
