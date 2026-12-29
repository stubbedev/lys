// Package steer tells whether what a project has the agents start is still
// what the user allowed: by a digest of the files that decide what it does.
package steer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/files"
	"github.com/stubbedev/lys/ctl/op"
)

// Start is something the project has a tool start.
type Start struct {
	// Known is that the user let it start as it is now.
	Known bool
	// Digest is of all that decides what it does.
	Digest   string
	consents tool.Consents
	to       string
	now      func() (string, error)
}

// Plan is the start of to, all that decides what it does being in what
// digest gives.
func Plan(ctx context.Context, consents tool.Consents, to string, digest func() (string, error)) (Start, error) {
	s := Start{consents: consents, to: to, now: digest}
	var err error
	if s.Digest, err = digest(); err != nil {
		return Start{}, err
	}
	s.Known, err = consents.Consented(ctx, to, s.Digest)
	return s, err
}

// Claim is the claim of a call that needs it started: the user is asked
// whenever what they let start is another.
func (s Start) Claim(rule string) tool.Claim {
	if s.Known {
		return tool.Claim{Rule: rule, Effect: op.Read}
	}
	return tool.Claim{Rule: rule, Effect: op.Destructive, EachTime: true}
}

// Allowed records that the user let it start, once a call that claimed it
// runs. What changed while they were asked is not what they allowed.
func (s Start) Allowed(ctx context.Context) error {
	switch now, err := s.now(); {
	case err != nil:
		return err
	case now != s.Digest:
		return errors.New("what decides what is started changed since the user was asked; try again")
	case s.Known:
		return nil
	}
	return s.consents.Consent(ctx, s.to, s.Digest)
}

// Brought is what a project has started together, which the user lets start as
// Digest has it, by To.
type Brought struct {
	To, Digest string
	Things     []agentsapi.Brought
}

// Unread is what a project has in a file that cannot be read, which stands in
// for all that the file has.
func Unread(to string, thing agentsapi.Brought, why error) (Brought, error) {
	thing.Problem = why.Error()
	digest, err := Digest(thing.Problem, nil)
	return Brought{To: to, Digest: digest, Things: []agentsapi.Brought{thing}}, err
}

// maxFile is how large a file that is part of a digest may be.
const maxFile = 64 << 20

// Digest is of what, which says what is started, and of the files at paths.
// One that is not there counts as such.
func Digest(what string, paths []string) (string, error) {
	sum := sha256.New()
	fmt.Fprintf(sum, "%q\n", what)
	for _, path := range paths {
		held, err := digest(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("read %s, which decides what is started: %w", path, err)
		}
		fmt.Fprintf(sum, "%q %x\n", path, held)
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

func digest(path string) ([]byte, error) {
	info, err := os.Stat(path)
	switch {
	case err != nil:
		return nil, err
	case !info.Mode().IsRegular():
		return nil, errors.New("it is no regular file")
	case info.Size() > maxFile:
		return nil, fmt.Errorf("it is larger than %d bytes", maxFile)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, io.LimitReader(file, maxFile)); err != nil {
		return nil, err
	}
	return sum.Sum(nil), nil
}

// Upwards are the paths of names in dir and in each directory above it, up to
// top.
func Upwards(top, dir string, names []string) []string {
	var out []string
	for ; files.Within(top, dir); dir = filepath.Dir(dir) {
		for _, name := range names {
			out = append(out, filepath.Join(dir, name))
		}
		if dir == top {
			break
		}
	}
	return out
}

// OfProject reports a program that is part of the project at root, itself or
// through a link.
func OfProject(root, program string) (bool, error) {
	real, err := filepath.EvalSymlinks(program)
	if err != nil {
		return false, err
	}
	return files.Within(root, program) || files.Within(root, real), nil
}

// steers are the files of a project that decide what the programs run that
// others are started with, as npx and uvx are.
var steers = []string{
	"package.json", "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "bun.lock", ".npmrc", "node_modules/.package-lock.json",
	"pyproject.toml", "uv.lock", "deno.json", "deno.lock",
}

// Named are the files that the words of a command name from the directory
// dir, also as the value of a flag.
func Named(dir string, command []string) []string {
	var out []string
	for _, word := range command {
		if _, value, ok := strings.Cut(word, "="); ok && strings.HasPrefix(word, "-") {
			word = value
		}
		if !filepath.IsAbs(word) {
			word = filepath.Join(dir, word)
		}
		if info, err := os.Stat(word); err == nil && info.Mode().IsRegular() {
			out = append(out, word)
		}
	}
	return out
}

// Programs is the Digest of commands that are started in the project at root:
// of what, which says how, of the files they name, and of those of the
// project that decide what programs that start others run.
func Programs(what, root string, commands ...[]string) (string, error) {
	paths := Upwards(root, root, steers)
	for _, command := range commands {
		paths = append(paths, Named(root, command)...)
	}
	return Digest(what, paths)
}

// Shown is a command as the user is asked about it.
func Shown(command []string) string {
	words := make([]string, len(command))
	for i, word := range command {
		if words[i] = word; word == "" || strings.ContainsAny(word, " \t\r\n\"'\\") {
			words[i] = strconv.Quote(word)
		}
	}
	return strings.Join(words, " ")
}
