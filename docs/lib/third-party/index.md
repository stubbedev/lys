# Third-party patch policy

`lib/third_party/` carries patched copies of upstream code as packages of the
`github.com/stubbedev/lys` module, so the patches reach every program that imports
lys without a `replace`.

Import the copy, not upstream. A value of one is not a value of the other:

```go
import dbus "github.com/stubbedev/lys/lib/third_party/godbus"
```

| Copy | Upstream | Used by |
| --- | --- | --- |
| [ac3](https://github.com/stubbedev/lys/tree/main/lib/third_party/ac3) | oxideav-ac3, as a reference | `ui/media`, for AC-3 and E-AC-3 sound |
| [amrnb](https://github.com/stubbedev/lys/tree/main/lib/third_party/amrnb) | goamr-nb | `ui/media`, for AMR-NB sound |
| [argon2](/lib/third-party/argon2) | golang.org/x/crypto/argon2 | `secrets`, for keys derived from passwords |
| [dav1d](https://github.com/stubbedev/lys/tree/main/lib/third_party/dav1d) | dav1d, ported to Go | `avif`, for AV1 pictures |
| [folio](https://github.com/stubbedev/lys/tree/main/lib/third_party/folio) | github.com/gen2brain/folio | `desktop/docrender`, for documents |
| [godbus](/lib/third-party/godbus) | github.com/godbus/dbus/v5 | `dbusx`, `portaldialogs`, `dbustest` |
| [gomath](/lib/third-party/gomath) | Go's `math` | Every component, for the same results on every architecture |
| [jxl](/lib/third-party/jxl) | github.com/gen2brain/jxl | `desktop/imagedecode`, for JPEG XL pictures |
| [libraw](/lib/third-party/libraw) | LibRaw's camera data (data only, CDDL-1.0) | `desktop/imagedecode/confined`, for camera raw files |
| [mpeg4](https://github.com/stubbedev/lys/tree/main/lib/third_party/mpeg4) | gen2brain's MPEG-4 decoder | `ui/media`, for MPEG-4 Part 2 and H.263 video |
| [oksvg](/lib/third-party/oksvg) | github.com/srwiley/oksvg | `render`, for SVG icons and glyphs |
| [onehtml](/lib/third-party/onehtml) | recursiveai.org/go/onehtml | `onerender`, for HTML and CSS |
| [onerender](/lib/third-party/onerender) | recursiveai.org/go/onerender | `desktop/htmlview`, for HTML mail and previews |
| [rasterx](/lib/third-party/rasterx) | github.com/srwiley/rasterx | `render` and `oksvg`, for strokes and transforms |
| [smb2](/lib/third-party/smb2) | github.com/cloudsoda/go-smb2 | `desktop/vfs/smbfs`, for Windows shares |
| [typesetting](/lib/third-party/typesetting) | github.com/go-text/typesetting | `render`, `text` and `gpu`, for fonts and shaping |
| [vector](/lib/third-party/vector) | golang.org/x/image/vector | `render` and `rasterx`, for coverage |
| [vk](/lib/third-party/vk) | github.com/gogpu/wgpu's `hal/vulkan/vk` | `gpu` |
| [wayland](/lib/third-party/wayland) | github.com/neurlang/wayland | `capture`, `vinput`, `wlr` and the other Wayland code |

## Rules

- A copy's `README.lys-lib.md` names the upstream version and licence and lists every
  difference. The upstream `LICENSE` stays beside it.
- Each patch has a test, in a `lys_*_test.go` file or beside the code it changes.
- Bug fixes are offered upstream. Drop a patch once upstream carries it, and a copy
  once upstream carries them all.
- Carry only what is used: no CI files, no `go.mod`, and upstream's tests only where they
  still run.
- Keep upstream's shape. The linters skip `third_party/`, except the rule that sends
  `math` calls to `gomath`.

## Updating a copy

1. Replace the sources with the new upstream version.
2. Apply the differences its README lists that upstream does not carry yet.
3. Run `just in lib fmt`, which rounds float products, and the package's tests.
4. Update the version in the README.
5. Update the copy's entry in `packaging/licenses.json`, then run:

```sh
go run ./ci/licenses
```

It writes each package's licence list and `copyright` file. CI fails when a
copy, a licence text or a written file is missing or stale.
