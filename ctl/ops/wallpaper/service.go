package wallpaper

import (
	"context"
	"iter"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/latest"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/wallpaperipc"
)

// wallpapers is what the operations need of the wallpaper service. An
// output goes by its name, and "" is every one.
type wallpapers interface {
	State(context.Context) (wallpaperipc.State, error)
	// Follow is the state now and after each change, until ctx ends.
	Follow(context.Context) iter.Seq2[wallpaperipc.State, error]
	Set(ctx context.Context, output, path string) error
	SetFit(ctx context.Context, output string, fit wallpapermode.FitMode) error
	StartCycling(ctx context.Context, directory string, interval time.Duration, order wallpapermode.CyclingMode) error
	StopCycling(context.Context) error
	Next(context.Context) error
	Previous(context.Context) error
	SetThemingOutput(ctx context.Context, output string) error
	ExtractColors(context.Context) error
}

func onWallpaper1(c *dial.Connections) op.Service[wallpapers] {
	return dial.Session(c, dial.Identity{Name: locale.Key("wallpaper-service"), Provider: identity.Name},
		func(conn *dbus.Conn) wallpapers { return service{wallpaperipc.NewClient(conn)} })
}

// service is the wallpaper service over Wallpaper1.
type service struct{ *wallpaperipc.Client }

func (s service) Follow(ctx context.Context) iter.Seq2[wallpaperipc.State, error] {
	return latest.Of(ctx, s.Client.Follow)
}
