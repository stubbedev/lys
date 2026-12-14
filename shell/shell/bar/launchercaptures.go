package bar

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/fileops"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/transfer"

	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/recorder"
)

// captureDirs are where cfg saves screenshots and recordings, the
// environment getenv reads naming the defaults: the screenshots, files
// ending as the configured name does, and the recordings, named as the
// recorder names them. A recorder without a directory saves none.
func captureDirs(cfg *config.Config, getenv func(string) string) []search.CaptureDir {
	ext := filepath.Ext(cfg.Screenshot.FilenameFormat.String())
	dirs := []search.CaptureDir{{
		Path: config.ScreenshotDirectory(cfg.Screenshot.OutputDirectory, xdg.Env(getenv)), Kind: search.CaptureScreenshot,
		Holds: func(name string) bool { return ext != "" && strings.EqualFold(filepath.Ext(name), ext) },
	}}
	videos, err := recorder.VideosDir(getenv)
	if err != nil {
		videos = ""
	}
	if dir := recorder.WithVideosDir(cfg.Recorder, videos).OutputDirectory; dir != "" {
		dirs = append(dirs, search.CaptureDir{Path: dir, Kind: search.CaptureRecording, Holds: recorder.IsRecording})
	}
	return dirs
}

// launcherCaptures copies captures to the clipboard through put, a
// picture as itself and every capture as its file, typed in types; and
// moves them to the trash of bin.
type launcherCaptures struct {
	put   func(transfer.Content) (func(), error)
	types *mime.Database
	bin   func() (fileops.Bin, error)
}

// Copy implements search.CaptureFiles.
func (l launcherCaptures) Copy(_ context.Context, path string) error {
	content := transfer.Files(path)
	if kind := l.types.TypeByName(path); strings.HasPrefix(kind, "image/") {
		data, err := os.ReadFile(path) //nolint:gosec // a capture the user chose
		if err != nil {
			return fmt.Errorf("copy %s: %w", path, err)
		}
		content = transfer.Merge(transfer.Bytes(kind, data), content)
	}
	if _, err := l.put(content); err != nil {
		return fmt.Errorf("copy %s: %w", path, err)
	}
	return nil
}

// Trash implements search.CaptureFiles.
func (l launcherCaptures) Trash(ctx context.Context, path string) error {
	bin, err := l.bin()
	if err != nil {
		return fmt.Errorf("trash %s: %w", path, err)
	}
	job := fileops.Start(fileops.Trash{Bin: bin, Paths: []string{path}}, unobserved{})
	defer context.AfterFunc(ctx, job.Cancel)()
	_, err = job.Wait()
	return err
}
