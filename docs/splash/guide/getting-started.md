# Getting started

Splash covers the boot messages with a logo and a progress bar, asks for disk
passwords, and shows again when the computer shuts down or restarts. It replaces
Plymouth; the two do not run side by side.

![The boot splash: the lys logo and a progress bar half way](../../../splash/internal/theme/testdata/golden/boot-progress-50.png)

## Start using it

1. [Install](/splash/guide/install) it.
2. Reboot.
3. Change the colours, logo or throbber in
   [`theme.yaml`](/splash/guide/configuration).

The first boot shows a throbber. From the second on, a progress bar runs against
how long the last boot took.

::: warning Do not start it on a running desktop
It takes the display from your session. Try it in a virtual machine.
:::

## See the boot messages

Press <kbd>Esc</kbd>, and again to go back.

## Unlock a disk

Type the passphrase and press <kbd>Enter</kbd>. The passphrase is tried on the
next disk too, so disks that share one ask once.

![A passphrase prompt: a lock, Unlock disk, root, a field with seven dots](../../../splash/internal/theme/testdata/golden/password.png)

A wrong passphrase turns the field red, and you can type it again:

![A refused passphrase: a red field and Incorrect passphrase](../../../splash/internal/theme/testdata/golden/password-error.png)

| Key | Action |
| --- | --- |
| <kbd>Esc</kbd> | Shows or hides the boot messages |
| <kbd>Enter</kbd> | Answers the prompt |
| <kbd>Backspace</kbd> | Deletes the last character |
| <kbd>Ctrl</kbd>+<kbd>C</kbd>, <kbd>Ctrl</kbd>+<kbd>D</kbd> | Abandons the prompt |

The keys follow the console's keyboard layout. With
[Login](/login/guide/sign-in#one-passphrase-for-disk-login-and-keyring), the same
passphrase can log you in as well.

## Boot once without it

Add `plymouth.enable=0` to the kernel command line in the boot menu.

## What else it shows

- **The logo**: the one your computer's firmware left on screen, otherwise lys's.
- **A message and a status**, one line each. A line too long for the screen ends
  in "…".
- **System updates**: the bar with its percentage, and "Do not turn off".
- **Questions**: in the password's place, with the answer shown as you type.

![An update at 42 percent: the bar, 42%, Installing updates, Do not turn off](../../../splash/internal/theme/testdata/golden/update.png)

::: details The bar and the prompt in detail
- The bar is this boot's elapsed time against the previous boot's duration, moving
  a pixel at a time. It stays short of full until the splash quits and never moves
  back. Without a recorded previous boot the throbber stays.
- An update (`--updates`, `--system-upgrade`, `--firmware-upgrade`) shows the
  throbber until the first percentage arrives, then the bar easing to each new
  value.
- The prompt takes the throbber's place under the logo: a breathing lock, "Unlock
  disk" with the disk's name under it (cryptsetup's own text when it is not one
  the splash knows), a field with a dot per character and a blinking caret, and
  the hints. When a disk asks again, the field turns red, shakes briefly and
  "Incorrect passphrase" shows under it.
:::
