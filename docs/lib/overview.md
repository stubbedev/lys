# Overview and package map

lys-lib is the part of the `github.com/stubbedev/lys` module that is not widgets. It
runs on Linux with `CGO_ENABLED=0`. Import each package on its own:

```sh
go get github.com/stubbedev/lys
```

```go
stride := render.Stride(320)
pixels := make([]byte, stride*120)
cv := render.New(pixels, stride, 320, 120)
cv.Clear(cv.Rect(), render.RGB(0x1f, 0x21, 0x36))
cv.FillRect(render.Rect{X: 40, Y: 40, W: 240, H: 40}, render.RGB(0xff, 0xb4, 0x54))
img := render.NRGBA(pixels, stride, 320, 120)
```

The [API reference](https://pkg.go.dev/github.com/stubbedev/lys/lib) lists every
package and signature.

## Native libraries

These libraries are opened at run time through
[purego](https://github.com/ebitengine/purego):

| Library | Loaded by | If missing |
| --- | --- | --- |
| `libvulkan.so.1` | `third_party/vk`, for `gpu` | `gpu.Open` fails with `ErrNoVulkan`; draw on the CPU with `render` |
| `libva.so.2`, `libva-drm.so.2` | `internal/va`, for `gpu.Encoder` | Optional; the encoder needs the device's Vulkan video queue instead |
| `libpam.so.0`, libc | `pam` | `pam.Start` and `pam.CheckLibrary` fail |

`LYS_LIBVULKAN` names another Vulkan loader, and a build can pin one
(see [vk](/lib/third-party/vk#pin-the-loader)).

## Package map

### Rendering and GPU

| Package | Purpose |
| --- | --- |
| [`render`](/lib/rendering#render) | 2D canvas and CPU rasterizer |
| [`text`](/lib/rendering#text) | Word and grapheme motion, bidirectional runs |
| [`gpu`](/lib/rendering#gpu) | Vulkan devices, GPU renderer, dmabuf export |
| [`motion`](/lib/rendering#motion) | Spring and cubic-bezier solvers |
| [`drm`, `fourcc`, `edid`](/lib/rendering#drm-fourcc-edid) | DRM ioctls, pixel formats and modifiers, EDID parsing |
| [`dmabuf`, `dmabufwl`, `udmabuf`, `dmabufprobe`](/lib/rendering#dmabufs) | dmabuf descriptions, linux-dmabuf plumbing, memfd-backed allocation, modifier probing |

### Wayland

| Package | Purpose |
| --- | --- |
| [`capture`](/lib/wayland#capture) | Screen, window and cursor capture |
| [`vinput`, `keymapfd`](/lib/wayland#vinput-keymapfd) | Virtual pointer, keyboard and touch; reading a keymap fd |
| [`xcursor`](/lib/wayland#xcursor) | Xcursor files and themes |
| [`xkb`](/lib/xkb) | The XKB keyboard model, plus `xkb/registry` and `xkb/x11` |
| [`wlr`](/lib/wayland#wlr) | Protocol bindings beyond the core and xdg-shell |
| [`third_party/wayland`](/lib/third-party/wayland) | Core client library and scanner |
| `protocols` | The Wayland protocol XML every lys binding is generated from |

### Media

| Package | Purpose |
| --- | --- |
| [`gpu.Encoder`](/lib/media#video-encoding) | H.264 and H.265 hardware encoding |
| [`media/mux`](/lib/media#media-mux) | Fragmented MP4 and Matroska muxing |
| [`media/demux`](/lib/media#media-demux) | MP4, Matroska, Ogg, WAV, AVI, MPEG, FLV and other demuxing with seeking and cover art |
| [`media/opus`](/lib/media#media-opus) | Opus encoder and decoder (CELT, SILK, hybrid, multistream) |
| [`media/aac`](/lib/media#media-aac) | AAC-LC decoder |
| [`media/vorbis`](/lib/media#media-vorbis) | Vorbis decoder, Ogg files or packets |
| [`media/flac`](/lib/media#media-flac) | FLAC decoder |
| [`media/mp3`](/lib/media#media-mp3) | MP3 and MP2 decoder |
| [`media/alac`, `media/mpeg2`, `media/theora` and more](/lib/media#other-decoders) | Other sound and video decoders |
| [`audiomix`](/lib/media#audiomix) | 16-bit PCM mixer |
| [`v4l2`](/lib/media#v4l2) | Webcam capture |

### System services

| Package | Purpose |
| --- | --- |
| [`pipewire`](/lib/system#pipewire) | ScreenCast video producer over PipeWire's native protocol |
| [`eis`](/lib/system#eis) | EIS server (the receiving end of libei) |
| [`dbusx`](/lib/system#dbusx) | D-Bus services, signal watches and the system-bus dial on [patched godbus](/lib/third-party/godbus) |
| [`pulse/native`](/lib/system#pulse-native) | PulseAudio native-protocol client |
| [`logind`](/lib/system#logind) | systemd-logind client: sessions, power, inhibitors, devices |
| [`polkit`](/lib/system#polkit) | polkitd Authority client |
| [`busauth`](/lib/system#busauth) | Who calls a system-bus service, by the pidfd the bus gives, and polkit's decision about them |
| [`shellbus`](/lib/system#shellbus) | lys-shell's bus name and the object of each interface it serves |
| [`portaldialogs`](/lib/system#portaldialogs) | The `dev.stubbe.lys.PortalDialogs1` contract |
| [`fdnotify`](/lib/system#fdnotify) | The `org.freedesktop.Notifications` client contract |
| [`desktopnotify`](/lib/system#desktopnotify) | Posts desktop notifications and waits for the button pressed on them |
| [`wmipc`](/lib/system#wmipc) | The wire contract of lys-wm's IPC socket, and its client |
| [`i3ipc`](/lib/system#i3ipc) | The wire format of the IPC socket of i3 and sway |
| [`pam`](/lib/system#pam) | libpam transactions |
| [`userdb`](/lib/system#userdb) | Users and groups from systemd's user database |
| [`shacrypt`](/lib/system#shacrypt) | SHA-512 crypt(3) password hashes |
| [`appearance`, `portalsettings`](/lib/system#appearance-portalsettings) | Desktop preferences as xdg-desktop-portal publishes them |
| [`icons`, `icontheme`](/lib/system#icons-icontheme) | Freedesktop icon theme lookup and raster cache |
| [`i18n`](/lib/system#i18n) | gettext catalogs in pure Go |
| [`glibclocale`](/lib/system#glibclocale) | glibc's compiled locale data and strftime in pure Go |
| `vaultserver` | A validated Bitwarden server address |
| [`backoff`, `clib`, `endpoint`, `intconv`, `atomicfile`, `assetfile`, `fileuri`, `hexcolor`, `diff`, `vt`, `filemagic`, `posixsh`, `livedb`, `sqlitedb`, `textsearch`, `xdg`, `peercred`, `peergone`, `parallel`, `lru`, `procstat`, `procwait`, `kernfile`, `debug`, `logutil`, `testbuild`, `timerfd`, `wallclock`](/lib/system#small-helpers) | Shared helpers |

### Calendars and address books

| Package | Purpose |
| --- | --- |
| [`dav`](/lib/dav#dav) | WebDAV, CalDAV and CardDAV client |
| [`itemsync`, `itemsync/sqlstore`, `dav/davsync`](/lib/dav#itemsync) | Offline sync of a collection with a server, its records in SQLite, and the DAV server it syncs with |
| [`gtasks`, `msgraph`, `itemsync/restsync`](/lib/dav#servers-that-keep-items-as-json) | Offline sync with Google Tasks, Microsoft Graph and servers like them |
| `ical`, `vcard` | Read and write calendars and contacts |

### Archives

| Package | Purpose |
| --- | --- |
| [`archive`](/lib/archives#archive) | Lists, extracts and creates archives: zip, tar, 7z, RAR and more |
| [`sevenzip`](/lib/archives#sevenzip) | 7z headers and contents |
| [`ppmd`](/lib/archives#ppmd) | The PPMd variant H model 7z and RAR share |

### Test support

The fakes and test helpers are on the [development page](/lib/development#test-support);
any test can import them.

### Third party

[`third_party/`](/lib/third-party/) holds patched copies of upstream code, such as
godbus, go-text/typesetting, the Vulkan bindings and the Wayland client library.
