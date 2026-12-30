package notifyview

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

var cardNow = time.Date(2026, time.March, 14, 9, 41, 0, 0, time.UTC)

func sampleContent() Content {
	return Content{App: "mail", Icon: Icon{Name: FallbackIcon}, Urgency: fdnotify.UrgencyNormal, Added: cardNow, Summary: "Hello", Body: "a &amp; b"}
}

func onlyCard(t *testing.T, root widget.Widget) *widget.Box {
	t.Helper()
	cards := treetest.WithClass(root, "notification-popup-card")
	if len(cards) != 1 {
		t.Fatalf("%d cards, want one", len(cards))
	}
	card, ok := cards[0].(*widget.Box)
	if !ok {
		t.Fatal("the card is no box")
	}
	return card
}

func TestAPreviewFollowsItsConfig(t *testing.T) {
	cfg := config.Defaults()
	cfg.Notification.PopupShadow = true
	cfg.Notification.PopupUrgencyBar = config.UrgencyBarThresholdNormal
	preview := Preview(Env{Config: cfg, Font: treetest.Font(t), Now: cardNow}, sampleContent(), widgets.NewFileIcons(func(func()) {}))
	card := onlyCard(t, preview)
	if !card.HasClass("shadow") || !card.HasClass("urgency-bar") || !card.HasClass("normal") {
		t.Errorf("a shadowed card whose urgency reaches the bar previews as %v", card.Classes())
	}
	labels := treetest.Labels(preview)
	for _, want := range []string{"mail", "Hello", shelllocale.T("notification-popup-time-just-now")} {
		if !slices.Contains(labels, want) {
			t.Errorf("the preview shows %v, want %q", labels, want)
		}
	}
	if sz := widget.SizeWithinAsChild(preview, widget.Size{W: 1920, H: 1080}); sz.W != Width(float64(cfg.Styling.Scale)) {
		t.Errorf("the preview is %dpx wide, want the card's %d", sz.W, Width(float64(cfg.Styling.Scale)))
	}

	cfg.Notification.PopupShadow = false
	cfg.Notification.PopupUrgencyBar = config.UrgencyBarThresholdCritical
	card = onlyCard(t, Preview(Env{Config: cfg, Font: treetest.Font(t), Now: cardNow}, sampleContent(), widgets.NewFileIcons(func(func()) {})))
	if card.HasClass("shadow") || card.HasClass("urgency-bar") {
		t.Errorf("no shadow and a critical-only bar preview a normal card as %v", card.Classes())
	}
	if widget.CursorNameOf(card) != "" {
		t.Error("a preview takes clicks like a card with a default action")
	}
	k := NewCard(Env{Config: cfg, Font: treetest.Font(t), Now: cardNow}, sampleContent(), Handlers{Close: func() {}, Icons: widgets.NewFileIcons(func(fn func()) { fn() })})
	if k.Close.TooltipText() != shelllocale.T("notification-popup-close") {
		t.Error("the close button is not named by its tooltip")
	}
}

// itemBorder is the head row's own border, inside which its age ends.
const itemBorder = 1

// The settings preview's "Just now" ended 38px short of the body's right
// edge, the room of a close button that shows only under the pointer. A
// preview shows no close button, and its age ends where its body does.
func TestAPreviewsAgeEndsWhereItsBodyDoes(t *testing.T) {
	cfg := config.Defaults()
	preview := Preview(Env{Config: cfg, Font: treetest.Font(t), Now: cardNow}, Content{
		App: "mail", Icon: Icon{Name: FallbackIcon}, Added: cardNow, Summary: "Hello",
		Body: "This is how notifications look with your settings, long enough to fill the line",
	}, widgets.NewFileIcons(func(func()) {}))
	card := onlyCard(t, preview)
	sz := widget.SizeWithinAsChild(preview, widget.Size{W: 1920, H: 1080})
	preview.Arrange(render.Rect{W: sz.W, H: sz.H})
	if buttons := treetest.All[*widget.Button](card); len(buttons) != 1 || buttons[0].Visible() {
		t.Error("a preview shows its close button")
	}
	age, body := treetest.First[*widget.Label](t, card), treetest.WithClass(card, "notification-popup-body")
	for _, l := range treetest.All[*widget.Label](card) {
		if l.HasClass("notification-popup-time") {
			age = l
		}
	}
	if len(body) != 1 {
		t.Fatalf("%d bodies", len(body))
	}
	a, b := age.Bounds(), body[0].(widget.Boundser).Bounds()
	if gap := b.X + b.W - (a.X + a.W); gap < 0 || gap > itemBorder {
		t.Errorf("the age ends at x %d, the body at %d", a.X+a.W, b.X+b.W)
	}
}

func TestACardShowsAnUpdateInPlace(t *testing.T) {
	var pressed []string
	k := NewCard(Env{Config: config.Defaults(), Font: treetest.Font(t), Now: cardNow}, sampleContent(), Handlers{
		Close: func() {}, Buttons: Buttons{Press: func(id string) { pressed = append(pressed, id) }}, Icons: widgets.NewFileIcons(func(fn func()) { fn() }),
	})
	if k.Actions.Visible() || len(k.Actions.Children()) != 0 || k.Progress.Visible() {
		t.Fatal("a card without actions or progress shows them")
	}
	next := sampleContent()
	next.Summary = "Bye"
	next.Urgency = fdnotify.UrgencyCritical
	next.Progress = notifymodel.NewProgress(40)
	next.Actions = []Action{{ID: "open", Label: "Open"}, {ID: "archive", Label: "Archive"}}
	k.Update(next)
	if k.Summary.Text() != "Bye" || !k.Root.HasClass("critical") || k.Root.HasClass("normal") {
		t.Errorf("the update reads %q with classes %v", k.Summary.Text(), k.Root.Classes())
	}
	if !k.Progress.Visible() || k.Progress.Value() != 0.4 {
		t.Errorf("the update's progress shows %v at %v", k.Progress.Visible(), k.Progress.Value())
	}
	buttons := treetest.All[*widget.Button](k.Actions)
	if len(buttons) != 2 {
		t.Fatalf("the update shows %d action buttons, want 2", len(buttons))
	}
	buttons[1].OnClick()
	if !slices.Equal(pressed, []string{"archive"}) {
		t.Errorf("pressing the second button acted on %v", pressed)
	}
}

func TestAButtonWithChoicesOpensThem(t *testing.T) {
	var heard []string
	b := ActionButton(widget.TextFace{Font: treetest.Font(t), Px: 13}, Action{
		ID: "snooze", Label: "Snooze",
		Icon: symbolic.Timer, Choices: []fdnotify.Action{{Key: "snooze-5", Label: "In 5 minutes"}, {Key: "snooze-60", Label: "In 1 hour"}},
	}, Buttons{
		Press: func(id string) { heard = append(heard, id) },
		Choosing: func(on bool) {
			if on {
				heard = append(heard, "opened")
			}
		},
	})
	items := menutest.Opened(t, b, func() { b.OnClick() })
	if got := menutest.Labels(items); !slices.Equal(got, []string{"In 5 minutes", "In 1 hour"}) {
		t.Fatalf("the choices are %q", got)
	}
	menutest.Choose(t, items, "In 1 hour")
	if !slices.Equal(heard, []string{"opened", "snooze-60"}) {
		t.Errorf("heard %q", heard)
	}
	if name := widget.Describe(b).Name; name != "Snooze" {
		t.Errorf("the button is named %q", name)
	}
}
