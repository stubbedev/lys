package xcursor

import (
	"image"
	"slices"
)

// Shape is a CSS cursor name and the legacy X names themes may ship it
// under instead, best first: those that point the same way, so that a theme
// without the CSS name still shows the shape.
type Shape struct {
	Name   string
	Legacy []string
}

// The CSS cursor names the components ask for.
const (
	ShapeDefault    = "default"
	ShapePointer    = "pointer"
	ShapeText       = "text"
	ShapeWait       = "wait"
	ShapeCrosshair  = "crosshair"
	ShapeMove       = "move"
	ShapeNotAllowed = "not-allowed"
	ShapeGrab       = "grab"
	ShapeGrabbing   = "grabbing"
	ShapeSeResize   = "se-resize"
	ShapeEwResize   = "ew-resize"
	ShapeNsResize   = "ns-resize"
	ShapeNeswResize = "nesw-resize"
	ShapeNwseResize = "nwse-resize"
	ShapeColResize  = "col-resize"
	ShapeRowResize  = "row-resize"
)

// Shapes is cursor-shape-v1's shapes in protocol order, the first being
// its value 1.
var Shapes = []Shape{
	{ShapeDefault, []string{"left_ptr"}},
	{"context-menu", nil},
	{"help", []string{"question_arrow"}},
	{ShapePointer, []string{"hand2", "hand1"}},
	{"progress", []string{"left_ptr_watch", "watch"}},
	{ShapeWait, []string{"watch"}},
	{"cell", []string{"plus"}},
	{ShapeCrosshair, []string{"cross", "tcross"}},
	{ShapeText, []string{"xterm"}},
	{"vertical-text", []string{"xterm"}},
	{"alias", []string{"dnd-link"}},
	{"copy", []string{"dnd-copy"}},
	{ShapeMove, []string{"fleur", "dnd-move"}},
	{"no-drop", []string{"dnd-none", "crossed_circle"}},
	{ShapeNotAllowed, []string{"crossed_circle"}},
	{ShapeGrab, []string{"openhand", "hand1"}},
	{ShapeGrabbing, []string{"closedhand", "fleur"}},
	{"e-resize", []string{"right_side", "sb_h_double_arrow"}},
	{"n-resize", []string{"top_side", "sb_v_double_arrow"}},
	{"ne-resize", []string{"top_right_corner", "fd_double_arrow"}},
	{"nw-resize", []string{"top_left_corner", "bd_double_arrow"}},
	{"s-resize", []string{"bottom_side", "sb_v_double_arrow"}},
	{ShapeSeResize, []string{"bottom_right_corner", "bd_double_arrow"}},
	{"sw-resize", []string{"bottom_left_corner", "fd_double_arrow"}},
	{"w-resize", []string{"left_side", "sb_h_double_arrow"}},
	{ShapeEwResize, []string{"sb_h_double_arrow"}},
	{ShapeNsResize, []string{"sb_v_double_arrow"}},
	{ShapeNeswResize, []string{"fd_double_arrow"}},
	{ShapeNwseResize, []string{"bd_double_arrow"}},
	{ShapeColResize, []string{"sb_h_double_arrow"}},
	{ShapeRowResize, []string{"sb_v_double_arrow"}},
	{"all-scroll", []string{"fleur"}},
	{"zoom-in", nil},
	{"zoom-out", nil},
	{"dnd-ask", []string{"dnd-copy"}},
	{"all-resize", []string{"fleur"}},
}

// rank is where name stands among the shape's names, its CSS name being 0;
// -1 when it is none of them.
func (s Shape) rank(name string) int {
	if s.Name == name {
		return 0
	}
	if i := slices.Index(s.Legacy, name); i >= 0 {
		return i + 1
	}
	return -1
}

// Find is the index in shapes of the shape called name: the one whose CSS
// name it is, else the one it is the best legacy name of, the first on a tie.
func Find(shapes []Shape, name string) (int, bool) {
	best, bestRank := -1, 0
	for i, s := range shapes {
		if r := s.rank(name); r >= 0 && (best < 0 || r < bestRank) {
			best, bestRank = i, r
		}
	}
	return best, best >= 0
}

// Names lists the names to try for the cursor called name, best first: those
// of the shape Find gives for it, or name alone when no shape has it.
func Names(name string) []string {
	i, ok := Find(Shapes, name)
	if !ok {
		return []string{name}
	}
	return slices.Concat([]string{Shapes[i].Name}, Shapes[i].Legacy)
}

// Builtin draws an arrow of the given size for a machine with no cursor
// theme, its tip at the hotspot.
func Builtin(size int) Image {
	size = max(size, 8)
	img := Image{Size: image.Pt(size, size), Nominal: size, Pixels: make([]byte, size*size*4)}
	inside := func(x, y int) bool {
		fy := float64(y) + 1
		return x >= 0 && y >= 0 && fy <= float64(size)*0.85 && float64(x) <= fy*0.6
	}
	for y := range size {
		for x := range size {
			if !inside(x, y) {
				continue
			}
			v := byte(0xff)
			if !inside(x-1, y) || !inside(x+1, y) || !inside(x, y-1) || !inside(x, y+1) {
				v = 0
			}
			copy(img.Pixels[(y*size+x)*4:], []byte{v, v, v, 0xff})
		}
	}
	return img
}
