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

`lysctl auth revoke` revokes every [retained admin authorization](/polkit/guide/how-it-works#retained-admin-authorizations)
of the session.

## Language

polkitd translates action messages into the locale Polkit registers with:
the first language of `LANGUAGE`, `LC_ALL`, `LC_MESSAGES`, `LANG`, else `C`.
Polkit's own strings follow the same variables (see
[details](/polkit/guide/how-it-works#details)). The unit inherits these from the systemd
user manager.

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
| `main.helperPrograms` | `/usr/lib/polkit-1/polkit-agent-helper-1:/run/wrappers/bin/polkit-agent-helper-1` | Colon-separated candidate paths of the setuid helper; the first that exists runs, only when the [helper socket](/polkit/guide/how-it-works#supported-polkit) is absent |
| `main.version` | Module version recorded by Go | Printed by `--version` |
