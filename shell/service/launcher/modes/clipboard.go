package modes

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/service/clipboard"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// ClipboardHistory is what the clipboard mode needs from the session's
// clipboard service; *clipboard.Clipboard implements it.
type ClipboardHistory interface {
	Entries() *clipboard.Snapshot
	Forget(id uint64) bool
	ClearUnpinned()
	Copy(id uint64) bool
	CopyForPaste(id uint64) bool
	CanPin() bool
	Pin(id uint64) error
	Unpin(id uint64) error
}

// previewChars is how much of an entry a row shows.
const previewChars = 160

// kb-custom-1 forgets the selected entry, kb-custom-2 every entry that
// is not pinned: a clipboard history is exactly where a password ends up
// when a password manager forgets to mark it. kb-custom-3 pins or unpins
// the selected entry.
const (
	forgetOne uint8 = 1
	forgetAll uint8 = 2
	togglePin uint8 = 3
)

// Clipboard lists the session's clipboard history: the
// cliphist | rofi -dmenu | wl-copy pipeline without a second daemon.
// Accepting a row puts it back under the mime it arrived with, so a
// copied file goes back as a file and an image as an image, and pastes
// it into the window the launcher leaves focused; the alternate accept
// only puts it back.
type Clipboard struct {
	history ClipboardHistory
	// l is the language the mode speaks.
	l *i18n.Loader
	// rows are the entries in row order, so a row index resolves to
	// the entry it was drawn for even after something new arrives.
	rows []clipboardRow
}

// clipboardRow is the entry a row was drawn for: its id, and whether it
// was pinned.
type clipboardRow struct {
	id     uint64
	pinned bool
}

// NewClipboard builds the mode; a nil history is a compositor without
// data-control, which the mode says rather than looking empty.
func NewClipboard(history ClipboardHistory) *Clipboard { return newClipboardIn(i18n.Shell(), history) }

// newClipboardIn builds the mode speaking l's language.
func newClipboardIn(l *i18n.Loader, history ClipboardHistory) *Clipboard {
	return &Clipboard{history: history, l: l}
}

// Name is "clipboard".
func (*Clipboard) Name() string { return "clipboard" }

func (c *Clipboard) state() launcher.ModeState {
	prompt := c.l.Get("launcher-clipboard-prompt")
	if c.history == nil {
		c.rows = nil
		msg := c.l.Get("launcher-clipboard-unsupported")
		return launcher.ModeState{Prompt: prompt, Message: &msg, NoCustom: true, UseHotKeys: true}
	}
	snap := c.history.Entries()
	defer snap.Release()
	entries := snap.Entries()
	c.rows = make([]clipboardRow, len(entries))
	items := make([]launcher.Item, len(entries))
	for i, e := range entries {
		c.rows[i] = clipboardRow{id: e.ID, pinned: e.Pinned}
		preview := EntryLabel(c.l, e, previewChars)
		info := strconv.FormatUint(e.ID, 10)
		items[i] = launcher.Item{Display: preview, MatchText: preview, Info: &info, Icon: iconFor(e)}
		if e.Pinned {
			items[i].Flags = launcher.FlagActive
		}
	}
	// Typed text matching nothing must not land on the clipboard: this
	// mode restores, it does not compose.
	return launcher.ModeState{Items: items, Prompt: prompt, NoCustom: true, UseHotKeys: true}
}

// rowAt is the entry a row was drawn for.
func (c *Clipboard) rowAt(target launcher.Target) (clipboardRow, bool) {
	i, ok := target.Row()
	if !ok || int(i) >= len(c.rows) {
		return clipboardRow{}, false
	}
	return c.rows[i], true
}

// Load lists the history, most recent first.
func (c *Clipboard) Load(context.Context) launcher.ModeState { return c.state() }

// Activate restores the entry and pastes it, or with the alternate
// accept only restores it; kb-custom-1/2 forget one or every unpinned
// one, kb-custom-3 pins or unpins it.
func (c *Clipboard) Activate(_ context.Context, target launcher.Target, kind launcher.ActivateKind, _ string) launcher.Action {
	row, ok := c.rowAt(target)
	if c.history == nil || !ok {
		return launcher.ActionNothing{}
	}
	if k, ok := kind.(launcher.ActivateKbCustom); ok {
		switch k.N {
		case forgetOne:
			c.history.Forget(row.id)
			return launcher.ActionReload{State: c.state()}
		case forgetAll:
			c.history.ClearUnpinned()
			return launcher.ActionReload{State: c.state()}
		case togglePin:
			if summary, err := c.togglePin(row); err != nil {
				return failed(c.state(), summary, err)
			}
			return launcher.ActionReload{State: c.state()}
		}
	}
	if _, ok := kind.(launcher.ActivateAlt); ok {
		if !c.history.Copy(row.id) {
			return c.gone(row)
		}
		return launcher.ActionClose{}
	}
	if !c.history.CopyForPaste(row.id) {
		return c.gone(row)
	}
	return launcher.ActionPaste{}
}

// RowActions paste the row's entry, only copy it, pin or unpin it when
// pins are kept, forget it, and clear every unpinned entry.
func (c *Clipboard) RowActions(index uint32) []launcher.RowAction {
	row, ok := c.rowAt(launcher.RowTarget(index))
	if c.history == nil || !ok {
		return nil
	}
	actions := []launcher.RowAction{
		{Label: c.l.Get("launcher-action-paste"), Verb: launcher.ActivateDefault{}},
		{Label: c.l.Get("launcher-action-copy"), Verb: launcher.ActivateAlt{}},
	}
	if c.history.CanPin() {
		pin := "launcher-action-pin"
		if row.pinned {
			pin = "launcher-action-unpin"
		}
		actions = append(actions, launcher.RowAction{Label: c.l.Get(pin), Verb: launcher.ActivateKbCustom{N: togglePin}})
	}
	return append(actions,
		launcher.RowAction{Label: c.l.Get("launcher-action-forget"), Verb: launcher.ActivateKbCustom{N: forgetOne}},
		launcher.RowAction{Label: c.l.Get("launcher-action-clear-unpinned"), Verb: launcher.ActivateKbCustom{N: forgetAll}})
}

// gone says the row's entry left the history before it could be put
// back.
func (c *Clipboard) gone(row clipboardRow) launcher.Action {
	return failed(c.state(), i18n.T("launcher-clipboard-gone"), fmt.Errorf("clipboard entry %d: %w", row.id, clipboard.ErrEntryGone))
}

// AllowsCustom is false.
func (*Clipboard) AllowsCustom() bool { return false }

// iconFor is a row's icon: one copied file is pictured by a thumbnail
// of itself; everything else, a multi-file copy included, gets a name.
func iconFor(e clipboard.Entry) launcher.Icon {
	name := launcher.IconName(KindIcon(e.Kind()))
	if e.Kind() == clipboard.KindFiles {
		if paths := e.Paths(); len(paths) == 1 {
			return launcher.IconThumbnail{Path: paths[0], Fallback: name}
		}
	}
	return name
}

// kindView is how the launcher shows one clipboard.Kind: its icon, its
// row label and its side pane.
type kindView struct {
	icon    string
	label   func(l *i18n.Loader, e clipboard.Entry, maxChars int) string
	preview func(history ClipboardHistory, e clipboard.Entry) launcher.Preview
}

// kindViews holds a kindView for every clipboard.Kind.
var kindViews = [clipboard.KindOther + 1]kindView{
	clipboard.KindText: {
		icon: "ld-file-text-symbolic",
		label: func(_ *i18n.Loader, e clipboard.Entry, maxChars int) string {
			line, _ := e.Line(maxChars)
			return line
		},
		preview: func(history ClipboardHistory, e clipboard.Entry) launcher.Preview {
			return launcher.Preview{Load: entryLoader(history, e), LoadsText: true}
		},
	},
	clipboard.KindFiles: {
		icon: "ld-folder-symbolic",
		label: func(l *i18n.Loader, e clipboard.Entry, maxChars int) string {
			return filesLabel(l, e.Paths(), maxChars)
		},
		preview: func(_ ClipboardHistory, e clipboard.Entry) launcher.Preview {
			paths := e.Paths()
			if len(paths) == 1 {
				return launcher.Preview{Path: paths[0]}
			}
			return launcher.Preview{Text: strings.Join(paths, "\n")}
		},
	},
	clipboard.KindImage: {
		icon:  "ld-image-symbolic",
		label: sizedLabel("launcher-clipboard-image"),
		preview: func(history ClipboardHistory, e clipboard.Entry) launcher.Preview {
			return launcher.Preview{Load: entryLoader(history, e), Facts: entryFacts(e)}
		},
	},
	clipboard.KindOther: {
		icon:  "ld-layers-symbolic",
		label: sizedLabel("launcher-clipboard-other"),
		preview: func(_ ClipboardHistory, e clipboard.Entry) launcher.Preview {
			return launcher.Preview{Facts: entryFacts(e)}
		},
	},
}

// KindIcon is the icon a clipboard entry of kind k is shown by.
func KindIcon(k clipboard.Kind) string { return kindViews[k].icon }

// sizedLabel labels an entry by its type and size in the message key
// names.
func sizedLabel(key string) func(*i18n.Loader, clipboard.Entry, int) string {
	return func(l *i18n.Loader, e clipboard.Entry, _ int) string {
		return l.Get(key, i18n.Str("mime", e.Mime), i18n.Str("size", l.ByteSize(intconv.Clamp[uint64](e.Size()))))
	}
}

// EntryLabel is a clipboard entry's row in l's language: text folded
// onto one line of at most maxChars characters, a copied file's name,
// several files' names, as many as fit in maxChars, with their count,
// and an image or anything else its type and size.
func EntryLabel(l *i18n.Loader, e clipboard.Entry, maxChars int) string {
	return kindViews[e.Kind()].label(l, e, maxChars)
}

// filesLabel names copied files: one by its name, several by as many
// names as fit in maxChars characters and how many there are.
func filesLabel(l *i18n.Loader, paths []string, maxChars int) string {
	switch len(paths) {
	case 0:
		return l.Get("launcher-clipboard-no-files")
	case 1:
		return fileName(paths[0])
	}
	const separator, more = ", ", ", …"
	var names strings.Builder
	chars := 0
	for i, p := range paths {
		name := fileName(p)
		width := utf8.RuneCountInString(name)
		if i > 0 {
			if chars+len(separator)+width > maxChars {
				names.WriteString(more)
				break
			}
			names.WriteString(separator)
			chars += len(separator)
		}
		names.WriteString(name)
		chars += width
	}
	return l.Get("launcher-clipboard-files", i18n.Str("names", names.String()), i18n.Int("count", int64(len(paths))))
}

// fileName is the last element of a copied path.
func fileName(path string) string { return path[strings.LastIndexByte(path, '/')+1:] }

// RowPreview is the row's entry in full, read from the history only once
// the row is selected; false once the entry has left the history.
func (c *Clipboard) RowPreview(index uint32) (launcher.Preview, bool) {
	row, ok := c.rowAt(launcher.RowTarget(index))
	if c.history == nil || !ok {
		return launcher.Preview{}, false
	}
	snap := c.history.Entries()
	defer snap.Release()
	for _, e := range snap.Entries() {
		if e.ID == row.id {
			return EntryPreview(c.history, e), true
		}
	}
	return launcher.Preview{}, false
}

// EntryPreview is a clipboard entry's side pane: text whole, an image
// decoded with its type and size, one copied file as that file, several
// as their paths, and anything else its type and size. Bytes are copied
// out of the history only when the row is selected.
func EntryPreview(history ClipboardHistory, e clipboard.Entry) launcher.Preview {
	return kindViews[e.Kind()].preview(history, e)
}

// entryLoader loads e's bytes once the row is selected.
func entryLoader(history ClipboardHistory, e clipboard.Entry) func() ([]byte, error) {
	id := e.ID
	return func() ([]byte, error) { return entryBytes(history, id) }
}

// entryFacts are e's type and size.
func entryFacts(e clipboard.Entry) []launcher.PreviewFact {
	return []launcher.PreviewFact{
		{Label: i18n.T("launcher-preview-type"), Value: e.Mime},
		{Label: i18n.T("launcher-preview-size"), Value: i18n.Shell().ByteSize(intconv.Clamp[uint64](e.Size()))},
	}
}

// entryBytes copies one entry's bytes out while a snapshot holds them.
func entryBytes(history ClipboardHistory, id uint64) ([]byte, error) {
	snap := history.Entries()
	defer snap.Release()
	for _, e := range snap.Entries() {
		if e.ID == id {
			return e.Bytes(), nil
		}
	}
	return nil, clipboard.ErrEntryGone
}

// PinFailure is what the launcher says of a pin that err refused.
func PinFailure(err error) string { return pinFailure(err, "launcher-clipboard-pin-failed") }

// UnpinFailure is what the launcher says of an unpin that err refused.
func UnpinFailure(err error) string { return pinFailure(err, "launcher-clipboard-unpin-failed") }

// pinFailure says err's own refusal, else the message key names.
func pinFailure(err error, key string) string {
	switch {
	case errors.Is(err, clipboard.ErrPinnedFull):
		return i18n.T("launcher-clipboard-pinned-full")
	case errors.Is(err, clipboard.ErrEntryGone):
		return i18n.T("launcher-clipboard-gone")
	}
	return i18n.T(key)
}

// togglePin pins the row's entry, or unpins a pinned one; a refusal
// comes with what the launcher says of it.
func (c *Clipboard) togglePin(row clipboardRow) (string, error) {
	if row.pinned {
		if err := c.history.Unpin(row.id); err != nil {
			return UnpinFailure(err), err
		}
		return "", nil
	}
	if err := c.history.Pin(row.id); err != nil {
		return PinFailure(err), err
	}
	return "", nil
}
