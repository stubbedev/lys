package nm

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/desktop/service/network"
)

// Connection is a connection that is saved.
type Connection struct {
	Name string `json:"name"`
	UUID string `json:"uuid"`
	// Kind is what it goes over, as in wifi, wired, vpn or wireguard.
	Kind string `json:"kind"`
	// Network is the name of the network of a wireless one.
	Network     string `json:"network,omitempty"`
	State       string `json:"state"`
	Autoconnect bool   `json:"autoconnect"`
}

// IsConnected reports whether the connection is up.
func (c Connection) IsConnected() bool { return c.State == network.ActiveActivated.String() }

// IsActive reports whether the connection is up, or on its way up or down.
func (c Connection) IsActive() bool { return c.State != network.ActiveDeactivated.String() }

func (c Connection) called(name string) bool { return c.Name == name || c.UUID == name }

func (c Connection) candidate() op.Candidate { return op.Candidate{Value: c.Name, Help: c.Kind} }

func (c Connection) answer() op.Document { return op.Answer(op.Text(c.Name), StateValue(c.State)) }

// StateValue is the state of a link or a connection in its color.
func StateValue(state string) op.Value {
	value := op.Text(state)
	switch state {
	case network.StatusConnected.String():
		return value.In(op.Good)
	case network.StatusDisconnected.String():
		return value.In(op.Muted)
	default:
		return value.In(op.Warn)
	}
}

var connectionFields = op.Fields[Connection]{
	{Label: "Name", Value: func(c Connection) op.Value { return op.Text(c.Name) }},
	{Label: "State", Value: func(c Connection) op.Value { return StateValue(c.State) }},
	{Label: "Kind", Value: func(c Connection) op.Value { return op.Text(c.Kind) }},
	{Label: "Automatic", Value: func(c Connection) op.Value { return op.YesNo(c.Autoconnect) }},
	{Label: "UUID", Value: func(c Connection) op.Value { return op.Text(c.UUID).In(op.Muted) }},
}

// Manager is what the operations every noun has on its connections need.
// Saved is one.
type Manager interface {
	Connections(context.Context) ([]Connection, error)
	Connect(ctx context.Context, uuid string) error
	Disconnect(ctx context.Context, uuid string) error
}

// Operations declares those operations, for a noun that calls a connection
// Word.
type Operations[M Manager] struct {
	On   op.Service[M]
	Word string
}

// Sorted is the connections of m by name.
func Sorted(ctx context.Context, m Manager) ([]Connection, error) {
	saved, err := m.Connections(ctx)
	slices.SortFunc(saved, func(a, b Connection) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.UUID, b.UUID))
	})
	return saved, err
}

// Any is every connection.
func Any(Connection) bool { return true }

// Param names a connection, completed from those that fit.
func (o Operations[M]) Param(into *string, fits func(Connection) bool) op.Param {
	return op.Arg(strings.ToLower(o.Word), into, "The name or the UUID of a "+o.Word+", as list shows them").
		Completing(named.Completing(o.On, func(ctx context.Context, m M) ([]Connection, error) {
			saved, err := Sorted(ctx, m)
			return slices.DeleteFunc(saved, func(c Connection) bool { return !fits(c) }), err
		}, Connection.candidate))
}

// Find is the connection that goes by name.
func (o Operations[M]) Find(ctx context.Context, m M, name string) (Connection, error) {
	saved, err := Sorted(ctx, m)
	if err != nil {
		return Connection{}, err
	}
	return named.One(named.Kind{Word: o.Word, Key: "UUID"}, saved, name, Connection.called)
}

// OnOne declares an operation on one connection: what is done to it and the
// connection as it is then.
func (o Operations[M]) OnOne(spec op.Spec[M, string, Connection], fits func(Connection) bool, do func(context.Context, M, *Connection) error) op.Operation {
	spec.Params = func(name *string) []op.Param { return []op.Param{o.Param(name, fits)} }
	spec.Run = func(ctx context.Context, m M, name string) (Connection, error) {
		connection, err := o.Find(ctx, m, name)
		if err != nil {
			return Connection{}, err
		}
		return connection, do(ctx, m, &connection)
	}
	return op.New(o.On, spec)
}

// List lists the connections.
func (o Operations[M]) List() op.Operation {
	return op.New(o.On, op.Spec[M, op.None, []Connection]{
		Verb: "list", Effect: op.Read, Public: true,
		Summary: "List the saved " + o.Word + "s and mark those that are up",
		Run:     func(ctx context.Context, m M, _ op.None) ([]Connection, error) { return Sorted(ctx, m) },
		View:    connectionFields.Table("No "+o.Word+" is saved.", Connection.IsConnected),
	})
}

// Show shows one.
func (o Operations[M]) Show() op.Operation {
	return o.OnOne(op.Spec[M, string, Connection]{
		Verb: "show", Effect: op.Read, Public: true,
		Summary: "Show a saved " + o.Word,
		View:    connectionFields.Record,
	}, Any, func(context.Context, M, *Connection) error { return nil })
}

// Connect brings one up. More is what else its help says.
func (o Operations[M]) Connect(more string) op.Operation {
	return o.OnOne(op.Spec[M, string, Connection]{
		Verb: "connect", Effect: op.Write, Public: true,
		Summary:      "Bring a saved " + o.Word + " up",
		Help:         "The desktop asks for a password that is not saved. " + more,
		WaitsForUser: true,
		View:         Connection.answer,
	}, func(c Connection) bool { return !c.IsConnected() }, func(ctx context.Context, m M, c *Connection) error {
		if c.IsConnected() {
			return nil
		}
		c.State = network.ActiveActivated.String()
		return m.Connect(ctx, c.UUID)
	})
}

// Disconnect takes one down.
func (o Operations[M]) Disconnect() op.Operation {
	return o.OnOne(op.Spec[M, string, Connection]{
		Verb: "disconnect", Effect: op.Write, Public: true,
		Summary: "Take a " + o.Word + " down, which stays saved",
		View:    Connection.answer,
	}, Connection.IsActive, func(ctx context.Context, m M, c *Connection) error {
		c.State = network.ActiveDeactivated.String()
		return m.Disconnect(ctx, c.UUID)
	})
}
