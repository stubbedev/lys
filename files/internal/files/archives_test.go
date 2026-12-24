package files

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/mime/mimetest"
	"github.com/stubbedev/lys/files/internal/locale"
	"github.com/stubbedev/lys/lib/archive"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/shell/shell/filebrowser"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

// newArchiveHarness is a harness whose types are shared-mime-info's,
// archives among them.
func newArchiveHarness(t *testing.T) *harness {
	t.Helper()
	return newHarnessWith(t, func(d *filebrowser.Deps) { d.MIME = mime.Load([]string{mimetest.Dir(t, nil)}) })
}

// zipped is a zip of files, by name.
func zipped(t *testing.T, files ...string) string {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for i := 0; i < len(files); i += 2 {
		w, err := zw.Create(files[i])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, files[i+1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// tarred is a tar of one file, name holding body.
func tarred(t *testing.T, name, body string) string {
	t.Helper()
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	if err := tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(tw, body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// noStage reports a private folder an extraction or a compression left
// in dir.
func (hs *harness) noStage(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".lys-files-") {
			t.Errorf("%s was left in %s", e.Name(), dir)
		}
	}
}

func archiveMsg(id, name string) string { return locale.T().Get(id, i18n.Str("name", name)) }

// Extract Here puts what an archive holds beside it; Extract to puts
// it in a folder of the archive's name; neither leaves its private
// folder behind.
func TestExtractHereAndIntoAFolder(t *testing.T) {
	hs := newArchiveHarness(t)
	hs.write(t, "in/pack.zip", zipped(t, "a.txt", "alpha", "dir/b.txt", "bravo"))
	hs.open(hs.path("in"))
	hs.pick(t, "pack.zip")
	hs.menu(t, msg("files-extract-here"))
	if hs.read(t, "in/a.txt") != "alpha" || hs.read(t, "in/dir/b.txt") != "bravo" {
		t.Error("Extract Here did not put the files beside the archive")
	}
	hs.pick(t, "pack.zip")
	hs.menu(t, archiveMsg("files-extract-to", "pack"))
	if hs.read(t, "in/pack/a.txt") != "alpha" || hs.read(t, "in/pack/dir/b.txt") != "bravo" {
		t.Error("Extract to did not put the files in a folder of the archive's name")
	}
	hs.noStage(t, hs.path("in"))
	if len(hs.toasts) != 0 {
		t.Errorf("toasts %v", hs.toasts)
	}
}

// What an extraction puts where a name is taken asks as a copy does:
// Keep Both keeps both, Skip leaves what is there, and Cancel stops
// with nothing more written.
func TestExtractAsksAboutTakenNames(t *testing.T) {
	hs := newArchiveHarness(t)
	hs.write(t, "pack.zip", zipped(t, "b.txt", "from the archive"))
	hs.open(hs.root)
	hs.pick(t, "pack.zip")
	hs.menu(t, msg("files-extract-here"))
	if hs.asking() == nil {
		t.Fatal("extracting onto b.txt asked nothing")
	}
	hs.answer(t, answerKeepBoth)
	if hs.read(t, "b.txt") != "" || hs.read(t, "b (2).txt") != "from the archive" {
		t.Error("Keep Both did not keep both")
	}
	hs.pick(t, "pack.zip")
	hs.menu(t, msg("files-extract-here"))
	hs.answer(t, answerSkip)
	if hs.read(t, "b.txt") != "" || hs.exists("b (3).txt") {
		t.Error("Skip wrote the file")
	}
	hs.pick(t, "pack.zip")
	hs.menu(t, msg("files-extract-here"))
	hs.answer(t, app.ResponseCancel)
	if hs.read(t, "b.txt") != "" || hs.exists("b (3).txt") || len(hs.f.jobs.running) != 0 {
		t.Error("Cancel went on extracting")
	}
	hs.noStage(t, hs.root)
	if slices.Contains(hs.toasts, archiveMsg("files-extract-failed", "pack.zip")) {
		t.Error("a cancel was reported as a failure")
	}
}

// An archive that would write outside its folder, or is damaged, says
// why it was not extracted and leaves nothing behind.
func TestAnArchiveThatFailsSaysWhyAndLeavesNothing(t *testing.T) {
	hs := newArchiveHarness(t)
	hs.write(t, "in/evil.tar", tarred(t, "../escaped.txt", "x"))
	good := zipped(t, "first.txt", "1", "second.txt", strings.Repeat("contents ", 500))
	hs.write(t, "in/cut.zip", good[:len(good)/2])
	hs.open(hs.path("in"))
	hs.pick(t, "evil.tar")
	hs.menu(t, archiveMsg("files-extract-to", "evil"))
	hs.pick(t, "cut.zip")
	hs.menu(t, msg("files-extract-here"))
	for _, want := range []string{archiveMsg("files-extract-unsafe", "evil.tar"), archiveMsg("files-extract-corrupt", "cut.zip")} {
		if !slices.Contains(hs.toasts, want) {
			t.Errorf("no %q among %v", want, hs.toasts)
		}
	}
	if hs.exists("escaped.txt") || hs.exists("in/evil") || hs.exists("in/first.txt") {
		t.Error("a failed extraction wrote something")
	}
	hs.noStage(t, hs.path("in"))
}

// A compressed file that is no archive decompresses beside itself, and
// offers no folder to extract into.
func TestACompressedFileDecompressesBesideItself(t *testing.T) {
	hs := newArchiveHarness(t)
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	_, _ = io.WriteString(zw, "plain notes\n")
	_ = zw.Close()
	hs.write(t, "notes.txt.gz", b.String())
	hs.open(hs.root)
	hs.pick(t, "notes.txt.gz")
	var items []string
	hs.run(func() { items = labels(hs.f.menu(hs.f.active(), hs.f.active().b.Selected())) })
	if slices.Contains(items, archiveMsg("files-extract-to", "notes.txt")) {
		t.Error("a compressed file offers a folder to extract into")
	}
	hs.menu(t, msg("files-extract-here"))
	if hs.read(t, "notes.txt") != "plain notes\n" {
		t.Error("the compressed file was not decompressed beside itself")
	}
}

// Opening an archive extracts it into a folder of its name; a document
// that is a zip inside still opens in its app.
func TestOpeningAnArchiveExtractsIt(t *testing.T) {
	hs := newArchiveHarness(t)
	hs.write(t, "pack.zip", zipped(t, "a.txt", "alpha"))
	hs.write(t, "book.epub", zipped(t, "mimetype", mediatype.EPUB))
	hs.open(hs.root)
	hs.do(func() { hs.f.openFile(hs.path("pack.zip")) })
	hs.settle()
	hs.do(func() { hs.f.openFile(hs.path("book.epub")) })
	if hs.read(t, "pack/a.txt") != "alpha" {
		t.Error("opening the zip did not extract it")
	}
	if !slices.Equal(hs.opened, []string{hs.path("book.epub")}) || hs.exists("book") {
		t.Errorf("opened %v, extracted the book %v", hs.opened, hs.exists("book"))
	}
}

// Compress offers each format lys makes, named for the one file
// selected or for the folder of several, and makes an archive that
// holds them.
func TestCompressMakesTheArchivePicked(t *testing.T) {
	hs := newArchiveHarness(t)
	hs.write(t, "work/notes.txt", "notes")
	hs.write(t, "work/sub/deep.txt", "deep")
	hs.open(hs.path("work"))
	hs.pick(t, "notes.txt")
	var formats []string
	hs.run(func() {
		for _, it := range hs.f.menu(hs.f.active(), hs.f.active().b.Selected()) {
			if it.Label == msg("files-compress") {
				formats = labels(it.Items)
			}
		}
	})
	if want := []string{"notes.txt.zip", "notes.txt.tar.gz", "notes.txt.tar.zst", "notes.txt.tar.xz"}; !slices.Equal(formats, want) {
		t.Errorf("Compress offers %v, want %v", formats, want)
	}
	hs.pick(t, "notes.txt", "sub")
	hs.menu(t, msg("files-compress"), "work.tar.zst")
	a, err := archive.Open(hs.path("work/work.tar.zst"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	if a.Kind() != archive.TargetTarZst.Kind() {
		t.Errorf("made a %v", a.Kind())
	}
	var names []string
	if err := a.Walk(context.Background(), func(e archive.Entry, _ io.Reader) error {
		names = append(names, e.Name)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	slices.Sort(names)
	if want := []string{"notes.txt", "sub/", "sub/deep.txt"}; !slices.Equal(names, want) {
		t.Errorf("the archive holds %v, want %v", names, want)
	}
	hs.noStage(t, hs.path("work"))
}

// The archive items are offered for archives alone, and Compress not
// in a place that is no folder on disk.
func TestTheArchiveItemsShowWhereTheyApply(t *testing.T) {
	hs := newArchiveHarness(t)
	hs.write(t, "pack.zip", zipped(t, "a", "a"))
	hs.open(hs.root)
	hs.pick(t, "b.txt")
	var items []string
	hs.run(func() { items = labels(hs.f.menu(hs.f.active(), hs.f.active().b.Selected())) })
	if slices.Contains(items, msg("files-extract-here")) || !slices.Contains(items, msg("files-compress")) {
		t.Errorf("a text file's menu %v", items)
	}
	hs.pick(t, "pack.zip", "b.txt")
	hs.run(func() { items = labels(hs.f.menu(hs.f.active(), hs.f.active().b.Selected())) })
	if slices.Contains(items, msg("files-extract-here")) {
		t.Errorf("an archive with a text file offers to extract: %v", items)
	}
}

// removeStage removes a private folder whatever an archive's folders
// forbid.
func TestRemoveStageRemovesFoldersTheArchiveLocked(t *testing.T) {
	stage := filepath.Join(t.TempDir(), "stage")
	if err := os.MkdirAll(filepath.Join(stage, "locked", "inner"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "locked", "inner", "f"), []byte("f"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{filepath.Join(stage, "locked", "inner"), filepath.Join(stage, "locked")} {
		if err := os.Chmod(d, 0o000); err != nil {
			t.Fatal(err)
		}
	}
	if err := removeStage(stage); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(stage); !os.IsNotExist(err) {
		t.Errorf("the stage is still there: %v", err)
	}
}

// An encrypted archive asks for its password: a wrong one asks again
// saying so and writes nothing, the right one extracts it, and Cancel
// stops without a failure.
func TestAnEncryptedArchiveAsksForItsPassword(t *testing.T) {
	hs := newArchiveHarness(t)
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "lib", "archive", "testdata", "aes256.zip"))
	if err != nil {
		t.Fatal(err)
	}
	hs.write(t, "secret.zip", string(data))
	hs.open(hs.root)
	answer := func(password, response, title string) {
		t.Helper()
		q := hs.asking()
		if q == nil || q.Title != archiveMsg(title, "secret.zip") {
			t.Fatalf("asked %+v, want %s", q, title)
		}
		hs.run(func() { q.Content.(*widget.Entry).SetText(password) })
		hs.answer(t, response)
	}
	hs.pick(t, "secret.zip")
	hs.menu(t, archiveMsg("files-extract-to", "secret"))
	answer("wrong", answerExtract, "files-password-title")
	if hs.exists("secret") {
		t.Error("a wrong password wrote the folder")
	}
	answer("", app.ResponseCancel, "files-password-wrong")
	if hs.asking() != nil || hs.exists("secret") || len(hs.toasts) != 0 {
		t.Errorf("Cancel left a question %v, the folder %v, toasts %v", hs.asking() != nil, hs.exists("secret"), hs.toasts)
	}
	hs.pick(t, "secret.zip")
	hs.menu(t, archiveMsg("files-extract-to", "secret"))
	answer("secret", answerExtract, "files-password-title")
	if hs.read(t, "secret/sub/hello.txt") != "hello from 7-Zip\n" {
		t.Error("the right password did not extract")
	}
	hs.noStage(t, hs.root)
}

// Browse Contents opens an archive as a read-only folder in a tab of
// its own, whose files copy out as any do; Close removes it.
func TestBrowsingAnArchiveOpensItReadOnlyInATab(t *testing.T) {
	hs := newArchiveHarness(t)
	browse := t.TempDir()
	hs.run(func() { hs.f.cfg.BrowseDir = browse })
	hs.write(t, "pack.zip", zipped(t, "a.txt", "alpha", "dir/b.txt", "bravo"))
	hs.open(hs.root)
	hs.pick(t, "pack.zip")
	hs.menu(t, msg("files-browse"))
	tabs := hs.tabs()
	if len(tabs) != 2 || filepath.Base(tabs[1]) != "pack" || !strings.HasPrefix(tabs[1], browse) {
		t.Fatalf("tabs %v, want the archive's folder under %s", tabs, browse)
	}
	folder := tabs[1]
	if data, err := os.ReadFile(filepath.Join(folder, "dir", "b.txt")); err != nil || string(data) != "bravo" {
		t.Errorf("dir/b.txt: %q, %v", data, err)
	}
	if err := os.WriteFile(filepath.Join(folder, "new.txt"), nil, 0o600); err == nil {
		t.Error("the browsed folder is writable")
	}
	if err := os.WriteFile(filepath.Join(folder, "a.txt"), nil, 0o600); err == nil {
		t.Error("a browsed file is writable")
	}
	hs.do(func() { hs.f.transfer([]string{filepath.Join(folder, "a.txt")}, hs.root, transfer.ActionCopy) })
	if hs.read(t, "a.txt") != "alpha" {
		t.Error("a browsed file did not copy out")
	}
	if hs.exists("pack") {
		t.Error("browsing extracted beside the archive")
	}
	hs.run(func() { hs.f.closeBrowsed() })
	if left := browseLeft(t, browse); len(left) != 0 {
		t.Errorf("Close left %v", left)
	}
}

// Browsing an archive that fails leaves nothing in the browse folder
// and no tab.
func TestBrowsingADamagedArchiveLeavesNothing(t *testing.T) {
	hs := newArchiveHarness(t)
	browse := t.TempDir()
	hs.run(func() { hs.f.cfg.BrowseDir = browse })
	hs.write(t, "evil.tar", tarred(t, "../escaped.txt", "x"))
	hs.open(hs.root)
	hs.pick(t, "evil.tar")
	hs.menu(t, msg("files-browse"))
	if left := browseLeft(t, browse); len(left) != 0 || len(hs.tabs()) != 1 {
		t.Errorf("left %v, tabs %v", left, hs.tabs())
	}
	if !slices.Contains(hs.toasts, archiveMsg("files-extract-unsafe", "evil.tar")) {
		t.Errorf("toasts %v", hs.toasts)
	}
}

// browseLeft are the private folders in the browse folder root.
func browseLeft(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, e := range entries {
		if e.Name() != browseLockName {
			left = append(left, e.Name())
		}
	}
	return left
}
