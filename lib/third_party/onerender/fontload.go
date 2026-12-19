package onerender

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"

	"recursiveai.org/go/onefont"
)

// FontLimits bound what [LoadFont] reads before it allocates. A zero field
// takes its default, which [DefaultLimits] shows in its Fonts field.
type FontLimits struct {
	// MaxInputBytes is the largest file accepted (default 32 MiB).
	MaxInputBytes int
	// MaxDecodedBytes is the largest font after a WOFF or WOFF2 container is
	// unpacked (default 64 MiB). The size the container declares is checked
	// first, so an oversized font is refused before it is unpacked.
	MaxDecodedBytes int
	// MaxTables is the most tables a font may declare (default 256).
	MaxTables int
}

func (l FontLimits) filled() FontLimits {
	if l.MaxInputBytes <= 0 {
		l.MaxInputBytes = 32 << 20
	}
	if l.MaxDecodedBytes <= 0 {
		l.MaxDecodedBytes = 64 << 20
	}
	if l.MaxTables <= 0 {
		l.MaxTables = 256
	}
	return l
}

// FontLoadStatus says why a font file was not loaded.
type FontLoadStatus uint8

// The failures [LoadFont] reports.
const (
	// FontLoaded is the zero status: the font loaded.
	FontLoaded FontLoadStatus = iota
	// FontEmpty: no bytes.
	FontEmpty
	// FontInputTooLarge: more bytes than [FontLimits].MaxInputBytes.
	FontInputTooLarge
	// FontUnsupportedFormat: the signature is not TrueType, OpenType, WOFF or
	// WOFF2, or the file is a collection where a single font is wanted.
	FontUnsupportedFormat
	// FontInvalidContainer: a WOFF or WOFF2 container is damaged (truncated,
	// inconsistent lengths, an invalid compressed stream).
	FontInvalidContainer
	// FontLimitExceeded: the decoded font would exceed
	// [FontLimits].MaxDecodedBytes, or declares more than MaxTables tables.
	FontLimitExceeded
	// FontInvalidFont: the sfnt tables are damaged or use something the
	// reader does not support.
	FontInvalidFont
)

var fontStatusNames = [...]string{"ok", "empty", "input-too-large", "unsupported-format", "invalid-container", "limit-exceeded", "invalid-font"}

// String returns the status as a short hyphenated word ("invalid-font").
func (s FontLoadStatus) String() string {
	if int(s) < len(fontStatusNames) {
		return fontStatusNames[s]
	}
	return "unknown"
}

// FontLoadError is the error [LoadFont] and [Fonts.Add] return for a file
// that cannot be used. Match the kind with errors.As and the Status field.
type FontLoadError struct {
	Status FontLoadStatus
	Detail string
	// Err is the underlying error from the font reader, when there is one.
	Err error
}

// Error implements error.
func (e *FontLoadError) Error() string {
	s := "onerender: font " + e.Status.String()
	if e.Detail != "" {
		s += ": " + e.Detail
	}
	return s
}

// Is reports whether target is [ErrLimit] and the status is [FontInputTooLarge]
// or [FontLimitExceeded]: a font stopped by a [FontLimits] bound is a limit
// error like any other.
func (e *FontLoadError) Is(target error) bool {
	return target == ErrLimit && (e.Status == FontInputTooLarge || e.Status == FontLimitExceeded)
}

// Unwrap returns the reader's error.
func (e *FontLoadError) Unwrap() error { return e.Err }

// ErrNoFonts is returned when a font file has no usable face.
var ErrNoFonts = errors.New("onerender: no usable font in the data")

func fontErr(s FontLoadStatus, detail string, err error) *FontLoadError {
	return &FontLoadError{Status: s, Detail: detail, Err: err}
}

// LoadFont parses one font from TrueType, OpenType (CFF) or WOFF/WOFF2 bytes.
// The limits bound input size, unpacked size and table count; the zero value
// uses the defaults. A collection is not a single font and is refused with
// [FontUnsupportedFormat]; add collections with [Fonts.Add]. The bytes must
// not change while the face is in use. The error is a *[FontLoadError].
func LoadFont(data []byte, lim FontLimits) (*onefont.Face, error) {
	return LoadFontContext(context.Background(), data, lim)
}

// LoadFontContext is [LoadFont] that returns the context's error if ctx is
// done before the container is unpacked or before the face is read. Unpacking
// one WOFF2 file, which the limits keep to 64 MiB, is not interrupted. A nil
// ctx never cancels.
func LoadFontContext(ctx context.Context, data []byte, lim FontLimits) (*onefont.Face, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	file, err := loadSfnt(ctx, data, lim)
	if err != nil {
		return nil, err
	}
	return parseSfntFace(file.data, file.index)
}

// loadSfnt unwraps a font file's container to the font file its first face
// is read from.
func loadSfnt(ctx context.Context, data []byte, lim FontLimits) (sfntFile, error) {
	sfnt, err := unwrapFont(data, lim.filled(), false)
	if err != nil {
		return sfntFile{}, err
	}
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return sfntFile{}, err
		}
	}
	return sfntFile{data: sfnt}, nil
}

// parseSfntFace parses face i of sfnt bytes and checks the tables text
// layout cannot work without.
func parseSfntFace(sfnt []byte, i int) (*onefont.Face, error) {
	face, err := onefont.Parse(sfnt, onefont.WithFace(i))
	if err != nil {
		st := FontInvalidFont
		if errors.Is(err, onefont.ErrUnsupportedFormat) {
			st = FontUnsupportedFormat
		}
		return nil, fontErr(st, "", err)
	}
	m := face.Metrics()
	switch {
	case m.UnitsPerEm <= 0 || m.NumGlyphs <= 0:
		return nil, fontErr(FontInvalidFont, "no head or maxp data", nil)
	case !face.HasTable(onefont.MakeTag("hhea")) || len(face.Table(onefont.MakeTag("hhea"))) < 36 || be16(face.Table(onefont.MakeTag("hhea")), 34) == 0:
		return nil, fontErr(FontInvalidFont, "hhea has no horizontal metrics", nil)
	case !fontHasCmapSubtable(face):
		return nil, fontErr(FontInvalidFont, "cmap has no subtable", nil)
	}
	return face, nil
}

func fontHasCmapSubtable(f *onefont.Face) bool {
	t := f.Table(onefont.MakeTag("cmap"))
	if len(t) < 4 || be16(t, 2) == 0 {
		return false
	}
	return true
}

func be16(b []byte, o int) int {
	if o+2 > len(b) {
		return 0
	}
	return int(binary.BigEndian.Uint16(b[o:]))
}

func be32(b []byte, o int) uint32 {
	if o+4 > len(b) {
		return 0
	}
	return binary.BigEndian.Uint32(b[o:])
}

const (
	sigTTF    = 0x00010000
	sigOTTO   = 'O'<<24 | 'T'<<16 | 'T'<<8 | 'O'
	sigTrue   = 't'<<24 | 'r'<<16 | 'u'<<8 | 'e'
	sigTTCF   = 't'<<24 | 't'<<16 | 'c'<<8 | 'f'
	sigWOFF   = 'w'<<24 | 'O'<<16 | 'F'<<8 | 'F'
	sigWOFF2  = 'w'<<24 | 'O'<<16 | 'F'<<8 | '2'
	woffHead  = 44
	woff2Head = 48
)

// unwrapFont checks the container and limits and returns plain sfnt bytes.
// With allowTTC a TrueType collection is passed through.
func unwrapFont(data []byte, lim FontLimits, allowTTC bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, fontErr(FontEmpty, "", nil)
	}
	if len(data) > lim.MaxInputBytes {
		return nil, fontErr(FontInputTooLarge, fmt.Sprintf("%d bytes, limit %d", len(data), lim.MaxInputBytes), nil)
	}
	if len(data) < 4 {
		return nil, fontErr(FontUnsupportedFormat, "too short to have a signature", nil)
	}
	switch sig := be32(data, 0); sig {
	case sigTTF, sigOTTO, sigTrue:
		if len(data) < 12 {
			return nil, fontErr(FontInvalidFont, "file shorter than a table directory header", nil)
		}
		if n := be16(data, 4); n > lim.MaxTables {
			return nil, fontErr(FontLimitExceeded, fmt.Sprintf("%d tables, limit %d", n, lim.MaxTables), nil)
		}
		return data, nil
	case sigTTCF:
		if allowTTC {
			return data, nil
		}
		return nil, fontErr(FontUnsupportedFormat, "a collection, not a single font", nil)
	case sigWOFF:
		return unwrapWOFF(data, lim, false)
	case sigWOFF2:
		return unwrapWOFF(data, lim, true)
	}
	return nil, fontErr(FontUnsupportedFormat, "unknown signature", nil)
}

// unwrapWOFF checks a WOFF or WOFF2 header against the limits, then has
// onefont unpack the container to a plain sfnt.
func unwrapWOFF(data []byte, lim FontLimits, v2 bool) ([]byte, error) {
	head := woffHead
	if v2 {
		head = woff2Head
	}
	if len(data) < head {
		return nil, fontErr(FontInvalidContainer, "shorter than the container header", nil)
	}
	if int(be32(data, 8)) > len(data) || int(be32(data, 8)) < head {
		return nil, fontErr(FontInvalidContainer, "length field disagrees with the file size", nil)
	}
	if be32(data, 4) == sigTTCF {
		return nil, fontErr(FontUnsupportedFormat, "a collection, not a single font", nil)
	}
	n := be16(data, 12)
	if n == 0 {
		return nil, fontErr(FontInvalidContainer, "no tables", nil)
	}
	if n > lim.MaxTables {
		return nil, fontErr(FontLimitExceeded, fmt.Sprintf("%d tables, limit %d", n, lim.MaxTables), nil)
	}
	if total := int64(be32(data, 16)); total > int64(lim.MaxDecodedBytes) {
		return nil, fontErr(FontLimitExceeded, fmt.Sprintf("%d bytes decoded, limit %d", total, lim.MaxDecodedBytes), nil)
	}
	out, err := onefont.UnwrapWebFont(data, onefont.WithMaxFontSize(lim.MaxDecodedBytes))
	switch {
	case err == nil:
		return out, nil
	case errors.Is(err, onefont.ErrLimit):
		return nil, fontErr(FontLimitExceeded, fmt.Sprintf("more than %d bytes decoded", lim.MaxDecodedBytes), err)
	}
	return nil, fontErr(FontInvalidContainer, "the container does not unpack", err)
}
