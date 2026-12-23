package bar

import (
	"os"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/ui/widget"
)

// osReleasePaths are read in order; the first readable one wins.
var osReleasePaths = []string{"/etc/os-release", "/usr/lib/os-release"}

// distroInfo is the os-release subset the icon pick reads.
type distroInfo struct {
	id   string
	logo string
}

// parseOSRelease reads ID and LOGO from an os-release body; ok is false
// without an ID.
func parseOSRelease(body string) (distroInfo, bool) {
	var info distroInfo
	hasID := false
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(line, "ID="); ok {
			info.id, hasID = unquoteOSRelease(v), true
		} else if v, ok := strings.CutPrefix(line, "LOGO="); ok {
			info.logo = unquoteOSRelease(v)
		}
	}
	return info, hasID
}

// unquoteOSRelease strips surrounding double, then single quotes.
func unquoteOSRelease(s string) string {
	return strings.Trim(strings.Trim(s, `"`), "'")
}

// detectDistro reads the first os-release file present.
func detectDistro() (distroInfo, bool) {
	for _, path := range osReleasePaths {
		body, err := os.ReadFile(path) //nolint:gosec // fixed system paths
		if err == nil {
			return parseOSRelease(string(body))
		}
	}
	return distroInfo{}, false
}

// bundledDistroIcons maps os-release IDs onto the bundled icon set
// verbatim.
var bundledDistroIcons = map[string]string{
	"alpine":              symbolic.LogoAlpinelinux,
	"almalinux":           symbolic.LogoAlmalinux,
	"arch":                symbolic.LogoArchlinux,
	"artix":               symbolic.LogoArtixlinux,
	"asahi":               symbolic.LogoAsahilinux,
	"cachyos":             symbolic.LogoCachyos,
	"centos":              symbolic.LogoCentos,
	"debian":              symbolic.LogoDebian,
	"deepin":              symbolic.LogoDeepin,
	"elementary":          symbolic.LogoElementary,
	"endeavouros":         symbolic.LogoEndeavouros,
	"fedora":              symbolic.LogoFedora,
	"garuda":              symbolic.LogoGarudalinux,
	"gentoo":              symbolic.LogoGentoo,
	"kali":                symbolic.LogoKalilinux,
	"kdeneon":             symbolic.LogoKdeneon,
	"kubuntu":             symbolic.LogoKubuntu,
	"linuxmint":           symbolic.LogoLinuxmint,
	"lubuntu":             symbolic.LogoLubuntu,
	"manjaro":             symbolic.LogoManjaro,
	"mx":                  symbolic.LogoMxlinux,
	"nixos":               symbolic.LogoNixos,
	"nobara":              symbolic.LogoNobaralinux,
	"opensuse-leap":       symbolic.LogoOpensuse,
	"opensuse-tumbleweed": symbolic.LogoOpensuse,
	"opensuse":            symbolic.LogoOpensuse,
	"pop":                 symbolic.LogoPopos,
	"rhel":                symbolic.LogoRedhat,
	"rocky":               symbolic.LogoRockylinux,
	"slackware":           symbolic.LogoSlackware,
	"solus":               symbolic.LogoSolus,
	"steamos":             symbolic.LogoSteam,
	"ubuntu":              symbolic.LogoUbuntu,
	"ubuntumate":          symbolic.LogoUbuntumate,
	"void":                symbolic.LogoVoidlinux,
	"xubuntu":             symbolic.LogoXubuntu,
	"zorin":               symbolic.LogoZorin,
}

// dashboardIcon is the override when set;
// otherwise the bundled distro icon, the os-release LOGO, then
// distributor-logo-<id>, each only when the theme has it; the dashboard
// glyph last.
func dashboardIcon(override string, distro func() (distroInfo, bool), exists func(string) bool) string {
	if override != "" {
		return override
	}
	info, ok := distro()
	if !ok {
		return config.DashboardFallbackIcon
	}
	if icon, ok := bundledDistroIcons[info.id]; ok && exists(icon) {
		return icon
	}
	if info.logo != "" && exists(info.logo) {
		return info.logo
	}
	if logo := "distributor-logo-" + info.id; exists(logo) {
		return logo
	}
	return config.DashboardFallbackIcon
}

// dashboardModule is the icon-only quick-access button; its default
// left-click opens the dashboard dropdown through the shared binding
// path.
type dashboardModule struct {
	btn *barButton
}

func newDashboard(ctx ModuleContext) (Module, error) {
	cfg := ctx.Config.Dashboard
	icon := barview.Icon(cfg.Icon())
	if cfg.IconOverride == "" {
		mountOffLoop(ctx, func() {
			name := dashboardIcon(cfg.IconOverride, ctx.distro, widget.ThemeIconExists)
			returnToLoop(ctx, func() { icon.SetThemeName(name) })
		})
	}
	return &dashboardModule{btn: newBarButton(ctx, icon, "")}, nil
}

func (m *dashboardModule) Root() widget.Widget { return m.btn }

func (m *dashboardModule) button() *barButton { return m.btn }
