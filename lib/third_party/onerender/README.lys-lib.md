# recursiveai.org/go/onerender v1.5.0, patched for lys

A copy of recursiveai.org/go/onerender v1.5.0 (MIT or Apache License
2.0, LICENSE-MIT and LICENSE-APACHE), the non-test sources of its root
package and of `raster`, carried as packages of the lys module and
imported as `github.com/stubbedev/lys/lib/third_party/onerender` and
`.../onerender/raster`. `desktop/htmlview` lays out and draws HTML mail
and previews through them. Its sibling modules, onefont, onehtml and
oneimage, stay ordinary requirements in go.mod.

## Why it lives inside the module

As with `third_party/oksvg`: Go ignores a dependency's `replace`
directives, and a message body is text like any other in lys (#983):
its glyphs, its selection and its links have to come from the code that
draws an entry's, which onerender has no hooks for.

## Patches

Drop the copy once upstream carries every change below.

### No fused multiply-add

Every file: a float product that reaches an addition or a subtraction is
wrapped in a conversion to its own type, `float64(x*y) + z`, as
`ci/fusefix` rewrites it, so arm64 rounds the product as amd64 does.
Where the product meets the addition only once a call is inlined
(`round64`, `shapePt.scale`, `roundHalfUp`, the `in` and `fits`
closures of `paint_controls.go` and `shapes.go`, the corner transform of
`raster.matrixBounds`, which no longer calls oneimage's `Matrix3x2.Apply`),
the conversion is at the call or in the callee by hand. `no-fused` holds
the copy to none, as it does the rest of lys. amd64's results are
unchanged.

### No architecture-dependent math

Every file: `Sin`, `Cos`, `Sincos`, `Tan`, `Atan`, `Atan2`, `Asin`,
`Acos`, `Exp`, `Exp2`, `Log`, `Log2`, `Log10`, `Pow`, `Cbrt`, `Hypot`,
`Erf` and `Erfc` are called from `third_party/gomath`, not `math`, as
`lib/.golangci.yml`'s forbidigo requires of every fork.
