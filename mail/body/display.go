package body

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/filemagic"
	"github.com/stubbedev/lys/lib/mailheader"
	"github.com/stubbedev/lys/lib/mediatype"
)

const (
	MaxRemote    = 64
	MaxResource  = 2 << 20
	MaxResources = 16 << 20
	MaxDisplay   = (MaxMessage+MaxResources)/3*4 + 1<<20
	maxField     = 4 << 10
	// maxPartHeader is room for the header of a part to show.
	maxPartHeader  = 256
	displayParts   = "lys-display"
	unencoded      = "binary"
	contentIDField = "Content-ID"
)

var shownFields = []string{"From", "To", "Cc", "Date", "Subject"}

var pictures = []string{mediatype.PNG, mediatype.JPEG, mediatype.GIF, mediatype.WebP}

// IsPicture reports whether a message written here may show a picture of
// type media in its text: one that every reader of mail shows.
func IsPicture(media string) bool { return slices.Contains(pictures, media) }

type Resource struct {
	URL  string
	Type string
	Data []byte
}

type Display struct {
	Message     []byte       `json:"-"`
	Remote      []string     `json:"remote"`
	Attachments []Attachment `json:"attachments"`
	Skipped     []string     `json:"skipped"`
}

func RemoteURL(v string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(v))
	if err != nil {
		return nil, fmt.Errorf("remote resource %q: %w", v, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" || u.User != nil {
		return nil, fmt.Errorf("remote resource %q: want an http or https URL with a host and no user", v)
	}
	return u, nil
}

// CheckRemote reports why addresses, as Display.Remote lists them, cannot be
// fetched for a message to show.
func CheckRemote(addresses []string) error {
	if len(addresses) > MaxRemote {
		return fmt.Errorf("%d remote resources, past %d", len(addresses), MaxRemote)
	}
	for _, a := range addresses {
		if _, err := RemoteURL(a); err != nil {
			return err
		}
	}
	return nil
}

func checkResources(resources []Resource) error {
	total := 0
	for _, r := range resources {
		if kind, ok := filemagic.Picture(r.Data); !ok || kind != r.Type {
			return fmt.Errorf("remote resource %q: it is no picture of the type %q", r.URL, r.Type)
		}
		if len(r.Data) > MaxResource {
			return fmt.Errorf("remote resource %q: %w: %d bytes, past %d", r.URL, ErrTooLarge, len(r.Data), MaxResource)
		}
		total += len(r.Data)
	}
	if total > MaxResources {
		return fmt.Errorf("remote resources: %w: %d bytes, past %d", ErrTooLarge, total, MaxResources)
	}
	return nil
}

func fieldValue(v string) string {
	v = strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == 0 {
			return ' '
		}
		return r
	}, v)
	return string(clip([]byte(v), maxField))
}

// ValidContentID reports whether a header's angle brackets and an HTML
// attribute carry cid as it is: ASCII, without spaces, controls,
// brackets or quotes, and not too long.
func ValidContentID(cid string) bool {
	if cid == "" || len(cid) > maxField {
		return false
	}
	for _, c := range []byte(cid) {
		if c <= ' ' || c >= 0x7f || c == '<' || c == '>' || c == '"' {
			return false
		}
	}
	return true
}

type displayWriter struct {
	buf bytes.Buffer
}

func (d *displayWriter) field(name, value string) {
	d.buf.WriteString(name)
	d.buf.WriteString(": ")
	d.buf.WriteString(value)
	d.buf.WriteString("\r\n")
}

// whole writes data as it is: the message never goes over SMTP, so nothing of
// it is encoded.
func (d *displayWriter) whole(data []byte) {
	d.field("Content-Transfer-Encoding", unencoded)
	d.buf.WriteString("\r\n")
	d.buf.Write(data)
}

// displayPart is a part of a message to show: its HTML or its text, a picture
// that names by cid, or the invitation it carries.
type displayPart struct {
	media, cid string
	data       []byte
}

// boundaryOf is a boundary nothing in the parts holds: where one names the
// usual, their digest, which none of them can.
func boundaryOf(parts []displayPart) string {
	if !slices.ContainsFunc(parts, func(p displayPart) bool { return bytes.Contains(p.data, []byte(displayParts)) }) {
		return displayParts
	}
	sum := sha256.New()
	for _, p := range parts {
		sum.Write(p.data)
	}
	return displayParts + "-" + hex.EncodeToString(sum.Sum(nil)[:16])
}

func essence(media string) string {
	value, _, _ := strings.Cut(media, ";")
	return value
}

func (d *displayWriter) related(root string, parts []displayPart) {
	boundary, fields := boundaryOf(parts), d.buf.Bytes()
	size := len(fields)
	for _, p := range parts {
		size += len(p.data) + maxPartHeader
	}
	d.buf = *bytes.NewBuffer(append(make([]byte, 0, size), fields...))
	d.field("Content-Type", mime.FormatMediaType(mediatype.Related, map[string]string{"boundary": boundary, "type": root}))
	d.buf.WriteString("\r\n")
	for _, p := range parts {
		d.buf.WriteString("--" + boundary + "\r\n")
		d.field("Content-Type", p.media)
		if p.cid != "" {
			d.field(contentIDField, "<"+p.cid+">")
		}
		d.whole(p.data)
		d.buf.WriteString("\r\n")
	}
	d.buf.WriteString("--" + boundary + "--\r\n")
}

func remoteID(i int) string { return "remote-" + strconv.Itoa(i+1) + "@lys.invalid" }

// RemotePicture is the URL a message to show names the remote picture at i of
// its list by.
func RemotePicture(i int) string { return ContentURL(remoteID(i)) }

// Show makes the message raw safe to show. Its remote pictures are left out:
// Display.Remote lists them, and the message names each by RemotePicture.
func Show(raw []byte) (Display, error) {
	w, h, err := walk(raw, nil)
	if err != nil {
		return Display{}, err
	}
	d := &displayWriter{}
	for _, name := range shownFields {
		if v := h.Get(name); v != "" {
			d.field(name, fieldValue(v))
		}
	}
	d.field("MIME-Version", "1.0")
	text := mime.FormatMediaType(mediatype.Text, map[string]string{"charset": "utf-8"})
	writeNotices(d, w.notices)
	if !slices.ContainsFunc(w.content.rich, func(b block) bool { return !b.isText() }) {
		said, err := textOf(w.content.rich, toRead, MaxText)
		if err != nil {
			return Display{}, err
		}
		if w.invited.data != nil {
			d.related(mediatype.Text, []displayPart{{media: text, data: []byte(said)}, w.invited.display()})
			return finish(d, w, nil, nil)
		}
		d.field("Content-Type", text)
		d.whole([]byte(said))
		return finish(d, w, nil, nil)
	}
	page, err := w.page()
	if err != nil {
		return Display{}, err
	}
	s, err := sanitize(page, locationsOf(w), h.Get("Subject"))
	if err != nil {
		return Display{}, fmt.Errorf("%w: its HTML: %w", ErrDamaged, err)
	}
	parts := []displayPart{{media: mime.FormatMediaType(mediatype.HTML, map[string]string{"charset": "utf-8"}), data: s.markup}}
	drawn := map[string]bool{}
	for _, p := range w.pictures {
		if s.cids[p.cid] {
			parts = append(parts, displayPart{p.media, p.cid, p.data})
			drawn[p.part] = !w.files[p.part]
		}
	}
	if w.invited.data != nil {
		parts = append(parts, w.invited.display())
	}
	d.related(mediatype.HTML, parts)
	return finish(d, w, s.remote, drawn)
}

func finish(d *displayWriter, w *walker, remote []string, drawn map[string]bool) (Display, error) {
	if err := d.checkSize(); err != nil {
		return Display{}, err
	}
	if remote == nil {
		remote = []string{}
	}
	attachments := slices.DeleteFunc(w.attachments, func(a Attachment) bool { return drawn[a.Part] })
	if attachments == nil {
		attachments = []Attachment{}
	}
	skipped := w.skipped
	if skipped == nil {
		skipped = []string{}
	}
	return Display{Message: d.buf.Bytes(), Remote: remote, Attachments: attachments, Skipped: skipped}, nil
}

func (d *displayWriter) checkSize() error {
	if d.buf.Len() > MaxDisplay {
		return fmt.Errorf("%w: a message to show of %d bytes, past %d", ErrTooLarge, d.buf.Len(), MaxDisplay)
	}
	return nil
}

// remoteParts are the pictures fetched of the remote ones, each by the name a
// message to show has for it, and the addresses that nothing came of.
func remoteParts(remote []string, fetched []Resource) (parts []displayPart, missing []string, err error) {
	if err := errors.Join(CheckRemote(remote), checkResources(fetched)); err != nil {
		return nil, nil, err
	}
	missing = []string{}
	for i, address := range remote {
		at := slices.IndexFunc(fetched, func(r Resource) bool { return r.URL == address })
		if at < 0 {
			missing = append(missing, address)
			continue
		}
		parts = append(parts, displayPart{fetched[at].Type, remoteID(i), fetched[at].Data})
	}
	if len(parts) != len(fetched) {
		return nil, nil, fmt.Errorf("%d remote resources fetched for %d of the addresses asked for", len(fetched), len(parts))
	}
	return parts, missing, nil
}

// WithRemote is the message to show with the remote pictures fetched in it. It
// lists the others as left out still.
func (d Display) WithRemote(fetched []Resource) (Display, error) {
	remote, missing, err := remoteParts(d.Remote, fetched)
	if err != nil || len(remote) == 0 {
		return d, err
	}
	h, rest, err := mailheader.Split(d.Message)
	if err != nil {
		return Display{}, fmt.Errorf("%w: its header: %w", ErrNoDisplay, err)
	}
	var parts []displayPart
	for p, err := range partsOf(h, rest) {
		if err != nil {
			return Display{}, err
		}
		parts = append(parts, p)
	}
	w := &displayWriter{}
	own := bytes.Index(d.Message, []byte("\r\nContent-Type"))
	w.buf.Write(d.Message[:own+len("\r\n")])
	w.related(mediatype.HTML, append(parts, remote...))
	d.Message, d.Remote = w.buf.Bytes(), missing
	return d, w.checkSize()
}

// RemotePictures writes the pictures fetched of the remote ones of a message
// to show, for ReadPictures.
func RemotePictures(remote []string, fetched []Resource) ([]byte, error) {
	parts, _, err := remoteParts(remote, fetched)
	if err != nil {
		return nil, err
	}
	w := &displayWriter{}
	w.related(mediatype.HTML, parts)
	return w.buf.Bytes(), nil
}
