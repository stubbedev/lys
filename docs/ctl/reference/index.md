---
title: Reference
outline: 2
---

<div v-pre>

# Reference

Every command of `lysctl`, from the declarations its help is made of.

```sh
lysctl NOUN VERB [ARGUMENT]... [OPTION]...
```

## Shell

| Name | Meaning |
| --- | --- |
| [`bar`](/ctl/reference/bar) | The bars of the outputs: showing, hiding and using them |
| [`focus`](/ctl/reference/focus) | Focus sessions: do-not-disturb with a profile's apps hidden, for a while |
| [`icon`](/ctl/reference/icon) | The icons of the bar and the menus |
| [`idle`](/ctl/reference/idle) | Keeping the desktop awake while nobody uses it |
| [`launcher`](/ctl/reference/launcher) | The launcher: search, run and pick from a menu |
| [`shell`](/ctl/reference/shell) | The shell itself: whether it runs, starting and stopping it |
| [`tray`](/ctl/reference/tray) | The items that apps put in the tray, and their menus |
| [`wallpaper`](/ctl/reference/wallpaper) | The wallpapers, and what changes them |
| [`widget`](/ctl/reference/widget) | The custom widgets of the bar, and toasts |

## Compositor

| Name | Meaning |
| --- | --- |
| [`compositor`](/ctl/reference/compositor) | The compositor lys-wm: its config, its binds and its actions |
| [`input`](/ctl/reference/input) | The input devices, the keyboard layout and the lock keys |
| [`output`](/ctl/reference/output) | The outputs: their focus, their power, their light and what they show |
| [`window`](/ctl/reference/window) | The windows: their focus, their place and how each shows |
| [`workspace`](/ctl/reference/workspace) | The workspaces and scratchpads, and how their windows are laid out |

## Media and capture

| Name | Meaning |
| --- | --- |
| [`audio`](/ctl/reference/audio) | The volume, the mute, the sound devices and the apps that play |
| [`capture`](/ctl/reference/capture) | Screenshots, recordings, and the text and colors on the screen |
| [`clipboard`](/ctl/reference/clipboard) | The clipboard, and what it remembers |
| [`media`](/ctl/reference/media) | The media players, and what they play |
| [`notification`](/ctl/reference/notification) | The notifications, and do-not-disturb |

## System

| Name | Meaning |
| --- | --- |
| [`auth`](/ctl/reference/auth) | The admin authorizations that are in force without asking again |
| [`bluetooth`](/ctl/reference/bluetooth) | The Bluetooth adapter and the devices around it |
| [`config`](/ctl/reference/config) | The settings of the desktop |
| [`login`](/ctl/reference/login) | The login screen, and switching to another user |
| [`network`](/ctl/reference/network) | How the computer is connected, and the saved connections |
| [`portal`](/ctl/reference/portal) | What apps were granted through the desktop portal, and its dialogs |
| [`power`](/ctl/reference/power) | The power profile, the battery, energy use, sleep and device power |
| [`secret`](/ctl/reference/secret) | The passwords and keys in the keyring |
| [`session`](/ctl/reference/session) | Locking the session, logging out, and suspending or turning off the machine |
| [`system`](/ctl/reference/system) | The processor, the memory, the disks and the uptime |
| [`vault`](/ctl/reference/vault) | The Bitwarden vault |
| [`vpn`](/ctl/reference/vpn) | The saved VPNs, and bringing them up and down |
| [`wifi`](/ctl/reference/wifi) | The wireless networks around the computer and the saved ones |

## Apps

| Name | Meaning |
| --- | --- |
| [`account`](/ctl/reference/account) | The accounts of the mail, the calendars and the contacts |
| [`agent`](/ctl/reference/agent) | The sessions of the coding agents and their models |
| [`app`](/ctl/reference/app) | The installed apps, and which of them opens what |
| [`calendar`](/ctl/reference/calendar) | The events of the calendars, and their calls |
| [`contact`](/ctl/reference/contact) | The contacts and their address books |
| [`file`](/ctl/reference/file) | The trash, drives, network locations, and finding files |
| [`mail`](/ctl/reference/mail) | The mail of the accounts: reading, filing and sending it |
| [`note`](/ctl/reference/note) | The notes and their folders |
| [`todo`](/ctl/reference/todo) | The todos and their lists |

## More

| Name | Meaning |
| --- | --- |
| `completion` | Print the completions of a shell |

## Options

| Name | Meaning |
| --- | --- |
| `-h, --help` | Show how to use the command |
| `    --json` | Print the result as JSON, a watch as one line for each value |
| `    --version` | Print the version |

## Exit status

| Name | Meaning |
| --- | --- |
| `0` | done |
| `1` | failed |
| `2` | the command line is wrong |
| `3` | the service is not running |
| `4` | refused or cancelled |
| `5` | the service speaks another version of its protocol |

</div>
