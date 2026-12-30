# AGENTS.md

`README.md` says what lys-settings is, and `../docs/settings/guide/development.md` has its
recipes and packages.

## Gates

Run before every commit, from the repository root:

```sh
just settings::docker check
just packages lys-settings
```

The tests start a headless lys-wm in a private runtime directory where
`LYS_TEST_HEADLESS` is set: in `just docker <recipe>` and in CI. A plain
`go test ./...` stays safe: the end-to-end test skips without it, and no test
touches the real config, whose directories are private to each test.

The repository's own rules (the vendor hash, CI, releases, the tracker) are in
the root `AGENTS.md`.

## Tests define behavior

Every feature and every bug fix lands with tests, positive and negative: a
behavior holds when it should, and when it should not, the failure is the defined
one. A fix without a test that fails before it is not a fix. Gates count work,
never wall clock; timeouts only stop hangs.

## Where things belong

- lys-settings holds no copy of a config rule. It reads lys-shell's through
  `desktop/config`, and lys-wm's through `lys-wm --config-schema`, `--default-config` and
  `--check-config`. A new key in either needs a row here, not a rule.
- `internal/wmconfig` is pure edits over bytes plus the file's effects at the edge.
  An edit that would change more than its key is refused, never approximated.
- Every message lives in `internal/locale/locales`, in en-US, de, es, fr, it, nl
  and pt (European Portuguese).
- A part of a page (a row, an editor, a preview) holds its widget in a field and embeds
  `onBox` or `onRow` of `internal/settings/part.go`, never the widget, which
  `embeds_test.go` refuses. `partAt` finds the part of a widget.
- An icon a page names is one `resources/icons` ships, in the app's own share
  directory, so no file is owned by both lys-settings' package and lys-shell's.

## The tracker

GitHub issues on `stubbedev/lys`. Nothing is planned in local files.
