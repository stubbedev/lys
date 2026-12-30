# Files

Files is the file manager and the app folders open in. Each tab is a folder, and
copying, moving, renaming and deleting can be undone.

<Shot name="files" alt="A folder of pictures as icons, one of them selected and previewed" />

Open it from the launcher, or on a folder from a terminal:

```sh
lys-files ~/Pictures
```

## Copy, move and rename

<Shot name="files-menu" alt="Six pictures selected and the menu of a right click on them" />

Right-click files for everything you can do with them, or use the keys:

| To | Press |
| --- | --- |
| Copy, cut, paste | **Ctrl+C**, **Ctrl+X**, **Ctrl+V** |
| Rename the file selected | **F2** |
| Make a folder | **Ctrl+Shift+N** |
| Undo the last copy, move, rename or trash | **Ctrl+Z**; **Ctrl+Shift+Z** does it again |

Dragging files onto a folder moves them on the same drive and copies them to
another. Hold **Shift** to move or **Ctrl** to copy.

When a name is taken, Files asks whether to replace it, keep both or skip it. A
long copy shows its progress at the bottom of the window with a **Cancel** button.

## Delete, and get files back

**Delete** moves files to the trash; press **Undo** in the message that appears, or
**Ctrl+Z**, to take it back. Later, open **Trash** in the sidebar, right-click the
file and pick **Restore**. Right-click an empty spot there to empty the trash.

**Shift+Delete** deletes for good, once asked. A network location has no trash, so
files there are always deleted for good.

## Find a file

**Ctrl+F** filters the folder shown. The button with the magnifying glass on a
folder makes the filter look in the subfolders too. To find a file anywhere, type
its name in [the launcher](/shell/guide/launcher-files).

## Look at a file without opening it

Press **Space**: the file shows large in Quick Look, and the arrows step through
the others. The preview button of the toolbar keeps a preview beside the files.

## Make it yours

Drag the line beside the sidebar or the preview to resize it, and the line between two
column headers to resize a column. Files remembers these, the preview, hidden files,
the sort and the size of the icons.

## Keep a folder at hand

**Ctrl+D** adds the folder shown to the sidebar's bookmarks. **Ctrl+T** opens a new
tab, and **Ctrl+Shift+T** brings back the tab closed last.

**Ctrl+L** takes a path to go to:

```
~/Projects/station-map
```

## Open archives

Double-click an archive to extract it into a folder of its name. Nothing else needs
to be installed. Documents and packages that are zips inside, such as EPUB books,
still open in their own apps.

A right click offers more:

| Pick | To |
| --- | --- |
| **Extract Here** | put what the archive holds beside it; works on several at once |
| **Extract to *name*/** | put it in a folder named after the archive |
| **Browse Contents** | look inside in a tab of its own and copy out what you need, without extracting it |

An archive with a password asks for it.

| Kind | Formats it opens |
| --- | --- |
| Archives | zip, tar, 7z, RAR 3 to 5, cpio, ar and Debian packages, RPM, ISO 9660 images |
| Compressed files | gzip, bzip2, xz, lzma, zstd, lzip, lz4, brotli, Unix compress |

- One split in volumes, as `name.7z.001`, opens from any of its volumes.
- A file that is only compressed, as `notes.txt.gz`, becomes `notes.txt` beside it.
- An archive that would write outside its folder, or unpack to more than the free space, is
  refused.

## Compress files

Right-click files or folders and pick **zip**, **tar.gz**, **tar.zst** or
**tar.xz** under **Compress**. The archive appears beside them, named after the
file, or after the folder when several are selected.

## Open a folder on a server

1. Pick **Connect to Server…** in the sidebar.
2. Type the address:

   ```
   smb://nas.example.org/photos
   sftp://sam@server.example.org/srv/files
   davs://cloud.example.org/remote.php/dav
   ftp://ftp.example.org
   ```

3. Log in, and choose whether the password is forgotten, kept until you log out or
   kept in the keyring.

A file you open from a server is saved back there each time you save it, as long as
the window stays open. When it changed on the server meanwhile, Files asks which version
to keep.

`sftp://` trusts the hosts in `~/.ssh/known_hosts` and tries the SSH agent before a
password.

## Open a phone or a camera

Plug it in over USB, unlock it, allow access to its files on its screen, and pick
it in the sidebar. If it does not show, check that the udev rule is
[installed](#running-it).

## Make it the default for folders

::: code-group

```nix [home-manager]
{
  imports = [inputs.lys.homeModules.lys-files];
  programs.lys-files = {
    enable = true;
    defaultApplication = true;
  };
}
```

```sh [Command]
xdg-mime default dev.stubbe.lys.files.desktop inode/directory
```

:::

[Default applications](/install/nixos#default-applications) has the options. Other
apps' "show in folder" opens Files too.

## Keys

| Key | What it does |
| --- | --- |
| Enter | open |
| Space | Quick Look |
| Backspace, Alt+Up | go to the folder above |
| Alt+Left, Alt+Right | back, forward (the mouse's thumb buttons too) |
| Ctrl+L | type a path |
| Ctrl+F | filter this folder |
| Ctrl+H | show or hide hidden files |
| Ctrl+1, Ctrl+2 | list, icons |
| Ctrl++, Ctrl+-, Ctrl+0 | larger, smaller, usual icons (Ctrl and the wheel too) |
| F5, Ctrl+R | reload |
| Ctrl+D | bookmark the folder |
| Ctrl+A, Ctrl+Shift+A | select all, select none |
| Ctrl+Shift+I | invert the selection |
| Ctrl+C, Ctrl+X, Ctrl+V | copy, cut, paste |
| Ctrl+Z | undo |
| Ctrl+Shift+Z, Ctrl+Y | redo |
| F2 | rename |
| Ctrl+Shift+N | new folder |
| Alt+Enter | properties |
| Delete, Shift+Delete | move to the trash, delete for good |
| Ctrl+T, Ctrl+W | new tab, close the tab |
| Ctrl+Shift+T | reopen the tab closed last |
| Ctrl+Tab, Ctrl+Shift+Tab | next, previous tab (Ctrl+Page Down, Ctrl+Page Up too) |

## Running it

```
lys-files [--service] [PATH]...
```

Each path opens in a tab of its own: a folder, a file (selected in its folder), or a
`file://`, `trash:///` or `mtp://` address. No path opens the home folder.

```sh
lys-files ~/Downloads ~/Documents   # two tabs
lys-files trash:///                 # the trash
lys-files --version
```

It comes with [the whole desktop](/install/). Alone:

- **NixOS:** `programs.lys-files.enable = true;` installs it with the udev rule that
  lets you open phones and cameras.
- **home-manager:** `programs.lys-files.enable = true;`.
- **Debian, Ubuntu and Fedora:** the `lys-files` `.deb` or `.rpm`.
- **Archive:**

```sh
tar xzf lys-files-*-linux.tar.gz
cd lys-files-*-linux
sudo install -Dm755 lys-files -t /usr/local/bin
sudo install -Dm755 lys-docthumb -t /usr/local/libexec/lys-files
sudo install -Dm755 lys-mtp-probe -t /usr/lib/udev
sudo install -Dm644 69-lys-mtp.rules -t /etc/udev/rules.d
sudo install -Dm644 dev.stubbe.lys.files.desktop -t /usr/local/share/applications
sed 's|^Exec=/usr/bin/|Exec=/usr/local/bin/|' org.freedesktop.FileManager1.service |
  sudo install -Dm644 /dev/stdin /usr/local/share/dbus-1/services/org.freedesktop.FileManager1.service
sudo install -Dm644 lys-files.svg -t /usr/local/share/icons/hicolor/scalable/apps
sudo mkdir -p /usr/local/share/lys-files
sudo cp -r icons /usr/local/share/lys-files/
```

`lys-files` looks for `lys-docthumb`, which reads documents for previews, beside its
binary and in `../libexec/lys-files/`. The udev rule runs `/usr/lib/udev/lys-mtp-probe`, so
that path is fixed.
