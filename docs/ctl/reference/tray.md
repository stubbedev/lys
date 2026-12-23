---
title: tray
outline: 2
---

<div v-pre>

# lysctl tray

The items that apps put in the tray, and their menus.

## list

List the items in the tray. It changes nothing.

```sh
lysctl tray list [OPTION]...
```

An item is active, passive when its app has nothing to tell, or asks for attention.

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].title` | string |
| `[].icon` | string, left out when empty |
| `[].status` | string |
| `[].menu` | boolean |

## activate

Do what a click on an item does. It changes what can be changed back.

```sh
lysctl tray activate ITEM [OPTION]...
```

What that is, its app decides. An item that only has a menu cannot be activated.

| Argument | Meaning |
| --- | --- |
| `ITEM` | The ID or the title of an item, as list shows them |

With `--json` it prints an empty object.

## menu

List what can be chosen in the menu of an item. It changes nothing.

```sh
lysctl tray menu ITEM [OPTION]...
```

An entry of a submenu is listed after the names of the submenus it is in. An app may number its entries anew whenever its menu opens.

| Argument | Meaning |
| --- | --- |
| `ITEM` | The ID or the title of an item, as list shows them |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | integer |
| `[].label` | string |
| `[].submenu` | array of strings |
| `[].enabled` | boolean |

## choose

Choose an entry in the menu of an item. It changes what can be changed back.

```sh
lysctl tray choose ITEM ENTRY [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `ITEM` | The ID or the title of an item, as list shows them |
| `ENTRY` | The ID or the label of an entry, as menu shows them |

```sh
# choose an entry by its label
lysctl tray choose nm-applet 'Enable Wi-Fi'
```

With `--json` it prints an empty object.

## watch

Print each item now and when it comes, changes or goes. It changes nothing.

```sh
lysctl tray watch [OPTION]...
```

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `title` | string |
| `icon` | string, left out when empty |
| `status` | string |
| `menu` | boolean |
| `gone` | boolean |

</div>
