# Configuration

There is nothing to set up: no configuration file, and the language follows your
session. This page is for packagers and for reference.

## Home-manager options

| Option | Type | Default | Effect |
| --- | --- | --- | --- |
| `services.lys-polkit.enable` | bool | `false` | Installs the package and links its user unit into `graphical-session.target.wants` |
| `services.lys-polkit.package` | package | the flake's `lys-polkit` | Package whose binary and user unit are used |

## Command line

```text
lys-polkit [--version | --help]
```

| Invocation | Effect |
| --- | --- |
| `lys-polkit` | Serves as the session's agent until SIGTERM or SIGINT, then unregisters |
| `--version` | Prints `lys-polkit <version>` and exits |
| `--help` | Prints usage and exits |

Exit status: 0 on success, 1 on failure, 2 on an invalid command line.

## D-Bus {#d-bus}

What is [still allowed](/polkit/guide/getting-started#end-what-is-still-allowed) is on
the session bus, as `dev.stubbe.lys.Polkit1` at `/dev/stubbe/lys/Polkit`:

```sh
busctl --user get-property dev.stubbe.lys.Polkit1 /dev/stubbe/lys/Polkit \
  dev.stubbe.lys.Polkit1 TemporaryAuthorizations
```

| Member | Does |
| --- | --- |
| `TemporaryAuthorizations`, `a(ssxx)` | Lists the ID, the action ID, and the Unix times it was given and ends |
| `Revoke(id)` | Ends one |
| `RevokeAll()` | Ends all, as `lysctl auth revoke` does |

## Language

The first of `LANGUAGE`, `LC_ALL`, `LC_MESSAGES` and `LANG` in the environment of the
systemd user manager decides. Polkit's own words are in English (US), German, Spanish,
French, Italian, Dutch and European Portuguese, else in English.

## User unit

[`polkit/dist/lys-polkit.service.in`](https://github.com/stubbedev/lys/blob/main/polkit/dist/lys-polkit.service.in):

| Setting | Value |
| --- | --- |
| `PartOf`, `After`, `WantedBy` | `graphical-session.target` |
| `Restart` / `RestartSec` | `on-failure` / `2` |
| `StartLimitBurst` / `StartLimitIntervalSec` | `3` / `60` |

A repeatedly refused registration ends as a failed unit, not a restart loop.

## Build-time values

Set with `go build -ldflags "-X <variable>=<value>"`.

| Variable | Default | Effect |
| --- | --- | --- |
| `main.helperPrograms` | `/usr/lib/polkit-1/polkit-agent-helper-1:/run/wrappers/bin/polkit-agent-helper-1` | Colon-separated candidate paths of the setuid helper; the first that exists runs, only when the socket `/run/polkit/agent-helper.socket` is absent |
| `main.version` | Module version recorded by Go | Printed by `--version` |
