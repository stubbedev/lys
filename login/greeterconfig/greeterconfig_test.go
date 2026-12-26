package greeterconfig

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/login/program"
)

func readRuntime(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out, err := config.ParseYAML(string(data))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// stageWrite stages text as a file and writes the change to the
// runtime file in dir.
func stageWrite(t *testing.T, dir, text string) (string, error) {
	t.Helper()
	staged := filepath.Join(dir, "staged.yaml")
	if err := os.WriteFile(staged, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Stage(staged)
	if err != nil {
		return "", err
	}
	return checkWrite(c, filepath.Join(dir, "runtime.yaml"))
}

func TestWriteKeepsOnlyTheAllowlistedKeys(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "runtime.yaml"), []byte("styling:\n  theme: kept\n"), 0o600)
	dest, err := stageWrite(t, dir, "login:\n  background-color: \"#123456\"\n  evil: x\n  greeter:\n    show-user-list: false\n  lock:\n    pam-service: evil\ngeneral:\n  foo: 1\n")
	if err != nil {
		t.Fatal(err)
	}
	out := readRuntime(t, dest)
	g := out["login"].(map[string]any)
	if g["background-color"] != "#123456" || g["evil"] != nil || out["general"] != nil || g["lock"] != nil ||
		g["greeter"].(map[string]any)["show-user-list"] != false {
		t.Errorf("runtime.yaml = %v", out)
	}
	if out["styling"].(map[string]any)["theme"] != "kept" {
		t.Error("other runtime.yaml tables must survive")
	}
	if _, err := os.Stat(filepath.Join(dir, "config.yaml")); err == nil {
		t.Error("the write touched config.yaml")
	}
	if fi, _ := os.Stat(dest); fi.Mode().Perm() != 0o644 {
		t.Errorf("runtime.yaml mode = %v, want world-readable", fi.Mode().Perm())
	}

	if _, err := stageWrite(t, dir, "general:\n  foo: 1\n"); err == nil {
		t.Error("a file without login screen keys applied")
	}
	dest, err = stageWrite(t, dir, "show-clock: false\n")
	if err != nil || readRuntime(t, dest)["login"].(map[string]any)["show-clock"] != false {
		t.Errorf("bare top-level keys: %v", err)
	}
	if _, err := stageWrite(t, dir, "[greeter]\nshow-clock = false\n"); err == nil || !strings.Contains(err.Error(), "invalid YAML") {
		t.Errorf("a TOML staged file: %v", err)
	}
}

// Image mode carries the image staged by the user and writes it next
// to the config; color mode leaves a home path alone and reads nothing.
func TestImageBackgrounds(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "wall.png")
	_ = os.WriteFile(src, []byte("PNGDATA"), 0o600)
	dest, err := stageWrite(t, dir, "login:\n  background-mode: image\n  background-image: \""+src+"\"\n")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "greeter-background.png")
	if got := readRuntime(t, dest)["login"].(map[string]any)["background-image"]; got != want {
		t.Errorf("background-image = %v, want %s", got, want)
	}
	if data, _ := os.ReadFile(want); string(data) != "PNGDATA" {
		t.Errorf("copied %q", data)
	}
	if fi, _ := os.Stat(want); fi.Mode().Perm() != 0o644 {
		t.Errorf("copy mode = %v, want world-readable", fi.Mode().Perm())
	}

	staged := filepath.Join(dir, "color.yaml")
	_ = os.WriteFile(staged, []byte("login:\n  background-mode: color\n  background-image: /nonexistent/x.png\n"), 0o600)
	c, err := Stage(staged)
	if err != nil || c.Image != nil {
		t.Fatalf("color mode: %+v, %v", c, err)
	}
	dest, err = checkWrite(c, filepath.Join(dir, "runtime.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if got := readRuntime(t, dest)["login"].(map[string]any)["background-image"]; got != "/nonexistent/x.png" {
		t.Errorf("color mode rewrote the path: %v", got)
	}

	if _, err := stageWrite(t, dir, "login:\n  background-mode: image\n  background-image: /nonexistent/secret\n"); err == nil {
		t.Error("an image the stager cannot read was staged")
	}
}

// Write trusts nothing a Change carries beyond the allowlisted keys: an
// image background needs its image, and the image's extension cannot
// leave the runtime file's directory.
func TestWriteRefusesAMalformedChange(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "etc", "runtime.yaml")
	image := "login:\n  background-mode: image\n  background-image: /home/u/w.png\n"
	for name, c := range map[string]Change{
		"no image":             {Staged: image},
		"a path as extension":  {Staged: image, Image: &Image{Ext: "/../../evil", Data: []byte("x")}},
		"an oversized image":   {Staged: image, Image: &Image{Ext: ".png", Data: make([]byte, MaxImage+1)}},
		"a mode not text":      {Staged: "login:\n  background-mode: [image]\n"},
		"an image not text":    {Staged: "login:\n  background-mode: image\n  background-image: 5\n"},
		"an oversized staging": {Staged: "show-clock: true\n" + strings.Repeat("#", MaxStaged)},
	} {
		if _, err := checkWrite(c, cfg); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "etc")); len(entries) != 0 {
		t.Errorf("a refused change left %v", entries)
	}
	dest, err := checkWrite(Change{Staged: image, Image: &Image{Data: []byte("x")}}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got := readRuntime(t, dest)["login"].(map[string]any)["background-image"]; got != filepath.Join(dir, "etc", "greeter-background.img") {
		t.Errorf("an image without an extension went to %v", got)
	}
}

func checkWrite(c Change, runtimePath string) (string, error) {
	checked, err := c.Check()
	if err != nil {
		return "", err
	}
	return Write(checked, runtimePath)
}

// formerFiles lays out a system config directory holding what lys-login
// wrote beside the config before, and the runtime path it moves to.
func formerFiles(t *testing.T, runtime string, background []byte) (configPath, runtimePath string) {
	t.Helper()
	etc := t.TempDir()
	if background != nil {
		if err := os.WriteFile(filepath.Join(etc, "greeter-background.png"), background, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runtime = strings.ReplaceAll(runtime, "ETC", etc)
	if err := os.WriteFile(filepath.Join(etc, "runtime.yaml"), []byte(runtime), 0o644); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(etc, "config.yaml"), filepath.Join(t.TempDir(), program.Login, "greeter", "runtime.yaml")
}

func exists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

// The runtime file lys-login wrote beside the system config moves to the
// runtime path whole, with the background it wrote there, and the
// image's path follows it. A second run finds nothing to move.
func TestMigrateMovesTheRuntimeAndItsBackground(t *testing.T) {
	configPath, runtimePath := formerFiles(t, "styling:\n  theme: kept\nlogin:\n  background-mode: image\n  background-image: ETC/greeter-background.png\n  show-clock: false\n", []byte("PNGDATA"))
	etc := filepath.Dir(configPath)
	moved, err := Migrate(configPath, runtimePath)
	if err != nil || !moved {
		t.Fatalf("Migrate = %v, %v; want moved", moved, err)
	}
	out := readRuntime(t, runtimePath)
	login := out["login"].(map[string]any)
	background := filepath.Join(filepath.Dir(runtimePath), "greeter-background.png")
	if login["background-image"] != background || login["show-clock"] != false || out["styling"].(map[string]any)["theme"] != "kept" {
		t.Errorf("the moved runtime file = %v", out)
	}
	if data, err := os.ReadFile(background); err != nil || string(data) != "PNGDATA" {
		t.Errorf("the moved background = %q, %v", data, err)
	}
	for _, mode := range []string{runtimePath, background} {
		if fi, err := os.Stat(mode); err != nil || fi.Mode().Perm() != 0o644 {
			t.Errorf("%s: %v, want world-readable", mode, err)
		}
	}
	if exists(t, filepath.Join(etc, "runtime.yaml")) || exists(t, filepath.Join(etc, "greeter-background.png")) {
		t.Error("the former files stayed beside the system config")
	}
	if moved, err := Migrate(configPath, runtimePath); err != nil || moved {
		t.Errorf("a second Migrate = %v, %v; want nothing to move", moved, err)
	}
}

// A background the former file names elsewhere is the user's, not one
// lys-login wrote: its path stays as it is.
func TestMigrateLeavesABackgroundItDidNotWrite(t *testing.T) {
	configPath, runtimePath := formerFiles(t, "login:\n  background-mode: image\n  background-image: /usr/share/backgrounds/x.png\n", nil)
	if moved, err := Migrate(configPath, runtimePath); err != nil || !moved {
		t.Fatalf("Migrate = %v, %v", moved, err)
	}
	if got := readRuntime(t, runtimePath)["login"].(map[string]any)["background-image"]; got != "/usr/share/backgrounds/x.png" {
		t.Errorf("background-image = %v, want the user's path", got)
	}
}

func TestAChangeWhoseBackgroundIsNotTextIsNotStaged(t *testing.T) {
	for staged, key := range map[string]string{
		"login:\n  background-mode: 5\n":                             "background-mode",
		"login:\n  background-mode: image\n  background-image: {}\n": "background-image",
	} {
		if _, err := NewChange(staged); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), key) {
			t.Errorf("%q: %v, want ErrInvalid naming %s", staged, err, key)
		}
	}
	for _, staged := range []string{
		"login:\n  background-mode: image\n",
		"login:\n  background-mode: image\n  background-image: \"\"\n",
		"login:\n  background-mode: color\n  background-image: 5\n",
		"login:\n  show-clock: true\n",
	} {
		if c, err := NewChange(staged); err != nil || c.Image != nil {
			t.Errorf("%q: %+v, %v; want a change without an image", staged, c, err)
		}
	}
}

func TestMigrateWithNothingToMoveWritesNothing(t *testing.T) {
	root := t.TempDir()
	runtimePath := filepath.Join(root, program.Login, "greeter", "runtime.yaml")
	if moved, err := Migrate(filepath.Join(root, "etc", "config.yaml"), runtimePath); err != nil || moved {
		t.Fatalf("Migrate = %v, %v; want nothing to move", moved, err)
	}
	if exists(t, filepath.Dir(runtimePath)) {
		t.Error("Migrate with nothing to move created the runtime directory")
	}
	same := filepath.Join(root, "runtime.yaml")
	if err := os.WriteFile(same, []byte("login:\n  show-clock: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if moved, err := Migrate(filepath.Join(root, "config.yaml"), same); err != nil || moved || !exists(t, same) {
		t.Errorf("a runtime path beside the config = %v, %v; want it left as the runtime file", moved, err)
	}
}

// What Migrate cannot carry over whole is an error that leaves the
// former file where it was and writes nothing in its place.
func TestMigrateDropsNothing(t *testing.T) {
	for name, c := range map[string]struct {
		runtime    string
		background []byte
		existing   bool
		want       string
	}{
		"both files":      {runtime: "login:\n  show-clock: false\n", existing: true, want: "two files"},
		"invalid YAML":    {runtime: "login: [\n", want: "is invalid"},
		"a missing image": {runtime: "login:\n  background-mode: image\n  background-image: ETC/greeter-background.png\n", want: "the background it names"},
	} {
		t.Run(name, func(t *testing.T) {
			configPath, runtimePath := formerFiles(t, c.runtime, c.background)
			former := filepath.Join(filepath.Dir(configPath), "runtime.yaml")
			if c.existing {
				if err := os.MkdirAll(filepath.Dir(runtimePath), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(runtimePath, []byte("login:\n  show-clock: true\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			moved, err := Migrate(configPath, runtimePath)
			if moved || err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), former) {
				t.Fatalf("Migrate = %v, %v; want an error naming %s that says %q", moved, err, former, c.want)
			}
			if c.existing != errors.Is(err, ErrBothRuntimes) {
				t.Errorf("errors.Is(%v, ErrBothRuntimes) = %v", err, !c.existing)
			}
			if !exists(t, former) {
				t.Error("the former file is gone after a failed move")
			}
			if c.existing {
				if got := readRuntime(t, runtimePath)["login"].(map[string]any)["show-clock"]; got != true {
					t.Errorf("the failed move changed the runtime file: show-clock %v", got)
				}
			} else if exists(t, runtimePath) {
				t.Error("a failed move wrote the runtime file")
			}
		})
	}
}

func TestNewChangeReadsTheImageWithTheCallersRights(t *testing.T) {
	src := filepath.Join(t.TempDir(), "wall.jpg")
	if err := os.WriteFile(src, []byte("JPEG"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := NewChange("login:\n  background-mode: image\n  background-image: " + src + "\n")
	if err != nil {
		t.Fatal(err)
	}
	if c.Image == nil || c.Image.Ext != ".jpg" || string(c.Image.Data) != "JPEG" {
		t.Errorf("image = %+v", c.Image)
	}
	if _, err := c.Check(); err != nil {
		t.Errorf("a change NewChange made fails Check: %v", err)
	}
	for name, staged := range map[string]string{
		"no login keys": "general:\n  foo: 1\n",
		"not YAML":      "login: [",
		"oversized":     "show-clock: true\n" + strings.Repeat("#", MaxStaged),
	} {
		if _, err := NewChange(staged); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	if _, err := NewChange("login:\n  background-mode: image\n  background-image: /nonexistent/x.png\n"); err == nil || errors.Is(err, ErrInvalid) {
		t.Errorf("an unreadable image: %v, want a read failure", err)
	}
}
