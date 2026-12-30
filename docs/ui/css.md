# CSS

lys-ui reads GTK-flavoured stylesheets. They sit above the typed
[`Theme`](architecture.md#theming): a rule overrides the palette where it
matches, and GTK application stylesheets load unchanged.

```css
@define-color accent #a6e3a1;

button.primary {
  background-color: @accent;
  border-radius: 8px;
  padding: 6px 12px;
  transition: background-color var(--lys-duration-short) ease-out;

  &:hover { background-color: shade(@accent, 1.1); }
  &:disabled { opacity: 0.5; }
}

@media (prefers-color-scheme: light) {
  button.primary { background-color: #2e7d32; }
}
```

## Loading

```go
s, err := widget.AddStylesheetFile("theme.css", widget.StylePriorityTheme) // hot-reloaded
err = widget.LoadStylesheetFile("app.css")      // the application slot, hot-reloaded
widget.LoadStylesheet(`.title { color: #c00 }`) // from a string; "" removes it

settings := widget.AddStylesheet(css, widget.StylePrioritySettings)
settings.Load(newCSS)                    // replace its rules
parsed := widget.ParseStylesheet(newCSS) // on any goroutine
settings.LoadParsed(parsed)              // on the loop
settings.Remove()

b := widget.NewButton(child, 10, 8)
b.AddClass("destructive")
b.SetID("save-button")
b.SetState(widget.StateSelected, true)
b.SetInlineStyle("padding: 4px")
b.SetAttr("data-kind", "danger") // [data-kind="danger"]
box.AttachStylesheet(widget.NewStylesheet(css, widget.StylePriorityApplication)) // a subtree
```

| Priority, low to high | For |
| --- | --- |
| `StylePriorityFallback` | defaults |
| `StylePriorityTheme` | the theme, regenerated on `SetTheme`; also app defaults its `:hover` and other state rules should beat |
| `StylePrioritySettings` | desktop settings |
| `StylePriorityApplication` | the `LoadStylesheet` slot |
| `StylePriorityUser` | inline styles |

- Files reload when they change, while an `Application` runs. A file that
  vanishes or stops parsing keeps its last good rules.
- An initial load that cannot read or parse returns an error naming the path.
- A malformed declaration is dropped alone; a malformed selector drops its
  rule. Both warn through the logger of `app.SetLogger`.
- `widget.SetFaceResolver` resolves `font-family` and `font-weight`; without
  one the constructor's face stays.
- `widget.SetRootFontSize` sets what `rem` measures (16).

## At-rules

| Rule | Supported |
| --- | --- |
| `@import` | quoted path or `url(...)`, with `layer`, `supports(...)` and a media query. Relative to the importing file, or to the working directory for strings. `@define-color` may precede an `@import`; other rules may not. |
| `@media` | [features](#media-and-container-queries), `min-`/`max-` and range syntax, `not`, `and`, `or`, lists, nested in a rule |
| `@container` | [container queries](#media-and-container-queries) |
| `@supports` | `(prop: value)`, `selector(...)`, `not`, `and`, `or` |
| `@layer` | cascade layers, dotted and nested names |
| `@scope (root) to (limit)` | lists, nesting, `:scope`, `&` |
| `@font-face` | `font-family`, `src: url(...) format()` (TrueType, OpenType), `font-weight` range, `font-style` |
| `@property` | `syntax`, `inherits`, `initial-value` |
| `@keyframes`, `@-gtk-keyframes` | see [Motion](#motion) |
| `@starting-style` | inside a rule: what a new widget's transitions start from |
| `@define-color name value;` | read as `@name` or `var(--name)`; all of libadwaita's named colours are defined |
| `@-lys-define name value;` | a sheet-wide value, read as `var(--name)` |

## Selectors

| Kind | Supported |
| --- | --- |
| Simple | element, `.class`, `#id`, `*` |
| Nesting | `&:hover`, `& > .child`, `.x &`; without `&` a descendant |
| Attribute | `[attr]`, `=`, `~=`, `\|=`, `^=`, `$=`, `*=`, with `i`/`s`. Built in: `id`, `class`, `role`; others read `SetAttr` |
| Combinators | descendant, `>`, `+`, `~` |
| State | `:hover`, `:active`, `:focus`, `:focus-visible`, `:focus-within`, `:enabled`, `:disabled`, `:read-only`, `:read-write`, `:placeholder-shown` |
| State from `SetState` | `:checked`, `:selected`, `:indeterminate`, `:backdrop`, `:target` |
| Functional | `:is()`, `:where()`, `:not()`, `:has()` |
| Structural | `:first-child`, `:last-child`, `:only-child`, `:nth-child(an+b of S)`, `:nth-last-child()`, the `-of-type` forms, `:root`, `:empty` |
| Pseudo-elements | `::before`, `::after`, `::first-letter` (a single-line `Label`), `::placeholder`, `::selection`, `::marker` |

`::before` and `::after` take `content:` strings, `attr()`, `counter()`,
`counters()`, `url(...)` images and the quote keywords.

### Element names

Widgets use GTK's CSS node names, else their Go type in lowercase.

| Part | Name |
| --- | --- |
| Widgets | `button`, `label`, `entry`, `scale`, `scrolledwindow`, `textview`, `listview`, `row`, `gridview`, `child`, `flowboxchild` |
| Sub-nodes | `entry > text`, `checkbutton > check`, `notebook > header > tabs > tab`, `progressbar > trough > progress`, `paned > separator` |
| Surfaces | `dialog`, `popover`, `tooltip`, `toast` |
| Menus | `popover.menu` with `modelbutton` rows |
| Calendar views | `timegrid`, `monthgrid`, `agendalist` with `event` and `more` nodes |
| Event classes | `tentative`, `declined`, `busy`, `done`, `past`, `lifted`, `dragging` |
| Calendar parts | `.title`, `.heading`, `.hours`, `.today`, `.weekend`, `.off-hours`, `.now` |

A popover is styled as a child of the widget it opens from: it inherits that
window's fonts and colours, and descendant selectors see the anchor.

### Syntax and selector limits

| Feature | Behaviour |
| --- | --- |
| `@property` animation | Animating a registered property is not supported: a keyframe drops it, a transition applies at once |
| `::first-line` | `::first-line` parses but never matches |
| `:has()` | stops matching past 4096 node visits per style compute |

## Values

| Kind | Supported |
| --- | --- |
| Custom properties | `--x`, `var(--x, fallback)` in every value |
| Math | `calc()`, `min()`, `max()`, `clamp()`, `round()`, `mod()`, `rem()`, `abs()`, `sign()`, trigonometry, `pow()`, `sqrt()`, `hypot()`, `log()`, `exp()`, `e`, `pi`, `infinity`, `NaN` |
| Font-relative units | `rem`, `em`, `ch`, `ex`, `cap`, `ic`, `lh`, `rlh` |
| Viewport units | `vw`, `vh`, `vi`, `vb`, `vmin`, `vmax` and their `sv*`, `lv*`, `dv*` forms |
| Container units | `cqw`, `cqh`, `cqi`, `cqb`, `cqmin`, `cqmax` |
| Other units | `px`, `pt`, `pc`, `in`, `cm`, `mm`, `Q`, `%`; `deg`, `grad`, `rad`, `turn`; `s`, `ms`; `dpi`, `dpcm`, `dppx`, `x` |
| `env()` | `safe-area-inset-*` and `keyboard-inset-*`, all zero |
| `attr()` | untyped, a type keyword, `type(<length>)` or a unit, with a fallback |
| Keywords | `inherit`, `initial`, `unset`, `revert`, `revert-layer`, and the property `all` |

| Colour | Supported |
| --- | --- |
| Basic | hex, named, `transparent`, `currentColor` |
| Functions | `rgb()`, `hsl()`, `hwb()`, `lab()`, `lch()`, `oklab()`, `oklch()`, `color()`, and relative colours (`rgb(from ...)`) |
| Mixing | `color-mix(in <space>, A, B)`, `light-dark(a, b)` |
| GTK | `alpha()`, `shade()`, `mix()`, `@name` |
| System | `Canvas`, `CanvasText`, `LinkText`, `VisitedText`, `GrayText`, `Highlight`, `HighlightText`, `Mark`, `MarkText`, `ButtonFace`, `ButtonText`, `ButtonBorder`, `Field`, `FieldText` |

Images are `none`, `url("file")` (a local path, no network), linear, radial
and conic gradients with their `repeating-` forms, and `image-set()`.

## Properties

### Text

| Property | Values and notes |
| --- | --- |
| `color` | |
| `font`, `font-family`, `font-size`, `font-weight`, `font-style` | `bolder`, `lighter` |
| `font-feature-settings`, `font-variation-settings` | |
| `font-variant` and longhands | caps, numeric, ligatures, east-asian, position, alternates |
| `font-synthesis` | a family without italic paints a synthetic oblique whatever it says |
| `font-optical-sizing` | `auto` feeds the size to `opsz` |
| `font-palette` | `normal`, `light`, `dark` (see limits) |
| `letter-spacing`, `word-spacing` | |
| `line-height` | `normal`, number, length, percentage |
| `text-transform` | |
| `text-align` | `start`, `end`, `left`, `right`, `center`, `justify` |
| `text-indent` | a length |
| `white-space` | `normal`, `nowrap`, `pre`, `pre-wrap`, `pre-line`, `break-spaces` |
| `word-break` | `normal`, `break-all`, `keep-all` |
| `line-break` | `auto`, `loose`, `normal`, `strict`, `anywhere` |
| `overflow-wrap` (`word-wrap`) | `normal`, `break-word`, `anywhere` |
| `hyphens` | `none`, `manual` |
| `text-overflow` | `clip`, `ellipsis` |
| `line-clamp`, `-webkit-line-clamp` | |
| `vertical-align` | `baseline`, `sub`, `super`, length, percentage |
| `direction`, `unicode-bidi` | force the base direction of a label or entry |
| `writing-mode` | horizontal only (see limits) |
| `text-decoration` and longhands | `underline`, `overline`, `line-through`; `solid`, `double`, `dotted`, `dashed`, `wavy`; colour |
| `text-shadow` | a list of offset, blur, colour |
| `caret-color`, `caret-shape` | `auto`, `bar`, `block`, `underscore` |
| `user-select` | `auto`, `none`, `text`, `all`, `contain`, on `Entry`, `TextArea`, `RichLabel` |

They apply to `Label` and what holds one, and to generated content. `Entry`
takes direction and `text-decoration`; `RichLabel` the font group,
`line-height` and `text-decoration`.

#### Text limits

| Feature | Behaviour |
| --- | --- |
| `text-align` | does not apply to `Entry` and `TextArea`; rows without spaces are not justified |
| `hyphens` | `hyphens: auto` (no hyphenation dictionary ships; without one, auto would guess) reads as `manual` |
| `line-break` | `auto`, `loose`, `normal` and `strict` behave the same |
| `unicode-bidi` | embed and isolate values have no effect |
| `vertical-align` | `top`, `middle`, `bottom`, `text-top` and `text-bottom` have no effect on text |
| `writing-mode` | `writing-mode`'s vertical forms (vertical-rl/vertical-lr parse and compute but paint horizontally) |
| Percentages | `word-spacing` and `text-indent` percentages are invalid |
| `text-overflow` | `text-overflow` ellipsizes a label whatever its `overflow` |
| `font-palette` | `font-palette` computes and inherits; color glyphs always paint with the font's first palette. `@font-palette-values` is not parsed |

### Box

| Property | Values and notes |
| --- | --- |
| `background`, `background-color` | the colour paints under every image layer |
| `background-image` | a comma list of layers, the first on top; the other longhands are lists matched by index |
| `background-size`, `background-position` | `auto`, `cover`, `contain`, lengths, percentages |
| `background-repeat` | `repeat-x`, `repeat-y`, `repeat`, `space`, `round`, `no-repeat` |
| `background-clip`, `background-origin` | `border-box`, `padding-box`, `content-box` |
| `background-attachment` | `scroll`, `local` (reads as `scroll`), `fixed` |
| `padding`, `margin` | and their sides; `margin: auto` in CSS layouts |
| `border`, `border-*`, `border-radius` | the width needs a visible style |
| `border-image` and longhands | `-source`, `-slice` (with `fill`), `-width`, `-outset`, `-repeat` |
| `box-shadow` | lists, `inset`, spread, blur |
| `outline`, `outline-offset` | `outline-style: auto` is the focus ring |
| `border-spacing` | the Box gap |

### Layout

A `Box` is the container CSS layouts run in.

```css
.toolbar { display: flex; gap: 8px; align-items: center; }
.toolbar .spacer { flex: 1; }
.tiles { display: grid; grid-template-columns: repeat(auto-fill, minmax(160px, 1fr)); gap: 12px; }
```

| Group | Properties |
| --- | --- |
| Display | `display`: `block`, `inline`, `inline-block`, `flow-root`, `flex`, `inline-flex`, `grid`, `inline-grid`, `contents`, `none` |
| Size | `width`, `height`, `min-*`, `max-*`, `box-sizing`, `aspect-ratio`; `min-content`, `max-content`, `fit-content` |
| Position | `position` (`relative`, `sticky`, `absolute`, `fixed`), `top`, `right`, `bottom`, `left`, `inset`, `z-index` |
| Flex | `flex`, `flex-grow`, `flex-shrink`, `flex-basis`, `flex-direction`, `flex-wrap`, `flex-flow`, `order` |
| Grid tracks | `grid`, `grid-template`, `grid-template-columns`, `grid-template-rows`, `grid-template-areas`, `grid-auto-columns`, `grid-auto-rows`, `grid-auto-flow` |
| Grid placement | `grid-area`, `grid-row`, `grid-column` and their `-start`, `-end` |
| Alignment | `justify-content`, `justify-items`, `justify-self`, `align-content`, `align-items`, `align-self`, `place-*`, `gap`, `row-gap`, `column-gap` |
| Flow | `float`, `clear`, `overflow`, `overflow-x`, `overflow-y`, `visibility` |
| Images | `object-fit`, `object-position`, on `Image` |

**The interaction rule.** A declared layout property wins over the
programmatic layout; elsewhere the programmatic one stays. A Box without
`display` keeps its GTK box layout. Inside a CSS layout these stand in for
what is not declared:

| Undeclared | Taken from |
| --- | --- |
| `flex-direction` | the box axis |
| `gap` | the box spacing |
| `flex-grow` | `Append`'s expand, `SetHExpand`, `SetVExpand` |
| `align-self` | `AppendAligned`, `SetHAlign`, `SetVAlign` |

#### Layout limits

| Feature | Behaviour |
| --- | --- |
| `subgrid` | `grid-template-columns`/`grid-template-rows: subgrid` parses and lays out as `none` |
| Grid sizing | the second pass of the track sizing (§11.1 steps 3–4) does not run |
| Grid `fr` | not re-resolved against the container's min and max size under a max-content constraint |
| Grid baselines | `justify-self: baseline` aligns as `start`; a grid reports a first baseline only |
| `justify-items: legacy` | computes to `normal` |
| Other containers | on `Grid`, `Stack`, `Paned` and the like `display` only sets how they sit in a CSS parent |
| `inline` | widgets are atomic, so `display: inline` lays out as `inline-block`; justified line boxes read as start |
| Floats and margins | floats never reach into a nested box; margins never collapse through a parent and its first or last child, or through an empty box |
| Stacking | Stacking contexts are per container: `z-index` orders a widget among its siblings only. Absolute and fixed widgets paint inside their parent's clip |
| Static position | The static position of an absolute child of a flex container is the content box's start corner |
| `overflow` | `scroll` and `auto` clip without scrollbars (use a `Scroll`); only Box clips |
| Mixed math | `min()`, `max()` and `clamp()` mixing percentages with lengths are invalid; `calc()` mixes work |
| `last baseline` | uses the widget's single baseline |
| `visibility: visible` | shows a descendant only inside a hidden Box |
| Text insets | those of `Entry` and `TextArea` count as content |
| Percentages | a measure reads them as `auto`; a height needs a definite parent height |
| Root widget | The window's root widget takes the window size; CSS sizes on it do not apply |

### Effects

```css
.sheet { backdrop-filter: blur(24px) saturate(1.4); clip-path: inset(0 round 16px); }
```

| Property | Values and notes |
| --- | --- |
| `opacity` | the subtree composites as a group |
| `filter`, `backdrop-filter` | `blur()`, `brightness()`, `contrast()`, `grayscale()`, `hue-rotate()`, `invert()`, `opacity()`, `saturate()`, `sepia()`, `drop-shadow()` |
| `mix-blend-mode`, `isolation` | all sixteen modes |
| `clip-path` | `inset()`, `circle()`, `ellipse()`, `polygon()`, `path()`; the clipped area takes no input |
| `mask` | one layer: `mask-image`, `-position`, `-size`, `-repeat`, `-mode` |
| `transform`, `transform-origin` | 2-D functions, `perspective()`, `rotateX()`, `rotateY()`, `translateZ()` |
| `perspective`, `backface-visibility` | `perspective` acts on the element itself, as in GTK |

#### Rendering limits

| Feature | Behaviour |
| --- | --- |
| `filter: url()` | `url()` filters are not supported: they name SVG filter graphs. The declaration is skipped |
| `mask` lists | Multiple mask layers are not supported: a comma list rejects the declaration |
| Other `mask-*` | `mask-origin`, `mask-clip`, `mask-composite` and `mask-border` are unknown |
| `transform-style` | `transform-style: preserve-3d` parses and computes but paints as `flat` |
| 3-D functions | `matrix3d()`, `rotate3d()`, `scale3d()` and `translate3d()` are rejected |
| `background-blend-mode` | `background-blend-mode` parses and is ignored |

### Motion

```css
.card { transition: transform var(--lys-duration-medium) var(--lys-spring-snappy); }
.badge { animation: pulse 1s ease-in-out infinite alternate; }
@keyframes pulse { to { opacity: 0.4; } }
```

| Property | Values and notes |
| --- | --- |
| `transition` and longhands | `-property`, `-duration`, `-delay`, `-timing-function`, `-behavior` (`allow-discrete`) |
| `animation` and longhands | `-name`, `-duration`, `-timing-function`, `-iteration-count`, `-direction`, `-play-state`, `-delay`, `-fill-mode`, `-composition` |
| Timing functions | `linear`, the `ease` family, `step-start`, `step-end`, `cubic-bezier()`, `steps()`, `linear()`, `-lys-spring(<bounce>?)`, `-lys-bounce` |

- Colours, opacity, lengths, numbers, `box-shadow` and `transform`
  interpolate. Other longhands flip at the midpoint.
- Keyframes drop transition and animation longhands, custom properties,
  `!important` and `var()` with a warning.

| Token | Values |
| --- | --- |
| Durations | `--lys-duration-short`, `--lys-duration-medium`, `--lys-duration-long`; zero under reduced motion |
| Easings | `--lys-ease-standard`, `--lys-ease-emphasized-decelerate`, `--lys-ease-emphasized-accelerate` |
| Springs | `--lys-spring-smooth`, `--lys-spring-snappy`, `--lys-spring-bouncy` |

### Icons

`-gtk-icon-size`, `-gtk-icon-source`, `-gtk-icon-palette`,
`-gtk-icon-transform`.

### Interaction

| Property | Behaviour |
| --- | --- |
| `cursor` | every CSS keyword, or `url("file.cur") x y, <keyword>` for an xcursor file; `auto` keeps the widget's own |
| `pointer-events` | `none` lets presses fall through |
| `accent-color` | switches, checks, radios, progress and level bars, sliders, the focus ring |
| `touch-action` | `pan-x`, `pan-y`, `pan-left`, `pan-right`, `pan-up`, `pan-down`, `none`, `manipulation`; not the wheel |
| `appearance` | `none`, `auto` (see limits) |

#### Interaction limits

| Feature | Behaviour |
| --- | --- |
| `appearance` | `appearance: none` parses and computes and leaves the widget's chrome painted. Restyle it with `background` and `border` |
| `touch-action` | `touch-action`'s pinch semantics (`manipulation`'s zoom half, `pinch-zoom`) are not supported |

### Scrolling

These style a `Scroll` (`scrolledwindow`) and its content.

| Property | Behaviour |
| --- | --- |
| `scroll-behavior` | `smooth` animates programmatic scrolls, not the wheel |
| `scroll-margin`, `scroll-padding` | room around a revealed or snapped rect |
| `scroll-snap-type`, `scroll-snap-align`, `scroll-snap-stop` | `x`, `y`, `block`, `inline`, `both` with `proximity` or `mandatory` |
| `overscroll-behavior` (`-x`, `-y`) | `auto` chains to the parent scroll, `contain` glows without chaining, `none` shows nothing |
| `scrollbar-color`, `scrollbar-width` | `auto` or thumb and track; `auto`, `thin`, `none` |
| `scrollbar-gutter` | `auto`, `stable`, `stable both-edges` |

### lys-ui extensions

| Extension | Does |
| --- | --- |
| `backdrop-filter: -lys-refract(<bezel> <displacement>)` | bends the backdrop along the rounded edge, as `.liquid-glass` does |
| `background-image: -lys-grain(<opacity>)` | fine noise, as `.frosted` has |
| `-lys-layout-motion: none \| smooth \| snappy \| bouncy` | springs the box from its old rect to its new one |

## Cascade

From highest precedence:

1. Colours set in code (`Button.Bg`, `Entry.SetColor`).
2. Stylesheets: `!important`, priority, cascade layer (unlayered first, then
   later layers), specificity, `@scope` proximity, source order.
3. The `Theme`.

Inline styles beat every layer at their priority. `revert` rolls back to the
next lower priority, `revert-layer` to the next lower layer.

| | Properties |
| --- | --- |
| Inherited | `color`, fonts, text properties, `cursor`, `pointer-events`, `accent-color`, `caret-*`, `scrollbar-color`, `text-shadow`, `visibility` |
| Not inherited | box, layout, backgrounds, effects, motion, `user-select`, `scrollbar-width`, `vertical-align`, `line-clamp`, `text-overflow`, `unicode-bidi` |

## Media and container queries

```css
.sidebar { container: side / inline-size; }
@container side (width < 200px) { .sidebar label { display: none; } }
```

| Media feature | Source |
| --- | --- |
| `width`, `height`, `aspect-ratio`, `orientation` | the window; `widget.SetMediaViewport` for trees outside one |
| `prefers-color-scheme` | `Theme.IsDark` |
| `prefers-reduced-motion` | [reduced motion](appearance.md#reduced-motion) |
| `prefers-contrast` | `widget.SetMediaContrast` |
| `resolution` | `widget.SetMediaResolution` (96 dpi by default) |

`@container` conditions use `width`, `height`, `inline-size`, `block-size`,
`aspect-ratio` and `orientation`. Height and block features need
`container-type: size`.

## Conformance

`TestCSSConformance` runs cases drawn from the specs and holds every limit on
this page to what the engine does:

```sh
go test ./ui/widget -run TestCSSConformance
```
