package contacts

import (
	"fmt"
	"io"

	"github.com/stubbedev/lys/lib/vcard"
)

// maxCards bounds what one vCard file or address book yields.
const maxCards = 20000

// ParseVCards reads the cards of a vCard file: each its formatted name (or its
// structured name, or its first address), organisation, email addresses and
// phone numbers. A card with no name and no address, and one the file ends
// within, is left out.
func ParseVCards(data []byte) ([]Contact, error) {
	cards, err := vcard.Read(data)
	if err != nil {
		return nil, err
	}
	var out []Contact
	for _, c := range cards {
		if name := c.DisplayName(); name != "" && c.Err == nil && len(out) < maxCards {
			out = append(out, Contact{Name: name, Org: c.Organization, Emails: values(c.Emails), Phones: values(c.Phones)})
		}
	}
	return out, nil
}

func values(fields []vcard.Field) []string {
	var out []string
	for _, f := range fields {
		out = append(out, f.Value)
	}
	return out
}

// errTooLarge is a file or a response past what is read of it.
var errTooLarge = fmt.Errorf("past %d bytes", maxBytes)

// maxBytes bounds a vCard file and an address book's response.
const maxBytes = 32 << 20

// readBounded reads r to its end, at most maxBytes.
func readBounded(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxBytes {
		return nil, errTooLarge
	}
	return b, nil
}
