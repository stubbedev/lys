package files

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/checkpoint"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/lib/filemagic"
	"github.com/stubbedev/lys/mcp"
)

const (
	defaultLines = 200
	maxLine      = 2_000
	maxSection   = 200 << 10
	maxEntries   = 200
	// maxRead is the largest file that is read at all.
	maxRead    = 64 << 20
	maxPicture = 5 << 20
	// binaryHead is how far into a file a zero byte marks it as no text.
	binaryHead = 8_000
)

type readArgs struct {
	Path   string `json:"file_path" doc:"The file or directory, absolute or from the workspace."`
	Offset int    `json:"offset,omitempty" doc:"How many lines to skip."`
	Limit  int    `json:"limit,omitempty" doc:"How many lines to read; 200 unless given."`
}

func (f files) read() tool.Tool {
	return tool.Define(tool.Spec{
		Name: "read", Description: "Read a file with its lines numbered, look at a picture, or list a directory. " +
			"The numbers are not part of the file. Read a file before you edit it.",
		Parallel: true, Repeatable: true, Public: mcp.Public{Arguments: []string{"file_path", "offset", "limit"}},
	}, func(_ context.Context, args readArgs) (tool.Plan, error) {
		path, err := f.resolve(args.Path)
		switch {
		case err != nil:
			return tool.Plan{}, err
		case args.Offset < 0 || args.Limit < 0:
			return tool.Plan{}, errors.New("offset and limit cannot be negative")
		case args.Limit == 0:
			args.Limit = defaultLines
		}
		return tool.Plan{Action: f.act("agents-read", path), Claims: []tool.Claim{f.bounds.ReadClaim(path)}, Run: func(ctx context.Context, _ func(string)) (tool.Output, error) {
			out, err := f.look(ctx, path, args)
			out.Detail.Path = path
			return out, err
		}}, nil
	})
}

func (f files) look(ctx context.Context, path string, args readArgs) (tool.Output, error) {
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return tool.Output{}, f.missing(path)
	case err != nil:
		return tool.Output{}, err
	case info.IsDir():
		return f.list(path)
	}
	data, err := load(path)
	if err != nil {
		return tool.Output{}, err
	}
	if kind, ok := filemagic.Picture(data); ok {
		return f.picture(path, kind, data)
	}
	if err := isText(path, data); err != nil {
		return tool.Output{}, err
	}
	if err := f.place.Host.SetSeen(ctx, path, checkpoint.Digest(data)); err != nil {
		return tool.Output{}, err
	}
	return tool.Output{Text: section(string(data), args.Offset, args.Limit)}, nil
}

// load reads a regular file whole.
func load(path string) ([]byte, error) {
	info, err := os.Stat(path)
	switch {
	case err != nil:
		return nil, err
	case !info.Mode().IsRegular():
		return nil, fmt.Errorf("%s is no regular file", path)
	case info.Size() > maxRead:
		return nil, fmt.Errorf("%s holds %d bytes, more than the %d this reads; take a part of it with the shell", path, info.Size(), maxRead)
	}
	return os.ReadFile(path)
}

// Text is what the text file at path holds.
func Text(path string) (string, error) {
	data, err := load(path)
	if err == nil {
		err = isText(path, data)
	}
	return string(data), err
}

func binary(data []byte) bool {
	return bytes.IndexByte(data[:min(len(data), binaryHead)], 0) >= 0
}

func isText(path string, data []byte) error {
	if binary(data) || !utf8.Valid(data) {
		return fmt.Errorf("%s is no UTF-8 text but %s", path, http.DetectContentType(data))
	}
	return nil
}

func (f files) picture(path, kind string, data []byte) (tool.Output, error) {
	file := agentsapi.File{Name: filepath.Base(path), MIME: kind, Data: data}
	switch {
	case f.place.Host.Blind():
		return tool.Output{}, fmt.Errorf("%s is a picture, and the model of this session reads none", path)
	case !model.IsPicture(file):
		return tool.Output{}, fmt.Errorf("%s is a picture of the type %s, which models do not read", path, kind)
	case len(data) > maxPicture:
		return tool.Output{}, fmt.Errorf("%s holds %d bytes, more than the %d a picture may have", path, len(data), maxPicture)
	}
	return tool.Output{Text: "The picture " + f.shown(path) + ":", Files: []agentsapi.File{file}}, nil
}

// section is the lines of text from offset on, numbered.
func section(text string, offset, limit int) string {
	lines := splitLines(text)
	if len(lines) == 0 {
		return "The file is empty."
	}
	if offset >= len(lines) {
		return fmt.Sprintf("The file has only %s.", count(len(lines), "line"))
	}
	var out strings.Builder
	at := offset
	for ; at < min(len(lines), offset+limit) && out.Len() < maxSection; at++ {
		fmt.Fprintf(&out, "%6d\t%s\n", at+1, shorten(strings.TrimSuffix(lines[at], "\r"), maxLine))
	}
	if rest := len(lines) - at; rest > 0 {
		fmt.Fprintf(&out, "\n[%s more; go on with offset %d.]", count(rest, "line"), at)
	}
	return out.String()
}

// splitLines is the lines of text without their ends.
func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// shorten cuts a line to most characters.
func shorten(line string, most int) string {
	if utf8.RuneCountInString(line) <= most {
		return line
	}
	runes := []rune(line)
	return fmt.Sprintf("%s… [%d characters in all]", string(runes[:most]), len(runes))
}

func (f files) list(dir string) (tool.Output, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return tool.Output{}, err
	}
	if len(entries) == 0 {
		return tool.Output{Text: "The directory is empty."}, nil
	}
	var out strings.Builder
	for _, e := range entries[:min(len(entries), maxEntries)] {
		out.WriteString(e.Name())
		switch {
		case e.IsDir():
			out.WriteByte('/')
		case e.Type()&fs.ModeSymlink != 0:
			out.WriteByte('@')
		}
		out.WriteByte('\n')
	}
	if rest := len(entries) - maxEntries; rest > 0 {
		fmt.Fprintf(&out, "\n[%d more]", rest)
	}
	return tool.Output{Text: out.String()}, nil
}

const maxSimilar = 5

// missing is the error for a file there is not, with those that have a name
// like it.
func (f files) missing(path string) error {
	err := fmt.Errorf("there is no %s", f.shown(path))
	entries, dir := os.ReadDir(filepath.Dir(path))
	if dir != nil {
		return err
	}
	base := strings.ToLower(filepath.Base(path))
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	var like []string
	for _, e := range entries {
		name := strings.ToLower(e.Name())
		if name == base || len(stem) > 2 && strings.Contains(name, stem) || len(name) > 2 && strings.Contains(base, name) {
			like = append(like, e.Name())
		}
	}
	if len(like) == 0 {
		return err
	}
	slices.Sort(like)
	return fmt.Errorf("%w; beside it there is %s", err, strings.Join(like[:min(len(like), maxSimilar)], ", "))
}
