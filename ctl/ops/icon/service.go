package icon

import (
	"context"
	"net/http"
	"os"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/icons"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/terminal"
	"github.com/stubbedev/lys/lib/xdg"
)

type library interface {
	Registry() *icons.Registry
	List() ([]string, error)
	IsInstalled(name string) bool
	Install(ctx context.Context, from icons.Source, slugs []string) (icons.InstallResult, error)
	Import(path, name string) (icons.InstallResult, error)
	InstallBundle() ([]string, error)
	Remove(name string) error
	Export(dir string) ([]string, error)
	Wanted() ([]icons.MissingIcon, error)
	InstallMissing(ctx context.Context, wanted []icons.MissingIcon) icons.SyncSummary
	Open() error
}

func onDirectory() op.Service[library] {
	return op.Service[library]{
		Name: "the icons",
		Dial: func(context.Context) (library, error) {
			manager, err := icons.NewManager(&http.Client{Timeout: icons.FetchTimeout})
			if err != nil {
				return nil, err
			}
			return directory{manager}, nil
		},
	}
}

type directory struct{ *icons.Manager }

func (d directory) Wanted() ([]icons.MissingIcon, error) {
	dir, err := config.Dir(os.Getenv)
	if err != nil {
		return nil, err
	}
	return d.Missing(icons.Referenced(config.Load(dir, config.StderrDiagnostics).Value()))
}

func (d directory) InstallMissing(ctx context.Context, wanted []icons.MissingIcon) icons.SyncSummary {
	return icons.InstallMissing(ctx, wanted, d.Manager)
}

func (d directory) Open() error {
	if err := d.Registry().EnsureSetup(); err != nil {
		return err
	}
	apps := opener.Scan(xdg.OS, mime.Load(xdg.OS.DataSearchPath()))
	spawner := spawn.New()
	defer spawner.Settle()
	return apps.Open(d.Registry().BasePath(), desktopentry.LaunchContext{
		Spawner:  spawner,
		Terminal: func() (string, error) { return terminal.Detect("", os.Getenv) },
	})
}
