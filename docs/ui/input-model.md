# Input model

Widgets take pointer, keyboard, touch and tablet input through callbacks and
small interfaces. Semantics follow GTK's event controllers.

```go
card.SetOnPointer(func(e widget.PointerEvent) bool { return handle(e) }) // true takes the event
card.SetOnScroll(func(e widget.ScrollEvent) bool { return zoom(e) })
if err := application.AddAccel("ctrl+s", save); err != nil {
	return err
}
```

## Pointer

- `SetOnPointer` (any button, click count, modifiers) and `SetOnScroll` work
  on every widget.
- A press grabs the pointer until its release, so a drag keeps feeding the
  widget it started on.
- A click is a press and a release on the same widget; a second within 400 ms
  is a double click.
- A primary press moves the focus to the widget, unless it set
  `SetFocusOnClick(false)`.
- `HitTest` returns the deepest widget under the point; an `Overlay` its
  topmost child.

## Keyboard

| Key | Does |
| --- | --- |
| Tab, shift+Tab | move the focus; a `widget.TabTrapper` is asked first |
| ctrl+c, ctrl+x, ctrl+v, ctrl+a | act on the focused widget's selection |
| shift+click, shift+arrows | extend the selection in `Entry` and `TextArea` |
| Menu | opens the context menu |

```go
func (e *editor) TakeKey(sym xkb.Keysym, mods widget.Mods) bool { // widget.KeyTaker
	return e.vim.Handle(sym, mods)
}
```

Bind other keys with `AddAccel`, `AddScopedAccel` or `WindowConfig.OnKey`. A
focused `widget.KeyTaker`, such as `TerminalView`, reads each press before
all of these.

## Disabled and read-only

| | `SetEnabled(false)` | `SetReadOnly(true)` |
| --- | --- | --- |
| On | every widget, with its subtree | `Entry`, `TextArea`, `BlockEditor` |
| Blocks | pointer, wheel, keys, focus | typing, paste, drop, composition, cut, undo |
| Leaves | the press swallowed | selection, copy, caret, scrolling, `SetText` |

## Changing the tree

`Box.Remove`, `RemoveAt`, `Clear`, `InsertAt`, `Stack.Remove`,
`Scroll.SetChild`, `Grid.Remove` and `Notebook.CloseTab` are safe from any
callback. A removed widget can be added elsewhere; a press on it is cancelled
and its focus moves to the next focusable widget.

## Drag and drop

| Interface | Role |
| --- | --- |
| `widget.DragSource` | the MIME types offered, best first, and a writer for them; a drag starts after 8 px |
| `widget.DragEnterer` | the MIME type a destination accepts, or `""` |
| `widget.DragOverSetter` | highlights the destination |
| `widget.Dropper` | receives the MIME type, the bytes and the point |

```go
type swatch struct {
	*widget.Button
	name string
}

func (s swatch) DragContent() *widget.DragContent {
	return &widget.DragContent{Content: transfer.Text(s.name)}
}
```

[Application model](application-model.md#clipboard-and-drag-and-drop) has the
content builders and actions.

## Input methods

`Entry` and `TextArea` work with input methods on compositors that offer
`zwp_text_input_manager_v3`. Composing text shows underlined at the caret;
`Text()` and `OnChanged` change only when it is committed.

## Cursors

A widget's cursor is a CSS name (`text`, `pointer`, `ns-resize`), set with
`SetCursorName` or the [`cursor` property](css.md#interaction). The compositor
draws it where it offers cursor-shape-v1, else the xcursor theme is used.
`LYS_UI_NO_CURSOR_SHAPE=1` forces the theme.

## Pointer lock

```go
lock, err := application.LockPointer(window, app.ConstraintPersistent)
if err != nil {
	return err
}
defer lock.Release()
```

| Call | Does |
| --- | --- |
| `LockPointer(host, lifetime)` | holds the pointer in place over the host |
| `ConfinePointer(host, region, lifetime)` | keeps it inside rects of the host |
| `OnRelativeMotion(host, fn)` | delivers accelerated and raw deltas |
| `PointerConstraint.SetCursorHint` | where the cursor reappears |

`ConstraintOneshot` ends at its first deactivation. No key frees a locked
pointer: release it yourself on Escape and when the focus leaves.

## Touch, gestures and tablets

| Input | Reaches |
| --- | --- |
| One finger | the widget as a pointer; a tap clicks |
| A hold of 500 ms | `GestureLongPress` |
| Two fingers | `GesturePinch` where a widget claims it, else scrolling |
| Touchpad swipe, pinch, hold | the first `widget.GestureHandler` up the tree that claims it |
| Pen | the pointer, plus pressure, tilt and distance to a `widget.StylusHandler` such as `DrawingArea` |

Tablet pads are not bound.

## Logging

The library logs nothing until you install a logger:

```go
app.SetLogger(slog.Default())
```

| Level | For |
| --- | --- |
| Error | terminal conditions, such as a fatal protocol error |
| Warn | degraded but running: a failed optional bind, a stylesheet problem, a theme below WCAG AA |
| Info | no GPU renderer |
| Debug | missing optional protocols, capability changes |

A build with the `lysdebug` tag traces the categories named in `LYS_DEBUG`,
such as `LYS_DEBUG=input,frame`.
