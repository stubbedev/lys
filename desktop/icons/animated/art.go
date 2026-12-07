package animated

import (
	"bytes"
	"context"
	"embed"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/desktop/icons"
)

// The art lys draws for its own animated icons is authored in Inkscape
// on Lucide's 24-pixel grid with Lucide's 2-pixel pen, one SVG per
// icon under art/, every shape a recipe uses named by its id. An id
// with a weight's suffix (pupil.bold) is the shape redrawn for that
// weight, where the heavier pen would crowd the regular drawing.
// ExportArt runs each through Inkscape - shapes to paths, and the
// clearance regions a recipe keeps other strokes out of - into
// art/export/, the plain SVG the recipes read; a test holds the
// committed exports to a fresh run.

//go:embed art/export/*.svg
var artExports embed.FS

const (
	artDir       = "art"
	artExportDir = "export"
	artGrid      = 24.0
	artPen       = 2.0
	artGap       = 1.5
	inkscapeTime = 2 * time.Minute
)

// artFile is one art source and the clearances its export carries.
type artFile struct {
	name       string
	clearances []clearance
}

// clearance is the region around some of an art file's shapes that
// another stroke drawn with them must stay out of, one per weight: the
// shapes' pen and a gap on each side, so two strokes never touch.
type clearance struct {
	name   string
	shapes []string
}

func artFiles() []artFile {
	return []artFile{
		{name: "idle-inhibit"},
		{name: "control-center"},
		{name: "treeman"},
		{name: "vpn-lock", clearances: []clearance{
			{name: "wifi-lock", shapes: []string{"wifi-lock-body", "wifi-lock-shackle"}},
			{name: "wired-lock", shapes: []string{"wired-lock-body", "wired-lock-shackle"}},
		}},
	}
}

func weightSuffix(w render.StrokeWeight) string {
	if w == render.StrokeRegular {
		return ""
	}
	return "." + w.String()
}

func clearanceID(c string, w render.StrokeWeight) string { return c + "-clearance-" + w.String() }

func (a artFile) actions(ids map[string]bool) string {
	acts := []string{"select-all:all", "object-to-path"}
	for _, c := range a.clearances {
		for _, w := range render.StrokeWeights() {
			shapes := make([]string, len(c.shapes))
			for i, s := range c.shapes {
				shapes[i] = s
				if ids[s+weightSuffix(w)] {
					shapes[i] = s + weightSuffix(w)
				}
			}
			reach := float64(artPen*w.Scale()) + artGap
			acts = append(acts,
				"select-by-id:"+strings.Join(shapes, ","),
				"duplicate",
				"object-set-property:stroke-width,"+strconv.FormatFloat(2*reach, 'f', -1, 64),
				"object-stroke-to-path",
				"selection-ungroup",
				"path-union",
				"object-set-attribute:id,"+clearanceID(c.name, w),
			)
		}
	}
	return strings.Join(acts, ";")
}

// ExportArt runs every art source under dir through inkscape into
// dir/export, each file replaced atomically.
func ExportArt(ctx context.Context, dir, inkscape string) error {
	for _, a := range artFiles() {
		data, err := a.export(ctx, dir, inkscape)
		if err != nil {
			return err
		}
		if err := atomicfile.WriteFile(filepath.Join(dir, artExportDir, a.name+".svg"), data, 0o644); err != nil {
			return fmt.Errorf("write the art export %s: %w", a.name, err)
		}
	}
	return nil
}

func (a artFile) export(ctx context.Context, dir, inkscape string) (exported []byte, err error) {
	src := filepath.Join(dir, a.name+".svg")
	data, err := os.ReadFile(src) //nolint:gosec // the art sources under the directory the caller names
	if err != nil {
		return nil, fmt.Errorf("read the art %s: %w", a.name, err)
	}
	ids, err := artIDs(data)
	if err != nil {
		return nil, fmt.Errorf("art %s: %w", a.name, err)
	}
	tmp, err := os.MkdirTemp("", "lys-art-")
	if err != nil {
		return nil, fmt.Errorf("export the art %s: %w", a.name, err)
	}
	defer func() {
		if rerr := os.RemoveAll(tmp); rerr != nil && err == nil {
			err = fmt.Errorf("remove the export directory of %s: %w", a.name, rerr)
		}
	}()
	out := filepath.Join(tmp, a.name+".svg")
	ctx, cancel := context.WithTimeout(ctx, inkscapeTime)
	defer cancel()
	args := []string{src, "--actions=" + a.actions(ids), "--export-plain-svg", "--export-filename=" + out}
	cmd := exec.CommandContext(ctx, inkscape, args...) //nolint:gosec // the inkscape the caller names, on the art sources, argv only
	cmd.Env = append(os.Environ(), "HOME="+tmp, "XDG_CONFIG_HOME="+tmp, "XDG_CACHE_HOME="+tmp)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err = cmd.Run(); err != nil {
		return nil, fmt.Errorf("inkscape %s: %w: %s", a.name, err, stderr.String())
	}
	exported, err = os.ReadFile(out) //nolint:gosec // the file inkscape wrote in its own temporary directory
	if err != nil {
		return nil, fmt.Errorf("inkscape wrote no export of %s: %w: %s", a.name, err, stderr.String())
	}
	return exported, nil
}

func artIDs(data []byte) (map[string]bool, error) {
	ids := map[string]bool{}
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return ids, nil
		}
		if err != nil {
			return nil, fmt.Errorf("parse: %w", err)
		}
		if t, ok := tok.(xml.StartElement); ok {
			for _, a := range t.Attr {
				if a.Name.Local == "id" && a.Name.Space == "" {
					ids[a.Value] = true
				}
			}
		}
	}
}

// artShapes reads an art export: each path by id, on the 16-pixel grid.
func artShapes(fsys fs.FS, name string) (map[string]sourceStroke, error) {
	file := path.Join(artDir, artExportDir, name+".svg")
	data, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, fmt.Errorf("read the art export %s: %w", file, err)
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	var groups []xml.StartElement
	shapes := map[string]sourceStroke{}
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return shapes, nil
		}
		if err != nil {
			return nil, fmt.Errorf("parse the art export %s: %w", file, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "g":
				if _, ok := attr(t, "transform"); ok {
					return nil, fmt.Errorf("art export %s: a group is transformed; apply the transform to its shapes", file)
				}
				groups = append(groups, t)
			case "path":
				id, ok := attr(t, "id")
				if !ok {
					return nil, fmt.Errorf("art export %s: a path has no id", file)
				}
				s, err := artShape(groups, t)
				if err != nil {
					return nil, fmt.Errorf("art export %s: #%s: %w", file, id, err)
				}
				shapes[id] = s
			}
		case xml.EndElement:
			if t.Name.Local == "g" {
				groups = groups[:len(groups)-1]
			}
		}
	}
}

func attr(t xml.StartElement, local string) (string, bool) {
	for _, a := range t.Attr {
		if a.Name.Local == local && a.Name.Space == "" {
			return a.Value, true
		}
	}
	return "", false
}

func artShape(groups []xml.StartElement, p xml.StartElement) (sourceStroke, error) {
	if _, ok := attr(p, "transform"); ok {
		return sourceStroke{}, errors.New("transformed; apply the transform to the path")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<svg xmlns='http://www.w3.org/2000/svg' width='%g' height='%g' viewBox='0 0 %g %g'>", artGrid, artGrid, artGrid, artGrid)
	for _, g := range groups {
		writeElement(&b, g, false)
	}
	writeElement(&b, p, true)
	for range groups {
		b.WriteString("</g>")
	}
	b.WriteString("</svg>")
	src, err := icons.ReadSource(b.String())
	if err != nil {
		return sourceStroke{}, err
	}
	if len(src) != 1 {
		return sourceStroke{}, fmt.Errorf("draws %d shapes, want one: a stroke or a fill", len(src))
	}
	s := sourceStroke{d: src[0].D}
	if pen := src[0].Stroke; pen != nil {
		s.width, s.cap, s.join, s.miter = pen.Width, pen.Cap, pen.Join, pen.Miter
	}
	return s, nil
}

func writeElement(b *strings.Builder, t xml.StartElement, closed bool) {
	b.WriteString("<" + t.Name.Local)
	for _, a := range t.Attr {
		if a.Name.Space != "" || a.Name.Local == "id" {
			continue
		}
		var v bytes.Buffer
		_ = xml.EscapeText(&v, []byte(a.Value))
		fmt.Fprintf(b, " %s=\"%s\"", a.Name.Local, v.String())
	}
	if closed {
		b.WriteString("/>")
		return
	}
	b.WriteString(">")
}

func (s *Sources) artShape(art, id string, w render.StrokeWeight) (sourceStroke, error) {
	shapes, ok := s.art[art]
	if !ok {
		var err error
		if shapes, err = artShapes(s.artFS, art); err != nil {
			return sourceStroke{}, err
		}
		s.art[art] = shapes
	}
	if got, ok := shapes[id+weightSuffix(w)]; ok {
		return got, nil
	}
	got, ok := shapes[id]
	if !ok {
		return sourceStroke{}, fmt.Errorf("art %s has no shape #%s", art, id)
	}
	return got, nil
}

func (s *Sources) weighted(art, id string) (bool, error) {
	if _, err := s.artShape(art, id, render.StrokeRegular); err != nil {
		return false, err
	}
	return slices.ContainsFunc(render.StrokeWeights(), func(w render.StrokeWeight) bool {
		_, ok := s.art[art][id+weightSuffix(w)]
		return w != render.StrokeRegular && ok
	}), nil
}
