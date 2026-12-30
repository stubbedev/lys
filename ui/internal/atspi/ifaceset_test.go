package atspi

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ui/internal/atspi/proto"
	"github.com/stubbedev/lys/ui/widget"
)

func TestRolesServeTheirSubinterfaces(t *testing.T) {
	for _, tc := range []struct {
		role widget.Role
		want ifaceSet
	}{
		{widget.RoleEntry, ifText},
		{widget.RoleHeading, ifText},
		{widget.RoleSwitch, ifAction},
		{widget.RoleRadio, ifAction},
		{widget.RoleProgressBar, ifValue},
		{widget.RoleSlider, ifValue},
		{widget.RoleImage, 0},
	} {
		if got := ifacesForRole(tc.role); got != tc.want {
			t.Errorf("role %v serves %b, want %b", tc.role, got, tc.want)
		}
	}
}

func TestIntrospectionHoldsExactlyTheSetsInterfaces(t *testing.T) {
	doc := introspectionXML(ifText | ifValue)
	for _, name := range []string{proto.IfaceAccessible, proto.IfaceComponent, proto.IfaceText, ifaceValue} {
		if !strings.Contains(doc, `<interface name="`+name+`">`) {
			t.Errorf("introspection lacks %s", name)
		}
	}
	for _, name := range []string{ifaceAction, proto.IfaceApplication} {
		if strings.Contains(doc, `<interface name="`+name+`">`) {
			t.Errorf("introspection holds %s, outside the set", name)
		}
	}
}

func TestOnlyTheRootListsTheApplicationInterface(t *testing.T) {
	root, leaf := &anode{id: 0}, &anode{id: 7, ifaces: ifAction}
	if got := ifacesOf(root); !slices.Contains(got, proto.IfaceApplication) {
		t.Errorf("root lists %v, without Application", got)
	}
	got := ifacesOf(leaf)
	if slices.Contains(got, proto.IfaceApplication) || !slices.Contains(got, ifaceAction) || slices.Contains(got, proto.IfaceText) {
		t.Errorf("an action leaf lists %v, want Action and no Application or Text", got)
	}
}
