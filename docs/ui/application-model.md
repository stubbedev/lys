# Application model

One `app.Application` runs every window of a process on one connection and
one loop.

```go
application := app.NewApplication(sess)
defer application.Close()

win, err := application.NewWindow(app.WindowConfig{
	Title: "Notes", AppID: "dev.example.notes", Width: 800, Height: 600, Root: root,
})
if err != nil {
	return err
}
win.SetCloseRequest(func() bool { return saved() }) // false keeps the window open

if err := application.Run(); !errors.Is(err, app.ErrClosed) {
	return err
}
```

`Run` returns `ErrClosed` after `Quit` or when the last window closes.

| relm4 / GTK | lys-ui |
| --- | --- |
| `RelmApp`, `gtk::Application` | `app.Application`: construct, hook, `Run` |
| `ApplicationWindow` | `app.Window` from a `WindowConfig` |
| gtk4-layer-shell | `app.LayerWindow` from a `LayerConfig` |
| `close-request` | `Window.SetCloseRequest` |
| `gtk::Application::quit` | `Application.Quit`, which ignores vetoes |

## Layer surfaces

Bars, docks and overlays are layer windows, one per output:

```go
for _, output := range sess.Outputs() {
	if _, err := application.NewLayer(app.LayerConfig{
		Output:        output,
		Layer:         app.LayerTop,
		Anchor:        app.AnchorTop | app.AnchorLeft | app.AnchorRight,
		Height:        32,
		ExclusiveZone: 32,
		Namespace:     "example-bar",
		Root:          bar(output),
	}); err != nil {
		return err
	}
}
```

- Without layer shell `NewLayer` fails with `ErrLayerShellUnavailable`.
- `Session.OnOutputAdded` and `OnOutputRemoved` follow outputs; a layer window
  closes with its output.
- `LayerConfig.Prepare` runs before each frame. While it returns false the
  surface keeps its last frame.
- The scale follows the output, fractional scales included, unless `Scale` is
  set.

## Dialogs

| Call | Shows |
| --- | --- |
| `NewDialog(parent, cfg)` | any content with buttons |
| `MessageBox` | a message with buttons |
| `PromptDialog` | one text entry |
| `ProgressDialog`, `BusyDialog` | work going on |
| `AdaptiveDialog` | a dialog over a wide window, a bottom sheet in a narrow one |
| `ColorChooserDialog`, `FontChooserDialog`, `CalendarDialog` | a chooser |
| `PreferencesDialog`, `ShortcutsDialog`, `AboutDialog` | the standard windows |

```go
err := application.PromptDialog(win, app.PromptConfig{
	Title: "Rename", Message: "New name", Initial: "notes.md",
	OnText: func(name string) { rename(name) },
})
```

### Files

`OpenFileDialog`, `OpenFilesDialog`, `OpenFolderDialog` and `SaveFileDialog`
show lys-ui's own picker, without a portal:

```go
err := application.OpenFileDialog(win, app.FileDialogConfig{
	Filters: []widget.FileFilter{{Name: "Images", Patterns: []string{"*.png", "*.jpg"}}},
	Recents: true,
	OnOpen:  func(paths []string) { open(paths[0]) },
})
```

Saving over a file asks first unless `SkipOverwriteConfirm` is set.
`Recents` shares the desktop's `recently-used.xbel`.

## Popovers and toasts

```go
popover, err := application.OpenPopover(win, app.PopoverConfig{Anchor: button, Content: list})

_, err = application.ShowToast("Copied", 3*time.Second, nil)

application.Notify("Backup done", "12 files copied", app.NotifyOptions{Icon: "emblem-ok"})
```

## Clipboard and drag and drop

```go
clip := application.Clipboard()
err := clip.WriteText("hello")
err = clip.Write(transfer.Merge(transfer.HTML("<b>hi</b>", "hi"), transfer.Files(path)))
err = clip.WriteExpiring(transfer.Text(password), 30*time.Second)

clip.ReadText(func(text string, err error) { entry.SetText(text) }) // on the loop
```

| Builder | Offers |
| --- | --- |
| `transfer.Text` | plain text |
| `transfer.Image` | PNG, and JPEG on white |
| `transfer.Files`, `transfer.URIs` | `text/uri-list` and plain text |
| `transfer.HTML` | HTML with a plain-text fallback |
| `transfer.Merge` | several of these |

- Payloads are capped at 16 MiB, 8 transfers at a time.
  `Application.SetTransferErrorHandler` hears failures.
- A widget takes pasted images or files as a `widget.ContentPaster`.

A drag is a `transfer.Drag`, returned by a
[`widget.DragSource`](input-model.md#drag-and-drop):

```go
return &widget.DragContent{
	Content: transfer.Files(path),
	Actions: transfer.ActionCopy | transfer.ActionMove,
	OnDone: func(done transfer.Action) {
		if done == transfer.ActionMove {
			remove(path)
		}
	},
}
```

A destination picks among the actions with `widget.DropActionChooser`.
`Application.CancelDrag` cancels.

## Title bar

Windows ask the compositor for its decorations. For your own, put a
`HeaderBar` in the tree and attach it:

```go
header := widget.NewHeaderBar(face)
header.SetTitle("Notes")
application.AttachHeader(win, header)
```

Dragging the header moves the window and a double press maximizes it.
`widget.MenuBar` and `widget.ActionBar` are the other bars.

| `Window` method | Does |
| --- | --- |
| `SetTitle`, `Minimize`, `ToggleMaximize` | what the controls call |
| `BeginMove`, `BeginResize(edge)` | start a move or resize from the current press |
| `FullscreenOn(output)` | fullscreen on one output |
| `SetTransientFor(parent)` | keeps the window above its parent |
| `RequestAttention` | marks the window urgent |

## Settings

Typed values, saved to `settings.json` in the app's config directory:

```go
var darkMode = app.Key[bool]{Name: "dark-mode", Default: false}

settings, err := app.NewSettings(application, "dev.example.notes")
if err != nil {
	return err
}
darkMode.Set(settings, true)
darkMode.Subscribe(settings, func(on bool) { apply(on) })
```

## Single instance

`app.ClaimInstance` makes the first process the primary. Later ones forward
their arguments and exit:

```go
ins, primary, err := app.ClaimInstance(app.InstanceConfig{
	AppID:         "dev.example.notes",
	OnCommandLine: func(args []string, cwd string) { present() },
	OnOpen:        func(paths []string, cwd string) { open(paths[0]) }, // --open paths
}, app.OSInvocation(os.Args[1:]))
if err != nil {
	return err
}
if !primary {
	return nil
}
defer ins.Close()
application := app.NewApplication(sess)
ins.Bind(application)
```

## Compositor restarts

`Run` returns `app.ErrDisconnected` when the connection is lost. Exit with
`app.DisconnectExitCode` (75), so systemd's `Restart=on-failure` starts the
app again:

```go
if errors.Is(err, app.ErrDisconnected) {
	os.Exit(app.DisconnectExitCode)
}
```

Or stay alive and have the windows rebuilt on the new session:

```go
application.SetReconnect(&app.ReconnectOptions{
	Timeout:       10 * time.Second,
	OnReconnected: func() { refresh() },
})
```

- Kept: windows with their state, widget trees, timers, accelerators, toasts.
- Lost: clipboard contents, drags, popovers, session locks, idle inhibitors
  and pointer constraints.
- A protocol error, or a window not made by the application, still ends
  `Run`.
- Read the session from `Application.Session` each time; it changes.
