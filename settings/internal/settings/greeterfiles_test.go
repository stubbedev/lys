package settings

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/login/dmsocket"
	"github.com/stubbedev/lys/login/program"
)

func greeterHost(files hostFiles, missing string) host {
	return host{
		env:   func(name string) string { return map[string]string{xdg.StateHomeEnv: "/state"}[name] },
		files: files,
		lookPath: func(program string) (string, error) {
			if program == missing {
				return "", fs.ErrNotExist
			}
			return "/bin/" + program, nil
		},
	}
}

func TestTheGreeterIsStagedForRootAndRememberedOnTheHostsFiles(t *testing.T) {
	files := newMemFiles(nil)
	h := greeterHost(files, "")
	k := testKit(t, "")
	_ = k.store.set("login.show-clock", false)
	var argv []string
	var staged string
	to := greeterTarget{runtimeDir: "/run/user/1000", run: func(_ context.Context, args ...string) ([]byte, error) {
		argv = args
		staged = files.text(t, args[len(args)-1])
		return nil, nil
	}}
	if pending, err := greeterPendingChanges(h, k.store); err != nil || !pending {
		t.Fatalf("never applied, pending %v, %v", pending, err)
	}
	if err := applyGreeter(h, k.store, to); err != nil {
		t.Fatal(err)
	}
	if len(argv) != 5 || !slices.Equal(argv[:4], []string{"/bin/" + greeterPrivilegedProgram, "--disable-internal-agent", "/bin/" + program.Login, "apply-config"}) {
		t.Fatalf("root is asked with %q", argv)
	}
	if doc, err := config.ParseYAML(staged); err != nil || len(doc) != 1 {
		t.Fatalf("staged %q: %v", staged, err)
	}
	if _, err := files.Stat(filepath.Dir(argv[4])); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the staging directory of %s is left behind: %v", argv[4], err)
	}
	if got := files.text(t, "/state/lys-settings/"+greeterAppliedFile); got != staged {
		t.Errorf("remembered %q, staged %q", got, staged)
	}
	if pending, err := greeterPendingChanges(h, k.store); err != nil || pending {
		t.Errorf("after applying, pending %v, %v", pending, err)
	}
}

func TestWithoutPkexecTheGreeterIsNeitherAppliedNorRemembered(t *testing.T) {
	files := newMemFiles(nil)
	h := greeterHost(files, greeterPrivilegedProgram)
	k := testKit(t, "")
	to := greeterTarget{runtimeDir: "/run/user/1000", run: func(context.Context, ...string) ([]byte, error) {
		t.Error("a change was run as root without pkexec")
		return nil, nil
	}}
	if err := applyGreeter(h, k.store, to); !errors.Is(err, dmsocket.ErrNoDaemon) {
		t.Fatalf("applied without pkexec: %v", err)
	}
	if _, err := files.Stat("/state/lys-settings/" + greeterAppliedFile); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a change never applied is remembered: %v", err)
	}
	if entries, err := files.ReadDir("/tmp"); err != nil || len(entries) != 0 {
		t.Errorf("the staging is left behind: %v, %v", entries, err)
	}
}
