package portal

import (
	"testing"

	"github.com/stubbedev/lys/shell/service/sharepickeripc"
)

func TestEveryTargetThePickerRepliesIsCastable(t *testing.T) {
	names := map[string]bool{}
	for _, payload := range []string{"screen:DP-1", "window:w1", "region:DP-1@0,0,10,10", "dynamic"} {
		target, ok := sharepickeripc.ParseTarget(payload)
		if !ok {
			t.Fatalf("the picker's %q does not parse", payload)
		}
		k := kindOf(target)
		if k.describe == nil || k.openStream == nil || k.openCursor == nil || k.openDmabuf == nil || k.resolve == nil || k.share == "" || k.sourceType == 0 {
			t.Errorf("%q is not castable: %+v", payload, k)
		}
		name := targetName(target)
		if names[name] {
			t.Errorf("%q is logged as %q, like another kind", payload, name)
		}
		names[name] = true
	}
}

func TestATokenKindThePickerDoesNotReplyIsRefused(t *testing.T) {
	bogus := sharepickeripc.TargetKind(len(castKinds))
	if _, ok := decodeTargets(0, []tokenTarget{{Kind: bogus, Name: "DP-1"}}); ok {
		t.Error("a token naming a kind no target has decoded")
	}
	if _, ok := decodeTargets(0, []tokenTarget{{Kind: sharepickeripc.TargetOutput, Name: "DP-1"}}); !ok {
		t.Error("a token naming an output was refused")
	}
}
