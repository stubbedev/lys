package app

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget"
)

func TestAdaptiveDialogAsABottomSheetWrapsAndRestoresTheParent(t *testing.T) {
	a := &Application{anim: anim.NewClock(time.Now)}
	a.anim.SetMotion(anim.MotionNone)
	parent := &Window{app: a}
	root := widget.NewSpacer(100, 100)
	hw := &hostWindow{router: &widget.Router{Root: root}, win: parent}
	a.windows = []*hostWindow{hw}

	var responses []string
	closed := 0
	err := a.AdaptiveDialog(parent, AdaptiveDialogConfig{
		Description: "Save it?", Buttons: []DialogButton{{Label: "OK", Response: ResponseOK}},
		CancelResponse: ResponseCancel,
		OnResponse:     func(r string) { responses = append(responses, r) },
		OnClosed:       func() { closed++ },
		Presentation:   PresentBottomSheet,
	})
	if err != nil {
		t.Fatal(err)
	}
	sheet, ok := hw.router.Root.(*widget.Sheet)
	if !ok || !sheet.Open() || sheet.Content() != widget.Widget(root) {
		t.Fatalf("the parent's tree is not wrapped in an open sheet: %T", hw.router.Root)
	}
	t.Cleanup(widget.Host(sheet, a.anim))
	hw.router.FocusNext()
	accept, ok := hw.router.Focused().(*widget.Button)
	if !ok {
		t.Fatalf("Tab in the sheet lands on %T, want its button", hw.router.Focused())
	}
	accept.OnClick()
	accept.OnClick()
	if len(responses) != 1 || responses[0] != ResponseOK || closed != 1 || hw.router.Root != widget.Widget(root) {
		t.Errorf("responses %v closed %d root restored=%v", responses, closed, hw.router.Root == widget.Widget(root))
	}

	err = a.AdaptiveDialog(parent, AdaptiveDialogConfig{
		Bare: true, Content: widget.NewSpacer(50, 50), CancelResponse: ResponseCancel,
		OnResponse:   func(r string) { responses = append(responses, r) },
		Presentation: PresentBottomSheet,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(widget.Host(hw.router.Root, a.anim))
	hw.router.Root.(*widget.Sheet).InterceptKey(nil, widget.KeyDismiss, 0)
	if restored := hw.router.Root == widget.Widget(root); !restored || len(responses) != 2 || responses[1] != ResponseCancel {
		t.Errorf("Esc on the sheet: root restored=%v responses %v, want the cancel response", restored, responses)
	}
}
