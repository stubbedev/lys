package vcard

import (
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/stubbedev/lys/lib/contentline"
	"github.com/stubbedev/lys/lib/urischeme"
)

// Photo is a card's picture: its media type, "" where the card does not say,
// and where it is, or, of no URL, the picture itself.
type Photo struct {
	Type, URL string

	encoded string
}

// NewPhoto is the picture data, of mediaType.
func NewPhoto(mediaType string, data []byte) Photo {
	return Photo{Type: mediaType, encoded: base64.StdEncoding.EncodeToString(data)}
}

// IsZero reports no photo.
func (p Photo) IsZero() bool { return p == Photo{} }

// Data is the picture, nil for one that is elsewhere.
func (p Photo) Data() ([]byte, error) {
	if p.encoded == "" {
		return nil, nil
	}
	data, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(strings.Join(strings.Fields(p.encoded), ""), "="))
	if err != nil {
		return nil, fmt.Errorf("vcard: a photo: %w", err)
	}
	return data, nil
}

const (
	imageType  = "image/"
	base64Mark = ";base64"
)

func photoOf(l contentline.Line) Photo {
	v := strings.TrimSpace(l.Value)
	mediaType := l.Param(paramMediaType)
	if mediaType == "" {
		mediaType = typedMedia(strings.ToLower(l.Param(contentline.ParamType)))
	}
	if l.Base64() {
		return Photo{Type: mediaType, encoded: v}
	}
	inline, ok := urischeme.Cut(v, urischeme.Data)
	head, data, _ := strings.Cut(inline, ",")
	if !ok || len(head) < len(base64Mark) || !strings.EqualFold(head[len(head)-len(base64Mark):], base64Mark) {
		return Photo{Type: mediaType, URL: v}
	}
	mediaType, _, _ = strings.Cut(head, ";")
	return Photo{Type: mediaType, encoded: data}
}

// line is the photo as version writes it.
func (p Photo) line(version Version) contentline.Line {
	l := contentline.Line{Name: propPhoto, Value: p.URL}
	switch {
	case version == V4 && p.URL == "":
		l.Value = urischeme.Data + p.Type + base64Mark + "," + p.encoded
	case version == V4:
		if p.Type != "" {
			l = l.WithParam(paramMediaType, p.Type)
		}
	default:
		if p.URL == "" {
			l.Value = p.encoded
			l = l.WithParam(contentline.ParamEncoding, valueBinary)
		} else {
			l = l.WithParam(contentline.ParamValue, valueURI)
		}
		if p.Type != "" {
			l = l.WithParam(contentline.ParamType, strings.ToUpper(strings.TrimPrefix(p.Type, imageType)))
		}
	}
	return l
}

// typedMedia is the media type a photo's TYPE names: a picture's alone, or, in
// version 4, none, but what the photo is for.
func typedMedia(t string) string {
	switch {
	case t == "", t == Home, t == Work, t == typePreferred, strings.Contains(t, ","):
		return ""
	case strings.Contains(t, "/"):
		return t
	}
	return imageType + t
}
