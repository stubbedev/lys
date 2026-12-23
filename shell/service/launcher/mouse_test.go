package launcher

import "testing"

func TestABareButtonIsASinglePress(t *testing.T) {
	b, ok := ParseMouse("MousePrimary")
	if !ok || b.Button != MousePrimary || b.Double || b.Modifiers != 0 {
		t.Errorf("got %+v %v", b, ok)
	}
}

func TestTheDPrefixIsADoublePress(t *testing.T) {
	if b, ok := ParseMouse("MouseDPrimary"); !ok || b.Button != MousePrimary || !b.Double {
		t.Errorf("got %+v", b)
	}
	b, ok := ParseMouse("Control+MouseDPrimary")
	if !ok || !b.Double || b.Modifiers != MouseControl {
		t.Errorf("got %+v", b)
	}
}

func TestEveryDocumentedButtonParses(t *testing.T) {
	for name, want := range map[string]MouseButton{
		"MousePrimary": MousePrimary, "MouseSecondary": MouseSecondary, "MouseMiddle": MouseMiddle,
		"MouseForward": MouseForward, "MouseBack": MouseBack, "MouseExtra7": 7,
	} {
		if b, ok := ParseMouse(name); !ok || b.Button != want || b.Double {
			t.Errorf("%s = %+v %v", name, b, ok)
		}
	}
	for name, want := range map[string]ScrollDirection{
		"ScrollUp": ScrollUp, "ScrollDown": ScrollDown, "ScrollLeft": ScrollLeft, "ScrollRight": ScrollRight,
	} {
		if b, ok := ParseMouse(name); !ok || b.Scroll != want || b.Button != 0 {
			t.Errorf("%s = %+v %v", name, b, ok)
		}
	}
}

func TestAKeyNameIsNotAMouseBinding(t *testing.T) {
	for _, spec := range []string{"Return", "Control+space", "", "MouseThird", "ScrollSideways", "MouseExtra", "MouseD", "Control+Shift"} {
		if _, ok := ParseMouse(spec); ok {
			t.Errorf("%q must not parse", spec)
		}
	}
}

func TestAMouseListKeepsWhatParses(t *testing.T) {
	got := ParseMouseList("MousePrimary, nonsense ,ScrollDown")
	if len(got) != 2 || got[0].Button != MousePrimary || got[1].Scroll != ScrollDown {
		t.Errorf("got %+v", got)
	}
	if len(ParseMouseList(" , ")) != 0 {
		t.Error("an empty list binds nothing")
	}
}
