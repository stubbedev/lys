package greeter

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sync"

	"github.com/stubbedev/lys/desktop/resources"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/lockview"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

const accessibilityIcon = symbolic.Accessibility

// themeIcons are the theme icons the greeter draws, each from the shared
// bundle: pre-login there is no icon theme to rely on.
func themeIcons() []string {
	return slices.Concat(buttonIcons(), lockview.Icons())
}

func buttonIcons() []string { return append(lockview.PowerIcons(), accessibilityIcon) }

func preloadButtonIcons(scale render.DeviceScale) error {
	var errs []error
	for _, name := range buttonIcons() {
		if err := widget.PreloadThemeIcon(name, lockview.PowerIconPx, scale); err != nil {
			errs = append(errs, fmt.Errorf("greeter: preload the %s icon at %dpx for scale %d/%d: %w", name, lockview.PowerIconPx, scale.Num, scale.Denom, err))
		}
	}
	return errors.Join(errs...)
}

func outputScales(outputs []*app.Output) []int {
	scales := make([]int, 0, len(outputs))
	for _, out := range outputs {
		scales = append(scales, out.Scale)
	}
	slices.Sort(scales)
	return slices.Compact(scales)
}

type iconPreload struct {
	scales  []int
	pending sync.WaitGroup
}

func (p *iconPreload) start(decode func(render.DeviceScale) error) {
	p.pending.Go(func() {
		for _, scale := range p.scales {
			if err := decode(render.DeviceScale{Num: scale, Denom: 1}); err != nil {
				log.Print(err)
			}
		}
	})
}

func (p *iconPreload) wait() { p.pending.Wait() }

const iconsDirName = "lys-greeter-icons"

// iconsDir is where the glyphs are written:
// $XDG_RUNTIME_DIR/lys-greeter-icons. The greeter is a Wayland client,
// which has a runtime directory.
func iconsDir(env xdg.Env) (string, error) {
	dir, ok := env.RuntimeDir(iconsDirName)
	if !ok {
		return "", fmt.Errorf("greeter: icon dir: XDG_RUNTIME_DIR=%q is not an absolute path", env("XDG_RUNTIME_DIR"))
	}
	return dir, nil
}

// installIcons is install_icons: the bundled glyphs written to
// iconsDir and that directory put first on the icon search path, so the
// widgets load them by name and recolor them as symbolic.
func installIcons() error {
	dir, err := iconsDir(xdg.OS)
	if err != nil {
		return err
	}
	if err := writeIcons(dir); err != nil {
		return err
	}
	widget.SetIconSearchPaths(append([]string{dir}, widget.IconSearchPaths()...))
	widget.RefreshIcons()
	return nil
}

// writeIcons materializes the glyph of every theme icon into dir.
func writeIcons(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("greeter: icon dir %s: %w", dir, err)
	}
	for _, name := range themeIcons() {
		file := name + ".svg"
		data, err := resources.Icons.ReadFile(path.Join(resources.IconsDir, file))
		if err != nil {
			return fmt.Errorf("greeter: bundled icon %s: %w", name, err)
		}
		if err := atomicfile.WriteFile(filepath.Join(dir, file), data, 0o600); err != nil {
			return fmt.Errorf("greeter: icon %s: %w", file, err)
		}
	}
	return nil
}
