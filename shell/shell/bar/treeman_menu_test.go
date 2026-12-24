package bar

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestTreemanWorktreeRowsOpenMenusOfTheirButtons(t *testing.T) {
	src := &fakeTreeman{status: treemanFixture(), ticks: make(chan struct{}, 1)}
	ctx := newTestContext(t, config.Defaults())
	ctx.Treeman = src
	v := openView(t, ctx, treemanDropdown).(*treemanView)
	size := widget.Size{W: 440, H: 460}
	menu := func(target widget.Boundser) []widget.MenuItem {
		return onHeadlessLoop(ctx.loop, func() []widget.MenuItem { return menutest.RightClick(t, v, target, size) })
	}
	row := treetest.WithClass(v.list, "treeman-wt")[0].(*revealItem)
	wt := treemanFixture().Repos[0].Worktrees[0]
	items := menu(row)
	want := []string{shelllocale.T("dropdown-treeman-action-info"), treemanPrepareLabel(wt.PrepareAction()), shelllocale.T("dropdown-treeman-action-reset"), shelllocale.T("dropdown-treeman-action-teardown")}
	if got := menutest.Labels(items); !slices.Equal(got, want) {
		t.Fatalf("the worktree's menu is %q, want %q", got, want)
	}
	onHeadlessLoop(ctx.loop, func() bool { menutest.Choose(t, items, shelllocale.T("dropdown-treeman-action-teardown")); return true })
	waitHeadless(t, ctx.loop, "the teardown", func() bool { return slices.Equal(src.ran(), []string{"worktree delete " + wt.Path + " --yes"}) })

	header := treetest.WithClass(v.list, "treeman-repo-header")[0].(widget.Boundser)
	if items := menu(header); items != nil {
		t.Errorf("a repository's header opened %q", menutest.Labels(items))
	}
}
