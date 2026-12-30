# Development

The flake provides every dev tool and the `lys-wm` the tests run against:

```sh
nix develop .#settings
cd settings
just run                # run the app
just docker check       # every gate, in a container away from the desktop session
```

| Recipe | What it does |
| --- | --- |
| `just docker [recipe]` | Run a recipe (default `check`) in a container |
| `just check` | `vet`, `lint`, `no-fused`, `test`, `race` and `build` |
| `just test`, `just race` | The tests, plain and under the race detector |
| `just fmt` | Format every Go source |
| `just dist` | The release binary, into `dist/` |
| `just run [args]` | Run the app |

Run the tests through `just docker`: the end-to-end test starts a headless lys-wm, and is
skipped elsewhere.

From the repository root, `just packages lys-settings` builds the package, and
`just checks settings-hm-module settings-wrapper-vulkan` checks the Home Manager module and
the desktop file. [Developing lys](/development/) has the rest.

## Packages

| Package | Holds |
| --- | --- |
| `cmd/lys-settings` | The program |
| `internal/settings` | The pages and their rows |
| `internal/wmconfig` | Edits to lys-wm's `runtime.yaml`, checked with `lys-wm --check-config` |
| `internal/locale/locales` | The messages, in every language |
| `e2e` | A headless lys-wm with the real window on it |

The shell's keys, defaults and previews come from `desktop/config` and `desktop/shell`, and
the window manager's from `lys-wm --config-schema` and `--default-config`. The rules for a
change are in [AGENTS.md](https://github.com/stubbedev/lys/blob/main/settings/AGENTS.md).
