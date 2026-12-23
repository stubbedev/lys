package viewer

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/resources/symbolic/symbolictest"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/mediatype"
)

func TestTheViewerClaimsEveryPictureTypeTheVideoOfEveryContainerAndEveryDocument(t *testing.T) {
	types := MimeTypes()
	for _, picture := range preview.PictureTypes() {
		if !slices.Contains(types, picture) {
			t.Errorf("the viewer does not claim %s, which the preview shows as a picture", picture)
		}
	}
	for base := range pictureSubtypes {
		if !slices.Contains(preview.PictureTypes(), base) {
			t.Errorf("the viewer claims subtypes of %s, which the preview does not show as a picture", base)
		}
	}
	for f := demux.Format(1); !strings.HasPrefix(f.String(), "Format("); f++ {
		if _, ok := containerTypes[f]; !ok {
			t.Errorf("demux reads %v, of which the viewer claims neither video types nor none", f)
		}
	}
	for _, document := range dochelper.Types() {
		if !slices.Contains(types, document) {
			t.Errorf("the viewer does not claim %s, which lys-docthumb reads", document)
		}
	}
	for _, mimeType := range types {
		if !strings.HasPrefix(mimeType, "image/") && !strings.HasPrefix(mimeType, "video/") && !slices.Contains(dochelper.Types(), mimeType) {
			t.Errorf("the viewer claims %s, neither a picture, a video nor a document", mimeType)
		}
	}
	for _, unclaimed := range []string{mediatype.Ogg, mediatype.FLAC, mediatype.MP3, mediatype.Zip, mediatype.SVG, mediatype.Text, mediatype.HTML} {
		if slices.Contains(types, unclaimed) {
			t.Errorf("the viewer claims %s", unclaimed)
		}
	}
	if !slices.IsSorted(types) || len(slices.Compact(slices.Clone(types))) != len(types) {
		t.Errorf("the types are not sorted once each: %v", types)
	}
}

func desktopFile(t *testing.T) *desktopentry.KeyFile {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "resources", AppID+".desktop"))
	if err != nil {
		t.Fatal(err)
	}
	kf, err := desktopentry.ParseKeyFile(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	return kf
}

func TestTheDesktopFileClaimsTheTypesTheViewerShows(t *testing.T) {
	kf := desktopFile(t)
	if got, want := kf.List(desktopentry.DesktopGroup, "MimeType"), MimeTypes(); !slices.Equal(got, want) {
		t.Errorf("MimeType= lists\n%v\nwant the types the viewer claims\n%v", got, want)
	}
	for key, want := range map[string]string{"StartupWMClass": AppID, "Icon": "lys-viewer", "Exec": "lys-viewer %U", "Type": "Application"} {
		if got, _ := kf.String(desktopentry.DesktopGroup, key); got != want {
			t.Errorf("%s=%q, want %q", key, got, want)
		}
	}
}

func TestEveryIconTheViewerShowsIsOneItShips(t *testing.T) {
	repo := filepath.Join("..", "..", "..")
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	sources = append(sources, filepath.Join(repo, "desktop", "shell", "preview", "view.go"), filepath.Join(repo, "desktop", "mime", "mime.go"))
	symbolictest.RequireShipped(t, filepath.Join("..", "..", "resources", "icons.txt"), sources...)
}
