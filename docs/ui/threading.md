# Threading

One goroutine, the one that calls `Application.Run`, owns the UI. Other
goroutines hand their results over with `Invoke`:

```go
go func() {
	data := fetch()
	application.Invoke(func() { label.SetText(data) })
}()
```

## Rules

1. Touch widgets only on the loop. Every callback (`OnClick`, `Every` ticks,
   `Invoke` closures) runs there.
2. Do not read widget state from another goroutine either; pass the value
   into the closure.
3. Never block a callback on a file, a bus or a network.
4. Build a tree before `Run` on the goroutine that will call it.

| Call | Runs |
| --- | --- |
| `Invoke(fn)` | `fn` on the loop, at the next pass; a burst costs one wake |
| `Every(d, fn)` | `fn` on the loop every `d`, until the returned function cancels it |
| `OnStop(fn)` | `fn` when the application closes, last registered first |

When `Run` returns, timers stop and queued closures are dropped.

`widget.SetOffLoopHook(fn)` reports calls from the wrong goroutine. It
samples common setters; it is not a lock.

## Typed messages

| Type | Use |
| --- | --- |
| `app.Stream[Msg]` (`NewStream`) | `Send` from any goroutine; `Subscribe` delivers on the loop |
| `app.SharedState[T]` (`NewSharedState`) | `Get` from any goroutine; `Update` changes the value and notifies on the loop |
| `app.Reducer[S, M]` (`NewReducer`) | `Emit` from any goroutine; the reducer runs on the loop, and subscribers hear reported changes |

`ui/cmd/lys-ui-messages` is the example. [Components](components.md) have
their own messages and commands.

## Animations

Package `anim` runs tweens and springs on the loop. Each names its owner,
usually the widget that moves:

```go
anim.Play(card, anim.Animate(200*time.Millisecond, func(t float64) {
	card.SetInlineStyle(fmt.Sprintf("opacity: %.2f", t))
}).Easing(anim.EaseOutQuad))
```

An animation of a widget no window shows starts when a window first lays it
out, and stops when the application closes.

## What runs off the loop

| Area | What you see |
| --- | --- |
| Icons, images, fonts, stylesheets | drawn once decoded. Tests wait with `widget.WaitAssetLoads` |
| Clipboard, drag and drop | `transfer.Content` writers run off the loop and must not touch widgets |
| `app.Settings` | written 250 ms after the last change, on exit, or by `Flush` |
| `Application.Notify` | dropped when its queue is full |
| Portals (`Inhibit`, `RequestBackground`, shortcuts) | return at once and answer through `done` on the loop |
| `media.Stream` | `Close` returns at once; `Wait` joins its goroutines |

To read a settled frame in a test, poll `Application.Animating` on the loop
until it is false.
