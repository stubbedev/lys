package wmipc

import (
	"encoding/json"
	"fmt"
	"strconv"
	"unicode/utf8"
)

const eventPrefix = `{"event":"`

// AppendEvent appends e's line to dst. The kind is always the line's
// first field, which EventKindOf reads.
func AppendEvent(dst []byte, e Event) ([]byte, error) {
	return appendLine(dst, string(e.kind()), e)
}

// AppendCaptureEvent appends e's line to dst.
func AppendCaptureEvent(dst []byte, e CaptureEvent) ([]byte, error) {
	return appendLine(dst, string(e.kind()), e)
}

func appendLine(dst []byte, kind string, fields any) ([]byte, error) {
	start := len(dst)
	dst = append(dst, eventPrefix...)
	dst = append(dst, kind...)
	dst = append(dst, '"')
	if a, ok := fields.(fieldAppender); ok {
		return append(a.appendFields(dst), '}', '\n'), nil
	}
	body, err := json.Marshal(fields)
	if err != nil {
		return dst[:start], fmt.Errorf("wmipc: encode the %s event: %w", kind, err)
	}
	if len(body) > len("{}") {
		dst = append(dst, ',')
	}
	dst = append(dst, body[1:]...)
	return append(dst, '\n'), nil
}

type fieldAppender interface {
	appendFields(dst []byte) []byte
}

func (e ModeEvent) appendFields(dst []byte) []byte {
	dst = appendUintField(dst, "window", uint64(e.Window))
	dst = appendBoolField(dst, "floating", e.Floating)
	dst = appendBoolField(dst, "fullscreen", e.Fullscreen)
	dst = appendBoolField(dst, "maximized", e.Maximized)
	return appendBoolField(dst, "client_fullscreen", e.ClientFullscreen)
}

func (e LayerEvent) appendFields(dst []byte) []byte {
	dst = appendStringField(dst, "change", string(e.Change))
	dst = appendUintField(dst, "id", e.ID)
	dst = appendStringField(dst, "namespace", e.Namespace)
	dst = appendStringField(dst, "output", e.Output)
	return appendStringField(dst, "layer", string(e.Layer))
}

func (e TitleEvent) appendFields(dst []byte) []byte {
	dst = appendUintField(dst, "window", uint64(e.Window))
	return appendStringField(dst, "title", e.Title)
}

func (e RectEvent) appendFields(dst []byte) []byte {
	dst = appendUintField(dst, "window", uint64(e.Window))
	dst = appendStringField(dst, "output", e.Output)
	return e.Rect.append(appendKey(dst, "rect"))
}

func (r Rect) append(dst []byte) []byte {
	dst = strconv.AppendInt(append(dst, `{"x":`...), int64(r.X), 10)
	dst = strconv.AppendInt(appendKey(dst, "y"), int64(r.Y), 10)
	dst = strconv.AppendInt(appendKey(dst, "width"), int64(r.Width), 10)
	dst = strconv.AppendInt(appendKey(dst, "height"), int64(r.Height), 10)
	return append(dst, '}')
}

func appendKey(dst []byte, key string) []byte {
	dst = append(dst, ',', '"')
	dst = append(dst, key...)
	return append(dst, '"', ':')
}

func appendUintField(dst []byte, key string, v uint64) []byte {
	return strconv.AppendUint(appendKey(dst, key), v, 10)
}

func appendBoolField(dst []byte, key string, v bool) []byte {
	return strconv.AppendBool(appendKey(dst, key), v)
}

func appendStringField(dst []byte, key, v string) []byte {
	return appendJSONString(appendKey(dst, key), v)
}

const hexDigits = "0123456789abcdef"

func appendJSONString(dst []byte, s string) []byte {
	dst = append(dst, '"')
	start := 0
	for i := 0; i < len(s); {
		if b := s[i]; b < utf8.RuneSelf {
			if htmlSafe(b) {
				i++
				continue
			}
			dst = append(dst, s[start:i]...)
			switch b {
			case '\\', '"':
				dst = append(dst, '\\', b)
			case '\b':
				dst = append(dst, '\\', 'b')
			case '\f':
				dst = append(dst, '\\', 'f')
			case '\n':
				dst = append(dst, '\\', 'n')
			case '\r':
				dst = append(dst, '\\', 'r')
			case '\t':
				dst = append(dst, '\\', 't')
			default:
				dst = append(dst, '\\', 'u', '0', '0', hexDigits[b>>4], hexDigits[b&0xf])
			}
			i++
			start = i
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			dst = append(dst, s[start:i]...)
			dst = append(dst, `�`...)
		case r == ' ' || r == ' ':
			dst = append(dst, s[start:i]...)
			dst = append(dst, '\\', 'u', '2', '0', '2', hexDigits[r&0xf])
		default:
			i += size
			continue
		}
		i += size
		start = i
	}
	dst = append(dst, s[start:]...)
	return append(dst, '"')
}

func htmlSafe(b byte) bool {
	return b >= 0x20 && b != '"' && b != '\\' && b != '<' && b != '>' && b != '&'
}
