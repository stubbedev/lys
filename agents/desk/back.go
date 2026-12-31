package desk

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/xdg"
)

// beginningLen is how much of a prompt names it.
const beginningLen = 60

// Prompts are what the user said in a session, the first first.
func Prompts(v *agentsapi.View) []agentsapi.Message {
	return slices.DeleteFunc(slices.Clone(v.Messages), func(m agentsapi.Message) bool { return m.Kind != agentsapi.KindPrompt })
}

// Rested reports a session that something was said in, and in which nothing goes
// on that would have to end first.
func Rested(v *agentsapi.View) bool {
	return v.Turn == nil && len(v.Queue) == 0 && len(Prompts(v)) > 0
}

// WentBack reports a session that went back and was not worked in since.
func WentBack(v *agentsapi.View) bool { return v.Turn == nil && v.Session.Undo != 0 }

// Beginning is how a prompt goes by in one line.
func Beginning(m agentsapi.Message) string {
	text := []rune(strings.Join(strings.Fields(m.Text()), " "))
	switch {
	case len(text) == 0:
		return locale.T().Get("agents-only-files")
	case len(text) > beginningLen:
		return string(text[:beginningLen-1]) + "…"
	}
	return string(text)
}

// Restoring are what can be put back, with what each is called.
var Restoring = []struct {
	What    agentsapi.Restores
	Message string
}{
	{agentsapi.RestoreBoth, "agents-back-both"},
	{agentsapi.RestoreConversation, "agents-back-conversation"},
	{agentsapi.RestoreFiles, "agents-back-files"},
}

var fileMessages = map[agentsapi.FileChangeKind]string{
	agentsapi.FileCreated: "agents-back-created",
	agentsapi.FileChanged: "agents-back-changed",
	agentsapi.FileDeleted: "agents-back-deleted",
}

// Returning is what going back does to the files of a project.
type Returning struct {
	// Says sums it up. Minds tells of those that somebody else than the session
	// wrote last, "" for none.
	Says, Minds string
	// Files are what happens to each, those that somebody else wrote first.
	Files []string
}

// ReturningFiles tells what going back does to the files, naming no more than
// most.
func ReturningFiles(past agentsapi.Past, most int) Returning {
	t := locale.T()
	switch {
	case !past.Kept:
		return Returning{Says: t.Get("agents-back-not-kept")}
	case past.Count == 0:
		return Returning{Says: t.Get("agents-back-same")}
	}
	out := Returning{Says: t.Get("agents-back-count", i18n.Int("count", int64(past.Count)))}
	if past.Others > 0 {
		out.Minds = t.Get("agents-back-others", i18n.Int("count", int64(past.Others)))
	}
	named := past.Changes[:min(len(past.Changes), most)]
	for _, f := range named {
		line := t.Get(fileMessages[f.Change], i18n.Str("path", f.Path))
		if f.By == agentsapi.WriterOther {
			line = t.Get("agents-back-by-other", i18n.Str("change", line))
		}
		out.Files = append(out.Files, line)
	}
	if more := past.Count - len(named); more > 0 {
		out.Files = append(out.Files, t.Get("agents-back-more", i18n.Int("count", int64(more))))
	}
	return out
}

// Irrevocable are the commands that ran in a session from a prompt on, and the
// files outside of root that it changed.
func Irrevocable(now *agentsapi.View, from agentsapi.MessageID, root, home string) []string {
	var out []string
	add := func(line string) {
		if line != "" && !slices.Contains(out, line) {
			out = append(out, line)
		}
	}
	for _, m := range now.Messages {
		if m.ID < from {
			continue
		}
		for _, p := range m.Parts {
			var d agentsapi.Detail
			switch p := p.(type) {
			case agentsapi.Ran:
				d = Ran(p).Result.Detail
			case agentsapi.Result:
				d = p.Detail
			default:
				continue
			}
			switch _, inside := Within(root, d.Path); {
			case d.Exit != nil || d.Job != "":
				first, _, _ := strings.Cut(d.Action, "\n")
				add(first)
			case filepath.IsAbs(d.Path) && !inside && (d.Added > 0 || d.Removed > 0):
				add(xdg.CollapseHome(d.Path, home))
			}
		}
	}
	return out
}

// WhyNotBack is the message for a going back that failed with err.
func WhyNotBack(err error) string {
	if errors.Is(err, agentsapi.ErrBusy) {
		return "agents-back-busy"
	}
	return "agents-back-failed"
}

// LeftAlone tells of files that were not put back, as somebody wrote them in
// the meantime, "" when there are none.
func LeftAlone(r agentsapi.Rewound) string {
	if len(r.Left) == 0 {
		return ""
	}
	return locale.T().Get("agents-back-left", i18n.Int("count", int64(len(r.Left))), i18n.Str("files", strings.Join(r.Left, ", ")))
}
