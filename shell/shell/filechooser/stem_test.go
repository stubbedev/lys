package filechooser

import (
	"testing"

	"github.com/stubbedev/lys/shell/service/filechooseripc"
)

func TestTypingReplacesASaveNameUpToItsExtension(t *testing.T) {
	hs := newHarness(t, "")
	got := hs.ask(t, func() []string {
		return hs.c.Save(testCaller, filechooseripc.SaveRequest{Title: "Save", CurrentName: "a.txt", CurrentFolder: hs.root}).URIs
	})
	for name, want := range map[string]string{
		"report.pdf":   "report",
		"my नोट.txt":   "my नोट",
		"a😀क.txt":      "a😀क",
		"e\u0301t.txt": "e\u0301t",
		"नोट":          "नोट",
		".profile":     ".profile",
	} {
		hs.do(func() {
			hs.c.name.SetText(name)
			selectStem(hs.c.name)
			if got, _ := hs.c.name.SelectedText(); got != want {
				t.Errorf("%q has %q selected, want %q", name, got, want)
			}
		})
	}
	hs.click(t, "Cancel")
	answer(t, got)
}
