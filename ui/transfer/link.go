package transfer

import (
	"encoding/binary"
	"io"
	"strings"
	"unicode/utf16"
)

// Link is an address with its title. What has no address is its title alone.
type Link struct{ Title, Address string }

// EncodeLinks writes links as mediatype.TitledLink has them.
func EncodeLinks(links []Link) []byte {
	var text strings.Builder
	for i, l := range links {
		if i > 0 {
			text.WriteByte('\n')
		}
		text.WriteString(l.Address + "\n" + strings.Join(strings.Fields(l.Title), " "))
	}
	units := utf16.Encode([]rune(text.String()))
	out := make([]byte, 0, 2*len(units))
	for _, u := range units {
		out = binary.LittleEndian.AppendUint16(out, u)
	}
	return out
}

// ParseLinks reads what EncodeLinks and the browsers write. A link without a
// title has its address for one.
func ParseLinks(data []byte) []Link {
	lines := strings.Split(strings.TrimRight(decodeUTF16(data, binary.LittleEndian), "\x00"), "\n")
	links := make([]Link, 0, (len(lines)+1)/2)
	for i := 0; i < len(lines); i += 2 {
		l := Link{Address: strings.TrimSpace(lines[i])}
		if i+1 < len(lines) {
			l.Title = strings.TrimSpace(lines[i+1])
		}
		if l.Title == "" {
			l.Title = l.Address
		}
		if l.Title != "" {
			links = append(links, l)
		}
	}
	return links
}

// SplitFiles is the paths of the files that links lead to, and the other links:
// some programs offer the files dragged out of them as links too.
func SplitFiles(links []Link) (paths []string, rest []Link) {
	for _, l := range links {
		if path, ok := URIPath(l.Address); ok {
			paths = append(paths, path)
		} else {
			rest = append(rest, l)
		}
	}
	return paths, rest
}

// Later is content that is made once somebody takes it.
func Later(mime string, read func() ([]byte, error)) Content {
	return Content{Mimes: []string{mime}, Write: func(_ string, w io.Writer) error {
		data, err := read()
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}}
}

func decodeUTF16(data []byte, order binary.ByteOrder) string {
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = order.Uint16(data[2*i:])
	}
	return string(utf16.Decode(units))
}
