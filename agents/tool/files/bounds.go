package files

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/gitignore"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/xdg"
)

// processes is where the kernel shows the environment and the memory of every
// program of the user, secrets among them.
const processes = kernfs.Proc

// Bounds is what the tools of a session read and write without a question.
type Bounds struct {
	// Root is the workspace.
	Root    string
	scratch string
	// home is empty when nobody can tell where it is.
	home string
	// private are the directories that programs keep settings and data in.
	private []string
}

// NewBounds is the bounds of a session at place, for the user of env.
func NewBounds(place tool.Place, env xdg.Env) Bounds {
	b := Bounds{Root: place.Root, scratch: real(place.Scratch)}
	if home, ok := env.Home(); ok {
		b.home = real(home)
	}
	for _, dir := range env.UserDirs() {
		b.private = append(b.private, real(dir))
	}
	return b
}

func real(dir string) string {
	if path, err := Resolve("", dir); err == nil {
		return path
	}
	return dir
}

// ReadEffect is what reading paths, with what is below them, is taken for: it
// is asked about where secrets are, those of other programs in memory and
// the user's own in the hidden entries of the home folder and where programs
// keep their settings and data.
func (b Bounds) ReadEffect(paths ...string) op.Effect {
	if slices.ContainsFunc(paths, b.secret) {
		return op.Destructive
	}
	return op.Read
}

func (b Bounds) secret(path string) bool {
	if related(processes, path) {
		return true
	}
	if b.scratch != "" && Within(b.scratch, path) {
		return false
	}
	if b.home == "" {
		return !Within(b.Root, path)
	}
	if Within(path, b.home) {
		return true
	}
	private := b.private
	if entry, ok := xdg.HiddenHome(path, b.home); ok {
		private = append(slices.Clone(private), entry)
	}
	return slices.ContainsFunc(private, func(dir string) bool {
		return related(dir, path) && (!Within(dir, b.Root) || !Within(b.Root, path))
	})
}

// related reports that one of two paths holds the other.
func related(a, b string) bool { return Within(a, b) || Within(b, a) }

// ReadClaim is that the paths are read.
func (b Bounds) ReadClaim(paths ...string) tool.Claim {
	return b.ReadClaimBy(RuleRead, paths...)
}

// ReadClaimBy is that the paths are read by what rule names, which is asked
// about each time where ReadEffect says so: what may read any file is not to
// read the secrets of the user too.
func (b Bounds) ReadClaimBy(rule string, paths ...string) tool.Claim {
	effect := b.ReadEffect(paths...)
	return tool.Claim{Rule: rule, Effect: effect, EachTime: effect != op.Read, Files: op.Files{Reads: paths}}
}

// WriteClaim is that a file is written, which is asked about outside the
// workspace, and each time where TouchesGit says so.
func (b Bounds) WriteClaim(path string) tool.Claim {
	kept := TouchesGit(path)
	effect := op.Write
	if kept || !Within(b.Root, path) {
		effect = op.Destructive
	}
	return tool.Claim{Rule: RuleWrite, Effect: effect, EachTime: kept, Files: op.Files{Changes: []string{path}}, Allows: locale.Text("agents-always-write")}
}

// InGit reports a path in what git keeps of a workspace: the configuration
// and the hooks there name programs that the next git command runs.
func InGit(path string) bool {
	return slices.Contains(strings.Split(path, string(filepath.Separator)), gitignore.Dir)
}

// mostWalked is how many entries of a directory are looked at before it is
// taken to hold what was looked for.
const mostWalked = 20_000

var errHeld = errors.New("held")

// TouchesGit reports a path that is in what git keeps, or a directory that
// holds such, as far as can be told.
func TouchesGit(path string) bool {
	if InGit(path) {
		return true
	}
	walked := 0
	err := filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
		walked++
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			return err
		case entry.Name() == gitignore.Dir || walked > mostWalked:
			return errHeld
		}
		return nil
	})
	return err != nil
}
