// Package mediatype is the media types that lys's packages name.
package mediatype

import "strings"

// The types of files that are not regular, as shared-mime-info calls them.
const (
	Directory   = "inode/directory"
	Fifo        = "inode/fifo"
	Socket      = "inode/socket"
	CharDevice  = "inode/chardevice"
	BlockDevice = "inode/blockdevice"
)

// The types of text. Text is any, UTF8Text the one that data transfers name
// first, URIList lines with a URI each as RFC 2483 has them, and TextXML the
// other name of XML. X11UTF8Text is the atom that X11 has for UTF8Text, which
// clients of X11 and some of Wayland offer beside it.
const (
	Text        = "text/plain"
	UTF8Text    = "text/plain;charset=utf-8"
	X11UTF8Text = "UTF8_STRING"

	Calendar = "text/calendar"
	CSS      = "text/css"
	CSV      = "text/csv"
	HTML     = "text/html"
	Markdown = "text/markdown"
	URIList  = "text/uri-list"
	VCard    = "text/vcard"
	TextXML  = "text/xml"
	XHTML    = "application/xhtml+xml"
)

// The types of pictures. AnyImage is a pattern that each of them matches, and
// the type of a picture whose format is not known yet.
const (
	AnyImage = "image/*"

	AVIF = "image/avif"
	BMP  = "image/bmp"
	GIF  = "image/gif"
	ICO  = "image/vnd.microsoft.icon"
	JPEG = "image/jpeg"
	JXL  = "image/jxl"
	PNG  = "image/png"
	PNM  = "image/x-portable-anymap"
	SVG  = "image/svg+xml"
	TIFF = "image/tiff"
	WebP = "image/webp"
)

// The types of sound and film. XMP3, XFLAC and XWAV are the older names some
// programs still send.
const (
	AAC       = "audio/aac"
	FLAC      = "audio/flac"
	MP3       = "audio/mpeg"
	XMP3      = "audio/mp3"
	MP4Audio  = "audio/mp4"
	Ogg       = "audio/ogg"
	OggVideo  = "video/ogg"
	MPEGVideo = "video/mpeg"
	MPEGTS    = "video/mp2t"
	Opus      = "audio/opus"
	WAV       = "audio/wav"
	WebMAudio = "audio/webm"
	XFLAC     = "audio/x-flac"
	XWAV      = "audio/x-wav"

	// ASF is Windows Media, whose type shared-mime-info files under
	// application.
	ASF       = "application/vnd.ms-asf"
	AVI       = "video/x-msvideo"
	Matroska  = "video/x-matroska"
	MP4       = "video/mp4"
	QuickTime = "video/quicktime"
	WebM      = "video/webm"
)

// The types of fonts. FontCollection is a file holding several: a TrueType or
// OpenType collection, or a Mac suitcase.
const (
	FontCollection = "font/collection"

	OTF   = "font/otf"
	TTF   = "font/ttf"
	WOFF  = "font/woff"
	WOFF2 = "font/woff2"
)

// The types of documents: DOC, XLS and PPT are those of Microsoft Office up to
// 2003, DOCX, XLSX and PPTX those since, and ODT, ODS and ODP OpenDocument's.
const (
	EPUB = "application/epub+zip"
	PDF  = "application/pdf"
	RTF  = "application/rtf"

	DOC  = "application/msword"
	XLS  = "application/vnd.ms-excel"
	PPT  = "application/vnd.ms-powerpoint"
	DOCX = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	XLSX = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	PPTX = "application/vnd.openxmlformats-officedocument.presentationml.presentation"

	ODT = "application/vnd.oasis.opendocument.text"
	ODS = "application/vnd.oasis.opendocument.spreadsheet"
	ODP = "application/vnd.oasis.opendocument.presentation"
)

// The types of archives and of compressed files.
const (
	Bzip2     = "application/x-bzip2"
	Gzip      = "application/gzip"
	SevenZip  = "application/x-7z-compressed"
	Tar       = "application/x-tar"
	XZ        = "application/x-xz"
	Zip       = "application/zip"
	Zstandard = "application/zstd"
)

// TitledLink is links with their titles, as browsers hand each other: an
// address and a title in lines of their own, in UTF-16.
const TitledLink = "text/x-moz-url"

// The types of what programs send each other. Bytes is contents of which
// nothing more is known, Form the fields of a web form, IPP a request of the
// Internet Printing Protocol or its answer, Mail an Internet message as an
// .eml file holds one, Alternative the versions of one text in a message,
// Related a part of a message with the parts it shows inside it, the three
// signatures what signs the part before, and SMIMEMessage a message sealed or
// signed whole, with its older name.
const (
	Bytes = "application/octet-stream"

	Form = "application/x-www-form-urlencoded"
	IPP  = "application/ipp"
	JSON = "application/json"
	XML  = "application/xml"

	Mail        = "message/rfc822"
	Alternative = "multipart/alternative"
	Related     = "multipart/related"

	PGPSignature    = "application/pgp-signature"
	SMIMESignature  = "application/pkcs7-signature"
	SMIMESignatureX = "application/x-pkcs7-signature"
	SMIMEMessage    = "application/pkcs7-mime"
	SMIMEMessageX   = "application/x-pkcs7-mime"
)

// DesktopEntry is a .desktop file, which says how a program starts, Executable a
// program and JavaArchive one of Java.
const (
	DesktopEntry = "application/x-desktop"
	Executable   = "application/x-executable"
	JavaArchive  = "application/java-archive"
)

// MailtoLink is the type by which an app says that it opens mailto: links.
const MailtoLink = "x-scheme-handler/mailto"

// WebcalLink is the type by which an app says that it opens webcal: links.
const WebcalLink = "x-scheme-handler/webcal"

// NoteLink is the type by which an app says that it opens the lys: links of
// notes.
const NoteLink = "x-scheme-handler/lys+note"

// MessageLink is the type by which an app says that it opens the lys: links of
// messages.
const MessageLink = "x-scheme-handler/lys+message"

// ContactLink is the type by which an app says that it opens the lys: links of
// people.
const ContactLink = "x-scheme-handler/lys+contact"

// EventLink, TodoLink and DayLink are the types by which an app says that it
// opens the lys: links of events, of todos and of days.
const (
	EventLink = "x-scheme-handler/lys+event"
	TodoLink  = "x-scheme-handler/lys+todo"
	DayLink   = "x-scheme-handler/lys+day"
)

// IsImage reports a type of pictures.
func IsImage(t string) bool { return strings.HasPrefix(t, strings.TrimSuffix(AnyImage, "*")) }
