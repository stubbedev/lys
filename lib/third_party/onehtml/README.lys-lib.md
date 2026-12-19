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
