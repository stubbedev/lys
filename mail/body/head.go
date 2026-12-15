package body

import (
	"bytes"
	"strings"

	"github.com/stubbedev/lys/lib/mailheader"
)

// HeadBytes is how much of the start of a file IsMessage is given to
// tell a message by.
const HeadBytes = 512

// messageFields are header fields only a message's head has.
var messageFields = map[string]bool{"received": true, "return-path": true, "delivered-to": true, "message-id": true, "mime-version": true}

// IsMessage reports the head of an Internet message (RFC 5322), a
// .eml file: lines that are all header fields, folded or not, up to the
// blank line before the body or the end of the head, naming a field only
// a message has, or both From and Date.
func IsMessage(head []byte) bool {
	marked, from, date := false, false, false
	for i := 0; ; i++ {
		end := bytes.IndexByte(head, '\n')
		if end < 0 {
			return i > 0 && (marked || from && date)
		}
		line := bytes.TrimSuffix(head[:end], []byte("\r"))
		head = head[end+1:]
		switch {
		case len(line) == 0:
			return i > 0 && (marked || from && date)
		case line[0] == ' ' || line[0] == '\t':
			if i == 0 {
				return false
			}
		default:
			name, _, ok := bytes.Cut(line, []byte(":"))
			if !ok || !mailheader.IsName(name) {
				return false
			}
			field := strings.ToLower(string(name))
			marked = marked || messageFields[field]
			from = from || field == "from"
			date = date || field == "date"
		}
	}
}
