package capture

import (
	"context"
	"iter"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/action"
	"github.com/stubbedev/lys/ctl/ops/internal/latest"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/portaldialogs"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/shell/service/recorderipc"
	"github.com/stubbedev/lys/shell/service/screenshotipc"
)

// screenshots is what the operations need of the screenshot service.
type screenshots interface {
	Capture(context.Context, portaldialogs.Caller, screenshotipc.Shot) (string, error)
	Read(context.Context, portaldialogs.Caller, config.ScreenReading) (string, error)
	PickColorText(context.Context, portaldialogs.Caller, screenshotipc.Pick) (string, error)
}

// recorder is what the operations need of the screen recorder.
type recorder interface {
	Status(context.Context) (recorderipc.Status, error)
	// Follow is the status now and after each change, until ctx ends.
	Follow(context.Context) iter.Seq2[recorderipc.Status, error]
	Start(context.Context) (string, error)
	Stop(context.Context) (string, error)
	Pause(context.Context) error
	Resume(context.Context) error
	StartReplay(context.Context) error
	StopReplay(context.Context) error
	SaveReplay(context.Context) (string, error)
	Now() time.Time
}

// desk is what there is to capture.
type desk interface {
	action.WindowLister
	action.OutputLister
	// Overview is whether the windows of every workspace are shown at once.
	Overview(context.Context) (bool, error)
}

type services struct {
	screenshots op.Service[screenshots]
	recorder    op.Service[recorder]
	desk        op.Service[desk]
}

func reached(c *dial.Connections) services {
	return services{
		screenshots: dial.Session(c, dial.Identity{Name: locale.Key("capture-service-screenshots"), Provider: identity.Name},
			func(conn *dbus.Conn) screenshots { return screenshotipc.NewClient(conn) }),
		recorder: dial.Session(c, dial.Identity{Name: locale.Key("capture-service-recorder"), Provider: identity.Name},
			func(conn *dbus.Conn) recorder { return recorder1{recorderipc.NewClient(conn)} }),
		desk: dial.Compositor(func(c *wmclient.Client) desk { return c }),
	}
}

// recorder1 is the recorder over Recorder1.
type recorder1 struct{ *recorderipc.Client }

func (r recorder1) Follow(ctx context.Context) iter.Seq2[recorderipc.Status, error] {
	return latest.Of(ctx, r.Client.Follow)
}

func (recorder1) Now() time.Time { return time.Now() }
