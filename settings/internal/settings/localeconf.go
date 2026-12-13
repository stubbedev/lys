package settings

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
)

const localeConfName = "locale.conf"

// localeConf is the user's locale.conf on files.
type localeConf struct {
	files hostFiles
	path  string
}

func (h host) localeConf() (localeConf, error) {
	config, err := h.configHome()
	if err != nil {
		return localeConf{}, fmt.Errorf("find the user's %s: %w", localeConfName, err)
	}
	return localeConf{files: h.files, path: filepath.Join(config, localeConfName)}, nil
}

func (c localeConf) read() (map[string]string, []string, error) {
	path := c.path
	data, err := c.files.ReadFile(path)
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

func (c localeConf) write(key, value string) error {
	path := c.path
	_, lines, err := c.read()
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
	if err := c.files.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}
	text := strings.Join(lines, "\n")
	if text != "" {
		text += "\n"
	}
	if err := c.files.WriteFile(path, []byte(text), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
