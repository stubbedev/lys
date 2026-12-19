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
