package richtext

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

// The letters that may begin an address or a mark, and begin none, do not make
// a copy of the paragraph so far each.
func TestReadingAParagraphDoesNotCopyItForEveryWord(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	read := func(words int) float64 {
		src := strings.Repeat("this h!s hardly has the a_b ", words)
		return testbuild.AllocsPerRun(20, func() { ReadMarkdown(src) })
	}
	few, many := read(1), read(500)
	if many > few+10 {
		t.Errorf("500 times the words take %v allocations to read, and once %v", many, few)
	}
}
