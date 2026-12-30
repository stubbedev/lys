# AGENTS.md

lys-files is the file manager and the default app for folders. `docs/files/index.md` is its
manual.

| Path | Holds |
| --- | --- |
| `cmd/lys-files` | The program, with one instance for all launches |
| `internal/files` | The window of tabs, the operations, the conflict dialog and undo |
| `internal/filemanager1` | `org.freedesktop.FileManager1`, for "show in folder" in other apps |
| `internal/locale` | The messages |
| `resources` | The desktop entry, the D-Bus activation file and the icons |

## Gates

Run before every commit, from the repository root:

```sh
just gates files
just packages lys-files
```

No test starts a compositor: the file manager is tested against a host the
tests drive, `lib/testhome` keeps every test away from the desktop session, and
the FileManager1 tests run on a private bus of `lib/dbustest`.

The repository's own rules (the vendor hash, CI, releases, the tracker) are in
the root `AGENTS.md`.

## Tests define behavior

Every feature and every bug fix lands with tests, positive and negative: a
behavior holds when it should, and when it should not, the failure is the
defined one. A fix without a test that fails before it is not a fix.

## Where things belong

- Browsing (places, views, thumbnails, search, Quick Look, dragging files out,
  the inline rename's entry) is the file browser's. lys-files adds what a file
  manager does with the files, through the browser's `Options` and methods.
- Copying, moving, deleting, trashing and undoing are `desktop/fileops`'; the
  file manager plans no file operation of its own.
- Clipboard and drag payloads are `filebrowser.FilesContent`'s and
  `ui/transfer`'s formats: `x-special/gnome-copied-files` and `text/uri-list`.
- An icon the window shows is one `resources/icons.txt` ships, in the app's own
  share directory; a test checks the list against what the code names.
- Every message lives in `internal/locale/locales`, in en-US, de, es, fr, it, nl
  and pt (European Portuguese).

## The tracker

GitHub issues on `stubbedev/lys`. Nothing is planned in local files.
