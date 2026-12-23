---
title: portal
outline: 2
---

<div v-pre>

# lysctl portal

What apps were granted through the desktop portal, and its dialogs.

## list-permissions

List what each app was granted through the portal. It changes nothing.

```sh
lysctl portal list-permissions [OPTION]...
```

It lists the screens an app may share again, its devices, its shortcuts, and whatever else it asked for.

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].app` | string |
| `[].table` | string (background, devices, gamemode, global-shortcuts, inhibit, input-capture, location, notifications, realtime, remote-desktop, screencast, screenshot, usb, wallpaper) |
| `[].entry` | string |
| `[].granted` | string |

## revoke-permission

Take back what an app was granted. What it does cannot be undone.

```sh
lysctl portal revoke-permission APP TABLE [ENTRY] [OPTION]...
```

The app has to ask again. Without an entry it takes back every one of the table.

| Argument | Meaning |
| --- | --- |
| `APP` | The ID of an app, as list-permissions shows it |
| `TABLE` | The table that the permission is in (background, devices, gamemode, global-shortcuts, inhibit, input-capture, location, notifications, realtime, remote-desktop, screencast, screenshot, usb, wallpaper) |
| `ENTRY` | The entry of the table, as camera |

```sh
# take back the camera
lysctl portal revoke-permission org.mozilla.firefox devices camera
# take back every screen that may be shared again
lysctl portal revoke-permission com.obsproject.Studio screencast
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `revoked` | integer |

## show-dialog

Show a dialog of the portal, as an app that asks for it does. It changes what can be changed back.

```sh
lysctl portal show-dialog DIALOG [OPTION]...
```

Nothing comes of the answer, but that it is printed: no app gets a file, a screen or a permission. It is for trying a theme, or for working on the dialogs.

| Argument | Meaning |
| --- | --- |
| `DIALOG` | The dialog to show (access, account, app-chooser, authenticate, color, install-launcher, open-file, open-files, open-folder, open-folders, print, save-file, screenshot, share-source, share-sources, wallpaper) |

| Option | Meaning |
| --- | --- |
| `--image STRING` | The image in the wallpaper dialog |

```sh
# show the dialog that opens files
lysctl portal show-dialog open-files
# show the one that an app sets the wallpaper with
lysctl portal show-dialog wallpaper --image ~/lake.jpg
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `accepted` | boolean |
| `chosen` | array of strings |

</div>
