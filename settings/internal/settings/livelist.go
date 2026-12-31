package settings

import (
	"slices"

	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// liveList is a list read from the system, read again on its reload
// button, which its row carries on its title line: its rows, and the
// state its reading leaves (loading, empty, a failure) in their place.
type liveList struct {
	onBox
	rows    *widget.ItemGroup
	state   *cardState
	reading string
	reload  *widget.Button
}

func newLiveList(k *kit, readingKey, reloadKey string, reload func()) *liveList {
	l := &liveList{rows: widget.NewItemGroup(), state: k.cardState(), reading: locale.T().Get(readingKey), reload: k.reloadButton(reloadKey, reload)}
	l.root = rootBox{gapBox(widget.Column), owned{l}}
	l.root.Append(l.rows, false)
	l.setRows(nil)
	return l
}

// rowActions is the reload button, an action of the list's row.
func (l *liveList) rowActions() []widget.Widget { return []widget.Widget{l.reload} }

// setRows makes rows those of the list, under its state.
func (l *liveList) setRows(rows []widget.Widget) { l.rows.SetItems(underState(l.state, rows)...) }

func (l *liveList) startReading() { l.state.Loading(l.reading) }

// underState is a group's state followed by its rows.
func underState(state *cardState, rows []widget.Widget) []widget.Widget {
	return append([]widget.Widget{state.widget()}, rows...)
}

// setFlow makes ws the children of flow, in order, those it holds staying.
func setFlow(flow *widget.FlowBox, ws []widget.Widget) {
	for i := flow.Len() - 1; i >= 0; i-- {
		if !slices.Contains(ws, flow.ChildAt(i).Child()) {
			flow.RemoveAt(i)
		}
	}
	for i, w := range ws {
		at := i
		for at < flow.Len() && flow.ChildAt(at).Child() != w {
			at++
		}
		if at == flow.Len() {
			flow.Insert(i, w)
			continue
		}
		flow.Move(at, i)
	}
}

// layChips makes chips those of box, in order, those it holds staying.
func layChips(box *widget.ChipBox, chips []*widget.Chip) {
	for _, chip := range box.Chips() {
		if !slices.Contains(chips, chip) {
			box.Remove(chip)
		}
	}
	for i, chip := range chips {
		if box.ChipAt(i) != chip {
			box.Insert(i, chip)
		}
	}
}

// showOn has sw read on, which only the user's own change tells its handler.
func showOn(sw *widget.Switch, on bool) {
	told := sw.OnChanged
	sw.OnChanged = nil
	sw.SetOn(on)
	sw.OnChanged = told
}
