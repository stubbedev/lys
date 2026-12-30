# lysctl

`lysctl` controls the lys desktop from a terminal and from scripts. The manual is at
[stubbedev.github.io/lys/ctl](https://stubbedev.github.io/lys/ctl/).

```sh
lysctl --help              # the nouns
lysctl audio volume +5     # a noun, a verb, its arguments
lysctl audio status --json
```

| Directory | What it holds |
| --- | --- |
| `op/` | What an operation is: parameters, result, errors and the view of the result |
| `ops/` | The nouns, a package each, and `ops.go`, the list of them |
| `ops/internal/` | What nouns share, such as `named` (find a thing by its name) and `switched` (print, set or toggle) |
| `dial/` | The connections to the buses and to lys-wm |
| `cli/` | The command line: arguments, help, completions, manual page, rendering |
| `locale/` | The messages, in every language |
| `cmd/lysctl/` | The program |
| `reference/` | Writes `docs/ctl/reference` and `docs/mcp/tools.md` |

`lys-mcp` serves the same operations as tools.

## Adding a noun

`ops/audio/` is the example to copy.

1. **Declare** the operations in `ops/<noun>/<noun>.go`, over an interface no wider than
   what they call, with their texts in `locale/locales/*/ops/`:

   ```go
   func volume(on op.Service[sound]) op.Operation {
   	return op.New(on, op.Spec[sound, volumeParams, Volume]{
   		Verb: "volume", Effect: op.Write, Public: true,
   		Summary: locale.Key("audio-volume"),
   		Params: func(p *volumeParams) []op.Param {
   			return []op.Param{op.OptionalArg("level", &p.Level, locale.Key("audio-volume-level"))}
   		},
   		Run:  func(ctx context.Context, s sound, p volumeParams) (Volume, error) { ... },
   		View: Volume.view,
   	})
   }
   ```

2. **Reach the service** in `ops/<noun>/service.go`, with `dial.Session`, `dial.System` or
   `dial.Compositor`.
3. **Register** the noun in `ops/ops.go`.
4. **Test** command lines on a fake, and the adapter on a private bus (`lib/dbustest`):

   ```go
   clitest.Run(noun(clitest.Service[sound](fake)), "audio", "volume", "+5")
   ```

5. **Generate** the reference and the tools, after every change of a name, a text or a
   result:

   ```sh
   just go-packages
   just ctl::reference
   ```

## What a declaration says

`op.Spec` documents every field. These decide who may do what:

| Field | Meaning |
| --- | --- |
| `Effect` | `op.Read` changes nothing, `op.Write` can be changed back, `op.Destructive` cannot |
| `Confirm` | The question before it runs; `--yes` answers it |
| `Public` | Neither arguments nor result can be private, so logs and saved chats may repeat them |
| `Files` | The files a run reads or changes. `lys-mcp` guards its own policy with it |
| `Consent` | The question `lys-mcp` asks a person each time |
| `WaitsForUser`, `Timeout` | For an operation that may take longer than 25 seconds |

- Take a password as an `op.Secret`: the command line then accepts it only as `-`.
- Wrap a service that has mail, apps or files with `op.Within`, so that `lys-mcp` can keep a
  client off some of them; `ops/mail/limits.go` is an example.
- List an operation that is no tool of `lys-mcp` in `mcp/leftout.go`.
- Give numbers in JSON the unit in their name (`length_seconds`).

The [exit statuses](https://stubbedev.github.io/lys/ctl/guide/scripts#exit-statuses) are in
the manual.
