package launcher

import (
	"github.com/stubbedev/lys/desktop/shell/launcherview"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/launcheripc"
	"github.com/stubbedev/lys/shell/shell/quicklook"
	"github.com/stubbedev/lys/ui/widget"
)

// views is one session's widget tree: the frame every session has,
// around the panel a rofi session shows and its preview pane.
type views struct {
	*panelFrame
	*launcherview.Session
	pane *previewPane
	ql   *quickLook
}

// buildViews builds and fills the tree for session a, its engine
// already started: the field shows the filter that engine began with,
// and only edits after it reach the engine.
func (s *Surface) buildViews(a *active) *views {
	ui := a.ui
	cfg := s.d.Config()
	px := launcherview.ScaledPx(cfg)
	look := ui.look
	look.Width = s.resolveWidth(ui)
	st := launcherview.RowStyle{
		Icons: s.d.FileIcons, Font: s.d.Font, Variants: s.d.Variants,
		IconPx: px(launcherview.SearchIconSize), ShowIcons: look.ShowIcons, Display: ui.display,
	}
	v := &views{pane: newPreviewPane(s.d, px, s.work.Go)}
	v.Session = launcherview.NewSession(launcherview.Spec{
		Font: s.d.Font, Variants: s.d.Variants, Config: cfg, Look: look, Side: v.pane.box,
		Row:   func(pos int) widget.Widget { return s.makeRow(a, pos, st) },
		Shows: s.shownRow,
	})
	v.Entry.SetText(deref(ui.filter, ""))
	if a.act != nil {
		v.Entry.OnChanged = func(text string) {
			if s.cur == a {
				s.send(cmdSetQuery{query: text})
			}
		}
	}
	v.SetMasked(ui.password)
	v.pane.box.height = previewMinRows*v.List.RowH() + 2*v.List.Edge()
	v.List.SetOnScroll(func(e widget.ScrollEvent) bool { return s.listScrolled(e.DY, mouseMods(e.Mods)) })

	v.panelFrame = newPanelFrame(s.d.Sheet, v.Content, widget.Size{W: launcherview.WidthIn(render.Rect{}, v.Width()), H: px(launcherview.InputRowHeight)}, func() Window { return a.win })
	if sheet, ok := look.Stylesheet(s.d.SheetPriority); ok {
		v.root.AttachStylesheet(sheet)
	}
	scale := float64(cfg.Styling.Scale)
	v.ql = newQuickLook(quicklook.Deps{
		Windows: s.lookWindows, Invoke: s.d.Invoke, Spawn: s.work.Go, Font: s.d.Font, MIME: s.d.MIME, Fonts: s.d.Fonts, Scale: func() float64 { return scale },
		Mail: s.d.QuickLookMail, ReadText: s.d.ReadText,
		OpenFile: lookOpener(s.d.OpenFile, func() {
			if s.cur == a {
				s.end(launcheripc.Cancelled())
			}
		}),
	})
	v.ql.gone = func() { a.lookWanted = false }
	v.target = v.targetIn
	v.place = v.PlaceIn

	v.SetChip(deref(ui.prompt, ""))
	message := ui.errorMessage
	if message == nil {
		message = ui.mesg
	}
	v.showMessage(message)
	v.Input.SetVisible(!a.dialog)
	v.Frame.SetVisible(!a.dialog)
	v.SetRows(0)
	return v
}

// shownRow is what the row at list position pos shows.
func (s *Surface) shownRow(pos int) launcherview.Row {
	index, _ := s.model.itemIndex(pos)
	return viewRow(s.model.item(pos), s.multi.ballot(index), s.d.MIME)
}

// makeRow is the row factory for list position pos; a thumbnail still
// being made lands on the row if it is still in view.
func (s *Surface) makeRow(a *active, pos int, st launcherview.RowStyle) widget.Widget {
	shown := s.shownRow(pos)
	row := launcherview.NewRow(shown, pos == s.sel, st)
	row.SetOnPointer(func(e widget.PointerEvent) bool {
		if at, ok := a.views.List.Position(row); ok {
			s.rowPressed(at, e)
		}
		return true
	})
	if shown.Thumbnail != "" && st.ShowIcons {
		a.generateThumbnail(s.work.Go, shown.Thumbnail, func(made string) {
			s.d.Invoke(func() {
				if _, ok := a.views.List.Position(row); s.cur == a && ok {
					row.ShowIcon(launcherview.IconFile(made))
				}
			})
		})
	}
	return row
}

// showMessage shows the message line, hidden without one.
func (v *views) showMessage(markup *string) { v.SetMessage(deref(markup, "")) }

// targetIn is the panel's size in an output, the preview pane beside the
// list while it shows.
func (v *views) targetIn(out render.Rect) (w, h int) {
	extra := 0
	if v.pane.box.Visible() {
		extra = v.pane.width
	}
	return v.TargetIn(out, extra)
}

// showPane shows the preview pane beside the list, previewMinRows rows
// tall so a short list still has room to preview.
func (v *views) showPane(on bool) {
	if on == v.pane.box.Visible() {
		return
	}
	v.pane.box.SetVisible(on)
}
