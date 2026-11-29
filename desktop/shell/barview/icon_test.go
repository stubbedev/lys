package barview

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
)

type iconCalls []string

func (c *iconCalls) SetThemeName(name string)  { *c = append(*c, "name "+name) }
func (c *iconCalls) SetIconState(state string) { *c = append(*c, "state "+state) }

// A choice moves the icon's name first, so a new icon starts in the
// state, then its state; a choice without a state clears the last one
// instead of leaving it on the next icon.
func TestShowIconMovesTheNameThenTheState(t *testing.T) {
	var calls iconCalls
	ShowIcon(&calls, config.IconChoice{Name: config.WifiAnimatedIcon, State: config.WifiLow})
	ShowIcon(&calls, config.IconChoice{Name: "plain-symbolic"})
	want := iconCalls{"name " + config.WifiAnimatedIcon, "state low", "name plain-symbolic", "state "}
	if !slices.Equal(calls, want) {
		t.Errorf("calls %q, want %q", calls, want)
	}
}

// The bar builds the icon a view names and none for a hidden or unnamed
// one.
func TestIconBuildsTheChosenIcon(t *testing.T) {
	choice := config.IconChoice{Name: config.BatteryAnimatedIcon, State: config.BatteryCharging}
	if icon := Icon(config.ChoiceIcon(true, choice, config.ColorValue{})); icon == nil || icon.Name() != choice.Name {
		t.Errorf("a shown choice builds %v, want %s", icon, choice.Name)
	}
	if icon := Icon(config.ChoiceIcon(false, choice, config.ColorValue{})); icon != nil {
		t.Errorf("a hidden icon builds %s", icon.Name())
	}
	if icon := Icon(config.ChoiceIcon(true, config.IconChoice{State: config.BatteryCharging}, config.ColorValue{})); icon != nil {
		t.Errorf("an unnamed icon builds %s", icon.Name())
	}
}
