package bar

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/treeman"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// treemanLook is how a bucket shows: the status-dot and badge color
// class, and what it puts on the module's icon.
type treemanLook struct {
	variant  string
	activity config.TreemanActivity
}

var treemanLooks = map[treeman.Bucket]treemanLook{
	treeman.BucketStable: {variant: "success"},
	treeman.BucketUp:     {variant: "info", activity: config.TreemanActivity{Preparing: true}},
	treeman.BucketDown:   {variant: "warning", activity: config.TreemanActivity{TearingDown: true}},
	treeman.BucketFailed: {variant: "error", activity: config.TreemanActivity{Failed: true}},
}

func treemanLookOf(b treeman.Bucket) treemanLook { return treemanLooks[b] }

func treemanTerm[T interface {
	~string
	Known() bool
}](kind string, name T) string {
	if name.Known() {
		return shelllocale.T("dropdown-treeman-" + kind + "-" + string(name))
	}
	return shelllocale.T("dropdown-treeman-"+kind+"-unknown", i18n.Str("name", string(name)))
}

func treemanBranch(wt treeman.Worktree) string {
	if wt.Branch == "" {
		return shelllocale.T("dropdown-treeman-detached")
	}
	return wt.Branch
}

// treemanShown is a status as a query shows it: the repos with a
// matching worktree, each with only its matches, and the per-bucket
// counts of what shows.
type treemanShown struct {
	repos  []treemanRepoShown
	counts map[treeman.Bucket]uint32
}

// treemanRepoShown is one repo's card as a query shows it: its matching
// worktrees and the count its badge carries.
type treemanRepoShown struct {
	repo      treeman.Repo
	worktrees []treeman.Worktree
	total     uint32
}

// treemanQuery is the search text as a query: trimmed and lowercased,
// "" for none.
func treemanQuery(text string) string { return strings.ToLower(strings.TrimSpace(text)) }

// treemanFilter is what query shows of s: without a query every
// worktree; with one, the worktrees whose repository, branch or path
// contains it (case insensitive); the repos holding one, and the counts
// per bucket tallied over them.
func treemanFilter(s *treeman.Status, query string) treemanShown {
	shown := treemanShown{counts: map[treeman.Bucket]uint32{}}
	if s == nil {
		return shown
	}
	for _, repo := range s.Repos {
		repoMatches := query == "" || strings.Contains(strings.ToLower(repo.Repo), query)
		r := treemanRepoShown{repo: repo}
		for _, wt := range repo.Worktrees {
			if repoMatches || strings.Contains(strings.ToLower(wt.Branch), query) || strings.Contains(strings.ToLower(wt.Path), query) {
				r.worktrees = append(r.worktrees, wt)
				r.total++
				shown.counts[wt.Bucket]++
			}
		}
		if r.total > 0 {
			shown.repos = append(shown.repos, r)
		}
	}
	return shown
}

// first is the first shown worktree that has a path, the one Enter in
// the search opens.
func (s treemanShown) first() (string, bool) {
	for _, r := range s.repos {
		for _, wt := range r.worktrees {
			if wt.Path != "" {
				return wt.Path, true
			}
		}
	}
	return "", false
}

// Pages of the list page's stack.
const (
	treemanListNone    = "none"
	treemanListNoMatch = "no-match"
	treemanListRepos   = "repos"
)

// treemanView is the treeman dropdown: the repo list (a search field
// over bucket summary chips over accordion repo cards of worktree rows)
// and a worktree's detail page; the header's back button returns to
// the list.
type treemanView struct {
	ctx  ModuleContext
	font render.Font
	px   float64

	*widget.Box
	title    *widget.Item
	back     *widget.Button
	search   *widget.SearchEntry
	pages    *widget.Stack
	listPage *widget.Stack
	list     *widget.Box
	summary  *widget.Box
	repos    *widget.Box
	details  *widget.Box

	status    *treeman.Status
	query     string
	detail    string
	collapsed map[string]bool
	cards     *keyedRows[string, treeman.Repo, *treemanCard]
	chips     *widgets.KeptRows[treeman.Bucket, treemanChip]
	// detailed is what the detail page was built for.
	detailed treemanDetail

	*openFollow
	reads *refresher[*treeman.Status]
}

func treemanDropdown(ctx ModuleContext) widget.Widget {
	font, px := dropdownFont(ctx)
	v := &treemanView{ctx: ctx, font: font, px: px, collapsed: map[string]bool{}}
	v.cards = &keyedRows[string, treeman.Repo, *treemanCard]{key: func(r treeman.Repo) string { return r.Repo }, build: func(r treeman.Repo) *treemanCard { return v.newCard(r.Repo) }}
	v.chips = widgets.NewKeptRows(func(c treemanChip) treeman.Bucket { return c.bucket }, v.summaryChip)
	v.openFollow = newOpenFollow(ctx, v.follow)
	v.reads = newRefresher(ctx, v.life, v.read, v.apply)
	v.Box = widget.NewBox(widget.Column, 0, 0)
	v.AddClass("dropdown", "treeman-dropdown")
	v.back = iconButton(widget.NewThemeIcon(symbolic.ArrowLeft, int(px)), shelllocale.T("dropdown-treeman-back"), func() { v.openDetail("") }, css.Ghost, css.Icon)
	header, _, title := dropdownHeaderParts(font, ctx.Config.Treeman.IconName, shelllocale.T("dropdown-treeman-title"), v.back)
	v.title = title
	v.Append(header, false)

	th := widget.Current()
	v.search = dropdownSearch(font, px, shelllocale.T("dropdown-treeman-search"), v.filter)
	v.search.OnActivate = v.openFirstMatch
	v.search.AddClass("treeman-search")
	v.summary = widget.NewBox(widget.Row, 2*th.Spacing, 0)
	v.summary.AddClass("treeman-summary")
	v.repos = widget.NewBox(widget.Column, 2*th.Spacing, 0)
	v.list = widget.NewBox(widget.Column, 2*th.Spacing, 0)
	v.list.AddClass("treeman-list")
	v.list.Append(v.summary, false)
	v.list.Append(v.repos, false)
	v.listPage = pageStack()
	v.listPage.Add(treemanListNone, widgets.EmptyState(widget.TextFace{Font: font, Px: px}, ctx.Config.Treeman.IconName, shelllocale.T("dropdown-treeman-empty-title"), shelllocale.T("dropdown-treeman-empty-desc")))
	v.listPage.Add(treemanListNoMatch, widgets.EmptyState(widget.TextFace{Font: font, Px: px}, ctx.Config.Treeman.IconName, shelllocale.T("dropdown-treeman-no-match-title"), ""))
	v.listPage.Add(treemanListRepos, v.list)
	v.details = widget.NewBox(widget.Column, 2*th.Spacing, 0)
	v.details.AddClass("treeman-list", "treeman-detail")
	v.pages = pageStack()
	pageSlide(v.pages, ctx.Config)
	v.pages.Add("list", v.listPage)
	v.pages.Add("detail", v.details)
	scroll := dropdownScroll(v.pages, "treeman-scroll")
	content := dropdownContent()
	content.Append(v.search, false)
	content.Append(scroll, true)
	v.Append(content, true)

	v.apply(nil)
	return v
}

func (v *treemanView) read(context.Context) *treeman.Status {
	if v.ctx.Treeman == nil {
		return nil
	}
	return v.ctx.Treeman.Status()
}

// apply follows a status change: the list re-renders and the page
// resyncs.
func (v *treemanView) apply(s *treeman.Status) {
	v.status = s
	v.renderList()
	v.syncPage()
}

// filter follows the search's settled text: the list shows what the
// query matches.
func (v *treemanView) filter(text string) {
	v.query = treemanQuery(text)
	v.renderList()
}

// openFirstMatch is Enter in the search: with a query, the first
// matching worktree's details.
func (v *treemanView) openFirstMatch(text string) {
	q := treemanQuery(text)
	if q == "" {
		return
	}
	if path, ok := treemanFilter(v.status, q).first(); ok {
		v.openDetail(path)
	}
}

// dropdownFocus implements dropdownFocuser: the search takes the
// keyboard on the list page; the detail page has no input.
func (v *treemanView) dropdownFocus() widget.Widget {
	if v.pages.Visible() == "list" {
		return v.search
	}
	return nil
}

// openDetail is OpenDetail and Back ("" is the list).
func (v *treemanView) openDetail(path string) {
	v.detail = path
	v.syncPage()
}

// syncPage is the detail page while its worktree exists,
// else back to the list (a teardown finishing under the open page).
func (v *treemanView) syncPage() {
	if v.detail != "" && v.status != nil {
		if repo, wt, ok := v.status.FindWorktree(v.detail); ok {
			v.title.SetTitle(treemanBranch(wt))
			v.back.SetVisible(true)
			v.search.SetVisible(false)
			v.renderDetail(repo, wt)
			v.pages.Show("detail")
			return
		}
	}
	v.detail = ""
	v.title.SetTitle(shelllocale.T("dropdown-treeman-title"))
	v.back.SetVisible(false)
	v.search.SetVisible(true)
	v.pages.Show("list")
}

// badge is lys-ui's Badge: the quiet secondary fill, or with a status
// variant the status color's fill.
func (v *treemanView) badge(text, variant string) *widget.Badge {
	b := widget.NewBadge(v.font, text)
	if variant == "" {
		b.SetVariant(widget.BadgeSecondary)
	} else {
		b.AddClass(variant)
	}
	return b
}

func (v *treemanView) stateBadge(wt treeman.Worktree) *widget.Badge {
	return v.badge(treemanTerm("state", wt.State), treemanLookOf(wt.Bucket).variant)
}

// mainBadge marks the repository's main worktree: lys-ui's outline
// badge.
func (v *treemanView) mainBadge() *widget.Badge {
	b := widget.NewBadge(v.font, shelllocale.T("dropdown-treeman-main"))
	b.SetVariant(widget.BadgeOutline)
	b.AddClass("treeman-badge", "main")
	return b
}

// worktreeItem is a worktree as lys-ui's Item: its status dot as the
// bare media, its branch as the one-line title, the main badge when it
// is the main worktree.
func (v *treemanView) worktreeItem(wt treeman.Worktree) *widget.Item {
	it := widget.NewItem(v.font, treemanBranch(wt), "")
	it.SetSmall(true)
	it.SetEllipsize(true)
	it.SetMedia(statusDot(treemanLookOf(wt.Bucket).variant), widget.MediaBare)
	if wt.IsMain {
		it.AddAction(v.mainBadge())
	}
	return it
}

// renderList shows what the query matches of the status: the
// summary over the matching repos' cards, each card and row kept from
// the last render while its repo and worktree are unchanged.
func (v *treemanView) renderList() {
	var repos []treeman.Repo
	if v.status != nil {
		repos = v.status.Repos
	}
	cards := v.cards.hold(repos)
	children := make([]widget.Widget, len(cards))
	for i, c := range cards {
		children[i] = c
	}
	v.repos.SetChildren(children...)
	if len(repos) == 0 {
		v.listPage.Show(treemanListNone)
		return
	}
	shown := treemanFilter(v.status, v.query)
	if len(shown.repos) == 0 {
		v.listPage.Show(treemanListNoMatch)
		return
	}
	v.renderSummary(shown.counts)
	visible := make(map[*treemanCard]bool, len(shown.repos))
	for _, r := range shown.repos {
		c := v.cards.At(r.repo.Repo)
		visible[c] = true
		c.sync(v, r)
	}
	for _, c := range cards {
		c.SetVisible(visible[c])
	}
	v.listPage.Show(treemanListRepos)
}

// treemanChip is one bucket of the summary and its count.
type treemanChip struct {
	bucket treeman.Bucket
	count  uint32
}

func (c treemanChip) text() string {
	return strconv.FormatUint(uint64(c.count), 10) + " " + treemanTerm("bucket", c.bucket)
}

// renderSummary is the per-bucket chip row, treeman's buckets in their
// order, then any it reported that this client does not know.
func (v *treemanView) renderSummary(counts map[treeman.Bucket]uint32) {
	order := treemanBucketOrder(counts)
	chips := make([]treemanChip, len(order))
	for i, bucket := range order {
		chips[i] = treemanChip{bucket: bucket, count: counts[bucket]}
	}
	v.summary.SetChildren(v.chips.Of(chips)...)
}

func (v *treemanView) summaryChip(c treemanChip) widgets.KeptRow[treemanChip] {
	chip := widget.NewBox(widget.Row, widget.Current().Spacing/2, 0)
	chip.AddClass("treeman-stat")
	chip.AppendAligned(statusDot(treemanLookOf(c.bucket).variant), false, widget.AlignCenter)
	label := widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, c.text(), 0)
	label.AddClass("treeman-stat-label", css.Caption, css.DimLabel)
	chip.AppendAligned(label, false, widget.AlignCenter)
	return widgets.KeptRow[treemanChip]{Root: chip, Show: func(c treemanChip) { label.SetText(c.text()) }}
}

func treemanBucketOrder(counts map[treeman.Bucket]uint32) []treeman.Bucket {
	rank := func(b treeman.Bucket) int {
		if i := slices.Index(treeman.Buckets, b); i >= 0 {
			return i
		}
		return len(treeman.Buckets)
	}
	order := slices.Collect(maps.Keys(counts))
	slices.SortFunc(order, func(a, b treeman.Bucket) int { return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a, b)) })
	return order
}

// treemanCard is a repo's card: lys-ui's card whose header Item (the
// chevron, the repo, its worktree count) folds the worktree rows into
// a slide-down revealer. Its rows are kept per worktree, so a refresh
// rebuilds only the worktrees that changed.
type treemanCard struct {
	*widget.Box
	chevron *widget.Icon
	count   *widget.Badge
	fold    *widget.Revealer
	group   *widget.ItemGroup
	rows    *keyedRows[treeman.Worktree, treeman.Worktree, widget.Widget]
}

// treemanFace is wt without when its state changed, which nothing here
// shows.
func treemanFace(wt treeman.Worktree) treeman.Worktree {
	wt.StateChangedAt = time.Time{}
	return wt
}

// newCard builds name's card, folded as the fold was left. A click on
// the header slides the fold and, without a query, is kept across
// refreshes; while a query holds every matching card open, a click
// leaves the kept fold alone.
func (v *treemanView) newCard(name string) *treemanCard {
	c := &treemanCard{Box: widget.NewBox(widget.Column, 0, 0), group: widget.NewItemGroup(), rows: &keyedRows[treeman.Worktree, treeman.Worktree, widget.Widget]{key: treemanFace, build: v.worktreeRow}}
	c.AddClass(css.Card, "treeman-repo")
	expanded := !v.collapsed[name]
	c.fold = widget.NewRevealer(c.group)
	slideOpen(c.fold, v.ctx.Config)
	head := widget.NewItem(v.font, name, "")
	head.SetSmall(true)
	head.SetEllipsize(true)
	head.AddClass("treeman-repo-header")
	c.chevron = widget.NewThemeIcon(treemanChevron(expanded), itemIconPx)
	head.SetMedia(c.chevron, widget.MediaBare)
	c.count = v.badge("", "")
	head.AddAction(c.count)
	head.SetOnActivate(func() {
		open := !c.fold.Revealed()
		c.setOpen(open)
		if v.query != "" {
			return
		}
		if open {
			delete(v.collapsed, name)
		} else {
			v.collapsed[name] = true
		}
	})
	c.setOpen(expanded)
	// A fresh card shows its fold as it stands; only a click slides it.
	c.fold.Finish()
	c.Append(head, false)
	c.Append(c.fold, false)
	return c
}

// setOpen folds or unfolds the card's rows.
func (c *treemanCard) setOpen(open bool) {
	c.fold.SetRevealed(open)
	c.chevron.SetThemeName(treemanChevron(open))
}

// sync shows r on the card: its count, its matching rows, a row built
// only for a worktree it has not shown as it stands, and its fold
// open while a query holds, else as it was left, without a slide.
func (c *treemanCard) sync(v *treemanView, r treemanRepoShown) {
	c.rows.hold(r.repo.Worktrees)
	items := make([]widget.Widget, len(r.worktrees))
	for i, wt := range r.worktrees {
		items[i] = c.rows.At(treemanFace(wt))
	}
	c.group.SetItems(items...)
	c.count.SetText(strconv.FormatUint(uint64(r.total), 10))
	if open := v.query != "" || !v.collapsed[r.repo.Repo]; open != c.fold.Revealed() {
		c.setOpen(open)
		c.fold.Finish()
	}
}

func treemanChevron(expanded bool) string {
	if expanded {
		return symbolic.ChevronDown
	}
	return symbolic.ChevronRight
}

// worktreeRow is the worktree's Item, whose trailing slot shows its
// state badge at rest and, while hovered or focused, its action cluster
// in the badge's place; activating the row opens its details.
func (v *treemanView) worktreeRow(wt treeman.Worktree) widget.Widget {
	row := v.worktreeItem(wt)
	row.AddClass("treeman-wt")
	row.SetTooltip(wt.Path)
	state := v.stateBadge(wt)
	if wt.Path == "" {
		row.AddAction(state)
		return row
	}
	path := wt.Path
	buttons := append([]*widget.Button{ghostIconButton(widget.NewThemeIcon(symbolic.Info, itemIconPx), shelllocale.T("dropdown-treeman-action-info"), func() { v.openDetail(path) })}, v.actionButtons(wt)...)
	slot := widget.NewStack()
	crossfade(slot, v.ctx.Config)
	slot.Add("state", atEnd(state))
	slot.Add("actions", treemanActions(buttons))
	row.SetOnActivate(func() { v.openDetail(path) })
	row.AddAction(slot)
	return widget.NewContextMenuFunc(v.font, newRevealSlot(row, slot, "state", "actions"), func() []widget.MenuItem { return buttonItems(buttons...) })
}

// actionButtons are the worktree's buttons: prepare, which on a failed
// worktree runs its setup again first, reset, which is confirmed, and
// teardown.
func (v *treemanView) actionButtons(wt treeman.Worktree) []*widget.Button {
	path := wt.Path
	prepare := wt.PrepareAction()
	return []*widget.Button{
		ghostIconButton(widget.NewThemeIcon(symbolic.RefreshCw, itemIconPx), treemanPrepareLabel(prepare), func() { v.run(prepare, path) }, "treeman-prepare"),
		ghostIconButton(widget.NewThemeIcon(symbolic.RotateCcw, itemIconPx), shelllocale.T("dropdown-treeman-action-reset"), func() { v.confirmReset(path) }),
		ghostIconButton(widget.NewThemeIcon(symbolic.Delete, itemIconPx), shelllocale.T("dropdown-treeman-action-teardown"), func() { v.run(treeman.ActionTeardown, path) }),
	}
}

// treemanActions lays a worktree's buttons out in a row.
func treemanActions(buttons []*widget.Button) *widget.Box {
	row := widget.NewBox(widget.Row, widget.Current().Spacing/2, 0)
	row.AddClass("treeman-actions")
	for _, b := range buttons {
		row.Append(b, false)
	}
	return row
}

// treemanPrepareLabel names the prepare button for what it runs.
func treemanPrepareLabel(a treeman.Action) string {
	if a == treeman.ActionFinalize {
		return shelllocale.T("dropdown-treeman-action-finalize")
	}
	return shelllocale.T("dropdown-treeman-action-prepare")
}

// run queues the action off the loop; a failure toasts.
func (v *treemanView) run(action treeman.Action, path string) {
	src := v.ctx.Treeman
	if src == nil {
		return
	}
	v.ctx.Go(func() {
		if err := src.RunAction(context.Background(), action, path); err != nil {
			toastFailure(v.ctx.Toast, "treeman", shelllocale.T("dropdown-treeman-action-failed"), err)
		}
	})
}

// confirmReset asks before a reset: a modal alert with the
// reset title and the worktree path, Cancel the default, and the
// action runs only when the accept button answers.
func (v *treemanView) confirmReset(path string) {
	v.ctx.showAlert(alertSpec{
		message: shelllocale.T("dropdown-treeman-confirm-reset-title"),
		detail:  path,
		cancel:  shelllocale.T("dropdown-treeman-confirm-cancel"),
		accept:  shelllocale.T("dropdown-treeman-confirm-reset-accept"),
	}, func(accepted bool) {
		if accepted {
			v.run(treeman.ActionReset, path)
		}
	})
}

// treemanDetail is everything the detail page shows.
type treemanDetail struct {
	repo     string
	worktree treeman.Worktree
}

// renderDetail is an item card with the worktree as its
// subject (its dot, branch and badges) over a row per field, and the
// actions under it at the end.
func (v *treemanView) renderDetail(repo treeman.Repo, wt treeman.Worktree) {
	detail := treemanDetail{repo: repo.Repo, worktree: treemanFace(wt)}
	if detail == v.detailed {
		return
	}
	v.detailed = detail
	v.details.Clear()
	card, group := itemCard()
	card.AddClass("treeman-detail-fields")
	head := v.worktreeItem(wt)
	head.AddClass("treeman-detail-head")
	head.AddAction(v.stateBadge(wt))
	group.Append(head)
	group.Append(v.field(shelllocale.T("dropdown-treeman-detail-repo"), repo.Repo))
	group.Append(v.field(shelllocale.T("dropdown-treeman-detail-bucket"), treemanTerm("bucket", wt.Bucket)))
	if wt.Slug != "" {
		group.Append(v.field(shelllocale.T("dropdown-treeman-detail-slug"), wt.Slug))
	}
	if wt.Path != "" {
		group.Append(v.wrappingField(shelllocale.T("dropdown-treeman-detail-path"), wt.Path))
	}
	v.details.Append(card, false)
	if wt.Path != "" {
		row := widget.NewBox(widget.Row, 0, 0)
		row.AddClass("treeman-detail-actions")
		row.Append(widget.NewSpacer(0, 0), true)
		row.Append(treemanActions(v.actionButtons(wt)), false)
		v.details.Append(row, false)
	}
}

// field is one key/value row: the value over its key, as an Item's
// title over its description, truncated.
func (v *treemanView) field(key, value string) *widget.Item {
	it := widget.NewItem(v.font, value, key)
	it.SetSmall(true)
	it.SetEllipsize(true)
	it.AddClass("treeman-detail-field")
	return it
}

// wrappingField is a field whose value wraps instead of truncating: a
// path.
func (v *treemanView) wrappingField(key, value string) *widget.Item {
	it := v.field(key, value)
	it.SetEllipsize(false)
	return it
}

// follow re-renders on every status change until the dropdown closes.
func (v *treemanView) follow(life context.Context) {
	if v.ctx.Treeman == nil {
		return
	}
	followInto(life, "treeman", infallibleStop(v.ctx.Treeman.Subscribe), v.reads)
}
