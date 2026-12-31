package bar

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/treeman"
	"github.com/stubbedev/lys/ui/widget"
)

func treemanFixture() *treeman.Status {
	return &treeman.Status{Total: 3, Stable: 2, Failed: 1, Repos: []treeman.Repo{
		{Repo: "acme-shell", Total: 2, Worktrees: []treeman.Worktree{
			{Branch: "master", Slug: "acme-shell-master", State: treeman.StateReady, Bucket: treeman.BucketStable, IsMain: true, Path: "/w/acme-shell"},
			{Branch: "feat", Slug: "acme-shell-feat", State: treeman.StateError, Bucket: treeman.BucketFailed, Path: "/w/feat"},
		}},
		{Repo: "acme-ui", Total: 1, Worktrees: []treeman.Worktree{
			{Branch: "main", State: treeman.StateReady, Bucket: treeman.BucketStable, IsMain: true, Path: "/w/acme-ui"},
		}},
	}}
}

// Every bucket and state treeman 3 reports has its color and its own
// name; one it does not know keeps no status color and reads as
// unknown, naming what treeman sent, never as one it knows.
func TestTreemanBucketAndStateTerms(t *testing.T) {
	for b, want := range map[treeman.Bucket]string{
		treeman.BucketStable: "success", treeman.BucketUp: "info", treeman.BucketDown: "warning", treeman.BucketFailed: "error", "sideways": "",
	} {
		if got := treemanLookOf(b).variant; got != want {
			t.Errorf("variant(%q) = %q, want %q", b, got, want)
		}
	}
	if got := treemanTerm("bucket", treeman.BucketDown); got != shelllocale.T("dropdown-treeman-bucket-down") {
		t.Errorf("down reads %q", got)
	}
	names := map[string]bool{}
	for _, b := range treeman.Buckets {
		names[treemanTerm("bucket", b)] = true
	}
	for _, s := range treeman.States {
		names[treemanTerm("state", s)] = true
		if got := treemanTerm("state", s); strings.HasPrefix(got, "dropdown-treeman-") {
			t.Errorf("state %q has no message: %q", s, got)
		}
	}
	for _, unknown := range []string{treemanTerm("bucket", treeman.Bucket("sideways")), treemanTerm("state", treeman.State("frobnicating"))} {
		if names[unknown] || strings.HasPrefix(unknown, "dropdown-treeman-") {
			t.Errorf("an unknown name reads %q, like a known one or no message", unknown)
		}
	}
	if got, want := treemanTerm("state", treeman.State("frobnicating")), shelllocale.T("dropdown-treeman-state-unknown", i18n.Str("name", "frobnicating")); got != want || !strings.Contains(got, "frobnicating") {
		t.Errorf("an unknown state reads %q, want %q naming it", got, want)
	}
	if got := treemanBranch(treeman.Worktree{}); got != shelllocale.T("dropdown-treeman-detached") {
		t.Errorf("a detached worktree is titled %q", got)
	}
}

func TestTreemanDropdownEmpty(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	v := openView(t, ctx, treemanDropdown).(*treemanView)
	if v.listPage.Visible() != treemanListNone || v.back.Visible() {
		t.Errorf("no service: list shows %q, back shown %v", v.listPage.Visible(), v.back.Visible())
	}
	ctx.Treeman = &fakeTreeman{status: &treeman.Status{}}
	v = openView(t, ctx, treemanDropdown).(*treemanView)
	empty, ok := v.listPage.Page(treemanListNone).(*widget.StatusPage)
	if !ok || v.listPage.Visible() != treemanListNone {
		t.Fatalf("no repos: list shows %q, want only the empty state", v.listPage.Visible())
	}
	// The empty state wraps its description; the title stays one line.
	for _, l := range treetest.All[*widget.Label](empty) {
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
		t.Fatalf("acme-shell rows = %d revealed %v", n, fold.Revealed())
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
	if fold.Revealed() || !v.collapsed["acme-shell"] {
		t.Error("the header did not fold the card")
	}
	if h := onLoopOf(ctx, func() int { fold.Finish(); return fold.Measure(widget.Column, 300).Nat }); h != 0 {
		t.Errorf("a folded card keeps %d of its rows' %d px of height", h, open)
	}
	// The fold survives a status refresh, which keeps the card and
	// rebuilds only the worktree that changed.
	rows := treetest.WithClass(card, "treeman-wt")
	next := treemanFixture()
	next.Repos[0].Worktrees[1].State = treeman.StatePreparing
	next.Repos[0].Worktrees[1].Bucket = treeman.BucketUp
	src.setStatus(next)
	src.ticks <- struct{}{}
	waitHeadless(t, ctx.loop, "the refresh", func() bool { return treetest.WithClass(card, "treeman-wt")[1] != rows[1] })
	if treetest.WithClass(v.list, "treeman-repo")[0] != card || treetest.WithClass(card, "treeman-wt")[0] != rows[0] {
		t.Error("a refresh rebuilt a card or row that did not change")
	}
	if fold.Revealed() {
		t.Error("a refresh reopened the folded card")
	}

	// A row is the worktree's Item, its path as the tooltip and its
	// trailing slot showing the state badge at rest.
	row := treetest.WithClass(treetest.WithClass(v.list, "treeman-repo")[1], "treeman-wt")[0].(*revealItem)
	if row.TooltipText() != "/w/acme-ui" {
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
		alerts.specs[0].accept != shelllocale.T("dropdown-treeman-confirm-reset-accept") ||
		alerts.specs[0].cancel != shelllocale.T("dropdown-treeman-confirm-cancel") {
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
	waitHeadless(t, ctx.loop, "the actions", func() bool { return len(src.ran()) == 2 })
	// Each action runs on its own goroutine: the order is not theirs.
	if got := slices.Sorted(slices.Values(src.ran())); !slices.Equal(got, []string{"db prepare /w/feat", "db reset /w/feat"}) {
		t.Errorf("ran = %q", got)
	}

	// A failed action toasts that it failed, its reason in the log.
	src.mu.Lock()
	src.actionErr = errors.New("busy")
	src.mu.Unlock()
	doOnLoopOf(ctx, func() { v.run(treeman.ActionTeardown, "/w/feat") })
	waitHeadless(t, ctx.loop, "the failure toast", func() bool {
		toastMu.Lock()
		defer toastMu.Unlock()
		return len(toasts) == 1
	})
	if toasts[0] != shelllocale.T("dropdown-treeman-action-failed") {
		t.Errorf("toast = %q, want the summary alone", toasts[0])
	}

	// The worktree going away drops back to the list.
	next := treemanFixture()
	next.Repos[0].Worktrees = next.Repos[0].Worktrees[:1]
	src.setStatus(next)
	src.ticks <- struct{}{}
	waitHeadless(t, v.ctx.loop, "back to the list", func() bool { return v.pages.Visible() == "list" })
	if itemText(v.title, "title") != shelllocale.T("dropdown-treeman-title") || v.back.Visible() {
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
	doOnLoopOf(ctx, treetest.Button(t, slot.Page("actions"), shelllocale.T("dropdown-treeman-action-teardown")).OnClick)
	waitHeadless(t, ctx.loop, "the teardown", func() bool { return slices.Equal(src.ran(), []string{"worktree delete " + path + " --yes"}) })
	if len(alerts.specs) != 0 {
		t.Fatalf("the teardown asked %+v, want it to run without a question", alerts.specs)
	}
	doOnLoopOf(ctx, treetest.Button(t, slot.Page("actions"), shelllocale.T("dropdown-treeman-action-reset")).OnClick)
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
	teardown := treetest.Button(t, slot.Page("actions"), shelllocale.T("dropdown-treeman-action-teardown"))
	if got := widget.Describe(teardown).Name; got != shelllocale.T("dropdown-treeman-action-teardown") {
		t.Errorf("the teardown button reads %q to assistive technology", got)
	}
	checkOnLoopOf(t, ctx, func() error {
		if err := tabUntil(router, v, teardown); err != nil {
			return err
		}
		router.KeyAction(widget.KeyEnter, 0)
		return nil
	})
	waitHeadless(t, ctx.loop, "Enter on teardown to run it", func() bool {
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
		{"/w/feat", shelllocale.T("dropdown-treeman-action-finalize"), "worktree setup /w/feat"},
		{"/w/acme-ui", shelllocale.T("dropdown-treeman-action-prepare"), "db prepare /w/acme-ui"},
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
		waitHeadless(t, ctx.loop, "the prepare action", func() bool { return len(src.ran()) == before+1 })
		if got := src.ran()[before]; got != tc.ran {
			t.Errorf("%s: prepare ran %q, want %q", tc.path, got, tc.ran)
		}
	}
}

// The filter matches a query against the repository, the branch and the
// path, case-insensitively, and counts only what it shows; no query
// shows the status as the daemon reported it.
func TestTreemanFilter(t *testing.T) {
	s := treemanFixture()
	type shownRepo struct {
		repo     string
		branches []string
		total    uint32
	}
	summarize := func(shown treemanShown) []shownRepo {
		var out []shownRepo
		for _, r := range shown.repos {
			var branches []string
			for _, wt := range r.worktrees {
				branches = append(branches, wt.Branch)
			}
			out = append(out, shownRepo{r.repo.Repo, branches, r.total})
		}
		return out
	}
	for _, tc := range []struct {
		name, query string
		repos       []shownRepo
		counts      map[treeman.Bucket]uint32
	}{
		{"none", "", []shownRepo{{"acme-shell", []string{"master", "feat"}, 2}, {"acme-ui", []string{"main"}, 1}}, map[treeman.Bucket]uint32{treeman.BucketStable: 2, treeman.BucketFailed: 1}},
		{"branch", "feat", []shownRepo{{"acme-shell", []string{"feat"}, 1}}, map[treeman.Bucket]uint32{treeman.BucketFailed: 1}},
		{"branch alone", "master", []shownRepo{{"acme-shell", []string{"master"}, 1}}, map[treeman.Bucket]uint32{treeman.BucketStable: 1}},
		{"repo, any case", treemanQuery(" ACME-UI "), []shownRepo{{"acme-ui", []string{"main"}, 1}}, map[treeman.Bucket]uint32{treeman.BucketStable: 1}},
		{"path", "w/acme", []shownRepo{{"acme-shell", []string{"master"}, 1}, {"acme-ui", []string{"main"}, 1}}, map[treeman.Bucket]uint32{treeman.BucketStable: 2}},
		{"nothing", "nope", nil, map[treeman.Bucket]uint32{}},
	} {
		shown := treemanFilter(s, tc.query)
		if got := summarize(shown); !reflect.DeepEqual(got, tc.repos) {
			t.Errorf("%s: shows %+v, want %+v", tc.name, got, tc.repos)
		}
		if !maps.Equal(shown.counts, tc.counts) {
			t.Errorf("%s: counts %v, want %v", tc.name, shown.counts, tc.counts)
		}
	}
	if shown := treemanFilter(nil, "feat"); shown.repos != nil || len(shown.counts) != 0 {
		t.Errorf("no status shows %+v", shown)
	}
}

// searchTreeman types query into the search and lets it settle.
func searchTreeman(ctx ModuleContext, v *treemanView, query string) {
	doOnLoopOf(ctx, func() {
		v.search.SetText(query)
		v.search.OnSearchChanged(v.search.Text())
	})
}

// shownCards are the repo cards the list shows.
func shownCards(v *treemanView) []widget.Widget {
	var out []widget.Widget
	for _, c := range treetest.WithClass(v.list, "treeman-repo") {
		if c.(*treemanCard).Visible() {
			out = append(out, c)
		}
	}
	return out
}

func rowBranches(card widget.Widget) []string {
	var out []string
	for _, r := range treetest.WithClass(card, "treeman-wt") {
		out = append(out, r.(*revealItem).Title())
	}
	return out
}

// A query leaves only the matching rows and their cards, open whatever
// their fold, and counts only them; a status refresh keeps it, and
// clearing it brings back the whole list with its folds as they were.
func TestTreemanSearchFiltersTheList(t *testing.T) {
	src := &fakeTreeman{status: treemanFixture(), ticks: make(chan struct{}, 1)}
	ctx := newTestContext(t, config.Defaults())
	ctx.Treeman = src
	v := openView(t, ctx, treemanDropdown).(*treemanView)
	shell := v.cards.At("acme-shell")
	head := treetest.WithClass(shell, "treeman-repo-header")[0].(*widget.Item)
	doOnLoopOf(ctx, func() { head.ClickAt(widget.Point{}) })
	if shell.fold.Revealed() {
		t.Fatal("the header did not fold the card")
	}

	searchTreeman(ctx, v, "FEAT")
	cards := shownCards(v)
	if len(cards) != 1 || cards[0] != shell || !slices.Equal(rowBranches(shell), []string{"feat"}) {
		t.Fatalf("query feat shows %d cards, acme-shell rows %q, want acme-shell with feat alone", len(cards), rowBranches(shell))
	}
	if !shell.fold.Revealed() || shell.count.Text() != "1" {
		t.Errorf("a matching card: open %v count %q, want open with 1", shell.fold.Revealed(), shell.count.Text())
	}
	if chips := treetest.WithClass(v.list, "treeman-stat"); len(chips) != 1 {
		t.Errorf("summary chips = %d, want the failed one alone", len(chips))
	}

	feat := treetest.WithClass(shell, "treeman-wt")[0]
	next := treemanFixture()
	next.Repos[1].Worktrees[0].State = treeman.StatePreparing
	src.setStatus(next)
	src.ticks <- struct{}{}
	waitHeadless(t, v.ctx.loop, "the refresh", func() bool { return v.status == next })
	if v.search.Text() != "FEAT" || len(shownCards(v)) != 1 || treetest.WithClass(shell, "treeman-wt")[0] != feat {
		t.Errorf("a refresh while filtering: query %q, %d cards, row kept %v", v.search.Text(), len(shownCards(v)), treetest.WithClass(shell, "treeman-wt")[0] == feat)
	}

	searchTreeman(ctx, v, "")
	if n := len(shownCards(v)); n != 2 || !slices.Equal(rowBranches(shell), []string{"master", "feat"}) {
		t.Errorf("cleared: %d cards, acme-shell rows %q, want both cards and every row", n, rowBranches(shell))
	}
	if shell.fold.Revealed() || !v.cards.At("acme-ui").fold.Revealed() {
		t.Error("clearing the query lost the folds as they were")
	}
	if chips := treetest.WithClass(v.list, "treeman-stat"); len(chips) != 2 {
		t.Errorf("summary chips = %d, want ready and failed", len(chips))
	}
}

// A query that matches nothing shows its own empty state, not an empty
// list; the no-worktrees state stays for a status with none.
func TestTreemanSearchWithoutMatches(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	ctx.Treeman = &fakeTreeman{status: treemanFixture()}
	v := openView(t, ctx, treemanDropdown).(*treemanView)
	searchTreeman(ctx, v, "nope")
	if v.listPage.Visible() != treemanListNoMatch {
		t.Fatalf("no match: the list shows %q", v.listPage.Visible())
	}
	var title string
	for _, l := range treetest.All[*widget.Label](v.listPage.Page(treemanListNoMatch)) {
		if l.HasClass("title") {
			title = l.Text()
		}
	}
	if title != shelllocale.T("dropdown-treeman-no-match-title") {
		t.Errorf("no-match title = %q", title)
	}
	searchTreeman(ctx, v, "feat")
	if v.listPage.Visible() != treemanListRepos {
		t.Errorf("a match: the list shows %q", v.listPage.Visible())
	}
}

// Opened from the keyboard, the dropdown focuses its search; the
// detail page has none and opens on no input.
func TestTreemanSearchTakesTheKeyboardOnTheListOnly(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	ctx.Treeman = &fakeTreeman{status: treemanFixture()}
	v := openView(t, ctx, treemanDropdown).(*treemanView)
	if got := onLoopOf(ctx, func() widget.Widget { return dropdownFocus(v, true) }); got != v.search || !v.search.Visible() {
		t.Errorf("from the keyboard the list focuses %T, search shown %v", got, v.search.Visible())
	}
	doOnLoopOf(ctx, func() { v.openDetail("/w/feat") })
	if v.search.Visible() || v.dropdownFocus() != nil {
		t.Errorf("the detail page: search shown %v, focus %T", v.search.Visible(), v.dropdownFocus())
	}
	doOnLoopOf(ctx, func() { v.openDetail("") })
	if !v.search.Visible() || v.dropdownFocus() != v.search {
		t.Error("back on the list the search is not shown and focused")
	}
}

// Esc clears a query, and only an empty search lets the dropdown close.
func TestTreemanSearchEscapeClearsFirst(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	ctx.Treeman = &fakeTreeman{status: treemanFixture()}
	v := openView(t, ctx, treemanDropdown).(*treemanView)
	searchTreeman(ctx, v, "feat")
	if !onLoopOf(ctx, v.search.ConsumeEscape) || v.search.Text() != "" {
		t.Fatalf("Esc on a query: text %q, want it taken and cleared", v.search.Text())
	}
	if onLoopOf(ctx, v.search.ConsumeEscape) {
		t.Error("Esc on the empty search was taken, want it to close the dropdown")
	}
}

// Enter in the search opens the first match; without a query or a
// match it stays on the list.
func TestTreemanSearchEnterOpensTheFirstMatch(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	ctx.Treeman = &fakeTreeman{status: treemanFixture()}
	v := openView(t, ctx, treemanDropdown).(*treemanView)
	for _, q := range []string{"", "nope"} {
		doOnLoopOf(ctx, func() { v.search.SetText(q); v.search.OnActivate(q) })
		if v.pages.Visible() != "list" {
			t.Errorf("Enter on %q opened %q", q, v.pages.Visible())
		}
	}
	doOnLoopOf(ctx, func() { v.search.SetText("feat"); v.search.OnActivate("feat") })
	if v.pages.Visible() != "detail" || v.detail != "/w/feat" {
		t.Errorf("Enter on feat opened %q for %q, want feat's details", v.pages.Visible(), v.detail)
	}
}

// The dropdown shows treeman 3's payload as it reads: the summary
// counts every bucket in treeman's order, then the one it does not
// know, named; each row's badge names its state, an unknown one as
// unknown with what treeman sent and without a status color; a
// detached worktree is titled as detached.
func TestTreemanDropdownShowsTreeman3Names(t *testing.T) {
	logtest.Capture(t)
	ctx := newTestContext(t, config.Defaults())
	ctx.Treeman = &fakeTreeman{status: decodeTreemanStatus(t, "status-crafted.json")}
	v := openView(t, ctx, treemanDropdown).(*treemanView)
	var chips []string
	for _, chip := range treetest.WithClass(v.list, "treeman-stat") {
		chips = append(chips, treetest.All[*widget.Label](chip)[0].Text())
	}
	wantChips := []string{
		"2 " + treemanTerm("bucket", treeman.BucketStable),
		"1 " + treemanTerm("bucket", treeman.BucketUp),
		"1 " + treemanTerm("bucket", treeman.BucketDown),
		"1 " + treemanTerm("bucket", treeman.BucketFailed),
		"1 " + shelllocale.T("dropdown-treeman-bucket-unknown", i18n.Str("name", "sideways")),
	}
	if !slices.Equal(chips, wantChips) {
		t.Errorf("chips %q, want %q", chips, wantChips)
	}
	badges := map[string]*widget.Badge{}
	for _, row := range treetest.WithClass(v.list, "treeman-wt") {
		badges[row.(*revealItem).Title()] = treetest.All[*widget.Badge](row)[0]
	}
	for title, want := range map[string]string{
		"tm-lys-error":   shelllocale.T("dropdown-treeman-state-error"),
		"tm-lys-leaving": shelllocale.T("dropdown-treeman-state-queued"),
		shelllocale.T("dropdown-treeman-detached"): shelllocale.T("dropdown-treeman-state-ready"),
		"tm-lys-new-state":                         shelllocale.T("dropdown-treeman-state-unknown", i18n.Str("name", "frobnicating")),
	} {
		b, ok := badges[title]
		if !ok {
			t.Errorf("no row titled %q in %v", title, slices.Collect(maps.Keys(badges)))
			continue
		}
		if b.Text() != want {
			t.Errorf("%s: badge %q, want %q", title, b.Text(), want)
		}
	}
	if b := badges["tm-lys-new-bucket"]; b == nil || b.Variant() != widget.BadgeSecondary {
		t.Errorf("a worktree in an unknown bucket has a status-colored badge")
	}
}
