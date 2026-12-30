<p align="center">
  <img src="docs/public/lys.svg" width="160" alt="lys">
</p>

<h1 align="center">lys</h1>

<p align="center">
  A Wayland desktop in pure Go: compositor, shell, display manager, settings,
  and apps for files, mail, calendar, contacts, notes and coding agents.
</p>

<p align="center">
  <a href="https://stubbedev.github.io/lys/">Manual</a>
</p>

<p align="center">
  <a href="https://stubbedev.github.io/lys/tour"><img src="docs/public/shots/wm-tiles.webp" alt="A lys desktop with a file manager and an editor side by side"></a>
</p>

## Components

| Directory | What it is | Binary or import path |
| --- | --- | --- |
| [`shell/`](shell) | Desktop shell: bar, notifications, launcher, wallpaper, dialogs, desktop portal | `lys-shell` |
| [`wm/`](wm) | Tiling Wayland compositor | `lys-wm` |
| [`login/`](login) | Display manager, greeter and lock screen | `lys-login` |
| [`settings/`](settings) | Settings app for lys-shell and lys-wm | `lys-settings` |
| [`viewer/`](viewer) | Viewer for pictures, videos, music and documents, the default app for them | `lys-viewer` |
| [`files/`](files) | File manager, the default app for folders, serving FileManager1 | `lys-files` |
| [`ctl/`](ctl) | Command line of the desktop, for terminals and scripts | `lysctl` |
| [`accounts/`](accounts) | The accounts of Mail, the calendars, the contacts and the todos: their file, passwords, sign-ins and server discovery, serving Accounts1 | `lys-accounts` |
| [`calendar/`](calendar) | The events, todos and reminders: their store, sync, invitations and reminders, serving Calendar1, and the Calendar window | `lys-calendar`, `lys-calendar-client` |
| [`contacts/`](contacts) | The contacts: their store, sync, search and which cards are one person, serving Contacts1, and the Contacts window | `lys-contacts`, `lys-contacts-client` |
| [`notes/`](notes) | The notes, plain Markdown files: their index, versions and merging, serving Notes1, and the Notes window | `lys-notes`, `lys-notes-client` |
| [`agents/`](agents) | Coding agents: the service that owns their sessions, models and tools, the Agents window, and a client for terminals and scripts | `lys-agentd`, `lys-agents`, `lys-agent` |
| [`mail/`](mail) | Mail service (IMAP sync, local store and search, serving Mail1) and mail client | `lys-mail`, `lys-mail-client` |
| [`polkit/`](polkit) | Polkit authentication agent | `lys-polkit` |
| [`power/`](power) | Adaptive battery charging and power profile switching | `lys-power` |
| [`secrets/`](secrets) | Secret Service and Bitwarden vault | `lys-secrets` |
| [`splash/`](splash) | Boot splash, in place of Plymouth | `lys-splash` |
| [`session/`](session) | Test of the apps' services and windows together, on a headless `lys-wm` | |
| [`lib/`](lib) | Rendering, Vulkan, Wayland, media, PipeWire, D-Bus and PAM | `github.com/stubbedev/lys/lib/...` |
| [`ui/`](ui) | Widget toolkit | `github.com/stubbedev/lys/ui/...` |
| [`desktop/`](desktop) | Config, theming, translations and service clients the apps share | `github.com/stubbedev/lys/desktop/...` |

Everything builds with `CGO_ENABLED=0`. Libraries such as libvulkan, libva and
libpam are loaded at run time where used.

## Install

The [manual's install section](https://stubbedev.github.io/lys/install/)
covers NixOS, Debian and Ubuntu, Fedora and other systems. In short:

- **NixOS:** add `inputs.lys.url = "github:stubbedev/lys";` and import
  `lys.nixosModules.lys-<app>` for each app.
- **Debian, Ubuntu, Fedora:** install the `.deb` or `.rpm` files from the
  [latest release](https://github.com/stubbedev/lys/releases/latest).
- **From source:** `go install github.com/stubbedev/lys/<app>/cmd/lys-<app>@latest`.

Every app is released together: one `vX.Y.Z` tag, one release page carrying
every app's tarball, `.deb` and `.rpm`.

## Use as a library

```sh
go get github.com/stubbedev/lys
```

```go
import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)
```

[lys-ui](https://stubbedev.github.io/lys/ui/) and
[lys-lib](https://stubbedev.github.io/lys/lib/) have guides; the API reference
is on [pkg.go.dev](https://pkg.go.dev/github.com/stubbedev/lys).

## Repository layout

One Go module, `github.com/stubbedev/lys`, at the root. Each component
directory holds its packages, its `cmd/` binaries, its packaging and its own
`README.md`. `docs/` is the manual, one VitePress site with a section per
component, published to <https://stubbedev.github.io/lys/>.

## License

MIT. Each component directory has its `LICENSE` and the notices of what it
embeds. The Windows Media decoders in `lib/media/third_party/ffmpeg` are ported
from FFmpeg and stay LGPL-2.1-or-later.
