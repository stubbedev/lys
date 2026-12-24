package animated

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/icons"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"
)

// The art lys draws for its own animated icons is authored in Inkscape
// on Lucide's 24-pixel grid with Lucide's 2-pixel pen, one SVG per
// icon under art/, every shape a recipe uses named by its id. An id
// with a weight's suffix (pupil.bold) is the shape redrawn for that
// weight, where the heavier pen would crowd the regular drawing.
// ExportArt runs each through Inkscape - shapes to paths, and the
// clearance regions a recipe keeps other strokes out of - into
// art/export/, the plain SVG the recipes read, and stamps each export
// with digests of the source and actions it was made from and of the
// bytes it holds. A test holds the committed exports to their stamps:
// Inkscape's path operations round differently on each architecture,
// so a fresh run reproduces an export only on the machine it was made
// on.

//go:embed art/export/*.svg art/export/stamps
var artExports embed.FS

const (
	artDir       = "art"
	artExportDir = "export"
	artStamps    = "stamps"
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
// dir/export and stamps the exports, each file replaced atomically.
func ExportArt(ctx context.Context, dir, inkscape string) error {
	stamps := make([]artStamp, 0, len(artFiles()))
	for _, a := range artFiles() {
		data, inputs, err := a.export(ctx, dir, inkscape)
		if err != nil {
			return err
		}
		if err := atomicfile.WriteFile(filepath.Join(dir, artExportDir, a.name+".svg"), data, 0o644); err != nil {
			return fmt.Errorf("write the art export %s: %w", a.name, err)
		}
		stamps = append(stamps, artStamp{name: a.name, inputs: inputs, export: digest(data)})
	}
	if err := atomicfile.WriteFile(filepath.Join(dir, artExportDir, artStamps), formatArtStamps(stamps), 0o644); err != nil {
		return fmt.Errorf("write the art export stamps: %w", err)
	}
	return nil
}

// artStamp is what one export was made from, the digest of its source
// and its actions, and the digest of the bytes it holds.
type artStamp struct {
	name, inputs, export string
}

func formatArtStamps(stamps []artStamp) []byte {
	var b bytes.Buffer
	for _, s := range stamps {
		fmt.Fprintf(&b, "%s %s %s\n", s.name, s.inputs, s.export)
	}
	return b.Bytes()
}

func parseArtStamps(data []byte) (map[string]artStamp, error) {
	stamps := map[string]artStamp{}
	lines := bufio.NewScanner(bytes.NewReader(data))
	for n := 1; lines.Scan(); n++ {
		f := strings.Fields(lines.Text())
		if len(f) != 3 {
			return nil, fmt.Errorf("art export stamps line %d: %q is not a name and two digests", n, lines.Text())
		}
		if _, dup := stamps[f[0]]; dup {
			return nil, fmt.Errorf("art export stamps line %d: %s is stamped twice", n, f[0])
		}
		stamps[f[0]] = artStamp{name: f[0], inputs: f[1], export: f[2]}
	}
	if err := lines.Err(); err != nil {
		return nil, fmt.Errorf("read the art export stamps: %w", err)
	}
	return stamps, nil
}

// checkArtExports holds the exports in fsys to their stamps: each art
// file's stamp names the digest of its source under dir and its actions
// now, and the digest of the export committed for it.
func checkArtExports(dir string, fsys fs.FS) error {
	data, err := fs.ReadFile(fsys, path.Join(artDir, artExportDir, artStamps))
	if err != nil {
		return fmt.Errorf("read the art export stamps: %w", err)
	}
	stamps, err := parseArtStamps(data)
	if err != nil {
		return err
	}
	var errs []error
	for _, a := range artFiles() {
		stamp, ok := stamps[a.name]
		delete(stamps, a.name)
		if !ok {
			errs = append(errs, fmt.Errorf("the export of %s is not stamped", a.name))
			continue
		}
		source, err := a.source(dir)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		inputs, _, err := a.inputs(source)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if inputs != stamp.inputs {
			errs = append(errs, fmt.Errorf("the export of %s was made from another source or other actions", a.name))
		}
		exported, err := fs.ReadFile(fsys, path.Join(artDir, artExportDir, a.name+".svg"))
		if err != nil {
			errs = append(errs, fmt.Errorf("the export of %s is not committed: %w", a.name, err))
			continue
		}
		if digest(exported) != stamp.export {
			errs = append(errs, fmt.Errorf("the export of %s is not what inkscape wrote", a.name))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(stamps)) {
		errs = append(errs, fmt.Errorf("the stamps name %s, which is no art file", name))
	}
	return errors.Join(errs...)
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (a artFile) source(dir string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(dir, a.name+".svg")) //nolint:gosec // the art sources under the directory the caller names
	if err != nil {
		return nil, fmt.Errorf("read the art %s: %w", a.name, err)
	}
	return data, nil
}

// inputs is the digest of what an export is made from, the source and
// the actions run over it, and those actions.
func (a artFile) inputs(source []byte) (sum, actions string, err error) {
	ids, err := artIDs(source)
	if err != nil {
		return "", "", fmt.Errorf("art %s: %w", a.name, err)
	}
	actions = a.actions(ids)
	return digest(slices.Concat(source, []byte{0}, []byte(actions))), actions, nil
}

func (a artFile) export(ctx context.Context, dir, inkscape string) (exported []byte, inputs string, err error) {
	source, err := a.source(dir)
	if err != nil {
		return nil, "", err
	}
	inputs, actions, err := a.inputs(source)
	if err != nil {
		return nil, "", err
	}
	tmp, err := os.MkdirTemp("", "lys-art-")
	if err != nil {
		return nil, "", fmt.Errorf("export the art %s: %w", a.name, err)
	}
	defer func() {
		if rerr := os.RemoveAll(tmp); rerr != nil && err == nil {
			err = fmt.Errorf("remove the export directory of %s: %w", a.name, rerr)
		}
	}()
	out := filepath.Join(tmp, a.name+".svg")
	ctx, cancel := context.WithTimeout(ctx, inkscapeTime)
	defer cancel()
	args := []string{filepath.Join(dir, a.name+".svg"), "--actions=" + actions, "--export-plain-svg", "--export-filename=" + out}
	cmd := exec.CommandContext(ctx, inkscape, args...) //nolint:gosec // the inkscape the caller names, on the art sources, argv only
	cmd.Env = append(os.Environ(), "HOME="+tmp, xdg.ConfigHomeEnv+"="+tmp, xdg.CacheHomeEnv+"="+tmp)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err = cmd.Run(); err != nil {
		return nil, "", fmt.Errorf("inkscape %s: %w: %s", a.name, err, stderr.String())
	}
	exported, err = os.ReadFile(out) //nolint:gosec // the file inkscape wrote in its own temporary directory
	if err != nil {
		return nil, "", fmt.Errorf("inkscape wrote no export of %s: %w: %s", a.name, err, stderr.String())
	}
	return exported, inputs, nil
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
