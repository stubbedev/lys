package accountsfile

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/lib/atomicfile"
)

// formerKeys are the keys of an account that have another name now, and what
// their values are under it.
var formerKeys = map[string]struct {
	now   string
	value func(string) (string, error)
}{
	"oauth": {"provider", asItIs},
	"poll":  {"poll-minutes", wholeMinutes},
}

func asItIs(value string) (string, error) { return value, nil }

func wholeMinutes(duration string) (string, error) {
	d, err := time.ParseDuration(duration)
	if err != nil || d <= 0 {
		return "", errors.New("want a whole number of minutes")
	}
	return strconv.Itoa(int(minutesOf(min(d, MaxPoll)))), nil
}

// Renamed is a line of the file with a former key, and what took its place.
type Renamed struct {
	Line    int
	Was, Is string
}

func (r Renamed) String() string { return fmt.Sprintf("line %d: %s, was %s", r.Line, r.Is, r.Was) }

// rename is data with the former keys of its accounts under their new names,
// and otherwise untouched.
func rename(data []byte) (current []byte, renamed []Renamed, err error) {
	var file struct {
		Accounts []yaml.Node `yaml:"accounts"`
	}
	if err := yaml.Unmarshal(data, &file); err != nil {
		return nil, nil, fmt.Errorf("read the accounts: %w", err)
	}
	lines := bytes.SplitAfter(data, []byte("\n"))
	for _, account := range slices.Backward(file.Accounts) {
		if account.Kind != yaml.MappingNode {
			continue
		}
		for i := len(account.Content) - 2; i >= 0; i -= 2 {
			key, value := account.Content[i], account.Content[i+1]
			former, ok := formerKeys[key.Value]
			if !ok {
				continue
			}
			r := Renamed{Line: key.Line, Was: key.Value + ": " + value.Value, Is: former.now + ":"}
			if value.Tag != nullTag {
				is, err := former.value(value.Value)
				if err != nil {
					return nil, nil, fmt.Errorf("line %d: %s is %s now: %w", r.Line, r.Was, former.now, err)
				}
				r.Is += " " + is
				if !replace(lines, value, is) {
					return nil, nil, r.byHand()
				}
			}
			if !replace(lines, key, former.now) {
				return nil, nil, r.byHand()
			}
			renamed = append(renamed, r)
		}
	}
	slices.Reverse(renamed)
	return bytes.Join(lines, nil), renamed, nil
}

const nullTag = "!!null"

func (r Renamed) byHand() error {
	return fmt.Errorf("line %d: write %s in place of %s", r.Line, r.Is, r.Was)
}

// replace puts text in the place of a scalar that is written on one line as
// it reads, and reports whether n is one. What comes before n on its line
// stays where it is.
func replace(lines [][]byte, n *yaml.Node, text string) bool {
	if n.Kind != yaml.ScalarNode {
		return false
	}
	written := n.Value
	switch n.Style {
	case yaml.SingleQuotedStyle:
		written = "'" + written + "'"
	case yaml.DoubleQuotedStyle:
		written = `"` + written + `"`
	}
	line := lines[n.Line-1]
	at := columnOf(line, n.Column)
	if !bytes.HasPrefix(line[at:], []byte(written)) {
		return false
	}
	lines[n.Line-1] = slices.Concat(line[:at], []byte(text), line[at+len(written):])
	return true
}

// columnOf is where in line the character of a column is, both counted from
// the left, the column from 1.
func columnOf(line []byte, column int) int {
	at := 0
	for range column - 1 {
		_, size := utf8.DecodeRune(line[at:])
		at += size
	}
	return at
}

// RenameKeys writes the file with the names its keys have now in place of
// former ones, once, and says which. A link, or a file in a linked directory,
// belongs to whoever made it: it stays, is read as if it had the new names, and
// the error says which with accountsapi.ErrLinked. A file that somebody writes
// meanwhile stays too.
func (s Store) RenameKeys() ([]Renamed, error) {
	path, data, err := s.read()
	if err != nil {
		return nil, err
	}
	current, renamed, err := rename(data)
	if err != nil || len(renamed) == 0 {
		return nil, err
	}
	link, err := linkTo(path)
	if err != nil {
		return nil, err
	}
	if link != "" {
		return nil, accountsapi.ErrLinked.Errorf("%s is a link; change it where it is made: %v", link, renamed)
	}
	replaced, err := atomicfile.ReplaceFile(path, data, current)
	if err != nil || !replaced {
		return nil, err
	}
	return renamed, nil
}
