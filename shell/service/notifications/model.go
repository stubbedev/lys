package notifications

import (
	"fmt"
	"path/filepath"

	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/lib/icons/iconname"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/vardict"
)

// Action is one notification action: the id ActionInvoked reports, its
// label, what the button does when the sender said (ActionPurposesHint),
// which styles it, and how it looks (fdnotify.ActionLooksHint).
type Action struct {
	ID      string
	Label   string
	Purpose string
	fdnotify.ActionLook
}

// ActionPurposesHint is lys-shell's a{ss} hint from action id to the
// button purpose a portal notification gave it (call.accept,
// call.decline, call.hang-up).
const ActionPurposesHint = "x-lys-action-purposes"

// ParseActions reads the flat id, label, ... list as
// pairs; a trailing id without a label labels itself.
func ParseActions(raw []string) []Action {
	actions := make([]Action, 0, (len(raw)+1)/2)
	for i := 0; i < len(raw); i += 2 {
		id, label := raw[i], raw[i]
		if i+1 < len(raw) {
			label = raw[i+1]
		}
		actions = append(actions, Action{ID: id, Label: label})
	}
	return actions
}

// hints are the decoded Notify hints the shell reads.
type hints struct {
	urgency          fdnotify.Urgency
	imagePath        string
	desktopEntry     string
	transient        bool
	resident         bool
	progress         notifymodel.Progress
	stackTag         string
	replyPlaceholder string
	purposes         map[string]string
	looks            map[string]fdnotify.ActionLook
	ref              string
	category         string
	soundFile        string
	soundName        string
	suppressSound    bool
}

// The spec's image-data hint, then its deprecated names, by preference.
var imageDataHints = []string{"image-data", "image_data", "icon_data"}

// decodeHints reads the spec hints; a missing or mistyped hint keeps
// its default. Inline image data (imageDataHints) is cached as a PNG whose
// path replaces image-path; cache turns pixels into a path.
func decodeHints(raw *vardict.Dict, cache func(ImageData) (string, bool)) hints {
	h := hints{
		imagePath:        vardict.Value[string](raw, fdnotify.ImagePathHint),
		desktopEntry:     vardict.Value[string](raw, fdnotify.DesktopEntryHint),
		transient:        vardict.Value[bool](raw, "transient"),
		resident:         vardict.Value[bool](raw, "resident"),
		progress:         progressHint(raw),
		stackTag:         stackTagHint(raw),
		replyPlaceholder: vardict.Value[string](raw, "x-kde-reply-placeholder-text"),
		soundFile:        soundFilePath(vardict.Value[string](raw, "sound-file")),
		soundName:        vardict.Value[string](raw, "sound-name"),
		suppressSound:    vardict.Value[bool](raw, "suppress-sound"),
		purposes:         vardict.Value[map[string]string](raw, ActionPurposesHint),
		looks:            looksHint(raw),
		ref:              vardict.Value[string](raw, fdnotify.RefHint),
		category:         vardict.Value[string](raw, fdnotify.CategoryHint),
	}
	if urgency, ok := vardict.Lookup[byte](raw, fdnotify.UrgencyHint); ok {
		h.urgency = fdnotify.UrgencyFromByte(urgency)
	}
	for _, key := range imageDataHints {
		v, ok := vardict.Lookup[dbus.Variant](raw, key)
		if !ok {
			continue
		}
		// A malformed preferred hint does not fall through to the
		// deprecated ones.
		img, err := parseImageData(v)
		if err != nil {
			raw.Refuse(key, err)
			break
		}
		if path, ok := cache(img); ok {
			h.imagePath = path
		}
		break
	}
	return h
}

// looksHint is how the buttons look, without the icons that are not symbolic.
func looksHint(raw *vardict.Dict) map[string]fdnotify.ActionLook {
	looks := vardict.Value[map[string]fdnotify.ActionLook](raw, fdnotify.ActionLooksHint)
	for id, look := range looks {
		if look.Icon != "" && !iconname.IsSymbolic(look.Icon) {
			raw.Refuse(fdnotify.ActionLooksHint, fmt.Errorf("the icon %q of %q is not symbolic", look.Icon, id))
			look.Icon = ""
			looks[id] = look
		}
	}
	return looks
}

// ImageData is the spec's (iiibiiay) image struct.
type ImageData struct {
	Width, Height, Rowstride int32
	HasAlpha                 bool
	BitsPerSample, Channels  int32
	Data                     []byte
}

// parseImageData decodes an (iiibiiay) variant, whose pixels stay the
// message's: dbus.Store copies them byte by byte.
func parseImageData(v dbus.Variant) (ImageData, error) {
	if fields, ok := v.Value().([]any); ok && len(fields) == 7 {
		width, okWidth := fields[0].(int32)
		height, okHeight := fields[1].(int32)
		rowstride, okRowstride := fields[2].(int32)
		hasAlpha, okAlpha := fields[3].(bool)
		bits, okBits := fields[4].(int32)
		channels, okChannels := fields[5].(int32)
		data, okData := fields[6].([]byte)
		if okWidth && okHeight && okRowstride && okAlpha && okBits && okChannels && okData {
			return ImageData{Width: width, Height: height, Rowstride: rowstride, HasAlpha: hasAlpha, BitsPerSample: bits, Channels: channels, Data: data}, nil
		}
	}
	return ImageData{}, fmt.Errorf("the value is a %T of signature %s, not an image (iiibiiay)", v.Value(), v.Signature())
}

// progressHint is the value hint, an integer of any width.
func progressHint(raw *vardict.Dict) notifymodel.Progress {
	v, ok := vardict.Lookup[dbus.Variant](raw, fdnotify.ProgressHint)
	if !ok {
		return notifymodel.Progress{}
	}
	switch n := v.Value().(type) {
	case int32:
		return notifymodel.NewProgress(int64(n))
	case uint32:
		return notifymodel.NewProgress(int64(n))
	case int64:
		return notifymodel.NewProgress(n)
	case uint64:
		return notifymodel.NewProgress(int64(min(n, 100)))
	case int16:
		return notifymodel.NewProgress(int64(n))
	case uint16:
		return notifymodel.NewProgress(int64(n))
	case byte:
		return notifymodel.NewProgress(int64(n))
	}
	raw.Refuse(fdnotify.ProgressHint, fmt.Errorf("the value is a %T, not an integer", v.Value()))
	return notifymodel.Progress{}
}

// The stack-tag hints: a notification carrying one replaces the sender's
// previous one with the same tag.
const (
	stackTagDunst     = "x-dunst-stack-tag"
	stackTagCanonical = "x-canonical-private-synchronous"
)

func stackTagHint(raw *vardict.Dict) string {
	for _, key := range []string{stackTagDunst, stackTagCanonical} {
		if tag := vardict.Value[string](raw, key); tag != "" {
			return tag
		}
	}
	return ""
}

// soundFilePath is the sound-file hint as a path: an absolute path, or a
// file URI of one; anything else names no file.
func soundFilePath(hint string) string {
	path := hint
	if local, ok := fileuri.Path(hint); ok {
		path = local
	}
	if !filepath.IsAbs(path) {
		return ""
	}
	return filepath.Clean(path)
}

// hinted is actions with what the hints say of their ids.
func (h hints) hinted(actions []Action) []Action {
	for i := range actions {
		actions[i].Purpose, actions[i].ActionLook = h.purposes[actions[i].ID], h.looks[actions[i].ID]
	}
	return actions
}
