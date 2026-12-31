package launcher

import (
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/shell/launcherview"
	engine "github.com/stubbedev/lys/shell/service/launcher"
)

// multiSelect is MultiSelect: whether the mode takes several rows, the
// rows picked so far (by item index), and the ballots that mark them.
type multiSelect struct {
	enabled                          bool
	picked                           map[uint32]bool
	ballotSelected, ballotUnselected string
}

// ballot is the mark item index's row shows, nil while the mode takes
// one row.
func (m *multiSelect) ballot(index uint32) *string {
	switch {
	case !m.enabled:
		return nil
	case m.picked[index]:
		return &m.ballotSelected
	}
	return &m.ballotUnselected
}

// viewRow is how the list shows an item with ballot, a file's type
// found in types.
func viewRow(it engine.Item, ballot *string, types *mime.Database) launcherview.Row {
	return launcherview.Row{
		Text: it.Display, Markup: it.Flags.Has(engine.FlagMarkup), Secondary: it.Secondary, Icon: viewIcon(it.Icon, types), Thumbnail: thumbnailPending(it.Icon),
		Urgent: it.Flags.Has(engine.FlagUrgent), Active: it.Flags.Has(engine.FlagActive),
		Unselectable: it.Flags.Has(engine.FlagNonselectable), Ballot: ballot,
	}
}

// viewIcon is the icon a row shows right away: a thumbnail shows its
// fallback until thumbnailPending's file is ready; a mimetype glyph is
// the type's in types.
func viewIcon(icon engine.Icon, types *mime.Database) launcherview.Icon {
	switch ic := icon.(type) {
	case engine.IconName:
		return launcherview.IconName(ic)
	case engine.IconFile:
		return launcherview.IconFile(ic)
	case engine.IconMime:
		return launcherview.IconName(ic.Source(types))
	case engine.IconThumbnail:
		return viewIcon(ic.Fallback, types)
	}
	return nil
}

// thumbnailPending is the file a row's icon waits on, "" when it shows
// its final icon.
func thumbnailPending(icon engine.Icon) string {
	if icon == nil {
		return ""
	}
	return icon.Thumbnail()
}

// generateThumbnail finds or makes path's thumbnail off the loop, on a
// goroutine spawn starts, for as long as the session lasts, and hands
// the file to done (nothing when none could be made).
func (a *active) generateThumbnail(spawn func(func()), path string, done func(string)) {
	spawn(func() {
		if made, ok := a.thumbs.Generate(a.ctx, path); ok {
			done(made)
		}
	})
}
