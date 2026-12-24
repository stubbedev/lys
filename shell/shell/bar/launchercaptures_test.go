package bar

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/fileops"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/mime/mimetest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/ui/transfer"
)

func TestCapturesAreReadFromTheScreenshotAndRecordingDirectories(t *testing.T) {
	cfg := config.Defaults()
	env := map[string]string{"HOME": "/home/u", xdg.PicturesDirEnv: "/home/u/Bilder"}
	dirs := captureDirs(cfg, func(name string) string { return env[name] })
	if len(dirs) != 2 || dirs[0].Path != "/home/u/Bilder" || dirs[0].Kind != search.CaptureScreenshot || dirs[1].Path != "/home/u/Videos" || dirs[1].Kind != search.CaptureRecording {
		t.Fatalf("dirs %+v", dirs)
	}
	for name, want := range map[string]bool{"Screenshot_2026-12-14.png": true, "photo.jpg": false} {
		if dirs[0].Holds(name) != want {
			t.Errorf("screenshots hold %s: %t", name, !want)
		}
	}
	for name, want := range map[string]bool{"lys-shell-20261214-093000.mkv": true, "holiday.mkv": false} {
		if dirs[1].Holds(name) != want {
			t.Errorf("recordings hold %s: %t", name, !want)
		}
	}
	cfg.Recorder.OutputDirectory = "/srv/casts"
	if dirs := captureDirs(cfg, func(string) string { return "" }); len(dirs) != 2 || dirs[1].Path != "/srv/casts" {
		t.Errorf("a configured recorder directory: %+v", dirs)
	}
	cfg.Recorder.OutputDirectory = ""
	if dirs := captureDirs(cfg, func(string) string { return "" }); len(dirs) != 1 {
		t.Errorf("a recorder with nowhere to save lists %+v", dirs)
	}
}

func TestCopyingAScreenshotOffersThePictureAndTheFile(t *testing.T) {
	dir := t.TempDir()
	shot, cast := filepath.Join(dir, "shot.png"), filepath.Join(dir, "cast.mkv")
	for _, p := range []string{shot, cast} {
		if err := os.WriteFile(p, []byte("data of "+p), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var put []transfer.Content
	l := launcherCaptures{types: mime.Load([]string{mimetest.Dir(t, nil)}), put: func(c transfer.Content) (func(), error) {
		put = append(put, c)
		return nil, nil
	}}
	if err := l.Copy(context.Background(), shot); err != nil {
		t.Fatal(err)
	}
	if err := l.Copy(context.Background(), cast); err != nil {
		t.Fatal(err)
	}
	if len(put) != 2 || !put[0].Has(mediatype.PNG) || !put[0].Has(mediatype.URIList) || put[1].Has(mediatype.PNG) || !put[1].Has(mediatype.URIList) {
		t.Fatalf("offered %v and %v", put[0].Mimes, put[1].Mimes)
	}
	if data, err := put[0].Bytes(mediatype.PNG); err != nil || !bytes.Equal(data, []byte("data of "+shot)) {
		t.Errorf("picture %q, %v", data, err)
	}
	refused := errors.New("no data device")
	l.put = func(transfer.Content) (func(), error) { return nil, refused }
	if err := l.Copy(context.Background(), shot); !errors.Is(err, refused) {
		t.Errorf("a refused copy: %v", err)
	}
	if err := l.Copy(context.Background(), filepath.Join(dir, "gone.png")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a gone capture: %v", err)
	}
}

func TestDeletingACaptureMovesItToTheTrash(t *testing.T) {
	data := t.TempDir()
	dir := filepath.Join(data, "Pictures")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	shot := filepath.Join(dir, "shot.png")
	if err := os.WriteFile(shot, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := fileops.Bin{DataHome: data, UID: os.Getuid(), Volume: fileops.SystemVolume, Now: time.Now}
	l := launcherCaptures{bin: func() (fileops.Bin, error) { return bin, nil }}
	if err := l.Trash(context.Background(), shot); err != nil {
		t.Fatal(err)
	}
	items, err := fileops.List([]string{filepath.Join(data, "Trash")})
	if err != nil || len(items) != 1 {
		t.Fatalf("trash %+v, %v", items, err)
	}
	if _, err := os.Stat(shot); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the capture is still there: %v", err)
	}
	noBin := errors.New("no data home")
	l.bin = func() (fileops.Bin, error) { return fileops.Bin{}, noBin }
	if err := l.Trash(context.Background(), shot); !errors.Is(err, noBin) {
		t.Errorf("without a trash: %v", err)
	}
}
