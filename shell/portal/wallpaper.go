package portal

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/internal/vardict"
	"github.com/stubbedev/lys/shell/service/wallpaperipc"
)

// wallpaperPortal maps SetWallpaperURI onto the shell's
// dev.stubbe.lys.Wallpaper1 (every output) and the lock screen's
// background; only file:// URIs are supported.
type wallpaperPortal struct {
	requests
	cfg *config.Service
	// dir is where the images are kept, "" without a data directory.
	dir string
}

func wallpaperIface(r requests, cfg *config.Service, dataDir string) dbusx.Interface {
	w := wallpaperPortal{requests: r, cfg: cfg}
	if dataDir != "" {
		w.dir = filepath.Join(dataDir, "wallpapers")
	}
	return dbusx.Interface{
		Name:    "org.freedesktop.impl.portal.Wallpaper",
		Methods: w,
	}
}

// wallpaperTarget is set-on: where the picture goes.
type wallpaperTarget struct{ desktop, lockScreen bool }

// parseSetOn reads set-on; absent, the picture goes on the desktop
// only, as the app did not ask for the lock screen.
func parseSetOn(sent Vardict) (wallpaperTarget, error) {
	place, ok, err := dbusx.Entry[string](sent, "set-on")
	if err != nil {
		return wallpaperTarget{}, err
	}
	if !ok {
		return wallpaperTarget{desktop: true}, nil
	}
	switch place {
	case "background":
		return wallpaperTarget{desktop: true}, nil
	case "lockscreen":
		return wallpaperTarget{lockScreen: true}, nil
	case "both":
		return wallpaperTarget{desktop: true, lockScreen: true}, nil
	}
	return wallpaperTarget{}, fmt.Errorf("set-on %q is not background, lockscreen or both", place)
}

// SetWallpaperURI sets the picture where set-on says, after the
// preview dialog when show-preview asks for one. The picture is copied
// into lys-shell's data directory first: the path an app passes may be
// a document-portal file that goes away with it.
func (w wallpaperPortal) SetWallpaperURI(handle dbus.ObjectPath, appID, parent, uri string, sent Vardict) (uint32, *dbus.Error) {
	options := readOptions("wallpaper", appID, sent)
	path, ok := fileuri.Path(uri)
	if !ok {
		warnf("wallpaper: only file:// URIs are supported: %s", uri)
		return portalrequest.ResponseOther, nil
	}
	target, err := parseSetOn(sent)
	if err != nil {
		warnf("wallpaper: %s: %v", appID, err)
		return portalrequest.ResponseOther, nil
	}
	dialogs := portaldialogs.NewClient(w.conn)
	c, ok := w.beginOr(handle, appID, parent, dialogs.Dismiss)
	if !ok {
		return portalrequest.ResponseOther, nil
	}
	defer c.end()
	if vardict.Value[bool](options, "show-preview") {
		set, err := dialogs.ConfirmWallpaper(c.onShell(), c.caller, uri)
		if code := c.response("wallpaper preview", set, err); code != portalrequest.ResponseSuccess {
			return code, nil
		}
	}
	if w.dir == "" {
		warnf("wallpaper: no data directory to keep the picture in (XDG_DATA_HOME and HOME unset)")
		return portalrequest.ResponseOther, nil
	}
	kept, err := keepPicture(w.dir, path)
	if err != nil {
		warnf("wallpaper: %v", err)
		return portalrequest.ResponseOther, nil
	}
	if target.desktop {
		if err := wallpaperipc.NewClient(w.conn).Set(c.onShell(), "", kept); err != nil {
			warnf("wallpaper: set the wallpaper: %v", err)
			return portalrequest.ResponseOther, nil
		}
	}
	if target.lockScreen {
		if err := w.setLockScreen(kept); err != nil {
			warnf("wallpaper: %v", err)
			return portalrequest.ResponseOther, nil
		}
	}
	return portalrequest.ResponseSuccess, nil
}

// setLockScreen makes the picture the lock screen's background and
// saves it as a runtime override.
func (w wallpaperPortal) setLockScreen(path string) error {
	refused, err := w.cfg.SaveChanges([]config.Change{
		config.Set("login.background-image", path),
		config.Set("login.background-mode", string(config.BackgroundImage)),
	})
	if err := errors.Join(append(refused, err)...); err != nil {
		return fmt.Errorf("set the lock screen's background: %w", err)
	}
	return nil
}

// keepPicture copies the picture at path into dir, named for its
// content (so setting the same picture twice keeps one copy) with its
// extension, through a temporary file renamed into place; it returns
// the copy's path.
func keepPicture(dir, path string) (string, error) {
	src, err := os.Open(path) //nolint:gosec // the picture the frontend resolved for the app
	if err != nil {
		return "", fmt.Errorf("open the picture: %w", err)
	}
	defer func() { _ = src.Close() }()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".picture.tmp.*")
	if err != nil {
		return "", fmt.Errorf("create a temporary file in %s: %w", dir, err)
	}
	sum := sha256.New()
	_, err = io.Copy(io.MultiWriter(tmp, sum), src)
	err = errors.Join(err, tmp.Sync(), tmp.Close())
	if err != nil {
		_ = os.Remove(tmp.Name())
		return "", fmt.Errorf("copy %s: %w", path, err)
	}
	kept := filepath.Join(dir, hex.EncodeToString(sum.Sum(nil))+strings.ToLower(filepath.Ext(path)))
	if err := os.Rename(tmp.Name(), kept); err != nil {
		_ = os.Remove(tmp.Name())
		return "", fmt.Errorf("move the copy of %s into place: %w", path, err)
	}
	return kept, nil
}
