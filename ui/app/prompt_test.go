package app

import (
	"testing"
	"time"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget"
)

func promptFace(t *testing.T) render.Font {
	t.Helper()
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	return face
}

func respondTo(cfg DialogConfig, responses ...string) {
	a := &Application{anim: anim.NewClock(time.Now)}
	d := &Dialog{app: a, win: &Window{app: a}, cfg: cfg}
	for _, r := range responses {
		d.Respond(r)
	}
}

func promptEntry(t *testing.T, cfg DialogConfig) *widget.Entry {
	t.Helper()
	var entry *widget.Entry
	for _, w := range cfg.Content.(*widget.Box).Children() {
		if e, ok := w.(*widget.Entry); ok {
			entry = e
		}
	}
	if entry == nil {
		t.Fatal("the prompt holds no entry")
	}
	return entry
}

func TestAPromptAnswersWithItsTextAndRefusesNone(t *testing.T) {
	var got []string
	cfg := promptDialogConfig(promptFace(t), PromptConfig{Title: "Rename", Message: "New name:", Initial: "old", OnText: func(s string) { got = append(got, s) }})
	entry := promptEntry(t, cfg)
	if entry.Text() != "old" || cfg.Title != "Rename" || !cfg.Modal {
		t.Errorf("entry %q title %q modal %v, want the initial text in a modal titled Rename", entry.Text(), cfg.Title, cfg.Modal)
	}
	entry.SetText("")
	if cfg.ValidateResponse("ok") {
		t.Error("an empty prompt closes on OK")
	}
	if !cfg.ValidateResponse("cancel") {
		t.Error("an empty prompt refuses Cancel")
	}
	entry.SetText("new")
	if !cfg.ValidateResponse("ok") {
		t.Error("a prompt with text refuses OK")
	}
	respondTo(cfg, "ok")
	if len(got) != 1 || got[0] != "new" {
		t.Errorf("OnText got %q, want [new]", got)
	}
}

func TestACancelledPromptAnswersNothing(t *testing.T) {
	called := false
	cfg := promptDialogConfig(promptFace(t), PromptConfig{OnText: func(string) { called = true }})
	respondTo(cfg, "cancel")
	if called {
		t.Error("a cancelled prompt delivered text")
	}
}

func TestAWorkDialogCancelsThroughItsHookOnly(t *testing.T) {
	cancels := 0
	cfg := workDialogConfig(promptFace(t), "Copying", "3 files", widget.NewProgressBar(0), func() { cancels++ })
	if len(cfg.Buttons) != 1 || cfg.Buttons[0].Response != "cancel" || cfg.CancelResponse != "cancel" {
		t.Errorf("buttons %+v cancel %q, want one Cancel answered by Escape", cfg.Buttons, cfg.CancelResponse)
	}
	respondTo(cfg, "cancel")
	if cancels != 1 {
		t.Errorf("cancel reached the hook %d times, want once", cancels)
	}

	bare := workDialogConfig(promptFace(t), "Copying", "", widget.NewSpinner(28), nil)
	if len(bare.Buttons) != 0 || bare.Buttons == nil || bare.CancelResponse != "" {
		t.Errorf("without a hook: buttons %+v cancel %q, want none and no Escape answer", bare.Buttons, bare.CancelResponse)
	}
	respondTo(bare, "cancel")
}

func TestProgressMovesItsBar(t *testing.T) {
	p := &Progress{bar: widget.NewProgressBar(0)}
	p.SetFraction(0.4)
	if got := p.bar.Value(); got != 0.4 {
		t.Errorf("bar at %v, want 0.4", got)
	}
}
