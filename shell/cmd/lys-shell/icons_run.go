package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/icons"
	"github.com/stubbedev/lys/desktop/icons/iconsearch"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/internal/cli"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// iconManager opens the icon manager the icons commands work through.
type iconManager func() (*icons.Manager, error)

// cdnIcons opens the icon manager over the default registry, fetching
// through client.
func cdnIcons(client *http.Client) iconManager {
	return func() (*icons.Manager, error) { return icons.NewManager(client) }
}

// cliError is an error whose text is printed verbatim after "Error: ".
type cliError string

func (e cliError) Error() string { return string(e) }

// setup copies the icons embedded in the binary into the icons
// directory.
func (open iconManager) setup(m *cli.Matches) error {
	manager, err := open()
	if err != nil {
		return err
	}
	names, err := manager.InstallBundle()
	for _, n := range names {
		fmt.Fprintf(m.Stdout(), "Installed: %s\n", n)
	}
	if _, ok := errors.AsType[*icons.DirectoryError](err); ok {
		return cliError("Failed to create icons directory: " + err.Error())
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(m.Stdout(), "\n%d icons installed to %s\n", len(names), manager.Registry().IconsDir())
	return nil
}

func (open iconManager) install(m *cli.Matches) error {
	name, _ := cli.Value[string](m, "source")
	source, err := icons.SourceByCLIName(name)
	if err != nil {
		return err
	}
	manager, err := open()
	if err != nil {
		return err
	}
	result, err := manager.Install(context.Background(), source, cli.Values[string](m, "slugs"))
	if err != nil {
		return err
	}
	for _, n := range result.Installed {
		fmt.Fprintf(m.Stdout(), "Installed: %s\n", n)
	}
	for _, f := range result.Failed {
		fmt.Fprintf(m.Stderr(), "Failed: %s - %s\n", f.Slug, f.Error)
	}
	if len(result.Failed) > 0 {
		fmt.Fprintf(m.Stderr(), "\n%d installed, %d failed\n", len(result.Installed), len(result.Failed))
	}
	return nil
}

func (open iconManager) importIcons(m *cli.Matches) error {
	src, _ := cli.Value[string](m, "path")
	manager, err := open()
	if err != nil {
		return err
	}
	if st, err := os.Stat(src); err == nil && st.IsDir() {
		result, err := manager.ImportDir(src)
		if err != nil {
			return err
		}
		if len(result.Installed) == 0 && len(result.Failed) == 0 {
			fmt.Fprintf(m.Stdout(), "No SVG files found in %s\n", src)
			return nil
		}
		for _, n := range result.Installed {
			fmt.Fprintf(m.Stdout(), "Imported: %s\n", n)
		}
		for _, f := range result.Failed {
			fmt.Fprintf(m.Stderr(), "Failed %s: %s\n", f.Slug, f.Error)
		}
		fmt.Fprintf(m.Stdout(), "\nImported %d icons (%d failed)\n", len(result.Installed), len(result.Failed))
		if len(result.Installed) == 0 {
			return cliError("All imports failed")
		}
		return nil
	}
	name, ok := cli.Value[string](m, "name")
	if !ok {
		return cliError("Name required when importing a single file")
	}
	iconName, err := manager.ImportLocal(src, name)
	if err != nil {
		return err
	}
	fmt.Fprintf(m.Stdout(), "Imported: %s\n", iconName)
	return nil
}

// remove stops at the first failure.
func (open iconManager) remove(m *cli.Matches) error {
	manager, err := open()
	if err != nil {
		return err
	}
	for _, name := range cli.Values[string](m, "names") {
		if err := manager.Remove(name); err != nil {
			return err
		}
		fmt.Fprintf(m.Stdout(), "Removed: %s\n", name)
	}
	return nil
}

func iconsSources(m *cli.Matches) error {
	out := m.Stdout()
	fmt.Fprint(out, "\nAvailable icon sources:\n\n")
	for _, s := range icons.Sources {
		fmt.Fprintf(out, "  %-16s %-6s %s\n", s.CLIName, s.Prefix+"-", s.Description)
		fmt.Fprintf(out, "  %-16s        %s\n\n", "", s.Website)
	}
	return nil
}

func (open iconManager) list(m *cli.Matches) error {
	manager, err := open()
	if err != nil {
		return err
	}
	all, err := manager.List()
	if err != nil {
		return err
	}
	prefix, filtered := cli.Value[string](m, "source")
	var names []string
	for _, n := range all {
		if !filtered || strings.HasPrefix(n, prefix+"-") {
			names = append(names, n)
		}
	}
	out := m.Stdout()
	if len(names) == 0 {
		if filtered {
			fmt.Fprintf(out, "No icons installed with prefix '%s-'\n", prefix)
		} else {
			fmt.Fprintln(out, "No icons installed")
		}
		return nil
	}
	if m.Flag("interactive") {
		return pickIcon(os.Stdin, out, names, copyIcon(out))
	}
	fmt.Fprintf(out, "\nInstalled icons (%d):\n\n", len(names))
	for _, n := range names {
		fmt.Fprintf(out, "  %s\n", n)
	}
	fmt.Fprintln(out)
	return nil
}

// iconPickLimit is how many of the best matches the picker lists.
const iconPickLimit = 20

// pickIcon asks on in for a search, lists the best matches on out by
// number and hands the one picked by its number to pick. Any other line
// searches again; an empty line or the end of in picks nothing.
func pickIcon(in io.Reader, out io.Writer, names []string, pick func(string) error) error {
	index := iconsearch.New(names)
	lines := bufio.NewScanner(in)
	var shown []string
	for {
		if len(shown) == 0 {
			fmt.Fprint(out, "Search icons: ")
		} else {
			fmt.Fprintf(out, "Pick 1-%d, or search again (empty quits): ", len(shown))
		}
		if !lines.Scan() {
			fmt.Fprintln(out)
			if err := lines.Err(); err != nil {
				return cliError("Failed to read the search: " + err.Error())
			}
			return nil
		}
		line := strings.TrimSpace(lines.Text())
		if line == "" {
			return nil
		}
		if n, err := strconv.Atoi(line); err == nil && n >= 1 && n <= len(shown) {
			return pick(shown[n-1])
		}
		ranked := index.Search(line)
		if len(ranked) == 0 {
			fmt.Fprintf(out, "No icons match '%s'\n", line)
			shown = nil
			continue
		}
		shown = ranked[:min(len(ranked), iconPickLimit)]
		for i, n := range shown {
			fmt.Fprintf(out, "%3d  %s\n", i+1, n)
		}
		if more := len(ranked) - len(shown); more > 0 {
			fmt.Fprintf(out, "     ... %d more\n", more)
		}
	}
}

// copyIcon copies name through the running shell and says so.
func copyIcon(out io.Writer) func(string) error {
	return func(name string) error {
		if err := copyToClipboard(name); err != nil {
			return err
		}
		fmt.Fprintf(out, "Copied to clipboard: %s\n", name)
		return nil
	}
}

// iconsOpen sets the directory up and opens it with the default app
// for directories without waiting.
func iconsOpen(m *cli.Matches) error {
	registry, err := icons.NewRegistry()
	if err != nil {
		return err
	}
	if err := registry.EnsureSetup(); err != nil {
		return err
	}
	base := registry.BasePath()
	if err := opener.Scan(xdg.OS, mime.Load(xdg.OS.DataSearchPath())).Open(base, launcher.AppContext(spawn.New(), launcher.FindTerminal("", os.Getenv), "")); err != nil {
		return cliError("Failed to open the icons directory: " + err.Error())
	}
	fmt.Fprintf(m.Stdout(), "Opened: %s\n", base)
	return nil
}

func (open iconManager) export(m *cli.Matches) error {
	dest, _ := cli.Value[string](m, "destination")
	manager, err := open()
	if err != nil {
		return err
	}
	names, err := manager.Export(dest)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		fmt.Fprintln(m.Stdout(), "No icons installed")
		return nil
	}
	fmt.Fprintf(m.Stdout(), "Exported %d icons to %s\n", len(names), dest)
	return nil
}

func (open iconManager) sync(m *cli.Matches) error {
	referenced, err := referencedIcons()
	if err != nil {
		return err
	}
	manager, err := open()
	if err != nil {
		return err
	}
	missing, err := manager.Missing(referenced)
	if err != nil {
		return err
	}
	out := m.Stdout()
	if len(missing) == 0 {
		fmt.Fprintf(out, "All %d referenced icons already installed.\n", len(referenced))
		return nil
	}
	if m.Flag("dry_run") {
		fmt.Fprintf(out, "Would install %d icons:\n", len(missing))
		for _, icon := range missing {
			switch icon.From {
			case icons.FromImport:
				fmt.Fprintf(out, "  %s (no auto-install: import manually)\n", icon.Name)
			case icons.FromBundle:
				fmt.Fprintf(out, "  %s (bundled)\n", icon.Name)
			case icons.FromCDN:
				fmt.Fprintf(out, "  %s (from %s)\n", icon.Name, icon.Source)
			}
		}
		return nil
	}
	summary := icons.InstallMissing(context.Background(), missing, manager)
	for _, n := range summary.Installed {
		fmt.Fprintf(out, "Installed: %s\n", n)
	}
	for _, s := range summary.Skipped {
		fmt.Fprintf(out, "Skipped (manual import required): %s\n", s)
	}
	for _, f := range summary.Failed {
		fmt.Fprintf(m.Stderr(), "Failed: %s - %s\n", f.Name, f.Error)
	}
	fmt.Fprintf(out, "\n%d installed, %d skipped, %d failed\n", len(summary.Installed), len(summary.Skipped), len(summary.Failed))
	return nil
}

// referencedIcons is the icon names the effective config mentions:
// every string leaf of the serialized config.
func referencedIcons() (map[string]bool, error) {
	svc, err := config.LoadUser(os.Getenv, config.StderrDiagnostics)
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}
	return icons.Referenced(svc.Value()), nil
}
