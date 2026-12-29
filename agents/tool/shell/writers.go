package shell

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/files"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/i18n"
)

// writer is a program that changes the files it is given. One that is told
// more than its grammar holds is asked about each time, as what it changes is
// then not known.
type writer struct {
	grammar
	touches func(at place, given said) (touched, bool)
}

// touched is the files that a program reads and changes, by absolute paths
// whose links were not followed yet.
type touched struct{ reads, changes []string }

const (
	intoFlag  = "-t"
	intoLong  = "--target-directory"
	asIsFlag  = "-T"
	asIsLong  = "--no-target-directory"
	placing   = " -t= -T -v --target-directory= --no-target-directory --verbose"
	ownership = "-c -f -v -h -R -H -P --changes --silent --quiet --verbose --from= --dereference --no-dereference --recursive --preserve-root"
)

// writers are held to the manual of GNU coreutils, and gofmt to its own. Left out are flags that
// name one more file to write, as those for backups, and that follow links
// below a directory. None takes a wildcard.
var writers = map[string]writer{
	"chgrp": changer(afterFirst, ownership),
	"chmod": changer(afterFirst, "-c -f -v -R --changes --silent --quiet --verbose --recursive --preserve-root"),
	"chown": changer(afterFirst, ownership),
	"cp": changer(copied, placing, "-a -d -f -i -H -L -n -P -p -R -r -u -x --archive --force --interactive --dereference --no-clobber --no-dereference --preserve? "+
		"--recursive --reflink? --remove-destination --strip-trailing-slashes --update? --one-file-system --sparse="),
	"gofmt":    {style: expression, flags: flagsOf(gofmtShows, "-w"), most: many, fixed: true, touches: everyOne},
	"ln":       changer(linked, placing, "-f -i -L -P -r -s --force --interactive --logical --physical --relative --symbolic"),
	"mkdir":    changer(everyOne, "-m= -p -v --mode= --parents --verbose"),
	"mktemp":   changer(everyOne, "-d -q -u --directory --quiet --dry-run"),
	"mv":       changer(moved, placing, "-f -i -n -u --force --interactive --no-clobber --strip-trailing-slashes --update?"),
	"rm":       changer(everyOne, "-d -f -i -I -r -R -v --dir --force --interactive? --one-file-system --preserve-root? --recursive --verbose"),
	"rmdir":    changer(everyOne, "-p -v --ignore-fail-on-non-empty --parents --verbose"),
	"tee":      changer(everyOne, "-a -i -p --append --ignore-interrupts --output-error?"),
	"touch":    changer(everyOne, "-a -c -d= -f -h -m -r< -t= --date= --no-create --no-dereference --reference< --time="),
	"truncate": changer(everyOne, "-c -o -r< -s= --no-create --io-blocks --reference< --size="),
}

func changer(touches func(place, said) (touched, bool), flags ...string) writer {
	return writer{flags: flagsOf(flags...), most: many, fixed: true, touches: touches}
}

// under is names from dir. Links on the way are left for later.
func under(dir string, names ...string) []string {
	out := make([]string, len(names))
	for i, name := range names {
		if out[i] = filepath.Clean(name); !filepath.IsAbs(name) {
			out[i] = filepath.Join(dir, name)
		}
	}
	return out
}

func everyOne(at place, given said) (touched, bool) {
	return touched{reads: under(at.dir, given.reads...), changes: under(at.dir, given.names()...)}, !slices.Contains(given.names(), "")
}

// afterFirst is for a program whose first operand says how to change the
// others.
func afterFirst(at place, given said) (touched, bool) {
	names := given.names()
	if len(names) < 2 {
		return touched{}, false
	}
	return touched{changes: under(at.dir, names[1:]...)}, !slices.Contains(names, "")
}

func copied(at place, given said) (touched, bool) {
	p, ok := at.placed(given)
	return touched{reads: under(at.dir, p.sources...), changes: p.targets}, ok
}

func moved(at place, given said) (touched, bool) {
	p, ok := at.placed(given)
	return touched{changes: slices.Concat(under(at.dir, p.sources...), p.targets)}, ok
}

// linked counts what a link leads to as changed: whoever writes to the link
// writes there.
func linked(at place, given said) (touched, bool) {
	if len(given.operands) == 1 && !given.has(intoFlag, intoLong) {
		given.operands = append(slices.Clone(given.operands), word{text: ".", glob: -1})
	}
	p, ok := at.placed(given)
	if !ok {
		return touched{}, false
	}
	from := at.dir
	if given.has("-s", "--symbolic") && !given.has("-r", "--relative") {
		from = filepath.Dir(p.targets[0])
	}
	return touched{changes: slices.Concat(under(from, p.sources...), p.targets)}, true
}

// placement is what cp, mv and ln put somewhere, and the path that each gets.
type placement struct{ sources, targets []string }

func (at place) placed(given said) (placement, bool) {
	names := given.names()
	into, inside := given.flag(intoFlag, intoLong)
	if !inside {
		if len(names) < 2 {
			return placement{}, false
		}
		names, into = names[:len(names)-1], names[len(names)-1]
	}
	if into == "" || len(names) == 0 || slices.Contains(names, "") {
		return placement{}, false
	}
	target := under(at.dir, into)[0]
	if !inside && !given.has(asIsFlag, asIsLong) {
		info, err := os.Stat(target)
		inside = err == nil && info.IsDir() || into[len(into)-1] == '/' || len(names) > 1
	}
	if !inside {
		return placement{names, []string{target}}, true
	}
	targets := make([]string, len(names))
	for i, name := range names {
		if base := filepath.Base(name); base == ".." {
			targets[i] = target
		} else {
			targets[i] = filepath.Join(target, base)
		}
	}
	return placement{names, targets}, true
}

// writes is the claim of a program that changes files.
func (at place) writes(w writer, name string, args []word) tool.Claim {
	claim := tool.Claim{Rule: ruleOf(name), Effect: op.Destructive, EachTime: true, Allows: locale.Text("agents-always-files", i18n.Str("command", name))}
	given, ok := w.read(args)
	if !ok {
		return claim
	}
	named, ok := w.touches(at, given)
	if !ok {
		return claim
	}
	if claim.Files.Reads, ok = followed(named.reads); !ok {
		return claim
	}
	if claim.Files.Changes, ok = followed(named.changes); !ok {
		return claim
	}
	all := slices.Concat(named.reads, named.changes, claim.Files.Reads, claim.Files.Changes)
	slices.Sort(all)
	claim.EachTime = at.ReadEffect(claim.Files.Reads...) != op.Read || slices.ContainsFunc(slices.Compact(all), files.TouchesGit)
	return claim
}

// followed is the files that paths lead to, false when that cannot be told.
func followed(paths []string) ([]string, bool) {
	var out []string
	for _, path := range paths {
		real, err := files.Resolve("", path)
		if err != nil {
			return nil, false
		}
		out = append(out, real)
	}
	slices.Sort(out)
	return slices.Compact(out), true
}
