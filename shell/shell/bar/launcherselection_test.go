package bar

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

// fakeOffer offers data under mimes, or fails a read with err.
type fakeOffer struct {
	mimes []string
	data  map[string]string
	err   error
}

func (o fakeOffer) Mimes() []string { return o.mimes }

func (o fakeOffer) ReadTo(mime string, _ int64, w io.Writer, done func(int64, error)) error {
	if o.err != nil {
		done(0, o.err)
		return nil
	}
	n, err := io.WriteString(w, o.data[mime])
	done(int64(n), err)
	return nil
}

func readPrimary(offer selectionOffer, err error) (search.Selected, error) {
	p := primarySelection{invoke: func(f func()) { f() }, offer: func() (selectionOffer, error) { return offer, err }}
	return p.read(context.Background())
}

func TestThePrimarySelectionIsItsFilesOrItsText(t *testing.T) {
	files, err := readPrimary(fakeOffer{
		mimes: []string{mediatype.UTF8Text, mediatype.URIList},
		data:  map[string]string{mediatype.URIList: "# a comment\r\nfile:///home/ada/a%20b.txt\r\nfile:///tmp/c\r\n", mediatype.UTF8Text: "ignored"},
	}, nil)
	if got, ok := files.(search.SelectedFiles); err != nil || !ok || !slices.Equal(got, search.SelectedFiles{"/home/ada/a b.txt", "/tmp/c"}) {
		t.Errorf("a uri-list read as %#v, %v", files, err)
	}
	text, err := readPrimary(fakeOffer{mimes: []string{mediatype.X11UTF8Text}, data: map[string]string{mediatype.X11UTF8Text: "  hello\n"}}, nil)
	if text != search.SelectedText("hello") || err != nil {
		t.Errorf("text read as %#v, %v", text, err)
	}
	fallback, err := readPrimary(fakeOffer{
		mimes: []string{mediatype.URIList, mediatype.UTF8Text},
		data:  map[string]string{mediatype.URIList: "https://example.org/\n", mediatype.UTF8Text: "the selected words"},
	}, nil)
	if fallback != search.SelectedText("the selected words") || err != nil {
		t.Errorf("non-local uris with text read as %#v, %v", fallback, err)
	}
	mixed, err := readPrimary(fakeOffer{
		mimes: []string{mediatype.URIList, mediatype.UTF8Text},
		data:  map[string]string{mediatype.URIList: "file:///tmp/a\r\nhttps://example.org/\r\n", mediatype.UTF8Text: "mixed text"},
	}, nil)
	if mixed != search.SelectedText("mixed text") || err != nil {
		t.Errorf("mixed uris with text read as %#v, %v", mixed, err)
	}
}

func TestAPrimarySelectionOfNothingToActOnIsNoSelection(t *testing.T) {
	for name, c := range map[string]struct {
		offer selectionOffer
		err   error
	}{
		"none":             {err: search.ErrNoSelection},
		"an image":         {offer: fakeOffer{mimes: []string{mediatype.PNG}}},
		"blank text":       {offer: fakeOffer{mimes: []string{mediatype.UTF8Text}, data: map[string]string{mediatype.UTF8Text: " \n"}}},
		"remote uris only": {offer: fakeOffer{mimes: []string{mediatype.URIList}, data: map[string]string{mediatype.URIList: "https://example.org/\n"}}},
	} {
		if sel, err := readPrimary(c.offer, c.err); !errors.Is(err, search.ErrNoSelection) {
			t.Errorf("%s: %#v, %v", name, sel, err)
		}
	}
	if _, err := readPrimary(fakeOffer{mimes: []string{mediatype.UTF8Text}, data: map[string]string{mediatype.UTF8Text: "\xff\xfe"}}, nil); err == nil || errors.Is(err, search.ErrNoSelection) {
		t.Errorf("text that is no UTF-8: %v", err)
	}
	if _, err := readPrimary(fakeOffer{mimes: []string{mediatype.UTF8Text}, err: errors.New("timed out")}, nil); err == nil {
		t.Error("a read that failed was taken")
	}
}

func TestAPrimarySelectionReadIsCancelled(t *testing.T) {
	p := primarySelection{invoke: func(func()) {}, offer: nil}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.read(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("a read the loop never ran: %v", err)
	}
}

func TestCompressPutsAZipBesideTheFilesUnderAFreeName(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte(filepath.Base(p)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ops := launcherFileOps{}
	first, err := ops.Compress(context.Background(), []string{a, b})
	if err != nil || first != filepath.Join(dir, "Archive.zip") {
		t.Fatalf("compressed into %q, %v", first, err)
	}
	second, err := ops.Compress(context.Background(), []string{a, b})
	if err != nil || second != filepath.Join(dir, "Archive 2.zip") {
		t.Fatalf("compressed again into %q, %v", second, err)
	}
	r, err := zip.OpenReader(first)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	var names []string
	for _, f := range r.File {
		names = append(names, f.Name)
	}
	if slices.Sort(names); !slices.Equal(names, []string{"a.txt", "b.txt"}) {
		t.Errorf("the archive holds %q", names)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 4 {
		t.Errorf("the folder holds %d entries, want the files and two archives, no temporary one left", len(entries))
	}
	if _, err := ops.Compress(context.Background(), []string{a, filepath.Join(t.TempDir(), "c")}); err == nil {
		t.Error("files of two folders were compressed together")
	}
}
