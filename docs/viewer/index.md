# lys-viewer

lys-viewer is the lys desktop's default app for pictures, videos,
music and documents. It shows one file at a time, filling the window, and steps
through the others of its folder by name. It moves the file
shown to the trash with undo, copies a picture, opens the file in another app
and goes full screen.

<Shot name="viewer" alt="A picture in the viewer" />

```
lys-viewer <FILE>...
```

One file opens with the others of its folder beside it; one folder opens on
what it holds; several files open as those files alone. A file is a path or a
`file://` URI. Hidden files, folders and files of a type the viewer does not
show are passed over.

## What it shows

| Kind | Types |
| --- | --- |
| Pictures | PNG, JPEG, GIF, WebP, AVIF, HEIF, JPEG XL, JPEG 2000, TIFF, BMP, ICO and ICNS, TGA, QOI, PCX, SGI, the Netpbm formats, farbfeld, Radiance HDR, OpenEXR, DDS, KTX, ASTC, Photoshop, EPS, WMF and EMF, X bitmaps and pixmaps, and the raw files of Canon, Nikon, Sony, Fujifilm, Olympus, Panasonic, Pentax, Samsung, Sigma, Hasselblad, Phase One and DNG |
| Videos | MP4 and M4V, QuickTime, 3GP, Matroska, WebM, Ogg (Theora), AVI, MPEG (MPG, VOB, TS, M2TS), Flash Video (Sorenson Spark, Screen Video, VP6, H.264), Windows Media (WMV 7 to 9, VC-1) and raw DV |
| Music | MP3, MP2, AAC (also in MP4, as M4A and M4B, with Apple Lossless), FLAC, Ogg (Vorbis, Opus, FLAC, Speex), Matroska, WebM, WAV, AIFF, CAF and Windows Media Audio, each with its cover, title and artist |
| Documents | PDF, EPUB, Kindle (MOBI, AZW3), FictionBook, CHM, RTF, Word, Excel and PowerPoint, OpenDocument text, spreadsheets, presentations and drawings, and Pages, Numbers and Keynote |

<Shot name="viewer-document" alt="A Markdown document with a table and a task list" />

Pictures, videos and music show in the desktop's shared preview, the one lys-shell's
Quick Look shows them in. A
document is read page by page by `lys-docthumb`, a helper process the viewer
starts; the viewer itself links no document renderer. A document that cannot
be shown says why over the page: it is damaged, protected with a password, has
a page too large to show, took too long, or is a kind the helper does not
read.

The types it shows are exactly the `MimeType=` of its desktop entry,
`dev.stubbe.lys.viewer.desktop`, which is what makes it the default app for
them ([Default applications](/install/nixos#default-applications) on Nix).

## The window

The toolbar steps to the previous and next file, loops a video, opens the file
in another app (**Open With…**, listing the apps that open its type), copies
the picture shown, and moves the file to the trash. A file moved to the trash
says so in a toast with **Undo**, and Ctrl+Z undoes the last; the file comes
back to its place in the row.

A document adds its page, as a field that takes a page number and its count,
buttons for the previous and next page, its outline (F9) and a find bar
(Ctrl+F) that steps through the matches on every page. Text dragged over is
selected and Ctrl+C copies it. A link goes to its page in the document, or
opens its address in the default app.

| Key | Picture | Video | Document |
| --- | --- | --- | --- |
| Left, Right | pan a zoomed picture, else previous or next file | previous or next file | scroll, else previous or next file |
| Up, Down | pan a zoomed picture | volume up or down | scroll |
| Page Up, Page Down | previous or next page of a picture with pages (a TIFF's, an MPO's), else file | previous or next file | previous or next page |
| Home, End | first or last file | first or last file | first or last page |
| Space | next file | play or pause | scroll down a screen |
| Backspace | previous file | previous file | previous file |
| Shift+Left, Shift+Right | | seek 5 s back or on | |
| M, L | | mute, loop | |
| +, − | zoom in, out | | zoom in, out |
| 0, 1 | fit the window, actual size | | fit the window, actual size |
| Ctrl+C | copy the picture | | copy the selected text |
| Ctrl+F, F3, Shift+F3 | | | find, next match, previous match |
| F9 | | | show or hide the outline |

In every view, F11 goes full screen and back, Escape closes the find bar or
leaves full screen, Delete moves the file to the trash and Ctrl+Z brings it
back.

## Running it

lys-viewer is a desktop app with no service of its own: other apps start it
through its desktop entry for the types it is the default for.

- **NixOS and home-manager:** `programs.lys-viewer.enable = true;` installs
  it, and `programs.lys-viewer.defaultApplication = true;` makes it the default
  for every type it shows ([Default applications](/install/nixos#default-applications)).
- **Debian, Ubuntu and Fedora:** the `lys-viewer` `.deb` or `.rpm` installs
  the binary, `lys-docthumb` in `/usr/libexec/lys-viewer/`, the desktop entry
  and the icons.
- **Archive:**

```sh
tar xzf lys-viewer-*-linux.tar.gz
cd lys-viewer-*-linux
sudo install -Dm755 lys-viewer -t /usr/local/bin
sudo install -Dm755 lys-docthumb -t /usr/local/libexec/lys-viewer
sudo install -Dm644 dev.stubbe.lys.viewer.desktop -t /usr/local/share/applications
sudo install -Dm644 lys-viewer.svg -t /usr/local/share/icons/hicolor/scalable/apps
sudo mkdir -p /usr/local/share/lys-viewer
sudo cp -r icons /usr/local/share/lys-viewer/
```

The viewer starts `lys-docthumb` from beside its binary, else from
`../libexec/lys-viewer/` relative to it, and loads its icons from
`../share/lys-viewer/icons`.

Run `lys-viewer --version` for the release it was built from.
