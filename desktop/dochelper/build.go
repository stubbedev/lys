package dochelper

import (
	"debug/buildinfo"
	"debug/elf"
	"debug/gosym"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// goEnv is the environment Program is built in past CGO_ENABLED=0, as
// a JSON object of variables, which its Nix package reads too.
//
//go:embed goenv.json
var goEnv []byte

// buildVars is goEnv's variables by name.
func buildVars() (map[string]string, error) {
	var vars map[string]string
	if err := json.Unmarshal(goEnv, &vars); err != nil {
		return nil, fmt.Errorf("%s: reading its build environment: %w", Program, err)
	}
	return vars, nil
}

// BuildEnv is the environment Program is built in past CGO_ENABLED=0,
// as KEY=value entries in the order of their keys: its Nix package's,
// for the tests that build it to build it the same way. It leaves out
// the Green Tea collector, which dies of a segmentation fault where
// the memory limit Program holds itself to should end it as out of
// memory.
func BuildEnv() ([]string, error) {
	vars, err := buildVars()
	if err != nil {
		return nil, err
	}
	env := make([]string, 0, len(vars))
	for _, k := range slices.Sorted(maps.Keys(vars)) {
		env = append(env, k+"="+vars[k])
	}
	return env, nil
}

// CheckBuild fails for a Go program at path whose build info does not
// record each variable of BuildEnv at its value: one not built in the
// environment Program is.
func CheckBuild(path string) error {
	vars, err := buildVars()
	if err != nil {
		return err
	}
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		return fmt.Errorf("%s: reading the build info of %s: %w", Program, path, err)
	}
	settings := make(map[string]string, len(info.Settings))
	for _, s := range info.Settings {
		settings[s.Key] = s.Value
	}
	for _, k := range slices.Sorted(maps.Keys(vars)) {
		if got, ok := settings[k]; !ok || got != vars[k] {
			return fmt.Errorf("%s is built with %s=%q, want %s=%q as %s is", path, k, got, k, vars[k], Program)
		}
	}
	return nil
}

// RendererPackage is the import path of the document renderer's
// packages, which parse untrusted documents and which only Program may
// link.
const RendererPackage = "github.com/stubbedev/lys/lib/third_party/folio"

// LinksRenderer reports whether the Go program at path, an ELF binary,
// links a function of RendererPackage's packages: its function table,
// which a build keeps however it is stripped, names one.
func LinksRenderer(path string) (_ bool, err error) {
	f, err := elf.Open(path)
	if err != nil {
		return false, fmt.Errorf("%s: reading %s: %w", Program, path, err)
	}
	defer func() {
		if cerr := f.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("%s: closing %s: %w", Program, path, cerr)
		}
	}()
	pcln, text := f.Section(".gopclntab"), f.Section(".text")
	if pcln == nil || text == nil {
		return false, fmt.Errorf("%s: %s has no Go function table", Program, path)
	}
	data, err := pcln.Data()
	if err != nil {
		return false, fmt.Errorf("%s: reading the function table of %s: %w", Program, path, err)
	}
	table, err := gosym.NewTable(nil, gosym.NewLineTable(data, text.Addr))
	if err != nil {
		return false, fmt.Errorf("%s: reading the function table of %s: %w", Program, path, err)
	}
	for _, fn := range table.Funcs {
		if pkg := fn.PackageName(); pkg == RendererPackage || strings.HasPrefix(pkg, RendererPackage+"/") {
			return true, nil
		}
	}
	return false, nil
}
