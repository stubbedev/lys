package desk

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/gitignore"
	"github.com/stubbedev/lys/lib/text"
)

const (
	// mostOffers is how many commands or files are offered at a time.
	mostOffers = 8
	// mostFiles is how many files of a project are looked through.
	mostFiles = 20000
)

// Word is one that something can be offered for: where it begins in its line,
// the mark it begins with and what follows that up to the caret.
type Word struct {
	Line, From int
	Mark, Rest string
}

// WordAt is the word before the caret, false for one that nothing is offered
// for.
func WordAt(written string, line, col int) (Word, bool) {
	lines := strings.Split(written, "\n")
	if line >= len(lines) {
		return Word{}, false
	}
	before := []rune(lines[line])
	before = before[:min(col, len(before))]
	from := len(before)
	for from > 0 && !unicode.IsSpace(before[from-1]) {
		from--
	}
	said := string(before[from:])
	for _, mark := range []string{CommandMark, FileMark} {
		if rest, ok := strings.CutPrefix(said, mark); ok && (mark == FileMark || line == 0 && from == 0) {
			return Word{Line: line, From: from, Mark: mark, Rest: rest}, true
		}
	}
	return Word{}, false
}

// Place is where the word stands, whatever follows its mark.
func (w Word) Place() Word { return Word{Line: w.Line, From: w.From, Mark: w.Mark} }

// Offer is a command or a file that a word may become.
type Offer struct {
	Name, Label, Detail string
	// Problem is that it cannot be taken, which Detail tells why.
	Problem bool
}

// BestOffers are those of all that words mean most likely.
func BestOffers(all []Offer, words string) []Offer {
	return text.FuzzyBest(all, words, mostOffers, func(o Offer) string { return o.Name })
}

// CommandOffers offers commands.
func CommandOffers(known []agentsapi.Command) []Offer {
	out := make([]Offer, len(known))
	for i, one := range known {
		name := spelled(one.ID, known)
		out[i] = Offer{
			Name: name, Label: strings.TrimSpace(CommandMark + name + " " + one.Hint),
			Detail: cmp.Or(one.Problem, one.Description), Problem: one.Problem != "",
		}
	}
	return out
}

// FileOffers offers files by their paths.
func FileOffers(paths []string) []Offer {
	out := make([]Offer, len(paths))
	for i, path := range paths {
		out[i] = Offer{Name: path, Label: path}
	}
	return out
}

var errEnough = errors.New("enough files")

// FilesOf are the files of the project at root by their paths in it, without
// those that git ignores.
func FilesOf(ctx context.Context, root string) ([]string, error) {
	var out []string
	err := gitignore.Walk(ctx, root, gitignore.Tracked, func(path string) error {
		if len(out) == mostFiles {
			return errEnough
		}
		in, err := filepath.Rel(root, path)
		out = append(out, in)
		return err
	}, func(string) {})
	if errors.Is(err, errEnough) {
		err = nil
	}
	return out, err
}

// Within is path from root on, false for one that is not in it.
func Within(root, path string) (string, bool) {
	if root == "" {
		return "", false
	}
	in, err := filepath.Rel(root, path)
	return in, err == nil && filepath.IsLocal(in)
}

// Named is how a prompt names the file at path.
func Named(root, path string) string {
	if in, ok := Within(root, path); ok {
		return FileMark + in
	}
	return path
}
