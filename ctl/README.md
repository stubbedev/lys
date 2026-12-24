# lysctl

`lysctl` controls the lys desktop from a terminal and from scripts:
`lysctl <noun> <verb>`, over the services the desktop runs. On a terminal it
prints aligned columns in colour; in a pipe it prints plain lines, tab
between fields; `--json` prints the result itself. `lysctl --help` lists the
nouns, `lysctl <noun>` the operations of one, `lysctl completion <shell>`
prints the completions of bash, fish or zsh.

| Directory | What it holds |
| --- | --- |
| `op/` | What an operation is: its parameters, its result, its errors, and the view that describes the result without rendering it |
| `ops/` | The nouns, a package each, and `ops.go`, the list of them |
| `dial/` | The connections to the buses, opened by the first operation that needs one, and what the errors of a call over one mean |
| `cli/` | The command line over any list of nouns: arguments, help, completions, the manual page, rendering |
| `identity/` | What the program calls itself |
| `cmd/lysctl/` | The program |
| `reference/` | The command that writes `docs/ctl/reference`: a page for each noun, and one of the commands that lysctl took over; and the tools of lys-mcp, for `docs/mcp/tools.md` and for lys-settings |

`op/` and `ops/` know nothing of the command line, so another frontend, such
as `lys-mcp`, can serve the same operations: `Operation.Call` gives it the
parameters, `Call.Schema` and `Call.Decode` their JSON, `Call.Run` and
`Call.Watch` the typed results.

## Adding a noun

`ops/audio/` is the example to copy.

1. **Declare.** Make `ops/<noun>/<noun>.go`. Write the interface your
   operations need, in the words of the command line, and no wider than what
   they call. Write each result as a struct with `json` tags. Declare each
   operation with `op.New`, or `op.Watch` for one that streams:

   ```go
   func volume(on op.Service[sound]) op.Operation {
   	return op.New(on, op.Spec[sound, volumeParams, Volume]{
   		Verb: "volume", Effect: op.Write,
   		Summary: "Print or set the volume",
   		Params: func(p *volumeParams) []op.Param {
   			return []op.Param{
   				op.OptionalArg("level", &p.Level, "The level from 0 to 100, or a step such as +5 or -10"),
   				op.Flag("input", &p.Input, "The input (microphone) instead of the output (speakers)").Short('i'),
   			}
   		},
   		Run:  func(ctx context.Context, s sound, p volumeParams) (Volume, error) { ... },
   		View: func(v Volume) op.Document { return op.Answer(op.Percent(v.Volume)) },
   	})
   }
   ```

2. **Reach the service.** In `ops/<noun>/service.go`, implement the interface
   over the service's client, and make the `op.Service` with `dial.Session`
   or `dial.System`. Nothing else in the package knows of the bus. lys-wm is
   reached with `dial.Compositor`, whose client needs no adapter, and
   `ops/internal/action` declares the commands that run one of its actions.
3. **View.** Declare `op.Fields[T]` beside the result type `T`: a label and a
   value for each field. `.Record` shows one `T`, `.Table(empty, active)` a
   list, and `op.Answer` a short answer. Give a value a meaning, never a
   colour: `op.Text(name).In(op.Muted)`. `op.Bytes`, `op.Percent`,
   `op.Duration` and `op.Time` write the units.
4. **Register.** Add the noun to the list in `ops/ops.go`.
5. **Test.** Write a fake of the interface and run command lines on it with
   `clitest.Run(noun(clitest.Service[sound](fake)), "audio", "volume", "+5")`,
   which returns the exit status and both outputs. Test the adapter against
   the service itself on a private bus (`lib/dbustest`). List the lys packages
   the noun links with `opstest.RequireLinks`: every command pays for them.
   `ops/ops_test.go` holds the names and summaries of every noun to the rules.
6. Run `just go-packages` in the root, and `just ctl::reference`, which writes
   the noun's page of the manual and its tools. Run it after every change of a name, a help
   text or a result: the tests fail while a file is not what the nouns declare.
   An operation that is to be no tool of lys-mcp is listed in `mcp/leftout.go`.

What nouns share is in `ops/internal`: `named` finds and completes a thing by
the name a person gives it, `switched` is a command that prints, sets or
toggles a state, `latest` makes a watch of what a client follows, `distinct`
leaves the repetitions out of one, `changed` makes one of the single things of a
list, and `launch` opens files and links with their apps.

A noun can take the command line of a program it stands in for as well: its
`Compat` runs `lysctl NOUN -option`, one dash and as that program reads it, and
a link to `lysctl` with that program's name. `launcher` does so for rofi, and
`programs.lys-ctl.rofi` of the Nix modules installs the link. The packages leave
it out, since a rofi that is installed too has the same file.

What the declaration decides:

- **Effect.** `op.Read` changes nothing, `op.Write` changes what can be
  changed back, `op.Destructive` loses or sends something for good.
- **Confirm** returns the question to ask before the operation runs, empty for
  none. `--yes` answers it, and without it a script is refused.
- **Public** says that neither the arguments nor the result can hold a secret or
  what somebody wrote for few to read: a mail, a notification, a clipboard entry,
  an appointment. The log of `lys-mcp` and the saved chats of the launcher repeat
  the arguments and the result of such an operation, and mask those of any other.
- **Limits.** `lys-mcp` keeps a client off some mail accounts and folders, apps and
  files. A noun that tells of any or does something to them wraps its service with
  `op.Within`, whose narrowed client leaves out what is past the limits and
  refuses it by name; `ops/mail/limits.go` is one. A run of `lysctl` has no limits.
- **Files** returns the files on this computer that a run reads, to hand on what is in
  them, and those it puts somewhere, writes over or takes away; an operation that takes
  a file declares it. `lys-mcp` asks each time about those that hold its own policy.
- **Consent** returns the question for a person that a program makes the call for, told
  from how things are now, empty for none. `lys-mcp` asks it each time; a run of
  `lysctl` does not, since a person typed it. It may change the parameters to exactly
  what it asked about.
- **WaitsForUser** is for an operation that ends when a person has done
  something. Any other is given up after 25 seconds, or its **Timeout**.
- **Parameters** are strings, booleans, numbers, `time.Duration`, `op.File`,
  `op.Switch` (`on`, `off`, `toggle`), `op.Level` (`50`, `+5`, `-10`), or any
  type with `UnmarshalText`; a string type with `Values() []string` is an
  enum. A slice takes many, a pointer stays nil when it is not given, and a
  value that `Params` sets is the default. `.Completing` completes from the
  service and `.OrStdin` takes `-`. A passphrase is an `op.Secret`: the
  command line takes it only as `-`, which asks a person without showing
  what they type, and it prints as nothing.
- **Results** carry numbers in the unit their name says (`seconds`): a
  `time.Duration` field has no JSON form and fails. A nil slice is `[]`.
- **Errors** are returned as the client gives them, wrapped with what was
  attempted. The frontend adds the operation and the service. `op.Errorf`
  gives an error a kind only the operation knows. A client of `lys-mcp` reads them
  too, so they name no flag.

| Exit status | Meaning |
| --- | --- |
| 0 | done |
| 1 | failed |
| 2 | the command line is wrong |
| 3 | the service is not running |
| 4 | refused or cancelled |
| 5 | the service speaks another version of its protocol |

Results go to standard output and everything else to standard error. Text from
a service is stripped of control characters before a terminal sees it.
