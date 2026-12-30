# Completeness

What lys-ui has for each part of relm4, GTK 4 and libadwaita. The
[gaps](#known-gaps) are at the end; [non-goals](architecture.md#non-goals) are
out of scope.

```go
ui.Column(
	ui.Label("Volume"),                                     // gtk::Label
	ui.Slider(0, 100, 1, 40).OnChanged(setVolume),          // gtk::Scale
	ui.Button(ui.Label("Done"), 12, 6).AddClass(css.SuggestedAction), // gtk::Button
).Spacing(12)
```

## Framework

| relm4 / GTK | lys-ui |
| --- | --- |
| `Application`, `ApplicationWindow` | `app.Application`, `app.Window`, `app.LayerWindow` |
| `glib::timeout_add` | `Application.Every`, `Invoke` |
| `Component`, `Controller`, `RelmApp::run` | `component.Component[In, Out]`, `Context`, `Controller`, `component.Run` |
| `view!`, `#[watch]`, `#[track]`, `#[name]` | `ui` builders with `Watch*`, `Track`, `Ref`, `If`, `Match`, `Each` |
| `widget_template` | a function that returns a `ui.Node` |
| `Command`, `oneshot_command`, `AsyncComponent` | `Context.Oneshot`, `Spawn`, `Await`, `Loader` |
| `FactoryVecDeque`, `FactoryHashMap` | `component.Factory`, `KeyedFactory` |
| `Worker` | `component.Worker[In, Out]` |
| `tracker::track` | `Context.Tracked` |
| `MessageBroker`, `SharedState`, `Reducer` | `app.Stream`, `app.SharedState`, `app.Reducer` |
| `binding` | `widget.Binding[T]` and the widgets' `Bind*` |
| Single instance, `command-line`, `open` | `app.ClaimInstance` |
| GSettings | `app.NewSettings` with `app.Key[T]` |
| gettext | lys-lib's `i18n`; `widget.SetMessageCatalog`, `Tr`, `TrN`, `TrCtx` |
| `RelmAction`, `menu!`, accelerators | `widget.Action`, `ParamAction`, `StateAction`, `AddAccel`, `AddScopedAccel` |
| GTK inspector | [Inspector](inspector.md) |

## Widgets

[Widgets](widgets.md) has pictures. Where both columns would name the same
widget, one row lists them.

| GTK / libadwaita | lys-ui |
| --- | --- |
| Label | `Label`, `RichLabel` (markup, links), `Inscription` |
| Button, ToggleButton, CheckButton, Switch | the same names; radio groups through `CheckButton` and `ToggleButton` |
| Scale, ProgressBar, LevelBar, SpinButton | `Slider`, `ProgressBar`, `ProgressRing`, `LevelBar`, `SpinButton` |
| Entry, PasswordEntry, SearchEntry | `Entry` (`EchoPassword`), `SearchEntry`, `SearchBar`, `ComboEntry`, `EditableLabel` |
| TextView, SourceView | `TextArea`, with line numbers and lys-lib's `highlight` |
| DropDown, ComboBox | `Dropdown`, `DropdownOf[T]` |
| Box, CenterBox, Stack, Overlay, Grid, FlowBox, Fixed | the same names, and `NewWrapBox` |
| ScrolledWindow, Paned, Frame, AspectFrame | `Scroll`, `Scrollbar`, `Paned`, `Frame`, `AspectFrame` |
| Revealer, Expander, SizeGroup, Notebook | the same names |
| ListView, GridView, ColumnView, TreeExpander | virtualized `List`, `GridView`, `TypedList[T]`, `TypedGrid[T]`, `ColumnView[T]`, `FlatTree[T]` |
| ListBox | `ListBox` |
| PopoverMenu, PopoverMenuBar | `Menu`, `MenuBar` |
| HeaderBar, WindowControls, ActionBar | the same names |
| Popover, Tooltip | `app.Popover`, `SetTooltip`, `SetTooltipMarkup` |
| Dialog, AlertDialog, FileDialog | [dialogs](application-model.md#dialogs) |
| ColorDialogButton, FontDialogButton, EmojiChooser | `ColorButton`, `FontButton`, `Application.EmojiChooser` |
| GLArea, DrawingArea, GestureStylus | `GPUArea`, `DrawingArea`, `DrawSurface` |
| Video, MediaControls | `Video`, `MediaControls` over `media.Stream` |
| Image, Icon, Spinner, Separator | the same names; `ImageView` zooms |
| adw NavigationView, NavigationSplitView, OverlaySplitView, Carousel, Clamp, BreakpointBin | the same names |
| adw ViewSwitcher, StackSwitcher, ToggleGroup, SplitButton, ButtonContent | the same names |
| adw ToolbarView, TabView, TabBar, TabOverview, WindowTitle | the same names |
| adw PreferencesPage, PreferencesGroup, ActionRow and the other rows | the same names, and `PreferencesView` |
| adw Banner, BottomSheet, StatusPage, Avatar, Toast | the same names; `Application.ShowToast` |
| ShortcutsWindow | `ShortcutsView`, `ShortcutRecorder` |

Without a GTK counterpart:

| For | lys-ui |
| --- | --- |
| Forms and data | `Accordion`, `Alert`, `Badge`, `Breadcrumb`, `Chart`, `Combobox`, `DataTable`, `DatePicker`, `Form`, `HoverCard`, `InputOTP`, `Pagination`, `Sidebar` |
| Calendars | `TimeGrid`, `MonthGrid`, `AgendaList` over an `EventModel` |
| Documents | `BlockEditor` (Markdown), package `document`, `DiffView` |
| Terminals | `TerminalView` over lys-lib's `vt` |
| Shells | `Bar`, `BarButton`, `SegmentIndicator`, `FloatingPanel`, `Card`, `Chip`, `ChipBox` |

Every widget takes `SetHExpand`, `SetVExpand`, `SetHAlign`, `SetVAlign`,
`SetMargin`, `SetSizeRequest` and `SetMaximumSize`.

### Media formats

`media.OpenFile` plays these without an external program:

| | Formats |
| --- | --- |
| Containers | MP4, Matroska, WebM, Ogg, AVI, MPEG-TS, MPEG-PS, FLV, ASF, DV, FLAC, YUV4MPEG2 |
| Video on the GPU only | H.264, H.265, AV1, VP9 |
| Video on the CPU | VP8, Theora, MPEG-1, MPEG-2, MPEG-4 Part 2, H.263, DV, VC-1, WMV 7 and 8, MS-MPEG-4, VP6, Flash Screen Video, ProRes, Motion JPEG |
| Sound | AAC-LC, Opus, Vorbis, FLAC, MP3, MP2, AC-3, WMA, Speex, Nellymoser |

A GPU without a decoder for the codec fails the stream with an error that
names the codec.

## Text and theming

| Area | lys-ui |
| --- | --- |
| Rendering | CPU or [Vulkan](architecture.md#renderer) |
| Fonts | system lookup, per-character fallback, variable fonts, colour emoji |
| Right-to-left text | in every text path; menus mirror |
| Theming | [`Theme`](architecture.md#theming) and [CSS](css.md) |
| Glass | the `css.Glass`, `css.LiquidGlass`, `css.Frosted` and `css.BlurBehind` classes; `BackgroundBlur` on windows, layers and popovers |
| Animation | `anim`: tweens, springs, timelines, [reduced motion](appearance.md#reduced-motion) |

## Protocols and platform

| Area | lys-ui |
| --- | --- |
| Windows | xdg-shell, wlr-layer-shell, xdg-decoration, xdg-toplevel-icon |
| Scale | fractional, with an integer fallback |
| Input | text-input-v3, cursor-shape, pointer constraints, touch, gestures, tablet tools |
| Clipboard | clipboard, primary selection, data-control for clipboard managers |
| Taskbars | foreign-toplevel management, xdg-activation |
| Lock screens | `Application.LockSession` |
| Idle | `Application.OnIdle`, `Inhibit` |
| Shortcuts | `RegisterGlobalShortcut` through the portal |
| Links and files | `OpenURL`, `OpenPath`, `WatchFiles`, `WatchTrees` |
| Printing | `Application.Print`, `ExportPDF` |
| Background | `RequestBackground`, `SetBackgroundStatus` |
| Notifications | `Application.Notify` |
| Screen capture | lys-lib's `capture` |
| Accessibility | [AT-SPI](a11y.md) |

lys-ui is tested on Sway and Hyprland.

## Known gaps

- [Accessibility](a11y.md#limits): no Selection or Table interfaces, no text
  attributes.
- Tablet pads are not bound.
- [CSS](css.md) lists its limits per section.
