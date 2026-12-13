---
title: mail
outline: [2, 3]
---

# mail

<div v-pre>

Unread mail count, read from lys-mail.

Counts the unread messages lys-mail holds and follows its signals, so
the count changes as mail arrives or is read. Hidden while the count is
zero when `hide-when-zero` is set.

Add it to your layout with `mail`:

```yaml
bar:
  layout:
    - monitor: "*"
      right: [mail]
```

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `format` | string | `"{{ count }}"` | Format string for the label. |
| `accounts` | array of [`MailAccount`](/shell/config/types#mail-account) | `[]` | The lys-mail accounts counted, each with its folders and icon, in the order the dropdown lists them. Empty counts the INBOX of every account lys-mail serves, under the module icon. |
| `hide-when-zero` | bool | `true` | Hide the module entirely while the count is zero. |
| `notify` | bool | `false` | Fire a desktop notification when the unread count rises — i.e. new mail arrives in a counted folder. One notification per newly-arrived message (capped per burst), showing its sender and subject, with its account's icon. |
| `notify-summary` | string | `"{{ sender }}"` | Notification summary when new mail arrives. |
| `notify-body` | string | `"{{ subject }}"` | Notification body when new mail arrives. |
| `notify-click` | string | `""` | Shell command run when a new-mail notification is clicked, with the message's lys-mail thread id in `{{ thread }}`. Empty: the notification takes no click action. |
| `icon-name` | string | `"ld-mail-symbolic"` | Module icon. |
| `border-show` | bool | `false` | Display border around button. |
| `icon-show` | bool | `true` | Display module icon. |
| `tooltip` | bool | `true` | Show the module's state in a tooltip on hover. |
| `label-show` | bool | `true` | Display label. |
| `label-max-length` | u32 | `0` | Max label characters before truncation with ellipsis. Set to 0 to disable. |

::: details More about `format`

#### Placeholders

- `{{ count }}` - Unread messages in the counted folders

#### Examples

- `"{{ count }}"` - "3"

:::

::: details More about `notify-summary`

#### Placeholders

- `{{ sender }}` - Message sender (name or address)
- `{{ subject }}` - Message subject
- `{{ count }}` - Unread messages in the account's counted folders
- `{{ new }}` - How many arrived since the last count

:::

::: details More about `notify-body`

#### Placeholders

- `{{ sender }}` - Message sender (name or address)
- `{{ subject }}` - Message subject
- `{{ count }}` - Unread messages in the account's counted folders
- `{{ new }}` - How many arrived since the last count

:::

::: details More about `notify-click`

#### Placeholders

- `{{ thread }}` - The message's thread id in lys-mail

:::

## Colors

| Field | Type | Default | Description |
|---|---|---|---|
| `border-color` | [`ColorValue`](/shell/config/types#color-value) | `"blue"` | Border color token. |
| `icon-color` | [`ColorValue`](/shell/config/types#color-value) | `"auto"` | Icon foreground color. Auto selects based on variant for contrast. |
| `icon-bg-color` | [`ColorValue`](/shell/config/types#color-value) | `"bg-surface-elevated"` | Icon container background color token. |
| `label-color` | [`ColorValue`](/shell/config/types#color-value) | `"auto"` | Label text color token. |
| `button-bg-color` | [`ColorValue`](/shell/config/types#color-value) | `"bg-surface-elevated"` | Button background color token. |

## Click actions

| Field | Type | Default | Description |
|---|---|---|---|
| `left-click` | [`ClickAction`](/shell/config/types#click-action) | `"dropdown:mail"` | Action on left click. Defaults to opening the per-account dropdown; set to empty for no action, or a shell command (e.g. your mail client). |
| `right-click` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on right click. |
| `middle-click` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on middle click. |
| `scroll-up` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on scroll up. |
| `scroll-down` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on scroll down. |

## Default configuration

```yaml
modules:
  mail:
    format: '{{ count }}'
    accounts: []
    hide-when-zero: true
    notify: false
    notify-summary: '{{ sender }}'
    notify-body: '{{ subject }}'
    notify-click: ""
    icon-name: ld-mail-symbolic
    border-show: false
    border-color: blue
    icon-show: true
    tooltip: true
    icon-color: auto
    icon-bg-color: bg-surface-elevated
    label-show: true
    label-color: auto
    label-max-length: 0
    button-bg-color: bg-surface-elevated
    left-click: dropdown:mail
    right-click: ""
    middle-click: ""
    scroll-up: ""
    scroll-down: ""
```


</div>
