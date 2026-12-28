# Getting started

Login shows the screen you log in on, starts your session, and locks it when you
step away.

<Shot name="login-greeter" alt="The login screen: the clock, a user's picture, the username and password fields and the power buttons" />

## Install it

1. Install the package or turn on the module:
   [NixOS](/login/install/nixos),
   [Debian, Ubuntu and Fedora](/login/install/packages) or
   [other systems](/login/install/other). [Install](/install/) sets up the whole
   desktop at once.
2. Make it the display manager. The NixOS module does this; elsewhere:

   ```sh
   sudo systemctl disable gdm   # or your current display manager
   sudo systemctl enable lys-login
   ```

3. Reboot.

::: details What it needs
- **libpam**, loaded at runtime.
- **`lys-wm`** for the display manager, which shows the login screen in it.
- **A session file**: a `*.desktop` file in `wayland-sessions` or `xsessions`.
  Without one the display manager and the login screen refuse to start and name
  the directories searched. X11 sessions start through `startx`, which must be on
  the session's `PATH`.
- **A compositor with `ext-session-lock-v1`** for the lock screen.
- Optional: **Secrets** or **gnome-keyring** to open with the login;
  **libvulkan** for GPU drawing (the CPU is used otherwise).
:::

## Log in

1. Pick your picture, or type your username. The last user is filled in already.
2. Pick a session if there is more than one. The last one you used is selected,
   and X11 sessions are marked `(X11)`.
3. Type your password and press <kbd>Enter</kbd>, or touch the
   [fingerprint reader](/login/guide/sign-in#log-in-with-a-fingerprint).

One-time codes and expired passwords are asked for on the same screen. A wrong
password says so and lets you try again.

| On the screen | What it does |
| --- | --- |
| Keyboard layout, top right | Switches layout, when the system has [more than one](/login/guide/configuration#keyboard-layout) |
| **Accessibility** | Screen reader, large text, high contrast, sticky and slow keys: [the options](/login/guide/configuration#accessibility) |
| **Sleep**, **Restart**, **Shut down** | `systemctl suspend`, `reboot` and `poweroff` |

::: details Who is in the user list
Accounts with a login shell and a UID in `UID_MIN`–`UID_MAX` of
`/etc/login.defs` (1000–60000 where it sets none). The list is hidden above 8
users; typing a name always works.

An account whose `/var/lib/AccountsService/users/<user>` says
`SystemAccount=true` is left out. The daemon reads that file as root, and
AccountsService itself is never asked.

Pictures come from `/var/lib/lys/avatars/<user>`, then
`/var/lib/AccountsService/icons/<user>`, then `~/.face`.
:::

## Log in as another user

**Switch User** on the lock screen, or:

```sh
lysctl login switch-user
```

Your session stays locked on its own virtual terminal, and the login screen
opens for the other user. Choosing a user who is already logged in goes to that
session's lock screen.

## Next

- [Change the login screen](/login/guide/configuration): background, clock,
  layout, cursor.
- [The lock screen](/login/guide/lock-screen): when it locks and what it shows.
- [Fingerprint, autologin and keyring](/login/guide/sign-in).

## Troubleshooting

The display manager, its login screens and its sessions log to one unit:

```sh
journalctl -b -u lys-login
```

- **A black screen or text instead of the login screen**: the login screen
  failed and is started again after 2 seconds, then less often. After five
  quick failures the screen shows why.
- **It never shows on a virtual machine**: the card may have no Vulkan driver. See
  [Rendering without a GPU](/login/install/other#rendering-without-a-gpu).
- **The password is refused**: test the PAM service without logging out, see
  [PAM services](/login/guide/pam#test-a-service).

The screen is in English (US), German, Spanish, French, Italian, Dutch and
European Portuguese, as the rest of the desktop.
