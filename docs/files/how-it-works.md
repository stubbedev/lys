# How it works

What is behind [Files](/files/): how other apps open it, how it reads archives, and
where its files go.

## Opened by other apps

`lys-files` serves `org.freedesktop.FileManager1` on the session bus, which is how
other apps' "show in folder" reaches it. It takes `trash:///` and `mtp://` URIs
besides files. `lys-files --service` is how D-Bus activation starts it: it serves the
name and opens a window once asked to show something. A second `lys-files` hands its
paths to the window that is open.

A phone or camera plugged in over USB is read through the shell's MTP session when
the shell's service runs, else directly.

## Archives

`lys-files` opens archives itself, with no archive manager installed. It tells an
archive by its content, so a `.tgz` and a `.tar.gz` are the same thing.

| Kind | Formats |
| --- | --- |
| Archives | zip (and the formats built on it), tar, 7z, RAR 3 to 5, cpio, ar and Debian packages, RPM, ISO 9660 images |
| Compressed files | gzip, bzip2, xz, lzma, zstd, lzip, lz4, brotli, Unix compress |

An archive split in volumes (`name.7z.001`…, `name.z01`… with `name.zip`,
`name.partN.rar`) opens from any of its volumes. A file that is only compressed, such
as `notes.txt.gz`, decompresses beside itself to `notes.txt`. EPUB books, Java
archives, Android, Debian and RPM packages and disc images open in their own apps on
a double click.

What an extraction holds goes into place as a copy does, and a cancelled or failed
one leaves nothing behind. `lys-files` refuses an archive that would write outside
its folder, link out of it, or unpack to more than the free space or far more than its
own size, and says why.

**Browse Contents** unpacks the archive into the cache of `lys-files`, shown as a
read-only folder. It is removed when the window closes, or at the next start after a
crash.

Encrypted zip, 7z and RAR archives ask for their password when they are extracted or
browsed. A wrong one says so and asks again; nothing is written until the right one
is given.

## Files on a server

A file opened from a server is copied to the cache, and the copy is followed while
the window is open: each version saved goes back in the file's place. When the file
changed on the server since it was opened, `lys-files` asks which version to keep.
Closing the window with such a file open asks first.

Copies for thumbnails and previews are kept in the cache too, at most 1 GiB. Hosts in
`~/.ssh/known_hosts` are trusted for `sftp://`, and the SSH agent is tried before a
password.

## Installed files

| File | Where a package puts it |
| --- | --- |
| `lys-docthumb`, which reads documents for previews | `/usr/libexec/lys-files/` |
| The udev rule `69-lys-mtp.rules`, which lets the seat's user open phones and cameras, and its `lys-mtp-probe` | `/usr/lib/udev/` |
| The D-Bus activation file, the desktop entry and the icons | `/usr/share/` |

The udev rule runs `/usr/lib/udev/lys-mtp-probe`, so the probe goes there whatever the
prefix. `lys-files` starts `lys-docthumb` from beside its binary, else from
`../libexec/lys-files/` relative to it, and loads its icons from
`../share/lys-files/icons`.
