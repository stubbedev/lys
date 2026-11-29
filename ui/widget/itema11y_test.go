package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// An activatable item reads to assistive technology as one button,
// named by its title and described by its description, and it takes
// focus; a plain item claims no role and no focus, its title still its
// name.
func TestAnActivatableItemReadsAsAButtonNamedByItsTitle(t *testing.T) {
	face := entryFace(t)
	it := NewItem(face, "Tearing Mode", "Displays › General")
	SizeWithin(it, Size{W: 300, H: 200})
	it.Arrange(render.Rect{W: 300, H: 80})
	plain := Describe(it)
	if plain.Role != RoleNone || plain.Focusable || plain.Name != "Tearing Mode" {
		t.Errorf("a plain item reads as role %v, focusable %v, named %q; want no role, no focus, its title", plain.Role, plain.Focusable, plain.Name)
	}
	it.SetOnActivate(func() {})
	got := Describe(it)
	if got.Role != RoleButton || !got.Focusable || !got.Enabled {
		t.Errorf("an activatable item reads as role %v, focusable %v, enabled %v; want an enabled, focusable button", got.Role, got.Focusable, got.Enabled)
	}
	if got.Name != "Tearing Mode" || got.Description != "Displays › General" {
		t.Errorf("an activatable item is named %q and described %q, want its title and description", got.Name, got.Description)
	}
	it.SetTitle("Scale")
	it.SetDescription("")
	if got := Describe(it); got.Name != "Scale" || got.Description != "" {
		t.Errorf("a retitled item is named %q and described %q, want the new title and none", got.Name, got.Description)
	}
	it.SetOnActivate(nil)
	if got := Describe(it); got.Role != RoleNone || got.Focusable {
		t.Errorf("an item made plain again reads as role %v, focusable %v", got.Role, got.Focusable)
	}
}
