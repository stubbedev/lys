# Third-party patch policy

`lib/third_party/` carries patched copies of upstream Go code as packages of the
`github.com/stubbedev/lys` module.

| Copy | Upstream | Used by |
| --- | --- | --- |
| [argon2](/lib/third-party/argon2) | golang.org/x/crypto/argon2 | `secrets`, for deriving keys from passwords |
| [godbus](/lib/third-party/godbus) | github.com/godbus/dbus/v5 | `dbusx`, `portaldialogs`, `dbustest` |
| [gomath](/lib/third-party/gomath) | Go's `math` | Every lys component, for results that are the same on every architecture |
| [jxl](/lib/third-party/jxl) | github.com/gen2brain/jxl | `desktop/imagedecode`, for JPEG XL pictures |
| [libraw](/lib/third-party/libraw) | LibRaw's camera data: its colour table and its per-model raw crops (data only, CDDL-1.0) | `desktop/imagedecode/confined`, for camera raw files' colours and crops |
| [oksvg](/lib/third-party/oksvg) | github.com/srwiley/oksvg | `render`, for SVG icons and OT-SVG glyphs |
| [onehtml](/lib/third-party/onehtml) | recursiveai.org/go/onehtml | `onerender`, for parsing HTML and CSS and computing styles |
| [onerender](/lib/third-party/onerender) | recursiveai.org/go/onerender | `desktop/htmlview`, for laying out and drawing HTML mail and previews |
| [rasterx](/lib/third-party/rasterx) | github.com/srwiley/rasterx | `render` and `oksvg`, for strokes, dashes and transforms |
| [smb2](/lib/third-party/smb2) | github.com/cloudsoda/go-smb2 | `desktop/vfs/smbfs`, for Windows shares |
| [typesetting](/lib/third-party/typesetting) | github.com/go-text/typesetting | `render`, `text` and `gpu`, for fonts, shaping and bidirectional text |
| [vector](/lib/third-party/vector) | golang.org/x/image/vector | `render` and `rasterx`, for coverage |
| [vk](/lib/third-party/vk) | github.com/gogpu/wgpu's `hal/vulkan/vk` | `gpu` |
| [wayland](/lib/third-party/wayland) | github.com/neurlang/wayland | `capture`, `vinput`, `wlr` and the rest of the Wayland code |

Each page above is that copy's `README.lys-lib.md`, kept beside the code: its
upstream version, commit and licence, and every patch.

## Why the copies live inside the module

Go ignores a dependency's `replace` directives. A patched copy wired in through
`go.mod` would reach lys's own builds and none of its consumers'. As packages
of the module, the patches reach every program importing lys, with no
`replace`, and every component shares the same types.

When you import one of these directly, use the copy's import path, such as
`github.com/stubbedev/lys/lib/third_party/godbus`, not upstream's. A value from
upstream's module is not a value of the copy's: a `font.Face` from one is not a
face of the other.

## Rules

- **A copy records what it is.** Its `README.lys-lib.md` names the upstream
  version, commit and licence, and carries the upstream `LICENSE`.
- **A copy's licence travels with every package that links it.**
  `packaging/licenses.json` gives each copy's SPDX licence and the files
  that hold its text, as it does for every Go module and embedded asset
  the packages link. `go run ./ci/licenses` writes from it each
  package's licence list (`packaging/licenses.spdx`: the RPM's
  `License:`, and the Nix package's `meta.license` through
  `packaging/licenses.nix`), the `copyright` file its `.deb`, `.rpm`,
  release archive and Nix package install (from its `LICENSE` and a
  paragraph for each third party its binaries link, the Wayland
  protocol XML their bindings come from included) and the same two for
  the Nix packages no RPM ships (`<package>.spdx` and
  `<package>.copyright` beside them). The
  `packaging / licences` CI job, a test of `ci/licenses` and one of
  `lib/third_party` fail where a copy, a licence file, a protocol or a
  linked module is missing from the registry, or a written file is
  stale.
- **Every patch is written down,** with the files it touches, the bug it fixes and
  why, in that README. A patch that is not a bug fix says it is a lys-lib
  integration choice.
- **A patch is pinned by a test,** named in the README where one applies. Those
  tests are lys-lib's own: only non-test sources are carried from upstream.
- **Bug fixes are offered upstream.** The oksvg, vk and wayland READMEs link their
  pull requests. A patch is dropped once upstream carries it, and a copy is dropped
  once upstream carries every patch it needs.
- **Only what is used is carried.** Upstream's CI files and tests stay out, and a
  copy has no `go.mod` of its own.
- **The module's lint and format rules do not apply.** the linter configuration excludes
  `third_party/`, so a copy keeps upstream's shape and stays easy to compare.
