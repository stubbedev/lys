# Icon transform goldens

`symbolic/` holds SVGs and what the symbolic transform makes of each.
They are the reference the transform reproduces byte for byte:

- `<name>.svg.golden`: `to_symbolic`'s output, or `NONE` when it gives
  up;
- `<name>.svg.parse`: `OK`, or `ERR: ` and the error the parser rejects
  the file with.

`TestToSymbolicMatchesGoldens` holds the transform to both.

| Inputs | Source | Licence |
| --- | --- | --- |
| `si-` | Simple Icons | CC0 |
| `ld-` | Lucide | ISC |
| `tb-`, `tbf-` | Tabler, outline and filled | MIT |
| `md-` | Material Symbols, outlined | Apache-2.0 |
| `adwaita-` | Adwaita's symbolic icons | CC-BY-SA-3.0/LGPL-3.0 |
| `edge-`, `edge-xml-` | written for lys: rare SVG features, and the XML layer | MIT |

A change to the transform's output is a behavior change: review the diff of
the affected goldens and update them in the same commit.
