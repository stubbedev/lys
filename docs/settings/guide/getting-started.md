# Getting started

Settings changes the look, the bar, the windows, the keys and the system behind
them. Most changes show at once, without a save button.

<Shot name="settings-theme" alt="Settings on its Theme page" />

Open **Settings** from the launcher or the bar's dashboard, or run:

```sh
lys-settings
```

## Find a setting

Press **Ctrl+F** and type what you are after: a name, a word of its description or a
synonym. The launcher finds settings too.

Where the common ones are:

| To | Open the page |
| --- | --- |
| Switch between light and dark, pick colors | [Theme](/shell/guide/themes) |
| Change the background | Wallpaper |
| Lay out the bar | Bar |
| Arrange displays, change their scale | [Displays](/settings/guide/window-manager#arrange-your-displays) |
| Add or change a shortcut | [Keyboard Shortcuts](/settings/guide/window-manager#add-or-change-a-shortcut) |
| Change the keyboard layout | Keyboard |
| Dim, lock or sleep sooner | Idle & Power |
| Quiet an app's notifications | Notifications |
| Add a mail account | [Mail](/mail/accounts) |
| Pick the browser, the terminal, the mail app | Default Apps |
| Change your password or picture | Users |

[All pages](/settings/guide/pages) lists every one and what it changes.

## Change the look

On **Theme**, pick Auto, Light or Dark, then a palette. The picture at the top shows
the result.

## Move things around the bar

<Shot name="settings-bar" alt="The Bar page with the bar's layout" />

**Bar** lays out the bar, for all displays or for one. Each item has a page of its own
under **Bar Items**, with an **Add to Bar** button while it is not in the bar.

## Dim, lock and sleep later or sooner

<Shot name="settings-idle" alt="The Idle & Power page" />

**Idle & Power** sets how long the machine waits before it dims, locks, turns the
screens off and sleeps, on mains power and on battery.

## Undo a change

- **One setting:** press the reset button on its row. It shows while the value differs
  from the default.
- **Everything:** press **Reset all** at the foot of the sidebar. It asks first, then
  removes every change made in Settings, so your own `config.yaml` applies again.

A badge on a row says where its value comes from:

| Badge | Meaning |
| --- | --- |
| none | The default |
| **config** | Your `config.yaml` sets it |
| **custom** | You set it here, and `config.yaml` does not |
| **override** | You set it here, in place of what `config.yaml` says |

The reset button goes to the default even where `config.yaml` sets another value. To
get back to what `config.yaml` says, drop the change:

```sh
lysctl config reset bar.location
```

## Open a page from a terminal or a shortcut

```sh
lys-settings --page theme
lys-settings --setting bar.location
lys-settings --setting wm:input.touchpad.natural_scroll
```

The page and the setting open in the window that is already there, if there is one. The
IDs are in [All pages](/settings/guide/pages).

| Option | Effect |
| --- | --- |
| `--page <id>` | Open on a page |
| `--setting <path>` | Open on the page holding a setting, with its control focused |
| `--list-pages` | Print every page and its settings as JSON and exit |
| `-V`, `--version` | Print the version |
| `-h`, `--help` | Print help |

::: details What a setting's path looks like
A path of the shell's config (`bar.location`), or `wm:` and a path of the window
manager's (`wm:input.touchpad.natural_scroll`). `wm:` may be left out where the shell has
no such path.

A control a page reads from the system rather than a config, such as the time zone, has a
path under its page's ID: `date-time.time-zone`, `region.lc-paper`, `sound.balance`. The
Users page has `users.name`, `users.picture`, `users.password`, `users.fingerprint` and
`users.add`.

An unknown setting, or a `--page` that does not hold the `--setting`, exits with status 2.
:::

## Where changes are kept

| Pages | Written to |
| --- | --- |
| The shell's | `~/.config/lys-shell/runtime.yaml` |
| The window manager's | `~/.config/lys-wm/runtime.yaml` |

Both are overrides over the `config.yaml` beside them, which Settings only reads. That
is why it works with a config home-manager writes; see
[Home Manager and Nix](/settings/guide/window-manager#home-manager-and-nix). The shell's
pages work without the shell running.
