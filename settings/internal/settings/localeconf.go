package settings

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/atomicfile"
)

const localeConfName = "locale.conf"

func localeConfPath(h host) (string, error) {
	config, err := h.configHome()
	if err != nil {
		return "", fmt.Errorf("find the user's %s: %w", localeConfName, err)
	}
	return filepath.Join(config, localeConfName), nil
}

func readLocaleConf(path string) (map[string]string, []string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the user's locale.conf
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", path, err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	values := map[string]string{}
	for _, l := range lines {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok && !strings.HasPrefix(k, "#") {
			values[k] = strings.Trim(v, `"`)
		}
	}
	return values, lines, nil
}

func writeLocaleConf(path, key, value string) error {
	_, lines, err := readLocaleConf(path)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(lines, func(l string) bool {
		k, _, ok := strings.Cut(strings.TrimSpace(l), "=")
		return ok && k == key
	})
	switch {
	case value == "" && at >= 0:
		lines = slices.Delete(lines, at, at+1)
	case value == "":
	case at >= 0:
		lines[at] = key + "=" + value
	default:
		lines = append(lines, key+"="+value)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // ~/.config
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}
	text := strings.Join(lines, "\n")
	if text != "" {
		text += "\n"
	}
	if err := atomicfile.WriteFile(path, []byte(text), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
