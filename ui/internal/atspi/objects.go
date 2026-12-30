// The D-Bus object surface: the AT-SPI interface handlers exported per
// accessible object. Each interface is a small struct with the
// interface's methods (godbus's ExportAll path — the map form of
// Export does not dispatch in this godbus version, which the
// appearance tests already note). Every handler reads the published
// snapshot under the bridge mutex — no widget is ever touched from the
// D-Bus handler goroutine — and the actions that must reach widgets
// (DoAction, SetCurrentValue, GrabFocus, the caret and selection
// setters) hop through Scene.Invoke onto the loop; the geometry probes
// wait for theirs (programmatic.go).
package atspi

import (
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/ui/identity"
	"github.com/stubbedev/lys/ui/internal/atspi/proto"
	"github.com/stubbedev/lys/ui/widget"
)

// objRef is the (so) object reference: a bus name and an object path.
type objRef struct {
	Name string
	Path dbus.ObjectPath
}

// relation is one kind of relation of an object and what it is to, (ua(so)).
type relation struct {
	Type    uint32
	Targets []objRef
}

// textRange is a run of text within bounds, (iisv).
type textRange struct {
	Start, End int32
	Content    string
	User       dbus.Variant
}

// atspiRect is the (iiii) extents tuple.
type atspiRect struct {
	X, Y, W, H int32
}

func rectOf(r render.Rect) atspiRect {
	return atspiRect{X: intconv.Clamp[int32](r.X), Y: intconv.Clamp[int32](r.Y), W: intconv.Clamp[int32](r.W), H: intconv.Clamp[int32](r.H)}
}

// Interface names.
const (
	ifaceAction = "org.a11y.atspi.Action"
	ifaceValue  = "org.a11y.atspi.Value"
)

// ifaceSet is the AT-SPI interfaces a node serves beyond Accessible,
// Component, Properties and Introspectable, which every node serves.
type ifaceSet uint8

const (
	ifText ifaceSet = 1 << iota
	ifAction
	ifValue
	ifApplication
)

func (s ifaceSet) has(i ifaceSet) bool { return s&i != 0 }

// optionalIface is one member of an ifaceSet: its bus name, its
// introspection XML and the table that serves it on a node.
type optionalIface struct {
	bit   ifaceSet
	name  string
	xml   string
	table func(b *Bridge, id int32) any
}

var optionalIfaces = [...]optionalIface{
	{ifText, proto.IfaceText, xmlText, func(b *Bridge, id int32) any { return &textIface{b: b, id: id} }},
	{ifAction, ifaceAction, xmlAction, func(b *Bridge, id int32) any { return &actionIface{b: b, id: id} }},
	{ifValue, ifaceValue, xmlValue, func(b *Bridge, id int32) any { return &valueIface{b: b, id: id} }},
	{ifApplication, proto.IfaceApplication, xmlApplication, func(b *Bridge, _ int32) any { return &applicationIface{b: b} }},
}

// nullPath is the AT-SPI null object reference's path.
const nullPath dbus.ObjectPath = "/org/a11y/atspi/null"

// desktopRef is the registry's desktop object — the AT-SPI tree root
// above applications; the application root's parent.
var desktopRef = objRef{Name: proto.RegistryName, Path: proto.RootPath}

// exportNode wires one object's interfaces on the bus: the ones every
// node serves and those of ifaces. id 0 is the application root.
// Called under the bridge mutex (exportNew) or from Serve.
func (b *Bridge) exportNode(id int32, ifaces ifaceSet) {
	path := proto.RootPath
	if id != 0 {
		path = widgetPath(id)
	}
	mustExport(b, path, proto.IfaceAccessible, &accessibleIface{b: b, id: id})
	mustExport(b, path, proto.IfaceComponent, &componentIface{b: b, id: id})
	for _, o := range optionalIfaces {
		if ifaces.has(o.bit) {
			mustExport(b, path, o.name, o.table(b, id))
		}
	}
	mustExport(b, path, dbusx.PropertiesInterface, &propertiesIface{b: b, id: id})
	mustExport(b, path, dbusx.IntrospectableInterface, &introspectIface{ifaces: ifaces})
}

func (b *Bridge) unexportNode(id int32) {
	path := widgetPath(id)
	unexport := func(iface string) {
		if err := b.conn.Export(nil, path, iface); err != nil {
			debug.Log("a11y", "unexport %s on %s: %v", iface, path, err)
		}
	}
	for _, iface := range []string{proto.IfaceAccessible, proto.IfaceComponent, dbusx.PropertiesInterface, dbusx.IntrospectableInterface} {
		unexport(iface)
	}
	for _, o := range optionalIfaces {
		unexport(o.name)
	}
}

// mustExport is ExportAll with the error fatal — a table that fails to
// export means the bridge is broken, not degraded.
func mustExport(b *Bridge, path dbus.ObjectPath, iface string, obj any) {
	if err := b.conn.ExportAll(obj, path, iface); err != nil {
		panic("atspi: export " + iface + " on " + string(path) + ": " + err.Error())
	}
}

// accessibleIface is org.a11y.atspi.Accessible.
type accessibleIface struct {
	b  *Bridge
	id int32
}

func (o *accessibleIface) GetChildAtIndex(index int32) objRef { return o.b.childAt(o.id, index) }
func (o *accessibleIface) GetChildren() []objRef              { return o.b.childrenOf(o.id) }
func (o *accessibleIface) GetIndexInParent() int32            { return o.b.indexInParent(o.id) }
func (o *accessibleIface) GetRelationSet() []relation         { return nil }
func (o *accessibleIface) GetRole() uint32                    { return o.b.roleOf(o.id) }
func (o *accessibleIface) GetRoleName() string                { return o.b.roleNameOf(o.id) }
func (o *accessibleIface) GetLocalizedRoleName() string       { return o.b.roleNameOf(o.id) }
func (o *accessibleIface) GetState() []uint32                 { return o.b.stateOf(o.id) }
func (o *accessibleIface) GetAttributes() map[string]string   { return o.b.attributesOf(o.id) }
func (o *accessibleIface) GetApplication() objRef {
	return objRef{Name: o.b.name, Path: proto.RootPath}
}

func (o *accessibleIface) GetInterfaces() []string {
	return o.b.interfacesOf(o.id)
}

// componentIface is org.a11y.atspi.Component — extents and hit
// testing. Coordinates are window-relative: the semantic model carries
// arranged rects and the compositor owns the window's screen position,
// so a screen coord_type returns the same window-local values
// (documented limitation: review cursors and magnifiers read positions
// relative to the lys-ui window, not the desktop).
type componentIface struct {
	b  *Bridge
	id int32
}

func (o *componentIface) Contains(x, y int32, coordType uint32) bool {
	n := o.b.node(o.id)
	return n != nil && n.extents().Contains(int(x), int(y))
}

func (o *componentIface) GetAccessibleAtPoint(x, y int32, coordType uint32) objRef {
	return o.b.accessibleAtPoint(o.id, int(x), int(y))
}

func (o *componentIface) GetExtents(coordType uint32) atspiRect {
	if n := o.b.node(o.id); n != nil {
		return rectOf(n.extents())
	}
	return atspiRect{}
}

func (o *componentIface) GetPosition(coordType uint32) (int32, int32) {
	if n := o.b.node(o.id); n != nil {
		r := n.extents()
		return intconv.Clamp[int32](r.X), intconv.Clamp[int32](r.Y)
	}
	return 0, 0
}

func (o *componentIface) GetSize() (int32, int32) {
	if n := o.b.node(o.id); n != nil {
		return intconv.Clamp[int32](n.st.Bounds.W), intconv.Clamp[int32](n.st.Bounds.H)
	}
	return 0, 0
}

func (o *componentIface) GetLayer() uint32    { return 3 } // WIDGET
func (o *componentIface) GetMDIZOrder() int16 { return -1 }

func (o *componentIface) GetAlpha() float64                                  { return 1.0 }
func (o *componentIface) SetExtents(x, y, w, h int32, coordType uint32) bool { return false }
func (o *componentIface) SetPosition(x, y int32, coordType uint32) bool      { return false }
func (o *componentIface) SetSize(w, h int32) bool                            { return false }
func (o *componentIface) ScrollTo(scrollType uint32) bool                    { return false }
func (o *componentIface) ScrollToPoint(coordType uint32, x, y int32) bool    { return false }

// textIface is org.a11y.atspi.Text for text-bearing roles. The rune
// offsets are the semantic model's. The caret and selection setters
// and the character geometry live in programmatic.go: they reach the
// widget (widget.TextSelector, widget.TextGeometry) on the loop.
type textIface struct {
	b  *Bridge
	id int32
}

func (o *textIface) snapshot() (string, widget.A11yState) {
	n := o.b.node(o.id)
	if n == nil {
		return "", widget.A11yState{}
	}
	return n.st.Text, n.st
}

func (o *textIface) runes() []rune {
	t, _ := o.snapshot()
	return []rune(t)
}

func (o *textIface) bound(offset, kind int32) (string, int32, int32) {
	return textBoundary(o.runes(), offset, kind)
}

func (o *textIface) GetCaretOffset() int32 {
	_, st := o.snapshot()
	return intconv.Clamp[int32](st.Caret)
}

func (o *textIface) GetCharacterCount() int32 {
	return intconv.Clamp[int32](len(o.runes()))
}

// GetText is start..end; an end of -1 reads to the end (the AT-SPI
// convention ATs use to fetch everything).
func (o *textIface) GetText(start, end int32) string {
	r := o.runes()
	if end < 0 {
		end = intconv.Clamp[int32](len(r))
	}
	start = max32(0, min32(start, intconv.Clamp[int32](len(r))))
	end = max32(start, min32(end, intconv.Clamp[int32](len(r))))
	return string(r[start:end])
}

func (o *textIface) GetCharacterAtOffset(offset int32) int32 {
	r := o.runes()
	if offset < 0 || offset >= intconv.Clamp[int32](len(r)) {
		return -1
	}
	return r[offset]
}

func (o *textIface) GetNSelections() int32 {
	_, st := o.snapshot()
	if st.HasSelection {
		return 1
	}
	return 0
}

func (o *textIface) GetSelection(num int32) (int32, int32) {
	_, st := o.snapshot()
	if num != 0 || !st.HasSelection {
		return -1, -1
	}
	return intconv.Clamp[int32](st.SelStart), intconv.Clamp[int32](st.SelEnd)
}

func (o *textIface) GetStringAtOffset(off int32, granularity uint32) (string, int32, int32) {
	r := o.runes()
	switch granularity {
	case 0: // CHAR
		if off < 0 || off >= intconv.Clamp[int32](len(r)) {
			return "", off, off
		}
		return string(r[off]), off, off + 1
	case 1: // WORD
		return wordAt(r, off)
	case 2: // SENTENCE
		return sentenceAt(r, off)
	case 3: // LINE
		return lineAt(r, off)
	default: // PARAGRAPH: lys-ui text is a single paragraph
		return string(r), 0, intconv.Clamp[int32](len(r))
	}
}

func (o *textIface) GetTextBeforeOffset(off int32, kind uint32) (string, int32, int32) {
	s, start, end := o.bound(off, intconv.Clamp[int32](kind))
	if start >= off {
		return "", off, off
	}
	return s, start, min32(end, off)
}

func (o *textIface) GetTextAtOffset(off int32, kind uint32) (string, int32, int32) {
	return o.bound(off, intconv.Clamp[int32](kind))
}

func (o *textIface) GetTextAfterOffset(off int32, kind uint32) (string, int32, int32) {
	s, start, end := o.bound(off, intconv.Clamp[int32](kind))
	if end <= off {
		return "", off, off
	}
	return s, max32(start, off), end
}

func (o *textIface) GetAttributeValue(offset int32, name string) string { return "" }

func (o *textIface) GetAttributes(offset int32) (map[string]string, int32, int32) {
	return map[string]string{}, offset, intconv.Clamp[int32](len(o.runes()))
}

func (o *textIface) GetAttributeRun(offset int32, includeDefaults bool) (map[string]string, int32, int32) {
	return map[string]string{}, 0, intconv.Clamp[int32](len(o.runes()))
}

func (o *textIface) GetDefaultAttributes() map[string]string   { return map[string]string{} }
func (o *textIface) GetDefaultAttributeSet() map[string]string { return map[string]string{} }

func (o *textIface) GetBoundedRanges(x, y, w, h int32, coordType, xClip, yClip uint32) []textRange {
	return nil
}

func (o *textIface) ScrollSubstringTo(start, end int32, scrollType uint32) bool { return false }
func (o *textIface) ScrollSubstringToPoint(start, end int32, coordType uint32, x, y int32) bool {
	return false
}

// actionIface is org.a11y.atspi.Action for activatable controls: one
// action, the click, performed through the widget's own Clicker path
// on the loop goroutine — the same entry point a pointer release
// takes.
type actionIface struct {
	b  *Bridge
	id int32
}

func (o *actionIface) GetNActions() int32                  { return 1 }
func (o *actionIface) GetDescription(index int32) string   { return "Activate the control" }
func (o *actionIface) GetName(index int32) string          { return "click" }
func (o *actionIface) GetLocalizedName(index int32) string { return "click" }
func (o *actionIface) GetKeyBinding(index int32) string    { return "" }

// actionTuple is one (localized name, description, keybinding).
type actionTuple struct {
	Name, Description, KeyBinding string
}

func (o *actionIface) GetActions() []actionTuple {
	return []actionTuple{{Name: "click", Description: "Activate the control"}}
}

func (o *actionIface) DoAction(index int32) bool {
	if index != 0 {
		return false
	}
	n := o.b.node(o.id)
	if n == nil || !n.st.Enabled {
		return false
	}
	w := n.w
	center := widget.Point{
		X: n.st.Bounds.X + n.st.Bounds.W/2,
		Y: n.st.Bounds.Y + n.st.Bounds.H/2,
	}
	o.b.scene.Invoke(func() {
		if a, ok := w.(widget.AccessibleActivator); ok {
			a.AccessibleActivate()
			return
		}
		// The router's full press-release: a widget may act on the
		// press (wayle's bar toggle opens its dropdown there), the
		// release belongs to the Clicker when there is one.
		if p, ok := w.(widget.PressSetter); ok {
			p.SetPressed(true)
			p.SetPressed(false)
		}
		if c, ok := w.(widget.Clicker); ok {
			c.ClickAt(center)
		}
	})
	return true
}

// valueIface is org.a11y.atspi.Value for the ranged roles; the
// current-value setter applies through the widget where the widget has
// one (sliders do; progress bars are display-only).
type valueIface struct {
	b  *Bridge
	id int32
}

func (o *valueIface) GetMinimumValue() float64 {
	if n := o.b.node(o.id); n != nil {
		return n.st.Min
	}
	return 0
}

func (o *valueIface) GetMaximumValue() float64 {
	if n := o.b.node(o.id); n != nil {
		return n.st.Max
	}
	return 0
}

func (o *valueIface) GetMinimumIncrement() float64 {
	if n := o.b.node(o.id); n != nil {
		return n.st.Step
	}
	return 0
}

func (o *valueIface) GetCurrentValue() float64 {
	if n := o.b.node(o.id); n != nil {
		return n.st.Value
	}
	return 0
}

func (o *valueIface) GetText() string { return "" }

func (o *valueIface) SetCurrentValue(v float64) bool {
	n := o.b.node(o.id)
	if n == nil || n.st.Role != widget.RoleSlider {
		return false
	}
	w := n.w
	o.b.scene.Invoke(func() {
		if s, ok := w.(*widget.Slider); ok {
			s.SetValue(v)
		}
	})
	return true
}

// applicationIface is org.a11y.atspi.Application on the root: the
// toolkit identity the registry and ATs read during the handshake.
type applicationIface struct {
	b *Bridge
}

func (o *applicationIface) GetToolkitName() string           { return identity.Name }
func (o *applicationIface) GetVersion() string               { return toolkitVersion }
func (o *applicationIface) GetAtspiVersion() string          { return "2.1" }
func (o *applicationIface) GetLocale(lctype uint32) string   { return "" }
func (o *applicationIface) GetApplicationBusAddress() string { return "" }

// propertiesIface is org.freedesktop.DBus.Properties.
type propertiesIface struct {
	b  *Bridge
	id int32
}

func (o *propertiesIface) Get(iface, prop string) (dbus.Variant, *dbus.Error) {
	v, ok := o.b.property(o.id, iface, prop)
	if !ok {
		return dbus.Variant{}, dbus.NewError(dbusx.NameInvalidArgs,
			[]any{"unknown property " + iface + "." + prop})
	}
	return v, nil
}

func (o *propertiesIface) GetAll(iface string) map[string]dbus.Variant {
	return o.b.properties(o.id, iface)
}

func (o *propertiesIface) Set(iface, prop string, val dbus.Variant) *dbus.Error {
	if iface == proto.IfaceApplication && prop == "Id" {
		if v, ok := val.Value().(int32); ok {
			o.b.mu.Lock()
			o.b.appID = v
			o.b.mu.Unlock()
			return nil
		}
	}
	return dbus.NewError(dbusx.NamePropertyReadOnly,
		[]any{iface + "." + prop + " is read-only"})
}

// introspectIface is org.freedesktop.DBus.Introspectable: the node's
// interface set, so real AT tooling (which introspects before calling)
// marshals correctly.
type introspectIface struct {
	ifaces ifaceSet
}

func (o *introspectIface) Introspect() (string, *dbus.Error) {
	return introspectionXML(o.ifaces), nil
}

// xmlIntrospect answers Introspect with a fixed document.
type xmlIntrospect struct{ xml string }

func (o *xmlIntrospect) Introspect() (string, *dbus.Error) { return o.xml, nil }

// toolkitVersion reports the module's version from the build info,
// "devel" for untagged checkouts.
var toolkitVersion = readToolkitVersion()
