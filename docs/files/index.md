# lys-files

lys-files is the lys desktop's file manager and the default app for folders: a
window of tabs, each a folder, with copy, move, rename, trash and undo behind
its context menu, its keys, the clipboard and drag and drop. Other apps' "show
in folder" opens it through `org.freedesktop.FileManager1`, which also takes
`trash:///` and `mtp://` URIs.

<Shot name="files" alt="A folder of pictures as icons, one of them selected and previewed" />

## Archives

lys-files opens archives itself, with no archive manager installed. It tells
an archive by its content, so a `.tgz` and a `.tar.gz` are the same thing, and
it reads zip (and the formats built on it), tar, 7z, RAR 3 to 5, cpio, ar and
Debian packages, RPM and ISO 9660 images, and files compressed with gzip,
bzip2, xz, lzma, zstd, lzip, lz4, brotli or Unix compress. An archive split in
volumes (`name.7z.001`…, `name.z01`… with `name.zip`, `name.partN.rar`)
opens from any of its volumes.

### Extract

Right-click one or more archives:

- **Extract Here** puts what each archive holds beside it.
- **Extract to *name*/** puts what one archive holds in a folder named after
  it.
- A file that is only compressed, such as `notes.txt.gz`, decompresses beside
  itself to `notes.txt`.

Opening an archive (a double click, or **Open**) extracts it into a folder of
its name. Documents and packages that are zips or archives inside, such as
EPUB books, Java archives, Android, Debian and RPM packages and disc images,
still open in their own apps.

An extraction runs in the panel at the bottom of the window, with its progress
and a **Cancel** button. What it holds goes into place as a copy does: a name
already taken asks whether to replace it, keep both or skip it. A cancelled or
failed extraction leaves nothing behind.

lys-files refuses an archive that would write outside its folder, link out of
it, or unpack to more than the free space or far more than its own size, and
says why.

### Compress

Right-click files or folders and pick a format under **Compress**: zip,
tar.gz, tar.zst or tar.xz. The archive is named after the file, or after the
folder when several are selected, and appears beside them.

### Browse

**Browse Contents** opens an archive as a read-only folder in a tab of its
own, without extracting it beside the archive. Copy or drag what you need out
of it. The folder is unpacked into lys-files' cache and removed when the
window closes, or at the next start after a crash.

### Passwords

An encrypted zip, 7z or RAR archive asks for its password when it is
extracted or browsed. A wrong password says so and asks again; nothing is
written until the right one is given.

## Running it

```
lys-files [--service] [PATH]...
```

Each path, folder, file, `file://`, `trash:///` or `mtp://` URI, opens in a
tab of its own: a file shows selected in its folder, a `trash:///` URI the
trash and an `mtp://` URI a phone or camera plugged in over USB (sharing the
shell's MTP session when its service runs), and no path shows the home
folder.
`lys-files --service` is how D-Bus activation starts it: it serves
`org.freedesktop.FileManager1` and opens a window once asked to show
something. Run `lys-files --version` for the release it was built from.

- **NixOS:** `programs.lys-files.enable = true;` installs it with its udev
  rule, which lets the seat's user open phones and cameras.
- **home-manager:** `programs.lys-files.enable = true;`, and
  `programs.lys-files.defaultApplication = true;` to make it the default for
  folders ([Default applications](/install/nixos#default-applications)).
- **Debian, Ubuntu and Fedora:** the `lys-files` `.deb` or `.rpm` installs the
  binary, `lys-docthumb` in `/usr/libexec/lys-files/`, the udev rule and its
  `lys-mtp-probe`, the D-Bus activation file, the desktop entry and the icons.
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

The udev rule runs `/usr/lib/udev/lys-mtp-probe`, so the probe goes there
whatever the prefix. lys-files starts `lys-docthumb` from beside its binary,
else from `../libexec/lys-files/` relative to it, and loads its icons from
`../share/lys-files/icons`.
