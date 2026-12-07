package bar

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/service/treeman"
)

func treemanFixture() *treeman.Status {
	return &treeman.Status{Total: 3, Stable: 2, Failed: 1, Repos: []treeman.Repo{
		{Repo: "lys-shell", Total: 2, Worktrees: []treeman.Worktree{
			{Branch: "master", Slug: "lys-shell-master", State: "ready", Bucket: "stable", IsMain: true, Path: "/w/lys-shell"},
			{Branch: "feat", Slug: "lys-shell-feat", State: "error", Bucket: "failed", Path: "/w/feat"},
		}},
		{Repo: "lys-ui", Total: 1, Worktrees: []treeman.Worktree{
			{Branch: "main", State: "ready", Bucket: "stable", IsMain: true, Path: "/w/lys-ui"},
		}},
	}}
}

func TestTreemanBucketHelpers(t *testing.T) {
	for b, want := range map[treeman.Bucket]string{
		treeman.BucketStable: "success", treeman.BucketUp: "info", treeman.BucketDown: "warning", treeman.BucketFailed: "error",
	} {
		if got := treemanVariant(b); got != want {
			t.Errorf("variant(%v) = %q", b, got)
		}
	}
	if treemanBucketLabel(treeman.BucketDown) != i18n.T("dropdown-treeman-bucket-down") {
		t.Error("bucket label")
	}
}

func TestTreemanDropdownEmpty(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	v := openView(t, ctx, treemanDropdown).(*treemanView)
	if len(v.list.Children()) != 1 || v.back.Visible() {
		t.Errorf("no service: %d children, back shown %v", len(v.list.Children()), v.back.Visible())
	}
	ctx.Treeman = &fakeTreeman{status: &treeman.Status{}}
	v = openView(t, ctx, treemanDropdown).(*treemanView)
	if _, ok := v.list.Children()[0].(*widget.StatusPage); !ok || len(v.list.Children()) != 1 {
		t.Error("no repos: want only the empty state")
	}
	// The empty state wraps its description; the title stays one line.
	for _, l := range treetest.All[*widget.Label](v.list) {
		switch {
		case l.HasClass("description") && !l.Wrap():
			t.Error("the empty description does not wrap")
		case l.HasClass("title") && l.Wrap():
			t.Error("the empty title wraps")
		}
	}
}

func TestTreemanDropdownListAndCollapse(t *testing.T) {
	src := &fakeTreeman{status: treemanFixture(), ticks: make(chan struct{}, 1)}
	ctx := newTestContext(t, config.Defaults())
	ctx.Treeman = src
	v := openView(t, ctx, treemanDropdown).(*treemanView)

	if chips := treetest.WithClass(v.list, "treeman-stat"); len(chips) != 2 {
		t.Errorf("summary chips = %d, want ready and failed only", len(chips))
	}
	cards := treetest.WithClass(v.list, "treeman-repo")
	if len(cards) != 2 {
		t.Fatalf("repo cards = %d, want two", len(cards))
	}
	card := cards[0]
	header := treetest.WithClass(card, "treeman-repo-header")[0].(*widget.Item)
	fold := treetest.First[*widget.Revealer](t, card)
	if n := len(treetest.WithClass(fold, "treeman-wt")); n != 2 || !fold.Revealed() {
		t.Fatalf("lys-shell rows = %d revealed %v", n, fold.Revealed())
	}
	// A fresh card shows its open fold at once: a status refresh
	// rebuilds every card, so an animated fold would slide in on each.
	if p := fold.Progress(); p != 1 {
		t.Errorf("a fresh card's fold is at %v, want fully open", p)
	}
	open := onLoopOf(ctx, func() int { return fold.Measure(widget.Column, 300).Nat })
	if open == 0 {
		t.Fatal("an open fold takes no height")
	}
	doOnLoopOf(ctx, func() { header.ClickAt(widget.Point{}) })
	if fold.Revealed() || !v.collapsed["lys-shell"] {
		t.Error("the header did not fold the card")
	}
	if h := onLoopOf(ctx, func() int { fold.Finish(); return fold.Measure(widget.Column, 300).Nat }); h != 0 {
		t.Errorf("a folded card keeps %d of its rows' %d px of height", h, open)
	}
	// The fold survives a status refresh.
	src.ticks <- struct{}{}
	waitHeadless(t, "the refresh", func() bool { return treetest.WithClass(v.list, "treeman-repo")[0] != card })
	if treetest.First[*widget.Revealer](t, treetest.WithClass(v.list, "treeman-repo")[0]).Revealed() {
		t.Error("a refresh reopened the folded card")
	}

	// A row is the worktree's Item, its path as the tooltip and its
	// trailing slot showing the state badge at rest.
	row := treetest.WithClass(treetest.WithClass(v.list, "treeman-repo")[1], "treeman-wt")[0].(*revealItem)
	if row.TooltipText() != "/w/lys-ui" {
		t.Errorf("tooltip = %q", row.TooltipText())
	}
	slot := treetest.First[*widget.Stack](t, row)
	if slot.Visible() != "state" {
		t.Errorf("the trailing slot shows %q at rest, want the state", slot.Visible())
	}
}

// Hovering a worktree row swaps its state badge for the action cluster;
// leaving it brings the badge back.
func TestTreemanRowHoverSwapsTheActions(t *testing.T) {
	restore := widget.SetAnimationsInstant(true)
	t.Cleanup(restore)
	ctx := styledContext(t, config.Defaults())
	ctx.Treeman = &fakeTreeman{status: treemanFixture()}
	v := openView(t, ctx, treemanDropdown).(*treemanView)
	attachTheme(ctx, v)
	doOnLoopOf(ctx, func() {
		widget.SizeWithin(v, widget.Size{W: 440, H: 460})
		v.Arrange(render.Rect{W: 440, H: 460})
	})

	row := treetest.WithClass(v.list, "treeman-wt")[0].(*revealItem)
	slot := treetest.First[*widget.Stack](t, row)
	r := &widget.Router{Root: v}
	doOnLoopOf(ctx, func() {
		b := row.Bounds()
		r.Move(widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
		if slot.Visible() != "actions" {
			t.Errorf("hovered, the slot shows %q, want the actions", slot.Visible())
		}
		r.Leave()
		if slot.Visible() != "state" {
			t.Errorf("after leaving, the slot shows %q, want the state", slot.Visible())
		}
	})
}

func TestTreemanDropdownDetailAndActions(t *testing.T) {
	src := &fakeTreeman{status: treemanFixture(), ticks: make(chan struct{}, 1)}
	ctx := newTestContext(t, config.Defaults())
	ctx.Treeman = src
	alerts := &fakeAlert{}
	ctx.Alert = alerts.ask
	var toastMu sync.Mutex
	var toasts []string
	ctx.Toast = func(label, _ string) {
		toastMu.Lock()
		toasts = append(toasts, label)
		toastMu.Unlock()
	}
	v := openView(t, ctx, treemanDropdown).(*treemanView)

	doOnLoopOf(ctx, func() { v.openDetail("/w/feat") })
	if v.pages.Visible() != "detail" || itemText(v.title, "title") != "feat" || !v.back.Visible() {
		t.Fatalf("detail: page %q title %q back %v", v.pages.Visible(), itemText(v.title, "title"), v.back.Visible())
	}
	fields := treetest.WithClass(v.details, "treeman-detail-field")
	if len(fields) != 4 {
		t.Errorf("fields = %d, want repo, bucket, slug, path", len(fields))
	}

	// Prepare runs at once; reset asks first, in a modal alert naming
	// the worktree.
	doOnLoopOf(ctx, func() {
		v.run(treeman.ActionPrepare, "/w/feat")
		v.confirmReset("/w/feat")
	})
	if len(alerts.specs) != 1 || alerts.specs[0].detail != "/w/feat" ||
		alerts.specs[0].accept != i18n.T("dropdown-treeman-confirm-reset-accept") ||
		alerts.specs[0].cancel != i18n.T("dropdown-treeman-confirm-cancel") {
		t.Fatalf("alerts = %+v, want the reset question", alerts.specs)
	}
	doOnLoopOf(ctx, func() { alerts.answers[0](false) })
	if v.pages.Visible() != "detail" {
		t.Errorf("cancel left the page at %q", v.pages.Visible())
	}
	doOnLoopOf(ctx, func() {
		v.confirmReset("/w/feat")
		alerts.answers[1](true)
	})
	waitHeadless(t, "the actions", func() bool { return len(src.ran()) == 2 })
	// Each action runs on its own goroutine: the order is not theirs.
	if got := slices.Sorted(slices.Values(src.ran())); !slices.Equal(got, []string{"db reset /w/feat", "prepare --worktree /w/feat"}) {
		t.Errorf("ran = %q", got)
	}

	// A failed action toasts that it failed, its reason in the log.
	src.mu.Lock()
	src.actionErr = errors.New("busy")
	src.mu.Unlock()
	doOnLoopOf(ctx, func() { v.run(treeman.ActionTeardown, "/w/feat") })
	waitHeadless(t, "the failure toast", func() bool {
		toastMu.Lock()
		defer toastMu.Unlock()
		return len(toasts) == 1
	})
	if toasts[0] != i18n.T("dropdown-treeman-action-failed") {
		t.Errorf("toast = %q, want the summary alone", toasts[0])
	}

	// The worktree going away drops back to the list.
	next := treemanFixture()
	next.Repos[0].Worktrees = next.Repos[0].Worktrees[:1]
	src.setStatus(next)
	src.ticks <- struct{}{}
	waitHeadless(t, "back to the list", func() bool { return v.pages.Visible() == "list" })
	if itemText(v.title, "title") != i18n.T("dropdown-treeman-title") || v.back.Visible() {
		t.Error("the header kept the detail state")
	}
}

func TestTreemanTeardownRunsWithoutAsking(t *testing.T) {
	src := &fakeTreeman{status: treemanFixture(), ticks: make(chan struct{}, 1)}
	ctx := newTestContext(t, config.Defaults())
	ctx.Treeman = src
	alerts := &fakeAlert{}
	ctx.Alert = alerts.ask
	v := openView(t, ctx, treemanDropdown).(*treemanView)
	row := treetest.WithClass(v.list, "treeman-wt")[0].(*revealItem)
	slot := treetest.First[*widget.Stack](t, row)
	path := row.TooltipText()
	doOnLoopOf(ctx, treetest.Button(t, slot.Page("actions"), i18n.T("dropdown-treeman-action-teardown")).OnClick)
	waitHeadless(t, "the teardown", func() bool { return slices.Equal(src.ran(), []string{"worktree delete " + path + " --yes"}) })
	if len(alerts.specs) != 0 {
		t.Fatalf("the teardown asked %+v, want it to run without a question", alerts.specs)
	}
	doOnLoopOf(ctx, treetest.Button(t, slot.Page("actions"), i18n.T("dropdown-treeman-action-reset")).OnClick)
	if len(alerts.specs) != 1 || alerts.specs[0].detail != path {
		t.Fatalf("alerts = %+v, want the reset still to ask about %s", alerts.specs, path)
	}
	if ran := src.ran(); len(ran) != 1 {
		t.Fatalf("an unanswered reset ran: %q", ran)
	}
}

func TestTreemanRowKeyboardReachesItsActions(t *testing.T) {
	ctx := styledContext(t, config.Defaults())
	src := &fakeTreeman{status: treemanFixture()}
	ctx.Treeman = src
	alerts := &fakeAlert{}
	ctx.Alert = alerts.ask
	v := openView(t, ctx, treemanDropdown).(*treemanView)
	attachTheme(ctx, v)
	doOnLoopOf(ctx, func() { layoutForKeys(v) })
	row := treetest.WithClass(v.list, "treeman-wt")[0].(*revealItem)
	slot := treetest.First[*widget.Stack](t, row)
	if slot.Visible() != "state" {
		t.Fatalf("at rest the slot shows %q, want the state", slot.Visible())
	}
	router := &widget.Router{Root: v}
	checkOnLoopOf(t, ctx, func() error { return tabUntil(router, v, row) })
	if slot.Visible() != "actions" {
		t.Fatalf("Tab onto the row shows %q, want the actions", slot.Visible())
	}
	teardown := treetest.Button(t, slot.Page("actions"), i18n.T("dropdown-treeman-action-teardown"))
	if got := widget.Describe(teardown).Name; got != i18n.T("dropdown-treeman-action-teardown") {
		t.Errorf("the teardown button reads %q to assistive technology", got)
	}
	checkOnLoopOf(t, ctx, func() error {
		if err := tabUntil(router, v, teardown); err != nil {
			return err
		}
		router.KeyAction(widget.KeyEnter, 0)
		return nil
	})
	waitHeadless(t, "Enter on teardown to run it", func() bool {
		return slices.Equal(src.ran(), []string{"worktree delete " + row.TooltipText() + " --yes"})
	})
	if len(alerts.specs) != 0 {
		t.Fatalf("alerts = %+v, want Enter on teardown to ask nothing", alerts.specs)
	}
	doOnLoopOf(ctx, func() {
		router.FocusNext()
		layoutForKeys(v)
	})
	if treetest.Contains(row, router.Focused()) {
		t.Fatalf("Tab past the last action stayed in the row on %T", router.Focused())
	}
	if slot.Visible() != "state" {
		t.Errorf("focus leaving the row shows %q, want the state", slot.Visible())
	}
	if err := onLoopOf(ctx, func() error { return router.SetFocus(row) }); err != nil {
		t.Fatal(err)
	}
	doOnLoopOf(ctx, func() { router.KeyAction(widget.KeyEnter, 0) })
	if v.pages.Visible() != "detail" || v.detail != row.TooltipText() {
		t.Errorf("Enter on the row opened %q for %q, want its details", v.pages.Visible(), v.detail)
	}
}

// A worktree's prepare button runs what its bucket needs: finalize on
// the failed one, which the daemon would refuse to prepare, and prepare
// on a stable one, each named for what it runs.
func TestTreemanPrepareButtonFinalizesAFailedWorktree(t *testing.T) {
	src := &fakeTreeman{status: treemanFixture(), ticks: make(chan struct{}, 1)}
	ctx := newTestContext(t, config.Defaults())
	ctx.Treeman = src
	v := openView(t, ctx, treemanDropdown).(*treemanView)
	for _, tc := range []struct{ path, label, ran string }{
		{"/w/feat", i18n.T("dropdown-treeman-action-finalize"), "worktree finalize /w/feat"},
		{"/w/lys-ui", i18n.T("dropdown-treeman-action-prepare"), "prepare --worktree /w/lys-ui"},
	} {
		before := len(src.ran())
		doOnLoopOf(ctx, func() {
			v.openDetail(tc.path)
			b := findButton(v.details, "treeman-prepare")
			if b == nil {
				t.Fatalf("%s: no prepare button", tc.path)
			}
			if b.TooltipText() != tc.label {
				t.Errorf("%s: prepare button named %q, want %q", tc.path, b.TooltipText(), tc.label)
			}
			b.OnClick()
		})
		waitHeadless(t, "the prepare action", func() bool { return len(src.ran()) == before+1 })
		if got := src.ran()[before]; got != tc.ran {
			t.Errorf("%s: prepare ran %q, want %q", tc.path, got, tc.ran)
		}
	}
}
