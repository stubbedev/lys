package client

import (
	"context"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/notes/digest"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

const (
	// versionsW is how wide the column of versions is at scale 1, and
	// versionsRoom what it and the text need to stand beside each other.
	versionsW, versionsRoom = 200, 520
)

// version is what the note once held, or holds now.
type version struct {
	notesapi.Version
	now bool
}

// versions has what the open note once held, and what came since.
type versions struct {
	c  *Client
	id notesapi.ID
	// all are the versions, what the note holds now first, and texts those that
	// were read, by their ID.
	all   []version
	now   string
	texts map[int64]string
	root  *widget.BreakpointBin
	list  *widget.ListBox
	text  *widget.BlockEditor
	// title names what is on show; pick is in its place where there is no room
	// for the list.
	title   *widget.Label
	pick    *widget.Button
	picked  *widget.Label
	changes *widget.Switch
	// marks is changes where there is no room for its words.
	marks    *widget.ToggleButton
	restore  *widget.Button
	restores *widget.Label
	// shown counts what was asked for, so that an answer that is late is dropped.
	shown int
}

// showVersions lists the versions of the open note beside what they held.
func (c *Client) showVersions() {
	c.cfg.Desk.Settled(func() {
		n := c.page.note
		if n == nil {
			return
		}
		id, now := n.ID(), n.Text.Document().Markdown()
		type kept struct {
			all  []notesapi.Version
			last []byte
		}
		ask(c, func(ctx context.Context) (k kept, err error) {
			if k.all, err = c.cfg.Service.Versions(ctx, id); err == nil && len(k.all) > 0 {
				k.last, err = c.cfg.Service.VersionText(ctx, id, k.all[0].ID)
			}
			return k, err
		}, func(k kept, err error) {
			switch {
			case err != nil:
				c.failed(locale.T().Get("notes-versions-failed"), err, c.showVersions)
			case len(k.all) == 0:
				c.cfg.Host.Toast(locale.T().Get("notes-no-versions"), nil)
			case c.page.note == n:
				c.page.compare(newVersions(c, id, now, k.all, string(k.last)))
				c.focusNote()
			}
		})
	})
}

func newVersions(c *Client, id notesapi.ID, now string, kept []notesapi.Version, last string) *versions {
	cfg, t := c.cfg, locale.T()
	v := &versions{c: c, id: id, now: now, texts: map[int64]string{kept[0].ID: last}}
	v.all = make([]version, 1, len(kept)+1)
	v.all[0].now, v.all[0].Changed = true, int64(diff.WordsChanged(last, now))
	for _, k := range kept {
		v.all = append(v.all, version{Version: k})
	}
	text, scroll := cfg.Desk.Reader(id, t.Get("notes-text"), func(l richtext.Link) { c.follow(l, id) })
	v.text = text

	v.list = widget.NewListBox()
	v.list.RemoveClass(css.BoxedList)
	v.list.SetSeparators(false)
	v.list.AddClass("places")
	v.list.SetAccessibleName(t.Get("notes-versions"))
	v.list.SetSelectionMode(widget.SelectionBrowse)
	for _, was := range v.all {
		v.list.Append(v.row(was))
	}
	v.list.SetHeaderFunc(func(r *widget.ListBoxRow) widget.Widget { return v.day(r.Index()) })
	v.list.OnSelectionChanged = func([]int) { v.show() }
	listed := widget.NewScroll(v.list)
	listed.VerticalOnly, listed.FillX, listed.FillY, listed.ShowBars, listed.Overlay = true, true, true, true, true
	column := widget.NewBox(widget.Column, 0, 0).Append(listed, true)
	column.SetSizeRequest(cfg.Px(versionsW), 0)
	column.AddClass("notes-versions")

	bar, narrow := v.newBar()
	body := widget.NewBox(widget.Row, 0, 0).Append(scroll, true).Append(column, false)
	v.root = widget.NewBreakpointBin(widget.NewBox(widget.Column, 0, 0).Append(bar, false).Append(body, true))
	fit := func(small bool) {
		column.SetVisible(!small)
		narrow(small)
	}
	fit(false)
	v.root.Add(widget.Breakpoint{Max: cfg.Px(versionsRoom), Apply: func() { fit(true) }, Unapply: func() { fit(false) }})
	v.list.Select(0)
	return v
}

// newBar is the bar over the versions, and what has it take less room.
func (v *versions) newBar() (bar *widget.Box, narrow func(bool)) {
	cfg, t := v.c.cfg, locale.T()
	v.title = widget.NewLabel(cfg.Face(styling.Body), t.Get("notes-versions"), 0)
	v.title.AddClass(css.Heading)
	v.title.SetEllipsize(widget.EllipsizeEnd)

	v.picked = widget.NewLabel(cfg.Face(styling.Body), "", 0)
	v.picked.AddClass(css.Heading)
	v.picked.SetEllipsize(widget.EllipsizeEnd)
	picked := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	picked.AppendAligned(v.picked, false, widget.AlignCenter)
	picked.AppendAligned(cfg.Icon(symbolic.ChevronDown), false, widget.AlignCenter)
	v.pick = widget.NewButton(picked, 0, 0)
	v.pick.AddClass(css.Ghost, css.Small)
	v.pick.OnClick = func() {
		widget.OpenMenu(v.pick, v.pick, cfg.Face(styling.Body), v.menu(), widget.MenuOptions{Gap: widget.PopoverGap()})
	}

	showing := widget.NewLabel(cfg.Face(styling.Caption), t.Get("notes-show-changes"), 0)
	showing.AddClass(css.Caption, css.DimLabel)
	v.changes = widget.NewSwitch(true)
	v.changes.SetAccessibleName(t.Get("notes-show-changes"))
	v.changes.SetTooltip(t.Get("notes-show-changes"))
	v.marks = widget.NewToggleButton(cfg.Icon(symbolic.Highlighter), 0, 0)
	v.marks.AddClass(css.Ghost, css.Small)
	v.marks.SetAccessibleName(t.Get("notes-show-changes"))
	v.marks.SetTooltip(t.Get("notes-show-changes"))
	v.marks.SetActive(true)
	v.marks.OnToggled = v.changes.SetOn
	v.changes.OnChanged = func(on bool) {
		v.marks.SetActive(on)
		v.show()
	}

	v.restores = widget.NewLabel(cfg.Face(styling.Body), t.Get("notes-restore"), 0)
	restore := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	restore.AppendAligned(cfg.Icon(symbolic.RotateCcw), false, widget.AlignCenter)
	restore.AppendAligned(v.restores, false, widget.AlignCenter)
	v.restore = widget.NewButton(restore, 0, 0)
	v.restore.AddClass(css.SuggestedAction, css.Small)
	v.restore.SetAccessibleName(t.Get("notes-restore"))
	v.restore.SetTooltip(t.Get("notes-restore"))
	v.restore.OnClick = v.putBack

	bar = v.c.toolbar()
	center := func(w widget.Widget, grow bool) { bar.AppendAligned(w, grow, widget.AlignCenter) }
	center(v.c.iconButton(versionsBackAction), false)
	center(v.title, false)
	center(v.pick, false)
	center(widget.NewBox(widget.Row, 0, 0), true)
	switching := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	switching.SetPadding(render.Insets{Right: cfg.Space(tokens.SpaceSM)})
	switching.AppendAligned(showing, false, widget.AlignCenter)
	switching.AppendAligned(v.changes, false, widget.AlignCenter)
	center(switching, false)
	center(v.marks, false)
	center(v.restore, false)
	return bar, func(small bool) {
		v.title.SetVisible(!small)
		v.pick.SetVisible(small)
		switching.SetVisible(!small)
		v.marks.SetVisible(small)
		v.restores.SetVisible(!small)
	}
}

// at is when the note became as it was.
func (v *versions) at(was version) time.Time {
	return time.Unix(0, was.Written).In(v.c.cfg.Zone)
}

// name tells a version from the others of its day.
func (v *versions) name(was version) string {
	if was.now {
		return locale.T().Get("notes-version-now")
	}
	return shelllocale.Desktop().Time(v.at(was))
}

// change tells what a version changed.
func (v *versions) change(was version) string {
	if was.ID == v.all[len(v.all)-1].ID {
		return locale.T().Get("notes-version-first")
	}
	return locale.T().Get("notes-version-changed", i18n.Int("count", was.Changed))
}

func (v *versions) row(was version) widget.Widget {
	cfg := v.c.cfg
	name := widget.NewLabel(cfg.Face(styling.Body), v.name(was), 0)
	change := widget.NewLabel(cfg.Face(styling.Caption), v.change(was), 0)
	change.AddClass(css.Caption, css.DimLabel)
	change.SetEllipsize(widget.EllipsizeEnd)
	row := widget.NewBox(widget.Column, 0, 0).Append(name, false).Append(change, false)
	row.AddClass("notes-version")
	return row
}

// dayOf names the day of the version at i where it is the first of it, "" for
// one that is not.
func (v *versions) dayOf(i int) string {
	was := v.all[i]
	if was.now {
		return ""
	}
	today, _ := i18n.RecentDays(v.c.cfg.now())
	name := func(was version) string {
		at := v.at(was)
		if !at.Before(today) {
			return locale.T().Get("notes-today")
		}
		return shelllocale.Desktop().Recent(at, v.c.cfg.now())
	}
	day := name(was)
	if before := v.all[i-1]; !before.now && name(before) == day {
		return ""
	}
	return day
}

func (v *versions) day(i int) widget.Widget {
	day := v.dayOf(i)
	if day == "" {
		return nil
	}
	l := widget.NewLabel(v.c.cfg.Face(styling.Caption), day, 0)
	l.AddClass(css.CaptionHeading, css.DimLabel, "places-heading")
	return l
}

// menu is the list where there is no room for it.
func (v *versions) menu() []widget.MenuItem {
	selected := v.list.Selected()
	var out []widget.MenuItem
	for i, was := range v.all {
		if day := v.dayOf(i); day != "" {
			out = append(out, widget.MenuItem{Label: day, Kind: widget.ItemHeader})
		}
		out = append(out, widget.MenuItem{Label: v.name(was), Accel: v.change(was), Kind: widget.ItemRadio, Checked: i == selected, OnClick: func() { v.list.Select(i) }})
	}
	return out
}

// selected is the version on show and the one before it, false for the first.
func (v *versions) selected() (was, before version, changed bool) {
	i := max(0, v.list.Selected())
	if i+1 == len(v.all) {
		return v.all[i], version{}, false
	}
	return v.all[i], v.all[i+1], true
}

// show has the text of the version that is picked, with what it changed.
func (v *versions) show() {
	was, before, changed := v.selected()
	v.restore.SetVisible(!was.now)
	v.picked.SetText(v.name(was))
	v.pick.SetAccessibleName(locale.T().Get("notes-version-shown", i18n.Str("version", v.name(was))))
	wanted := []version{was}
	if changed = changed && v.changes.On(); changed {
		wanted = append(wanted, before)
	}
	v.shown++
	shown := v.shown
	v.read(wanted, func() {
		if shown != v.shown {
			return
		}
		doc := read(v.held(was))
		if changed {
			doc = richtext.Compare(read(v.held(before)), doc)
		}
		v.text.SetDocument(doc)
		if at, ok := doc.FirstChange(); ok {
			v.text.Reveal(at)
		}
	})
}

// read is the text a version held, without what the note said of itself.
func read(held string) richtext.Doc {
	_, body := digest.Apart(held)
	return richtext.ReadMarkdown(body)
}

// held is what a version that was read holds.
func (v *versions) held(was version) string {
	if was.now {
		return v.now
	}
	return v.texts[was.ID]
}

// read has the texts of all, and then does then.
func (v *versions) read(all []version, then func()) {
	missing := slices.DeleteFunc(all, func(was version) bool {
		_, have := v.texts[was.ID]
		return have || was.now
	})
	if len(missing) == 0 {
		then()
		return
	}
	ask(v.c, func(ctx context.Context) ([]string, error) {
		out := make([]string, len(missing))
		for i, was := range missing {
			text, err := v.c.cfg.Service.VersionText(ctx, v.id, was.ID)
			if err != nil {
				return nil, err
			}
			out[i] = string(text)
		}
		return out, nil
	}, func(texts []string, err error) {
		if v.c.page.versions != v {
			return
		}
		if err != nil {
			v.c.failed(reason(err), err, v.show)
			return
		}
		for i, was := range missing {
			v.texts[was.ID] = texts[i]
		}
		then()
	})
}

func (v *versions) putBack() {
	was, _, _ := v.selected()
	if was.now {
		return
	}
	v.c.leaveVersions()
	when := shelllocale.Desktop().DateTime(v.at(was))
	v.c.change(locale.T().Get("notes-restored", i18n.Str("when", when)), func(ctx context.Context) (notesapi.Token, error) {
		return v.c.cfg.Service.Restore(ctx, v.id, was.ID)
	})
}

func (c *Client) toggleVersions() {
	if c.page.versions != nil {
		c.leaveVersions()
		return
	}
	c.showVersions()
}

// escape closes the history, or else the sidebar where that lies over the note.
func (c *Client) escape() {
	if c.page.versions != nil {
		c.leaveVersions()
		return
	}
	c.panes.CloseSidebar()
}

// leaveVersions goes back to the note.
func (c *Client) leaveVersions() {
	c.page.compare(nil)
	c.focusNote()
}
