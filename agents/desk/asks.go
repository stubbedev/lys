package desk

import (
	"errors"
	"path/filepath"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/xdg"
)

// SettleTime is how long a question cannot be answered after it came, so that a
// press that was meant for what stood there before does not.
const SettleTime = 700 * time.Millisecond

// alwaysMessages name the answer that allows something from now on, by for whom
// it does.
var alwaysMessages = map[agentsapi.Extent]string{
	agentsapi.ExtentProject: "agents-always-project",
	agentsapi.ExtentAgent:   "agents-always-agent",
	agentsapi.ExtentPeer:    "agents-always-peer",
	agentsapi.ExtentCopy:    "agents-always-peer",
}

// AnswerName is what the answer d to a is called.
func AnswerName(a agentsapi.Approval, d agentsapi.Decision) string {
	message := alwaysMessages[a.Extent]
	switch d {
	case agentsapi.AllowOnce:
		message = "agents-once"
	case agentsapi.Deny:
		message = "agents-deny"
	}
	return locale.T().Get(message)
}

// AskedBy tells who asks, when that is not the session itself.
func AskedBy(by *agentsapi.Asker, peer *agentsapi.Peer) []string {
	t := locale.T()
	var out []string
	if by != nil {
		out = append(out, t.Get("agents-asked-by", i18n.Str("agent", by.Title)))
	}
	if peer != nil {
		out = append(out, t.Get("agents-asked-for", i18n.Str("session", peer.Title)))
	}
	return out
}

// AskedAbout is the question whether a call of the session s may run.
func (p *Projects) AskedAbout(s agentsapi.Session, a agentsapi.Approval, home string) string {
	t := locale.T()
	switch {
	case a.Detail.Command != "":
		return t.Get("agents-ask-run")
	case a.Detail.Path != "":
		return t.Get("agents-ask-change", i18n.Str("path", p.Short(s, a.Detail.Path, home)))
	}
	return t.Get("agents-ask-do")
}

// Does is what a call that asks would do, all of it, for an answer where the
// session is not shown: a command, with the folder it runs in, or what it does
// in words. A change to a file is not ok, as only the session shows it.
func Does(a agentsapi.Approval, home string) (does, in string, ok bool) {
	switch d := a.Detail; {
	case d.Path != "" || d.Diff != "":
		return "", "", false
	case d.Command != "":
		return d.Command, InFolder(d.Dir, home), true
	}
	return a.Action, "", a.Action != ""
}

// InFolder says in which folder a command runs.
func InFolder(dir, home string) string {
	return locale.T().Get("agents-ask-folder", i18n.Str("folder", xdg.CollapseHome(dir, home)))
}

// WorksIn is the folder that the paths of a session are told from, "" for a
// project that is not known.
func (p *Projects) WorksIn(s agentsapi.Session) string {
	if s.Worktree != nil {
		return s.Worktree.Root
	}
	if in := p.Of(s.Workspace); in != nil {
		return in.Root
	}
	return ""
}

// NameOf is what the project of a session is called, "" for one that is not
// known.
func (p *Projects) NameOf(s agentsapi.Session) string {
	if in := p.Of(s.Workspace); in != nil {
		return p.Name(in)
	}
	return ""
}

// Short is path as a session tells it: from its folder on, or from home.
func (p *Projects) Short(s agentsapi.Session, path, home string) string {
	if short, ok := Within(p.WorksIn(s), filepath.Clean(path)); ok {
		return short
	}
	return xdg.CollapseHome(path, home)
}

// WhyNotCopy is the message for what was refused about a copy, message unless
// the session works.
func WhyNotCopy(message string, err error) string {
	if errors.Is(err, agentsapi.ErrBusy) {
		return "agents-copy-busy"
	}
	return message
}

// NoDifference says why there is none to show of a change to a file.
func NoDifference(d agentsapi.Detail) string {
	message := "agents-diff-none"
	if d.Added > 0 || d.Removed > 0 {
		message = "agents-diff-large"
	}
	return locale.T().Get(message, i18n.Int("added", int64(d.Added)), i18n.Int("removed", int64(d.Removed)))
}

// OnlyIn is some of what is only in the copy of a session: Says tells what
// Names are.
type OnlyIn struct {
	Says  string
	Names []string
}

// OnlyInCopy is what would be lost with a copy.
func OnlyInCopy(held agentsapi.Copy) []OnlyIn {
	var out []OnlyIn
	for _, part := range []struct {
		message string
		names   []string
	}{
		{"agents-copy-files", held.Files}, {"agents-copy-commits", held.Commits}, {"agents-copy-ignored", held.Ignored},
	} {
		if len(part.names) > 0 {
			out = append(out, OnlyIn{Says: locale.T().Get(part.message, i18n.Int("count", int64(len(part.names)))), Names: part.names})
		}
	}
	return out
}
