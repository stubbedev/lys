# Components

A component is a model with typed input and output messages, as in relm4.
`Init` builds its view and `Update` handles each input.

## A component

```go
type Msg int

const (
	Increment Msg = iota
	Decrement
)

type Counter struct {
	env ui.Env
	n   int
}

func (c *Counter) Init(cx *component.Context[Msg, int]) widget.Widget {
	return ui.Mount(cx, c.env, ui.Row(
		ui.Button(ui.Label("-"), 8, 6).OnClick(func() { cx.Input(Decrement) }),
		ui.Expand(ui.Label("").WatchText(func() string { return strconv.Itoa(c.n) })),
		ui.Button(ui.Label("+"), 8, 6).OnClick(func() { cx.Input(Increment) }),
	).Spacing(6))
}

func (c *Counter) Update(cx *component.Context[Msg, int], msg Msg) {
	switch msg {
	case Increment:
		c.n++
	case Decrement:
		c.n--
	}
	cx.Output(c.n)
}
```

- The struct is the model; dependencies (`ui.Env`,
  `*app.Application`) are fields.
- `Init` runs once and returns the root widget.
- `Update` runs per input, in send order, never reentrantly. Input sent
  from `Update` arrives on the next pass.
- Optional: `UpdateView(cx)` runs after each batch of updates, and
  `Shutdown(cx)` when the component stops.

## Views

Package `ui` has a typed builder for every widget:

```go
ui.Column(
	ui.Label("").WatchText(func() string { return c.status }),
	ui.If(func() bool { return c.busy }, ui.Spinner(16), nil),
	ui.Button(ui.Label("Save"), 12, 6).
		AddClass(css.SuggestedAction).
		Tooltip("Write the file").
		WatchEnabled(func() bool { return c.dirty }).
		OnClick(func() { cx.Input(Save) }),
).Spacing(8).Margin(render.UniformInsets(12))
```

| relm4 `view!` | `ui` |
| --- | --- |
| `gtk::Label { set_label: "x" }` | `ui.Label("x")`, then any setter without `Set`: `.Wrap(true)` |
| `connect_clicked => Msg::Inc` | `.OnClick(func() { cx.Input(Inc) })`, for every exported hook |
| `#[watch] set_label: ...` | `.WatchText(func() string { ... })` for every setter, or `.Watch(func(*widget.Label))` |
| `#[track(cond)]` | `.Track(func(*widget.Label), deps...)` |
| `#[name = "x"]` | `.Ref(&field)` |
| child widgets | constructor and adder arguments take nodes: `ui.Button(ui.Label("+"), 8, 6)`, `.PackStart(n)`, `.AppendTab("t", n)` |
| `gtk::Box` children | `ui.Column(...)`, `ui.Row(...)`, with `ui.Expand(n)` and `ui.Aligned(n, a)` |
| `set_hexpand`, `set_halign`, `set_margin_all` | `.HExpand(true)`, `.HAlign(widget.AlignCenter)`, `.Margin(render.UniformInsets(12))` |
| `if` / `match` | `ui.If(cond, then, else)`, `ui.Match(key, ui.When(k, n)...)`, re-checked after every update |
| `#[iterate]` | `ui.Each(seq, fn)` |
| `#[local_ref]` | `ui.Use(w)` for a widget built elsewhere |
| `#[relm4::widget_template]` | a function returning a `ui.Node` |

Every builder also has these. Those that take a value have a `Watch` form:

| Group | Methods |
| --- | --- |
| Layout | `HExpand`, `VExpand`, `HAlign`, `VAlign`, `Margin`, `SizeRequest`, `MaximumSize` |
| Style | `AddClass`, `ID`, `State`, `Attr`, `InlineStyle`, `CursorName` |
| State | `Enabled`, `Visible`, `Tooltip`, `TooltipMarkup`, `AccessibleName`, `DebugName` |
| Events | `OnFocusChanged`, `OnPointer`, `OnScroll` |
| Anything else | `With(func(W))` |

`ui.Env` holds the typeface, text size and text colour builders use. A zero
`Ink` leaves the colour to the stylesheet. `Font` and `Ink` override them per
widget.

- `ui.Mount(cx, env, node)` builds inside a component: watches refresh
  after updates and bindings (`BindText`, ...) unbind on shutdown.
- `ui.Build(env, node)` builds standalone and returns the root and a
  `*ui.View` with `Refresh` and `Close`.

A builder referenced from two places (a `ui.Stack` passed to
`ui.ViewSwitcher`) builds once.

## Watching and tracking

| Call | Runs |
| --- | --- |
| `cx.Watch(fn)` | now and after every batch (relm4 `#[watch]`) |
| `cx.Track(fn, deps...)` | now, and after a batch only if a dep changed (relm4 `#[track]`) |
| `cx.Tracked(v)` | creates a `*component.Tracked[T]`; `Set` and `Update` mark it, `Changed()` reads the mark, which clears after each refresh |

```go
func (c *Counter) Init(cx *component.Context[Msg, int]) widget.Widget {
	c.count = cx.Tracked(0)
	return ui.Mount(cx, c.env, ui.Label("").
		Track(func(l *widget.Label) { l.SetText(strconv.Itoa(c.count.Get())) }, c.count))
}
```

A refresh runs `UpdateView`, then watches and tracks in registration
order, then clears marks.

Window properties follow the model too:

```go
cx.WindowTitle(func() string { return c.name + " - Notes" })
cx.WindowFullscreen(func() bool { return c.presenting })
```

`WindowMaximized`, `WindowMinSize` and the general `WatchWindow` work the same
way. `cx.Window()` and `cx.Layer()` return the surface; it does not exist
during `Init`.

## Launching

```go
ctrl, win, err := component.Window(application, app.WindowConfig{
	Title: "counter", AppID: "dev.example.counter",
}, &Counter{env: ui.Env{Face: face, Size: 15}})
```

| Function | Does |
| --- | --- |
| `component.Run(cfg, setup)` | connects, builds the root with `setup`, opens a window, runs the loop |
| `component.Window(a, cfg, c)`, `component.Layer(a, cfg, c)` | makes `c` the root of a toplevel or layer surface; it shuts down when the surface closes |
| `component.Dialog(a, parent, cfg, c)`, `component.Popover(a, host, cfg, c)` | runs `c` as dialog or popover content |
| `component.Launch(loop, c)` | starts `c` with no surface |
| `cx.Launch(c)` | starts a child of the current component |

Closing a dialog or popover shuts its component down, and `cx.Shutdown()`
closes it. A `DialogResponder` gets `OnResponse(cx, response)` first.

`*Controller[In, Out]`:

| Method | Does |
| --- | --- |
| `Widget()` | the root widget |
| `Send(msg)`, `Sender()` | input, from any goroutine |
| `Forward(fn)` | outputs to `fn`, on the loop |
| `ForwardTo(sender, f)` | outputs mapped by `f` into another component |
| `Detach()` | outlive the owner, until the loop stops |
| `Shutdown()`, `Alive()` | stop; check whether running |

## Children

```go
func (p *Parent) Init(cx *component.Context[ParentMsg, struct{}]) widget.Widget {
	child := cx.Launch(&Counter{env: p.env}).
		ForwardTo(cx.Sender(), func(n int) ParentMsg { return CounterMoved{n} })
	return ui.Mount(cx, p.env, ui.Column(ui.Label("counter"), ui.Use(child.Widget())))
}
```

A parent's shutdown stops its children, last launched first. `Detach` keeps a
child running until the loop stops.

## Commands and async

| Call | Does |
| --- | --- |
| `cx.Oneshot(func(ctx) In)` | runs on a goroutine and delivers the result to `Update` |
| `cx.Spawn(func(ctx, emit))` | runs on a goroutine; each `emit` delivers a message |
| `cx.Context()` | the context both receive, cancelled at shutdown; later results are dropped |
| `cx.Await(func(ctx) func())` | runs work on a goroutine, then applies the returned function on the loop |
| `cx.Busy()` | true while an `Await` is pending |

```go
case Save:
	cx.Await(func(ctx context.Context) func() {
		err := store.Save(ctx, c.doc)
		return func() { c.saveErr = err }
	})
```

Later input waits while an `Await` is pending. Shutdown cancels it.

A component implementing `Loader` initializes asynchronously:

1. `Loading()` returns the widget shown first.
2. `Load(ctx)` runs on a goroutine and may fill in the model.
3. `Init` runs on the loop afterwards; its view replaces the loading
   one.

```go
func (p *Page) Loading() widget.Widget     { return widget.NewSpinner(24) }
func (p *Page) Load(ctx context.Context)   { p.doc, p.err = fetch(ctx, p.url) }
```

Input sent while loading is held until `Init`.

## Factories

`Factory[C, In, Out]` renders a collection of components into a container, as
relm4's `FactoryVecDeque` does. `cx.Index()` returns an item's index, and
`Current()` follows edits.

```go
func (l *List) Init(cx *component.Context[ListMsg, struct{}]) widget.Widget {
	var box *widget.Box
	root := ui.Mount(cx, l.env, ui.Scroll(ui.Column().Ref(&box)))
	l.rows = cx.NewFactory(component.BoxView[*Row](box, false)).
		ForwardTo(cx.Sender(), func(x *component.Index, o RowOut) ListMsg { return Removed{x.Current()} })
	for _, item := range l.items {
		l.rows.PushBack(&Row{env: l.env, item: item})
	}
	return root
}
```

- Edits apply in place: `PushBack`, `PushFront`, `Insert`, `Remove`,
  `Move`, `Swap`, `Clear`. Kept items keep their widgets; moved items
  keep focus and selection.
- Read with `Len`, `Get(i)`, `All()`; send with `Send(i, msg)` and
  `Broadcast(msg)`.
- `Forward` and `ForwardTo` receive the emitting item's index.
- Removed items shut down.

`KeyedFactory` addresses items by key, as relm4's `FactoryHashMap` does:

```go
users := cx.NewKeyedFactory[UserID](component.BoxView[*UserRow](box, false))
users.Insert(u.ID, &UserRow{user: u}) // replaces in place
users.Send(u.ID, Renamed{"Ada"})
users.Remove(u.ID)
component.Sort(users) // by key; SortFunc takes an order of your own
```

| View | Container |
| --- | --- |
| `BoxView`, `FlowBoxView`, `ListBoxView` | in order |
| `StackView`, `NotebookView` | named pages, titled tabs |
| `GridView`, `FixedView` | placed by index |
| your own `FactoryView[C]` | anything else |

The container holds only the factory's items. For thousands of rows use
`widget.TypedList[T]` or `widget.ColumnView[T]`, which draw what is on screen.

## Workers

A worker handles its messages in order on a goroutine of its own; what it
emits arrives on the loop.

```go
type Indexer struct{ db *Index }

func (x *Indexer) Update(path string, emit func(Indexed)) {
	emit(Indexed{path, x.db.Add(path)})
}

func (a *App) Init(cx *component.Context[Msg, struct{}]) widget.Widget {
	a.indexer = cx.LaunchWorker(&Indexer{db: a.db}).
		ForwardTo(cx.Sender(), func(r Indexed) Msg { return IndexDone{r} })
	...
}
```

`component.LaunchWorker(loop, w)` starts one that no component owns. On
shutdown queued input is dropped, the current update finishes, and an optional
`Shutdown()` runs on the worker's goroutine.

## Actions

Actions are typed values that menu items, buttons, toggles and
accelerators bind to.

```go
save := widget.NewAction("save", func() { cx.Input(Save) })
wrap := widget.NewStateAction("wrap", true, func(on bool) { cx.Input(WrapChanged(on)) })
theme := widget.NewStateAction("theme", "dark", func(s string) { cx.Input(ThemeChanged(s)) })

application.AddAccel("ctrl+s", save)
application.DescribeAction(save, "Files", "Save the document")

menu := []widget.MenuItem{
	widget.ActionItem("Save", save),
	widget.CheckItem("Wrap lines", widget.Toggle(wrap)),
	widget.RadioItem("Dark", theme.Target("dark")),
	widget.RadioItem("Light", theme.Target("light")),
}
ui.Button(ui.Label("Save"), 8, 6).BindAction(save)
```

- `SetEnabled(false)` on an action disables every widget bound to it and its
  accelerator.
- `ParamAction[P]` (`NewParamAction`) takes a value:
  `open.Target(path)` is a bindable activation.
- A `StateAction[S]` shows its state wherever it is bound: `widget.Toggle`
  as a check, `Target(v)` as a radio.
- Menus opened through the application show each action's accelerator.
- `AddAccel(keys, action)` binds app-wide; `AddScopedAccel(scope, keys,
  action)` binds within a subtree, and the innermost scope wins.

## Messaging

- `cx.Input(msg)` and `Sender.Send(msg)` work from any goroutine.
- `cx.Output(msg)` goes to the controller's forward route on the loop;
  without a route it is dropped.
- `app.Stream`, `app.SharedState` and `app.Reducer` work alongside
  components ([Threading](threading.md#typed-messages)).

## Testing

`component/componenttest.Loop` runs components without a compositor.
`Pass` runs one loop pass, `Settle` runs until idle, `Stop` ends it like
`Run` returning.

```go
var loop componenttest.Loop
ctrl := component.Launch(&loop, &Counter{env: env})
ctrl.Send(Increment)
loop.Settle()
```
