---
title: file
outline: 2
---

<div v-pre>

# lysctl file

The trash, drives, network locations, and finding files.

## search

Find files by the words in their names. It changes nothing.

```sh
lysctl file search WORD... [OPTION]...
```

The best match comes first, files used of late before the rest. Caches, build outputs and other drives are left out.

| Argument | Meaning |
| --- | --- |
| `WORD` | A part of the name, in whatever case |

| Option | Meaning |
| --- | --- |
| `--hidden` | Look at hidden files too |
| `--in STRING` | The folder to look in, the home folder unless given |
| `--limit INTEGER` | The most files to list (50 when left out) |

```sh
# find the names with both words
lysctl file search tax 2025 --in ~/Documents
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].path` | string |
| `[].folder` | boolean |
| `[].recent` | boolean |

## open

Open files or links with the app for them. It changes what can be changed back.

```sh
lysctl file open TARGET... [OPTION]...
```

app default tells which app that is, and app openers which others there are.

| Argument | Meaning |
| --- | --- |
| `TARGET` | A file or a link |

| Option | Meaning |
| --- | --- |
| `--app STRING` | The id or the name of the app to use |

```sh
# open a picture with another app
lysctl file open photo.png --app gimp
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].target` | string |
| `[].app` | string |

## reveal

Show files selected in the file manager. It changes what can be changed back.

```sh
lysctl file reveal PATH... [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `PATH` | A file or a folder |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `paths` | array of strings |

## list

List a folder, on a server or a phone too. It changes nothing.

```sh
lysctl file list LOCATION [OPTION]...
```

ls does the same for a folder on this computer. A location is a path, or as in sftp://ann@host/srv, smb://host/share, davs://host/files, ftp://host/ or mtp://1-3/ for what is elsewhere.

| Argument | Meaning |
| --- | --- |
| `LOCATION` | The folder to list |

| Option | Meaning |
| --- | --- |
| `--password -` | The password for the server, instead of the one the file manager kept (- asks for it, or reads standard input) |

```sh
# list a folder on a server
lysctl file list sftp://ann@host/srv
# log in with the password in a file
lysctl file list smb://host/share --password - < key
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].location` | string |
| `[].folder` | boolean |
| `[].link` | boolean |
| `[].size` | integer |
| `[].modified` | string, left out when empty |

## read

Print a file, on a server or a phone too. It changes nothing.

```sh
lysctl file read LOCATION [OPTION]...
```

cat does the same for a file on this computer. It is printed byte for byte. In JSON it is text, or base64 data when it is no UTF-8 text. Of a file longer than 32 MiB a part is read, which an offset and a length name; copy takes all of it. A location is a path, or as in sftp://ann@host/srv, smb://host/share, davs://host/files, ftp://host/ or mtp://1-3/ for what is elsewhere.

| Argument | Meaning |
| --- | --- |
| `LOCATION` | The file to read |

| Option | Meaning |
| --- | --- |
| `--length INTEGER` | The most bytes to read, all that is left unless given |
| `--offset INTEGER` | How many bytes to skip |
| `--password -` | The password for the server, instead of the one the file manager kept (- asks for it, or reads standard input) |

```sh
# print a file on a server
lysctl file read sftp://ann@host/etc/motd
# print a part of a file
lysctl file read system.log --offset 1000 --length 500
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `location` | string |
| `size` | integer |
| `next` | integer, left out when empty |
| `text` | string, left out when empty |
| `data` | string, left out when empty |

## write

Write a text to a file. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl file write PATH [OPTION]...
```

It takes the place of all that the file held, at once: whoever reads the file gets the old text or the new one. The folders it needs are made.

| Argument | Meaning |
| --- | --- |
| `PATH` | The file to write |

| Option | Meaning |
| --- | --- |
| `-t, --text STRING` | What to write (- reads standard input) |
| `-y, --yes` | Do it without asking |

```sh
# write what another file holds
lysctl file write notes.txt --text - < draft.txt
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `path` | string |
| `bytes` | integer |

## copy

Copy files to or from a server, a phone or a drive. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl file copy FILE... [OPTION]...
```

cp does the same between two folders of this computer. Nothing that is there is written over unless what exists is to be replaced. A location is a path, or as in sftp://ann@host/srv, smb://host/share, davs://host/files, ftp://host/ or mtp://1-3/ for what is elsewhere.

| Argument | Meaning |
| --- | --- |
| `FILE` | A file or a folder |

| Option | Meaning |
| --- | --- |
| `--existing STRING` | What to do when a name is taken (keep-both, skip, replace) (keep-both when left out) |
| `--password -` | The password for the server, instead of the one the file manager kept (- asks for it, or reads standard input) |
| `--to STRING` | The folder to put them in |
| `-y, --yes` | Do it without asking |

```sh
# send a file to a server
lysctl file copy report.pdf --to sftp://ann@host/srv
# fetch the pictures of a phone
lysctl file copy 'mtp://1-3/Internal storage/DCIM' --to ~/Pictures
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `to` | string |
| `files` | array of strings |
| `skipped` | array of strings |

## move

Move files to or from a server, a phone or a drive. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl file move FILE... [OPTION]...
```

mv does the same between two folders of this computer. What cannot be renamed is copied whole before the original is removed. Nothing that is there is written over unless what exists is to be replaced. A location is a path, or as in sftp://ann@host/srv, smb://host/share, davs://host/files, ftp://host/ or mtp://1-3/ for what is elsewhere.

| Argument | Meaning |
| --- | --- |
| `FILE` | A file or a folder |

| Option | Meaning |
| --- | --- |
| `--existing STRING` | What to do when a name is taken (keep-both, skip, replace) (keep-both when left out) |
| `--password -` | The password for the server, instead of the one the file manager kept (- asks for it, or reads standard input) |
| `--to STRING` | The folder to put them in |
| `-y, --yes` | Do it without asking |

```sh
# send a file to a server
lysctl file move report.pdf --to sftp://ann@host/srv
# fetch the pictures of a phone
lysctl file move 'mtp://1-3/Internal storage/DCIM' --to ~/Pictures
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `to` | string |
| `files` | array of strings |
| `skipped` | array of strings |

## trash

Put files in the trash. It changes what can be changed back.

```sh
lysctl file trash PATH... [OPTION]...
```

Each goes to the trash of the drive it is on, and restore brings it back.

| Argument | Meaning |
| --- | --- |
| `PATH` | A file or a folder |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `paths` | array of strings |

## list-trash

List what is in the trash of every drive. It changes nothing.

```sh
lysctl file list-trash [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].path` | string |
| `[].trashed` | string, left out when empty |
| `[].trash` | string |

## restore

Put files from the trash back where they were. It changes what can be changed back.

```sh
lysctl file restore FILE... [OPTION]...
```

Nothing that is there by now is written over.

| Argument | Meaning |
| --- | --- |
| `FILE` | Its name in the trash, as list-trash shows it, or the path it had |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `paths` | array of strings |

## empty-trash

Delete everything in the trash for good. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl file empty-trash [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-y, --yes` | Do it without asking |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `files` | integer |

## list-drives

List the drives and phones and mark the mounted ones. It changes nothing.

```sh
lysctl file list-drives [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].device` | string |
| `[].kind` | string |
| `[].state` | string |
| `[].mounted_at` | array of strings |
| `[].size` | integer, left out when empty |
| `[].removable` | boolean |

## mount

Mount a drive, unlocking it if it is encrypted. It changes what can be changed back.

```sh
lysctl file mount DRIVE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `DRIVE` | The name of a drive, its device, or where it is mounted |

| Option | Meaning |
| --- | --- |
| `-p, --passphrase -` | What unlocks an encrypted drive (- asks for it, or reads standard input) |

```sh
# mount a drive by its name
lysctl file mount STICK
# ask for the passphrase and mount an encrypted one
lysctl file mount /dev/sdb1 --passphrase -
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `device` | string |
| `kind` | string |
| `state` | string |
| `mounted_at` | array of strings |
| `size` | integer, left out when empty |
| `removable` | boolean |

## unmount

Unmount a drive, which stays plugged in. It changes what can be changed back.

```sh
lysctl file unmount DRIVE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `DRIVE` | The name of a drive, its device, or where it is mounted |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `device` | string |
| `kind` | string |
| `state` | string |
| `mounted_at` | array of strings |
| `size` | integer, left out when empty |
| `removable` | boolean |

## eject

Unmount a drive and turn it off, to unplug it. It changes what can be changed back.

```sh
lysctl file eject DRIVE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `DRIVE` | The name of a drive, its device, or where it is mounted |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `device` | string |
| `kind` | string |
| `state` | string |
| `mounted_at` | array of strings |
| `size` | integer, left out when empty |
| `removable` | boolean |

## watch

Print each drive now and when it is plugged, mounted or gone. It changes nothing.

```sh
lysctl file watch [OPTION]...
```

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `device` | string |
| `kind` | string |
| `state` | string |
| `mounted_at` | array of strings |
| `size` | integer, left out when empty |
| `removable` | boolean |

</div>
