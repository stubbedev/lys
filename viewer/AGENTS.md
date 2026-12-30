# AGENTS.md

lys-viewer is the default app for pictures, videos, music and documents.
`docs/viewer/index.md` is its manual.

| Path | Holds |
| --- | --- |
| `cmd/lys-viewer` | The program |
| `internal/viewer` | The window, the document view and the types it opens (`types.go`) |
| `internal/locale` | The messages |
| `resources` | The desktop entry and the icons |

Pictures, videos and music show in the shared preview, `desktop/shell/preview`. Documents
are read by the helper `lys-docthumb`, through `desktop/dochelper`.

## Gates

Run before every commit, from the repository root:

```sh
just gates viewer
just packages lys-viewer
```

No test starts a compositor, a bus or a sound server: the viewer is tested
against a host the tests drive, and `lib/testhome` keeps every test away from the
desktop session.

The repository's own rules (the vendor hash, CI, releases, the tracker) are in
the root `AGENTS.md`.

## Tests define behavior

Every feature and every bug fix lands with tests, positive and negative: a
behavior holds when it should, and when it should not, the failure is the defined
one. A fix without a test that fails before it is not a fix.

## Where things belong

- How a picture or a video shows, and what it says when it cannot, is the
  preview's; the viewer adds no renderer and no message of its own for one.
- How a document reads is the document view's, over `lys-docthumb`: the viewer
  links no renderer, and what a document says when it cannot be shown is told by
  the helper's typed errors (`dochelper.Err*`), each one message of the viewer's.
- The types the viewer claims are derived from the preview's picture types,
  demux's containers and the document types `lys-docthumb` reads
  (`internal/viewer/types.go`); the `.desktop` file's `MimeType=` must list
  exactly them, which a test checks.
- An icon the viewer or the preview shows is one `resources/icons.txt` ships, in
  the app's own share directory.
- Every message lives in `internal/locale/locales`, in en-US, de, es, fr, it, nl
  and pt (European Portuguese).

## The tracker

GitHub issues on `stubbedev/lys`. Nothing is planned in local files.
