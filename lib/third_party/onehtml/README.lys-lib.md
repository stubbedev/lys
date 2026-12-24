# recursiveai.org/go/onehtml v1.6.0, patched for lys

A copy of recursiveai.org/go/onehtml v1.6.0 (MIT or Apache License
2.0, LICENSE-MIT and LICENSE-APACHE; the data its tables derive from
under the terms THIRD-PARTY-NOTICES.md lists), the non-test sources of
its root package, of `css` and of the `internal` packages they import
(`atom`, `cond`, `css`, `encoding`, `entities`, `limit`, `selector`,
`style`, `ua`), carried as packages of the lys module and imported as
`github.com/stubbedev/lys/lib/third_party/onehtml` and
`.../onehtml/css`. `third_party/onerender` parses HTML and CSS and
computes styles through it. The generators its `go:generate` lines name
are not carried: the tables they wrote are.

## Why it lives inside the module

As with `third_party/onerender`: a hover or a drag in a message body
restyled every element of it through onehtml (#986), and allocation
work on that has to be lys's own code to land.

## Patches

Drop the copy once upstream carries every change below.

### No fused multiply-add

Every file: a float product that reaches an addition or a subtraction is
wrapped in a conversion to its own type, `float64(x*y) + z`, as
`ci/fusefix` rewrites it (`internal/style`'s `calc.go`, `colorparse.go`,
`colorspace.go`, `probe.go` and `typed.go`, and `selvalid.go`), so arm64
rounds the product as amd64 does. `no-fused` holds the copy to none, as
it does the rest of lys. amd64's results are unchanged.

### No architecture-dependent math

`internal/style/calc.go`, `internal/style/colorspace.go`: `Sin`, `Cos`,
`Tan`, `Asin`, `Acos`, `Atan`, `Atan2`, `Exp`, `Log`, `Pow`, `Cbrt` and
`Hypot` are called from `third_party/gomath`, not `math`, as
`lib/.golangci.yml`'s forbidigo requires of every fork.

### Restyles that follow the interaction state

`restyle.go`, `restyle_sens.go`, `selform.go`: `Styles.WithInteraction`
gives the styles of a context that differs only in focus, hover or
active state, keeping every computed style the state cannot reach and
listing the elements it may have changed, as `Styles.Restyle` does for
an attribute: the sensitivity map records where each rule reads
`:hover`, `:active`, `:focus`, `:focus-visible` and `:focus-within`.
`onerender` restyles only those elements on a hover, a press or a focus
move, where it computed every element's style again (#986).

### Fewer allocations

`internal/style`: a style keeps its length context instead of building
one per number it reads; the initial value of each property is parsed
once per process; keywords are matched without splitting the keyword
list; declared properties sort without reflection.
`cascade_pseudo.go`: a document no rule of which styles a
`::scroll-button()` asks the cascade for none, and a pseudo-element's
name list is not allocated per element.

### The table and rule attributes of old mail

`cascade_hints.go`: `background` on the body and the parts of a table,
`bordercolor` on a table and `color` and `noshade` on a rule are
presentational hints as HTML's "Rendering" has them, and the cells of a
table with a `bordercolor` have plain lines of its colour, as browsers
draw them (#1182); `restyle.go` restyles the cells when either attribute
changes.

### Values of quirks mode

`internal/style/quirks.go`: the author sheets and style attributes of a
quirks-mode document take a length without a unit and a hex colour
without its hash, for the properties the Quirks Mode Standard lists
(#1183). The declaration keeps the standard value, so nothing after the
parser knows of the quirk. A value with a `var()` is read as in standards
mode. `clipValue` in `typed.go` takes a zero without a unit in every
mode, so `clip:rect(0,0,0,0)` hides its box.

### Alignment by attribute

`cascade_hints.go`: `align` on `div`, `p` and the parts of a table is a
presentational hint for the `-webkit-` values of `text-align`, which
move tables as well as text. The user agent sheet's rule for `table`,
`-internal-table`, ends such a value there and lets any other inherit
(#1180, #1181). The rules of quirks mode are ordered after the standard
ones.

### The border-image shorthand

`internal/style/borderimage.go`: `border-image` sets its longhands, whose
values are checked and computed, where the cascade kept the shorthand as
text (#1206). An invalid one is ignored whole.

### Table borders as browsers draw them

`cascade_hints.go`: the sides a table's `frame` attribute names are plain
lines, 1px wide without a `border` attribute, where the standard's sheet
leaves them 3px and raised, and the borders of `border`, `frame` and
`rules` have the text's colour where that sheet says black.
`ComputedStyle.IsCurrentColor` tells a border without a colour from one
in the text's (#1190).
