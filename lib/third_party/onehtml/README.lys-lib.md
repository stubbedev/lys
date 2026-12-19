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
