# How it works

What is behind [Viewer](/viewer/): every type it shows, and the helper that reads
documents.

## Every type

| Kind | Types |
| --- | --- |
| Pictures | PNG, JPEG, GIF, WebP, AVIF, HEIF, JPEG XL, JPEG 2000, TIFF, BMP, ICO and ICNS, TGA, QOI, PCX, SGI, the Netpbm formats, farbfeld, Radiance HDR, OpenEXR, DDS, KTX, ASTC, Photoshop, EPS, WMF and EMF, X bitmaps and pixmaps, and the raw files of Canon, Nikon, Sony, Fujifilm, Olympus, Panasonic, Pentax, Samsung, Sigma, Hasselblad, Phase One and DNG |
| Videos | MP4 and M4V, QuickTime, 3GP, Matroska, WebM, Ogg (Theora), AVI, MPEG (MPG, VOB, TS, M2TS), Flash Video (Sorenson Spark, Screen Video, VP6, H.264), Windows Media (WMV 7 to 9, VC-1) and raw DV |
| Music | MP3, MP2, AAC (also in MP4, as M4A and M4B, with Apple Lossless), FLAC, Ogg (Vorbis, Opus, FLAC, Speex), Matroska, WebM, WAV, AIFF, CAF and Windows Media Audio, each with its cover, title and artist |
| Documents | PDF, EPUB, Kindle (MOBI, AZW3), FictionBook, CHM, RTF, Word, Excel and PowerPoint, OpenDocument text, spreadsheets, presentations and drawings, and Pages, Numbers and Keynote |

These are the `MimeType=` of its desktop entry, `dev.stubbe.lys.viewer.desktop`, which
is what makes it the default app for them. Hidden files, folders and files of any other
type are passed over when it steps through a folder.

## Pictures, videos and music

They show in the desktop's shared preview, the one Quick Look of the shell shows them
in.

## Documents

A document is read page by page by `lys-docthumb`, a helper process the viewer starts;
the viewer itself links no document renderer. A document that cannot be shown says why
over the page: it is damaged, protected with a password, has a page too large to show,
took too long, or is a kind the helper does not read.

## Installed files

A `.deb` or `.rpm` puts `lys-docthumb` in `/usr/libexec/lys-viewer/`. The viewer starts
it from beside its binary, else from `../libexec/lys-viewer/` relative to it, and loads
its icons from `../share/lys-viewer/icons`.
