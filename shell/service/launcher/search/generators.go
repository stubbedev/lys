package search

import (
	"encoding/hex"
	"fmt"
	"io"
	"log"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/bitwarden/generator"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// The words asking for a generated value.
const (
	uuidWord     = "uuid "
	passwordWord = "password "
)

// defaultPasswordLength is a password's length when none is typed.
const defaultPasswordLength = 20

// iconGenerate leads every generated row.
var iconGenerate launcher.Icon = launcher.IconName(symbolic.Dices)

// Generators answers `uuid` with a random version 4 UUID and `password`
// or `password 32` with a random password of every character class,
// drawn from random. The values stay the same while the query does, so
// Enter copies what is shown. Any other query costs a few comparisons.
type Generators struct {
	random io.Reader
	// asked and answered are the last query answered and its rows: the
	// engine asks again as other rows arrive.
	asked    string
	answered []Entry
}

// NewGenerators draws from random (crypto/rand.Reader).
func NewGenerators(random io.Reader) *Generators { return &Generators{random: random} }

// Spec implements Provider.
func (*Generators) Spec() Spec { return Spec{Section: SectionAnswer} }

// Concealed implements Concealed.
func (*Generators) Concealed() {}

func (*Generators) prefixes() []string { return []string{"uuid", "password"} }

// Answer implements Answerer.
func (g *Generators) Answer(query string) []Entry {
	_, isUUID := typedArg(query, uuidWord)
	length, isPassword := typedArg(query, passwordWord)
	if !isUUID && !isPassword {
		return nil
	}
	if query == g.asked {
		return g.answered
	}
	var rows []Entry
	switch {
	case isUUID:
		rows = g.uuid(query)
	default:
		rows = g.password(length)
	}
	g.asked, g.answered = query, rows
	return rows
}

func (g *Generators) uuid(query string) []Entry {
	if rest, _ := typedArg(query, uuidWord); rest != "" {
		return nil
	}
	id, err := uuidV4(g.random)
	if err != nil {
		log.Printf("launcher: generate a UUID: %v", err)
		return nil
	}
	return []Entry{textAnswer("generate:uuid", shelllocale.T("launcher-generated-uuid"), iconGenerate, id)}
}

func (g *Generators) password(typed string) []Entry {
	n := uint32(defaultPasswordLength)
	if typed != "" {
		var ok bool
		if n, ok = typedUint(typed); !ok {
			return nil
		}
	}
	length, err := generator.NewLength(int(n))
	if err != nil {
		return nil
	}
	pw, err := generator.Password{Length: length}.Generate(g.random)
	if err != nil {
		log.Printf("launcher: generate a password: %v", err)
		return nil
	}
	return []Entry{textAnswer("generate:password", shelllocale.T("launcher-generated-password", i18n.Int("length", int64(length.Int()))), iconGenerate, pw)}
}

// Actions implements Provider.
func (*Generators) Actions(e Entry) []Action { return textActions(e) }

// uuidV4 is a random UUID (RFC 9562 §5.4): 122 random bits, the version
// nibble 4 and the variant bits 10.
func uuidV4(random io.Reader) (string, error) {
	var b [16]byte
	if _, err := io.ReadFull(random, b[:]); err != nil {
		return "", fmt.Errorf("read 16 random bytes: %w", err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}
