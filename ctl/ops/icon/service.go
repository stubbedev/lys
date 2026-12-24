package icon

import (
	"context"
	"net/http"
	"os"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/launch"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/icons"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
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

func onDirectory(c *dial.Connections) op.Service[library] {
	return op.Service[library]{
		Name: locale.Key("icon-service"),
		Dial: func(context.Context) (library, error) {
			manager, err := icons.NewManager(&http.Client{Timeout: icons.FetchTimeout})
			if err != nil {
				return nil, err
			}
			return directory{manager, c.SessionBus}, nil
		},
	}
}

type directory struct {
	*icons.Manager

	session func(context.Context) (*dbus.Conn, error)
}

func (d directory) Wanted() ([]icons.MissingIcon, error) {
	user, err := config.LoadUser(os.Getenv, config.StderrDiagnostics)
	if err != nil {
		return nil, err
	}
	return d.Missing(icons.Referenced(user.Value()))
}

func (d directory) InstallMissing(ctx context.Context, wanted []icons.MissingIcon) icons.SyncSummary {
	return icons.InstallMissing(ctx, wanted, d.Manager)
}

func (d directory) Open() error {
	if err := d.Registry().EnsureSetup(); err != nil {
		return err
	}
	return launch.On(d.session).OpenFolder(d.Registry().BasePath())
}
