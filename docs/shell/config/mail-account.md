---
title: mail-account
outline: [2, 3]
---

# mail-account

<div v-pre>

One lys-mail account the mail module counts, by the id lys-mail's
accounts file gives it.

The dropdown shows each account under the name lys-mail has for it, with
the unread messages of its folders; the bar shows their sum.

## Example

```yaml
modules: {mail: {accounts: [{id: work, folders: [INBOX, Lists], provider: gmail}]}}
```

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `id` | string | required | The account's id in lys-mail's accounts file. |
| `folders` | array | `[...]` | Folders whose unread messages are counted. |
| `provider` | [`MailProvider`](/shell/config/types#mail-provider) | `"generic"` | Provider, selecting the default brand icon. |
| `icon` | string or null | `null` | Optional icon override. Empty uses the provider's default icon. |

## Default configuration

Required fields (must be set in your config): `id`.

```yaml
modules:
  mail-account:
    - folders:
        - INBOX
      provider: generic
```


</div>
