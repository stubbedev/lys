---
layout: home

hero:
  name: lys
  text: A Wayland desktop in pure Go
  tagline: Windows, bar and launcher, with files, mail, calendar, contacts, notes and coding agents that work together. Take all of it, or only the parts you want.
  image:
    src: /shots/wm-tiles.webp
    alt: A lys desktop with a file manager and an editor side by side
  actions:
    - theme: brand
      text: Install
      link: /install/
    - theme: alt
      text: Take the tour
      link: /tour
    - theme: alt
      text: GitHub
      link: https://github.com/stubbedev/lys

features:
  - title: Shell
    details: The bar, the launcher, notifications, dropdowns, wallpaper and dialogs. Works on other compositors too.
    link: /shell/
    icon:
      src: /lys-shell.svg
  - title: Window manager
    details: Tiles windows as they open, with tabs, workspaces, an overview, animations and X11 programs.
    link: /wm/
    icon:
      src: /lys-wm.svg
  - title: CLI
    details: lysctl does from a terminal, a script or a key what the desktop does with a click.
    link: /ctl/
    icon:
      src: /lys-ctl.svg
  - title: Login
    details: The login screen and the lock screen, with your wallpaper, your clock and your fingerprint.
    link: /login/
    icon:
      src: /lys-login.svg
  - title: Settings
    details: Every setting of the desktop in one window, from displays to keyboard shortcuts.
    link: /settings/
    icon:
      src: /lys-settings.svg
  - title: Viewer
    details: Opens pictures, videos, music and documents, and steps through a folder.
    link: /viewer/
    icon:
      src: /lys-viewer.svg
  - title: Files
    details: Browses folders in tabs, with previews, undo, archives, network locations and phones.
    link: /files/
    icon:
      src: /lys-files.svg
  - title: Mail
    details: All your mail accounts in one inbox, with new mail in the bar and in the launcher.
    link: /mail/
    icon:
      src: /lys-mail.svg
  - title: Calendar
    details: Your events, todos and reminders in one window, on this computer and from your accounts.
    link: /calendar/
    icon:
      src: /lys-calendar.svg
  - title: Contacts
    details: The people you write to and call, named and completed in Mail, Calendar and the launcher.
    link: /contacts/
    icon:
      src: /lys-contacts.svg
  - title: Notes
    details: Your notes as plain Markdown files, with links, versions and a place in the launcher.
    link: /notes/
    icon:
      src: /lys-notes.svg
  - title: Agents
    details: Coding agents that read and change a project with a language model, and ask first for what you have not allowed.
    link: /agents/
    icon:
      src: /lys-agents.svg
  - title: Polkit
    details: Asks for your password or fingerprint when an app needs admin rights.
    link: /polkit/
    icon:
      src: /lys-polkit.svg
  - title: Power
    details: Keeps the battery healthy, switches the power profile and dims the screen to the light in the room.
    link: /power/
    icon:
      src: /lys-power.svg
  - title: Secrets
    details: Keeps your apps' passwords encrypted, unlocks them at login and brings in your Bitwarden vault.
    link: /secrets/
    icon:
      src: /lys-secrets.svg
  - title: Splash
    details: The picture while the computer starts, and where you type the disk password.
    link: /splash/
    icon:
      src: /lys-splash.svg
---

## Start here

1. Take the [tour](/tour) to see what is in it.
2. [Install](/install/) the whole desktop, or only the apps you want beside
   another one.
3. Pick the `lys-wm` session at the login screen. `SUPER + Return` opens a terminal,
   `SUPER + Space` the launcher; [these are the other keys](/wm/guide/getting-started#default-binds).
4. Make it yours in [Settings](/settings/guide/getting-started).

## Try a few things

```sh
lysctl audio volume +5
lysctl wallpaper set ~/Pictures/ridge.jpg
lysctl notification create "Tea is ready" --timeout 1m
lysctl config set bar.location bottom
```

Each of them has a button, a key or a page in Settings too. The [CLI](/ctl/) lists more.

## The libraries

The apps are built on three Go libraries. They are part of the
`github.com/stubbedev/lys` module, for anyone writing Wayland programs in Go.

| Library | What it is | Import path |
| --- | --- | --- |
| [Lib](/lib/) | Rendering, Vulkan, Wayland, media, PipeWire, D-Bus and PAM | `github.com/stubbedev/lys/lib/...` |
| [UI](/ui/) | Widget toolkit: components, widgets, CSS, accessibility | `github.com/stubbedev/lys/ui/...` |
| [Desktop](/desktop/) | The config, theming, translations and service clients the apps share | `github.com/stubbedev/lys/desktop/...` |

```sh
go get github.com/stubbedev/lys
```
