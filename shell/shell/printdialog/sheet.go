package printdialog

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/internal/ipp"
	"github.com/stubbedev/lys/shell/service/dnssd"
	"github.com/stubbedev/lys/shell/service/printipc"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// sheet is one request's dialog: the printer list, which fills once
// the scheduler answers, the form, and Print to File's output. The
// selected printer's state is read again while it is open, until
// close.
type sheet struct {
	h     *Dialog
	r     printipc.PrepareRequest
	appID string

	root   *widget.Card
	list   *widget.ListBox
	queues []queue
	// rows are the list's, and details the queues' lines under their names.
	rows    *widget.KeyedRows[printerLine, printerLine]
	details map[queueID]*widget.Label
	// loading is set while the "looking" row heads the list; picked
	// once the user chose a queue; selecting while the sheet itself
	// selects one.
	loading, picked, selecting bool

	ctx        context.Context
	cancel     context.CancelFunc
	refreshing bool
	// unfollow disarms the next state read, once follow armed it.
	unfollow func() bool

	// cupsQueues are the scheduler's queues once it answered, network
	// the printers found over DNS-SD, browser the browse finding them.
	cupsQueues []queue
	network    []queue
	browser    *dnssd.Browser

	copies      *widget.SpinButton
	pagesDrop   *choices[pagesKind]
	ranges      *widget.Entry
	orientation *widget.Dropdown
	papersOf    map[string]paper
	paperDrop   *choices[string]
	sideDrop    *choices[string]
	colorDrop   *choices[string]
	qualityDrop *choices[int32]
	// The layout controls, and the rows that hide with what a queue
	// does not offer.
	numberUpDrop  *choices[int32]
	layoutDrop    *choices[string]
	pageSetDrop   *choices[string]
	reverse       *widget.CheckButton
	collate       *widget.CheckButton
	scale         *widget.SpinButton
	scalingDrop   *choices[string]
	sourceDrop    *choices[string]
	mediaTypeDrop *choices[string]
	outputBinDrop *choices[string]
	optional      map[widget.Widget]*widget.Label

	outputRow        *widget.Box
	outputLabel      *widget.Label
	replaceNote      *widget.Label
	output           string
	confirmedReplace bool
	acceptLabel      string
}

// newSheet builds the sheet for a request with Print to File ready and
// the printers still being looked for: the title, the printer list in
// a scroll that grows with it from 64 to 240px, the .print-form grid
// of labels and controls, Print to File's output row, and the actions.
func (h *Dialog) newSheet(c portaldialogs.Caller, r printipc.PrepareRequest) *sheet {
	s := &sheet{h: h, r: r, appID: c.AppID, papersOf: map[string]paper{}, optional: map[widget.Widget]*widget.Label{}, details: map[queueID]*widget.Label{}}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.rows, s.list = widget.NewKeyedListBox(widget.KeyedBy(func(l printerLine) printerLine { return l }), s.row)
	s.list.SetClasses("print-printer-list")
	s.list.OnSelectionChanged = func(rows []int) {
		if len(rows) != 1 || s.selecting {
			return
		}
		s.picked = true
		s.selectQueue(rows[0])
	}
	printers := widget.NewScroll(s.list)
	printers.FillX = true
	printers.PropagateNaturalHeight = true
	printers.SetMaxContentHeight(listMaxHeight)
	printers.SetSizeRequest(0, listMinHeight)

	file := fileQueueRow()
	initial := initialForm(h.presets.withPreset(r, c.AppID, file.name), file.caps)
	th := widget.Current()
	px := widgets.TextPx(styling.Body, 1)
	s.copies = widget.NewSpinButton(widget.TextFace{Font: h.d.Font, Px: px}, 0, minCopies, maxCopies, 1, 0)
	s.copies.SetValue(float64(initial.copies))
	pageKinds := []pagesKind{pagesAll}
	if r.HasCurrentPage {
		pageKinds = append(pageKinds, pagesCurrent)
	}
	if r.HasSelectedPages {
		pageKinds = append(pageKinds, pagesSelection)
	}
	pageKinds = append(pageKinds, pagesRanges)
	s.pagesDrop = &choices[pagesKind]{drop: h.dropdown(nil), label: func(k pagesKind) string {
		return shelllocale.T([...]string{"print-pages-all", "print-pages-current", "print-pages-selection", "print-pages-range"}[k])
	}}
	s.pagesDrop.refill(pageKinds, initial.pages)
	s.ranges = widget.NewEntry(widget.TextFace{Font: h.d.Font, Px: px}, 0)
	s.ranges.SetPlaceholder(shelllocale.T("print-range-example"))
	s.ranges.SetText(initial.ranges)
	s.ranges.OnChanged = func(text string) {
		if text != "" {
			s.pagesDrop.drop.SetSelected(slices.Index(s.pagesDrop.values, pagesRanges))
		}
	}
	s.orientation = h.dropdown(labelsOf(orientations, func(id string) string { return shelllocale.T(id) }))
	if initial.landscape {
		s.orientation.SetSelected(1)
	}
	s.paperDrop = &choices[string]{drop: h.dropdown(nil), label: func(v string) string { return s.papersOf[v].label() }}
	s.sideDrop = &choices[string]{drop: h.dropdown(nil), label: func(v string) string { return shelllocale.T(sideLabels[v]) }}
	s.colorDrop = &choices[string]{drop: h.dropdown(nil), label: func(v string) string { return shelllocale.T(colorLabels[v]) }}
	s.qualityDrop = &choices[int32]{drop: h.dropdown(nil), label: func(v int32) string { return shelllocale.T(qualityLabels[v]) }}
	s.numberUpDrop = &choices[int32]{drop: h.dropdown(nil), label: func(v int32) string { return strconv.Itoa(int(v)) }}
	s.layoutDrop = &choices[string]{drop: h.dropdown(nil), label: func(v string) string { return shelllocale.T(layoutLabels[v]) }}
	s.layoutDrop.refill(allLayouts, initial.layout)
	s.pageSetDrop = &choices[string]{drop: h.dropdown(nil), label: func(v string) string { return shelllocale.T(pageSetLabels[v]) }}
	s.pageSetDrop.refill(allPageSets, initial.pageSet)
	s.reverse = widget.NewCheckButton(initial.reverse)
	s.collate = widget.NewCheckButton(initial.collate)
	s.scale = widget.NewSpinButton(widget.TextFace{Font: h.d.Font, Px: px}, 0, minScale, maxScale, 1, 0)
	s.scale.SetValue(float64(initial.scale))
	s.scalingDrop = &choices[string]{drop: h.dropdown(nil), label: func(v string) string { return shelllocale.T(scalingLabels[v]) }}
	s.sourceDrop = &choices[string]{drop: h.dropdown(nil), label: keywordLabel}
	s.mediaTypeDrop = &choices[string]{drop: h.dropdown(nil), label: keywordLabel}
	s.outputBinDrop = &choices[string]{drop: h.dropdown(nil), label: keywordLabel}

	grid := widget.NewGrid(2*th.Spacing, th.Spacing)
	grid.AddClass("print-form")
	for i, row := range []struct {
		message string
		control interface {
			widget.Widget
			SetHExpand(bool)
		}
		optional bool
	}{
		{"print-copies", s.copies, false},
		{"print-pages", s.pagesDrop.drop, false},
		{"print-pages-range", s.ranges, false},
		{"print-orientation", s.orientation, false},
		{"print-paper", s.paperDrop.drop, false},
		{"print-color", s.colorDrop.drop, false},
		{"print-sides", s.sideDrop.drop, false},
		{"print-quality", s.qualityDrop.drop, false},
		{"print-number-up", s.numberUpDrop.drop, true},
		{"print-layout", s.layoutDrop.drop, true},
		{"print-page-set", s.pageSetDrop.drop, false},
		{"print-reverse", s.reverse, false},
		{"print-collate", s.collate, false},
		{"print-scale", s.scale, false},
		{"print-scaling", s.scalingDrop.drop, true},
		{"print-source", s.sourceDrop.drop, true},
		{"print-media-type", s.mediaTypeDrop.drop, true},
		{"print-output-bin", s.outputBinDrop.drop, true},
	} {
		label := h.label(shelllocale.T(row.message), "print-form-label", css.DimLabel)
		grid.Attach(label, 0, i, 1, 1)
		row.control.SetHExpand(true)
		grid.Attach(row.control, 1, i, 1, 1)
		if row.optional {
			s.optional[row.control] = label
		}
	}
	s.offer(file.caps, initial)
	reset := widgets.DialogButton(h.d.Font, shelllocale.T("print-reset"), "print-reset", css.Flat, s.reset)

	s.acceptLabel = r.AcceptLabel
	if s.acceptLabel == "" {
		s.acceptLabel = shelllocale.T("print-confirm")
	}
	output, err := SuggestedOutput(xdg.OS, h.d.Home, outputFormat(r.OutputFormats))
	if err != nil {
		log.Printf("print dialog: %v", err)
	}
	s.output = output
	s.outputLabel = h.label(output, "print-output-path")
	s.replaceNote = widgets.DialogText(h.d.Font, "", "print-output-replace", css.Warning)
	s.replaceNote.SetVisible(false)
	s.outputRow = widget.NewBox(widget.Row, th.Spacing, 0)
	s.outputRow.AddClass("print-output")
	s.outputRow.Append(s.outputLabel, true)
	s.outputRow.Append(widgets.DialogButton(h.d.Font, shelllocale.T("print-choose-output"), "print-output-choose", css.Outline, func() {
		if h.d.PickOutput != nil {
			h.d.PickOutput(s.output, s.setOutput)
		}
	}), false)

	s.setQueues([]queue{file}, fileQueue, true)

	surface := widgets.DialogCard(h.d.Font, shelllocale.T("print-title"), "print-surface", surfaceWidth)
	surface.SetContent(widgets.DialogBody(printers, grid, reset, s.outputRow, s.replaceNote))
	surface.AppendFooter(widgets.DialogButton(h.d.Font, shelllocale.T("print-cancel"), "portal-dialog-cancel", css.Outline, func() { h.cancel() }))
	surface.AppendFooter(widgets.DialogButton(h.d.Font, s.acceptLabel, "portal-dialog-confirm", css.SuggestedAction, s.confirm))
	s.root = surface
	return s
}

// setOutput makes path Print to File's output.
func (s *sheet) setOutput(path string) {
	s.output, s.confirmedReplace = path, false
	s.outputLabel.SetText(path)
	s.replaceNote.SetVisible(false)
}

// offer puts a queue's capabilities in the form, keeping what want
// chose where the queue offers it.
func (s *sheet) offer(c capabilities, want form) {
	names := make([]string, len(c.papers))
	for i, p := range c.papers {
		names[i] = p.gtk
		s.papersOf[p.gtk] = p
	}
	s.paperDrop.refill(names, pick(names, want.paper.gtk, c.paper))
	s.sideDrop.refill(c.sides, pick(c.sides, want.side, c.side))
	s.colorDrop.refill(c.colors, pick(c.colors, want.color, c.color))
	s.qualityDrop.refill(c.qualities, pick(c.qualities, want.quality, c.quality))
	s.numberUpDrop.refill(c.numberUp, pick(c.numberUp, want.numberUp, 1))
	s.scalingDrop.refill(c.scalings, pick(c.scalings, want.scaling, c.scaling))
	s.sourceDrop.refill(withAutomatic(c.sources), pick(c.sources, want.source, ""))
	s.mediaTypeDrop.refill(withAutomatic(c.mediaTypes), pick(c.mediaTypes, want.mediaType, ""))
	s.outputBinDrop.refill(c.outputBins, pick(c.outputBins, want.outputBin, c.outputBin))
	s.show(s.numberUpDrop.drop, len(c.numberUp) > 1)
	s.show(s.layoutDrop.drop, len(c.numberUp) > 1)
	s.show(s.scalingDrop.drop, len(c.scalings) > 0)
	s.show(s.sourceDrop.drop, len(c.sources) > 0)
	s.show(s.mediaTypeDrop.drop, len(c.mediaTypes) > 0)
	s.show(s.outputBinDrop.drop, len(c.outputBins) > 0)
}

// withAutomatic is a queue's keywords after "" for its own choice.
func withAutomatic(keywords []string) []string {
	if len(keywords) == 0 {
		return nil
	}
	return append([]string{""}, keywords...)
}

// show shows an optional control and its label, or hides both.
func (s *sheet) show(control widget.Widget, on bool) {
	if v, ok := control.(interface{ SetVisible(bool) }); ok {
		v.SetVisible(on)
	}
	s.optional[control].SetVisible(on)
}

// setForm puts f in the controls; the queue selected offers what it
// names.
func (s *sheet) setForm(f form, c capabilities) {
	s.copies.SetValue(float64(f.copies))
	s.pagesDrop.set(f.pages)
	s.ranges.SetText(f.ranges)
	s.orientation.SetSelected(map[bool]int{false: 0, true: 1}[f.landscape])
	for _, d := range []interface{ clear() }{s.paperDrop, s.sideDrop, s.colorDrop, s.qualityDrop, s.numberUpDrop, s.scalingDrop, s.sourceDrop, s.mediaTypeDrop, s.outputBinDrop} {
		d.clear()
	}
	s.offer(c, f)
	s.layoutDrop.set(f.layout)
	s.pageSetDrop.set(f.pageSet)
	s.reverse.SetChecked(f.reverse)
	s.collate.SetChecked(f.collate)
	s.scale.SetValue(float64(f.scale))
}

// reset puts the selected queue's defaults in the form.
func (s *sheet) reset() {
	q, ok := s.selected()
	if !ok {
		return
	}
	s.setForm(initialForm(printipc.PrepareRequest{HasCurrentPage: s.r.HasCurrentPage, HasSelectedPages: s.r.HasSelectedPages}, q.caps), q.caps)
}

// form is what the form holds now.
func (s *sheet) form() form {
	return form{
		copies: int(s.copies.Value()), pages: s.pagesDrop.value(), ranges: s.ranges.Text(),
		landscape: s.orientation.Selected() == 1, paper: s.papersOf[s.paperDrop.value()],
		color: s.colorDrop.value(), side: s.sideDrop.value(), quality: s.qualityDrop.value(),
		numberUp: max(s.numberUpDrop.value(), 1), layout: s.layoutDrop.value(), pageSet: s.pageSetDrop.value(),
		reverse: s.reverse.Checked(), collate: s.collate.Checked(), scale: int(s.scale.Value()),
		scaling: s.scalingDrop.value(), source: s.sourceDrop.value(), mediaType: s.mediaTypeDrop.value(), outputBin: s.outputBinDrop.value(),
	}
}

// rowOffset is where the queues' rows start: after the "looking" row
// while it shows.
func (s *sheet) rowOffset() int {
	if s.loading {
		return 1
	}
	return 0
}

// selected is the queue selected, false for none.
func (s *sheet) selected() (queue, bool) {
	i := s.list.Selected() - s.rowOffset()
	if i < 0 || i >= len(s.queues) {
		return queue{}, false
	}
	return s.queues[i], true
}

// selectQueue offers the queue at row i, keeping the form's choices
// where it offers them.
func (s *sheet) selectQueue(row int) {
	i := row - s.rowOffset()
	if i < 0 || i >= len(s.queues) {
		return
	}
	q := s.queues[i]
	s.outputRow.SetVisible(q.kind == queueFile)
	s.replaceNote.SetVisible(false)
	s.confirmedReplace = false
	s.offer(q.caps, s.form())
	if q.kind == queueNetwork && !q.capsRead {
		s.readCaps(q)
	}
}

// setQueues lists queues, under the "looking" row while loading, and
// selects the one named want: the user's own pick instead once they
// made one.
func (s *sheet) setQueues(queues []queue, want string, loading bool) {
	was, had := s.selected()
	if had && s.picked {
		want = was.name
	}
	s.loading = loading
	lines := make([]printerLine, 0, 1+len(queues))
	if s.loading {
		lines = append(lines, printerLine{looking: true})
	}
	for _, q := range queues {
		lines = append(lines, printerLine{queue: q.id(), label: q.label})
	}
	s.selecting = true
	s.queues = queues
	s.rows.Become(lines)
	for i, q := range queues {
		s.setDetail(i, q.detail)
	}
	i := max(slices.IndexFunc(queues, func(q queue) bool { return q.name == want }), 0)
	s.list.Select(i + s.rowOffset())
	s.selecting = false
	if !had || !reflect.DeepEqual(was, queues[i]) {
		s.selectQueue(i + s.rowOffset())
	}
}

// printerLine is a row of the list: a queue under its label, or that the
// printers are being looked for.
type printerLine struct {
	looking bool
	queue   queueID
	label   string
}

func (s *sheet) row(l printerLine) *widget.ListBoxRow {
	if !l.looking {
		row, detail := s.h.printerRow(l.label)
		s.details[l.queue] = detail
		return widget.NewListBoxRow(row)
	}
	looking := widget.NewBox(widget.Column, 0, 0)
	th := widget.Current()
	looking.SetMargin(render.Insets{Top: th.Padding, Right: th.Padding + th.Padding/2, Bottom: th.Padding, Left: th.Padding + th.Padding/2})
	looking.Append(s.h.label(shelllocale.T("print-looking"), "print-printer-looking", css.DimLabel), false)
	row := widget.NewListBoxRow(looking)
	row.SetSelectable(false)
	return row
}

// load asks the scheduler for its queues and default and the user's
// lpoptions for theirs, off the loop, and lists them once they answer;
// then it follows the selected printer's state.
func (s *sheet) load() {
	s.browse()
	cups, lpoptions := s.h.d.CUPS, s.h.d.LPOptions
	go func() {
		ctx, cancel := context.WithTimeout(s.ctx, listTimeout)
		defer cancel()
		printers, err := cups.Printers(ctx)
		if err != nil && !ipp.IsNotFound(err) {
			log.Printf("print: listing printers: %v", err)
		}
		def, err := cups.Default(ctx)
		if err != nil {
			log.Printf("print: the default printer: %v", err)
		}
		user := lpoptionsDefault(lpoptions)
		s.h.d.Invoke(func() {
			if s.ctx.Err() != nil {
				return
			}
			s.cupsQueues = make([]queue, 0, len(printers))
			for _, p := range printers {
				s.cupsQueues = append(s.cupsQueues, cupsQueue(p))
			}
			queues := s.compose()
			picked := s.picked
			s.setQueues(queues, preferredQueue(queues, settingOf(s.r.Settings, "printer"), user, def), false)
			if q, ok := s.selected(); ok && !picked {
				s.setForm(initialForm(s.h.presets.withPreset(s.r, s.appID, q.name), q.caps), q.caps)
			}
			s.follow()
		})
	}()
}

// cupsQueue is a CUPS printer's row.
func cupsQueue(p ipp.Printer) queue {
	return queue{kind: queueCUPS, name: p.Name, label: p.Name, detail: printerDetail(p), caps: capabilitiesOf(&p), uuid: p.UUID, device: p.DeviceURI}
}

// follow reads the selected printer's state again every RefreshEvery
// until the sheet closes.
func (s *sheet) follow() {
	s.unfollow = s.h.d.Clock.AfterFunc(s.h.d.RefreshEvery, func() {
		s.h.d.Invoke(func() {
			if s.ctx.Err() != nil {
				return
			}
			s.refreshSelected()
			s.follow()
		})
	})
}

// refreshSelected reads the selected printer's state off the loop and
// shows it in its row, one read at a time; the form stays as it is.
func (s *sheet) refreshSelected() {
	q, ok := s.selected()
	if s.ctx.Err() != nil || s.refreshing || !ok || q.kind != queueCUPS {
		return
	}
	s.refreshing = true
	cups, name := s.h.d.CUPS, q.name
	go func() {
		ctx, cancel := context.WithTimeout(s.ctx, listTimeout)
		defer cancel()
		p, err := cups.Printer(ctx, name)
		s.h.d.Invoke(func() {
			s.refreshing = false
			if s.ctx.Err() != nil {
				return
			}
			if err != nil {
				log.Printf("print: reading %s: %v", name, err)
				return
			}
			s.showState(p)
		})
	}()
}

// showState shows a printer's state in its row.
func (s *sheet) showState(p ipp.Printer) {
	i := slices.IndexFunc(s.queues, func(q queue) bool { return q.kind == queueCUPS && q.name == p.Name })
	if i < 0 {
		return
	}
	s.setDetail(i, printerDetail(p))
}

// setDetail shows detail in the row of queue i.
func (s *sheet) setDetail(i int, detail string) {
	s.queues[i].detail = detail
	line := s.details[s.queues[i].id()]
	line.SetText(detail)
	line.SetVisible(detail != "")
}

// close stops the loading, the state reads and the browsing.
func (s *sheet) close() {
	s.cancel()
	if s.unfollow != nil {
		s.unfollow()
	}
	if s.browser != nil {
		stopBrowsing(s.browser)
		s.browser = nil
	}
}

// confirm answers the form for the queue selected; Print to File asks
// once before replacing a file that exists.
func (s *sheet) confirm() {
	q, ok := s.selected()
	if !ok {
		s.h.cancel()
		return
	}
	f := s.form()
	switch q.kind {
	case queueCUPS:
		s.done(prepared{printer: q.name, form: f})
		return
	case queueNetwork:
		s.done(prepared{printer: q.name, device: q.device, form: f})
		return
	}
	file := s.output
	go func() {
		_, err := os.Stat(file)
		exists := err == nil
		s.h.d.Invoke(func() {
			if s.ctx.Err() != nil {
				return
			}
			if exists && !s.confirmedReplace {
				s.confirmedReplace = true
				s.replaceNote.SetText(shelllocale.T("print-replace", i18n.Str("file", filepath.Base(file)), i18n.Str("action", s.acceptLabel)))
				s.replaceNote.SetVisible(true)
				return
			}
			f.output = file
			s.done(prepared{printer: q.name, form: f})
		})
	}()
}

// done answers the confirmed form, kept as the app's preset for the
// printer.
func (s *sheet) done(p prepared) {
	if s.appID != "" {
		s.h.presets.remember(s.appID, p.printer, p.form.settings(p.printer))
	}
	s.h.finish(p)
}
