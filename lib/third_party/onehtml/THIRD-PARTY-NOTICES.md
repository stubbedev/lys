# Third-party notices

onehtml-go is licensed MIT OR Apache-2.0 (see `LICENSE-MIT`, `LICENSE-APACHE`). It has no third-party
Go dependencies. The generated tables and a few hand-written tables in the source tree are derived from
the data below; each generator records the fetch date and checksum in its `SOURCE.md` or in the header
of the file it writes.

## w3c/webref

- What: `ed/css.json` of <https://github.com/w3c/webref> (branch `curated`, commit
  `2646f553fe3533b33709bcdd0504c761cbf3e852`, 2026-12-01), which merges the property indexes of the CSS
  specifications.
- Used by: `internal/style/internal/genprops`, which writes `internal/style/props_gen.go`: property
  names, inheritance, initial values, longhands of shorthands and legacy aliases.
- Licence: MIT. Copyright (c) 2020 World Wide Web Consortium.

```
MIT License

Copyright (c) 2020 World Wide Web Consortium

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## WHATWG HTML Standard

- What: `entities.json`, the named character references (<https://html.spec.whatwg.org/entities.json>,
  fetched 2026-12-01), and the standard's tables written out by hand: the quirks-mode doctype
  identifiers (`quirks_tables.go`) and the foreign-content case adjustments (`foreign_tables.go`).
  The element and attribute names in `internal/atom/names.txt` follow the standard's lists.
- Used by: `internal/entities/gen`, which writes `internal/entities/table_gen.go`.
- Licence: Creative Commons Attribution 4.0 International; portions incorporated into source code are
  under the BSD 3-Clause License. Copyright © WHATWG (Apple, Google, Mozilla, Microsoft).
  <https://github.com/whatwg/html/blob/main/LICENSE>

## WHATWG Encoding Standard

- What: `encodings.json` (the encodings and their labels) and `indexes.json` (the legacy encodings'
  index tables), fetched 2026-12-01 from <https://encoding.spec.whatwg.org/>.
- Used by: `internal/encoding/gen`, which writes `internal/encoding/tables_gen.go`: the label table and
  the single-byte and multi-byte decoder tables.
- Licence: Creative Commons Attribution 4.0 International; portions incorporated into source code are
  under the BSD 3-Clause License. Copyright © WHATWG (Apple, Google, Mozilla, Microsoft).
  <https://github.com/whatwg/encoding/blob/main/LICENSE>

## W3C CSS Color Module Level 4

- What: the table of named colors (`internal/style/colornames.go`), written out by hand from section 6.1.
- Licence: W3C Software and Document License. Copyright © World Wide Web Consortium.
  <https://www.w3.org/copyright/software-license/>

The WHATWG data was modified only by the generators (reformatted into Go tables); no other third-party
data is included in the module.

## W3C WCAG, ACT rules and ARIA in HTML; axe-core rule table

- What: the success criteria of <https://www.w3.org/WAI/WCAG22/wcag.json>; the W3C list of ACT rules
  (<https://github.com/w3c/wcag-act-rules>, `wcag-mapping.json`, commit `a7a18b1df1e60b1001fd27e443872ef04ba24c93`);
  the table of allowed roles of ARIA in HTML (<https://www.w3.org/TR/html-aria/>); and facts (ids, impacts,
  tags, linked ACT rules) from the public rule descriptions of axe-core 4.14.0. No axe-core code or text is used.
- Used by: `accessibility/validation/gen`, which writes `accessibility/validation/catalogue_gen.go`.
- Licence: W3C Document License for the W3C data; the axe facts carry no copyrightable text.
