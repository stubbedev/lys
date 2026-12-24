package clipboard

import (
	"context"
	"iter"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/latest"
	"github.com/stubbedev/lys/desktop/identity"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/clipboardipc"
)

// clipboard is what the operations need of the clipboard service.
type clipboard interface {
	Copy(ctx context.Context, text string) error
	// List is the entries, most recent first, at most limit of them.
	List(ctx context.Context, limit uint32) ([]clipboardipc.Entry, error)
	Read(ctx context.Context, id string) ([]byte, error)
	CopyEntry(ctx context.Context, id string) error
	Pin(ctx context.Context, id string) error
	Unpin(ctx context.Context, id string) error
	Remove(ctx context.Context, id string) error
	Clear(context.Context) error
	Count(context.Context) (uint32, error)
	// Follow is the count now and after each change, until ctx ends.
	Follow(context.Context) iter.Seq2[uint32, error]
}

func onClipboard1(c *dial.Connections) op.Service[clipboard] {
	return dial.Session(c, dial.Identity{Name: locale.Key("clipboard-service"), Provider: identity.Name},
		func(conn *dbus.Conn) clipboard { return service{clipboardipc.NewClient(conn)} })
}

// service is the clipboard service over Clipboard1.
type service struct{ *clipboardipc.Client }

func (s service) Follow(ctx context.Context) iter.Seq2[uint32, error] {
	return latest.Of(ctx, s.Client.Follow)
}
