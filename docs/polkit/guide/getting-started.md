# Getting started

Polkit shows the password dialog when a program needs an administrator, for
`pkexec` or a change to a system service. There is nothing to open: it runs in the
background and appears when asked.

## Set it up

1. [Install](/polkit/guide/install) it. With
   [the whole desktop](/install/nixos#the-whole-desktop) on NixOS it is there
   already.
2. Turn off any other polkit agent. Only one can serve a session.

## Check that it works

```sh
pkexec --disable-internal-agent true
```

The dialog opens. With the right password the command exits 0; if you cancel, it
exits 126. `No authentication agent found` means the service is not running for
this session:

```sh
systemctl --user status lys-polkit
```

## Answer the dialog

<Shot name="dialog-authenticate" alt="The dialog: what is asked for, the program and its command line, who answers, and the password field" />

It shows what is asked for, and the details name the program, its command line and
who started it. Type your password, or touch the fingerprint reader when PAM is set
up for one. A wrong password asks again.

If more than one administrator may answer, pick who. Your password goes to polkit's own
helper and is not stored.

## End what is still allowed

After some actions, the same one is allowed again without a password for a while,
five minutes by default. To see and end that:

```sh
lysctl auth list
lysctl auth revoke        # all of them
```

## Troubleshooting

```sh
journalctl --user -u lys-polkit
```

| Message starts with | What to do |
| --- | --- |
| `polkit: register the agent at /dev/stubbe/lys/PolicyKit1/AuthenticationAgent for unix-session` | polkitd refused, usually because another agent serves the session. Turn that one off; polkitd's reason follows. |
| `uid N has no display session in logind` | Start it from your desktop session, not from a console or over SSH. |
| `polkit: connect to the system bus` / `connect to the session bus` | That bus is unreachable. |

If every request fails at once, Shell is not running: the dialog is Shell's.

::: details What it needs
| Service | Bus name |
| --- | --- |
| polkitd, tested with polkit 127 | `org.freedesktop.PolicyKit1` (system) |
| systemd-logind | `org.freedesktop.login1` (system) |
| [Shell](/shell/)'s dialogs, `Authenticate` contract | `dev.stubbe.lys.Shell1` (session) |

Without the dialogs every request fails with polkit's `Failed`.
:::
