# Viewer

Viewer shows pictures, videos, music and documents, one at a time and filling the
window. The arrows step through the other files of the folder.

<Shot name="viewer" alt="A picture in the viewer" />

Double-click a file in [Files](/files/), or open one from a terminal:

```sh
lys-viewer ~/Pictures/ridge.jpg          # with the others of its folder beside it
lys-viewer ~/Pictures                    # what a folder holds
lys-viewer one.jpg two.jpg report.pdf    # these files alone
```

## Look through pictures

**Right** and **Left** step to the next and previous file. **+** and **−** zoom, **0**
fits the picture to the window, **1** shows it in its own size, and **F11** goes full
screen.

**Ctrl+C** copies the picture, to paste it into a message or a document.

## Sort out the bad ones

**Delete** moves the file shown to the trash and shows the next. **Undo** in the
message that appears, or **Ctrl+Z**, brings it back to its place.

## Play a video

**Space** plays and pauses, **Up** and **Down** change the volume, **Shift+Left** and
**Shift+Right** jump five seconds. **M** mutes and **L** plays it in a loop.

## Read a document

<Shot name="viewer-document" alt="A Markdown document with a table and a task list" />

**Page Up** and **Page Down** turn the pages; type a number in the page field to jump
to one.

- **Find text:** **Ctrl+F**, then **F3** for the next match and **Shift+F3** for the
  one before.
- **See the outline:** **F9**.
- **Copy text:** drag over it and press **Ctrl+C**.

A link goes to its page in the document, or opens in the default app. A document that
cannot be shown says why.

## Open it in another app

**Open With…** in the toolbar lists the apps that open the file's type.

## Make it the default

::: code-group

```nix [home-manager]
{
  imports = [inputs.lys.homeModules.lys-viewer];
  programs.lys-viewer = {
    enable = true;
    defaultApplication = true;
  };
}
```

```sh [Command]
xdg-mime default dev.stubbe.lys.viewer.desktop image/jpeg image/png application/pdf
```

:::

The home-manager option covers every type Viewer shows
([Default applications](/install/nixos#default-applications)). The Default Apps page of
[Settings](/settings/) sets it per kind of file.

## Keys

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

In every view:

| Key | What it does |
| --- | --- |
| F11 | full screen, and back |
| Escape | close the find bar, or leave full screen |
| Delete, Ctrl+Z | move the file to the trash, bring it back |
| Menu, Shift+F10 | the menu |

## What it shows

| Kind | Types |
| --- | --- |
| Pictures | PNG, JPEG, GIF, WebP, AVIF, HEIF, JPEG XL, JPEG 2000, TIFF, BMP, ICO, ICNS, TGA, QOI, PCX, SGI, Netpbm, farbfeld |
| HDR pictures and textures | Radiance HDR, OpenEXR, DDS, KTX, ASTC |
| Drawings | Photoshop, EPS, WMF, EMF, X bitmaps and pixmaps |
| Camera raw | Canon, Nikon, Sony, Fujifilm, Olympus, Panasonic, Pentax, Samsung, Sigma, Hasselblad, Phase One, DNG |
| Videos | MP4, M4V, QuickTime, 3GP, Matroska, WebM, Ogg, AVI, MPEG (MPG, VOB, TS, M2TS), Flash Video, Windows Media, raw DV |
| Music | MP3, MP2, AAC, Apple Lossless, FLAC, Ogg (Vorbis, Opus, FLAC, Speex), Matroska, WebM, WAV, AIFF, CAF, Windows Media Audio |
| Documents | PDF, EPUB, Kindle (MOBI, AZW3), FictionBook, CHM, RTF, Word, Excel, PowerPoint, OpenDocument, Pages, Numbers, Keynote |

Hidden files, folders and files of any other type are passed over when it steps through a
folder. A document protected with a password is not shown.

## Running it

Viewer has no service: other apps start it for the types it is the default for. It
comes with [the whole desktop](/install/). Alone:

- **home-manager:** `programs.lys-viewer.enable = true;`, as above.
- **NixOS without home-manager:** add the
  [package](/install/nixos#packages-only) `lys-viewer`.
- **Debian, Ubuntu and Fedora:** the `lys-viewer` `.deb` or `.rpm`.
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

`lys-viewer --version` prints the release it was built from.
