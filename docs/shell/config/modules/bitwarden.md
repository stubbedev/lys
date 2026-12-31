---
title: bitwarden
outline: [2, 3]
---

# bitwarden

<div v-pre>

Bitwarden vault: the bar shows whether it is locked; the dropdown logs
in, unlocks, searches the vault and copies an item's username,
password or one-time code.

The vault stays open in lys-secrets, which locks it after
`--vault-lock-after` and syncs it every `--vault-sync-interval`. The
clipboard history does not keep what you copy from it.

```sh
lysctl launcher -show vault    # search the open vault
lysctl vault lock
lysctl vault sync
```

In the launcher, Enter copies an item's password, or its first field, and
Shift+Enter lists its fields. A protected item asks for the master
password again.

The dropdown's shuffle button makes a password or passphrase from the
`generator-passwords` and `generator-passphrases` presets and copies it.
Passphrases draw from the EFF large wordlist (CC BY 3.0 US, by the
Electronic Frontier Foundation).

The dropdown's paper plane lists your Bitwarden Sends, and creates a text
Send that is deleted after an hour, a day, a week or 31 days.

Add it to your layout with `bitwarden`:

```yaml
bar:
  layout:
    - monitor: "*"
      right: [bitwarden]
```

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `server` | [`BitwardenServer`](/shell/config/types#bitwarden-server) | `"bitwarden.com"` | Server the login form logs in to. A logged-in account keeps the server it logged in to. |
| `email` | string | `""` | Email the login form starts with. |
| `lock-with-session` | bool | `true` | Lock the vault when the session locks. |
| `unlock-with-session` | bool | `false` | Unlock the vault with the password that unlocks the lock screen. Useful only when the master password is the login password. |
| `clipboard-clear-seconds` | u32 | `30` | Clear a copied secret from the clipboard after this many seconds, unless something else was copied since. 0 leaves it there. |
| `network-folder` | string | `""` | Vault folder whose logins answer for Wi-Fi, 802.1X and VPN passwords while the vault is open. A login is named exactly like its connection, and does not ask for the master password again. Empty turns this off. |
| `portal-folder` | string | `""` | Vault folder for the keys that sandboxed apps' saved passwords are encrypted with, so they survive a reinstall and are the same on every computer. Each app asks you first. Empty keeps the keys in the keyring only. |
| `format` | string | `"{{ count }}"` | Format string for the label. |
| `icon-locked` | string | `"ld-lock-symbolic"` | Icon while the vault is locked or logged out. |
| `icon-unlocked` | string | `"ld-lock-open-symbolic"` | Icon while the vault is open. |
| `border-show` | bool | `false` | Display border around button. |
| `icon-show` | bool | `true` | Display module icon. |
| `tooltip` | bool | `true` | Show the module's state in a tooltip on hover. |
| `label-show` | bool | `false` | Display label. |
| `label-max-length` | u32 | `0` | Max label characters before truncation with ellipsis. Set to 0 to disable. |

::: details More about `format`

#### Placeholders

- `{{ count }}` - Number of items in the open vault (empty while locked)

#### Examples

- `"{{ count }}"` - "142"

:::

## Colors

| Field | Type | Default | Description |
|---|---|---|---|
| `border-color` | [`ColorValue`](/shell/config/types#color-value) | `"blue"` | Border color token. |
| `icon-color` | [`ColorValue`](/shell/config/types#color-value) | `"auto"` | Icon foreground color. Auto selects based on variant for contrast. |
| `icon-bg-color` | [`ColorValue`](/shell/config/types#color-value) | `"blue"` | Icon container background color token. |
| `label-color` | [`ColorValue`](/shell/config/types#color-value) | `"fg-default"` | Label text color token. |
| `button-bg-color` | [`ColorValue`](/shell/config/types#color-value) | `"bg-surface-elevated"` | Button background color token. |

## Click actions

| Field | Type | Default | Description |
|---|---|---|---|
| `left-click` | [`ClickAction`](/shell/config/types#click-action) | `"dropdown:bitwarden"` | Action on left click. Defaults to opening the vault dropdown. |
| `right-click` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on right click. |
| `middle-click` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on middle click. |
| `scroll-up` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on scroll up. |
| `scroll-down` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on scroll down. |

## Generator

| Field | Type | Default | Description |
|---|---|---|---|
| `generator-passwords` | array of [`BitwardenPasswordPreset`](/shell/config/types#bitwarden-password-preset) | `[...]` | Password presets the dropdown's generator offers. Generating copies a new password as a secret, cleared after `clipboard-clear-seconds`. |
| `generator-passphrases` | array of [`BitwardenPassphrasePreset`](/shell/config/types#bitwarden-passphrase-preset) | `[...]` | Passphrase presets the dropdown's generator offers, of words from the EFF large wordlist. Generating copies a new passphrase as a secret, cleared after `clipboard-clear-seconds`. |

## Default configuration

```yaml
modules:
  bitwarden:
    server: bitwarden.com
    email: ""
    lock-with-session: true
    unlock-with-session: false
    clipboard-clear-seconds: 30
    network-folder: ""
    portal-folder: ""
    generator-passwords:
      - name: Password
        length: 20
        charsets:
          - lowercase
          - uppercase
          - digits
          - symbols
        avoid-ambiguous: false
    generator-passphrases:
      - name: Passphrase
        words: 6
        separator: '-'
        capitalize: true
        number: true
    format: '{{ count }}'
    icon-locked: ld-lock-symbolic
    icon-unlocked: ld-lock-open-symbolic
    border-show: false
    border-color: blue
    icon-show: true
    tooltip: true
    icon-color: auto
    icon-bg-color: blue
    label-show: false
    label-color: fg-default
    label-max-length: 0
    button-bg-color: bg-surface-elevated
    left-click: dropdown:bitwarden
    right-click: ""
    middle-click: ""
    scroll-up: ""
    scroll-down: ""
```


</div>
