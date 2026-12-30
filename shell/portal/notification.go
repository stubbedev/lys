package portal

import (
	"context"
	"errors"
	"fmt"
	"html"
	"image"
	"image/draw"
	"io"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	xdraw "golang.org/x/image/draw"

	"github.com/stubbedev/lys/desktop/imagedecode/helped"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/vardict"
	"github.com/stubbedev/lys/shell/service/notifications"
)

// NotificationIface turns portal notifications into
// org.freedesktop.Notifications calls the shell's daemon shows, and
// forwards the daemon's ActionInvoked back as the portal's. A press
// reaches the app as the action it named, with its target, then the
// platform-data holding the activation-token the daemon announced for
// the press (its ActivationToken), so the app can raise its window.
const NotificationIface = "org.freedesktop.impl.portal.Notification"

// maxIconBytes bounds an icon read from a file descriptor or bytes.
const maxIconBytes = 4 << 20

// maxIconSize is the largest icon edge handed to the daemon; bigger
// images are scaled down.
const maxIconSize = 256

// svgIconSize is the edge an SVG icon is rasterized at.
const svgIconSize = 128

// portalKey names one app notification.
type portalKey struct{ appID, id string }

// portalAction is an app action a daemon action key stands for.
type portalAction struct {
	name   string
	target *dbus.Variant
}

// shown is one daemon notification this portal created: whose it is
// and what its action keys stand for.
type shown struct {
	key     portalKey
	actions map[string]portalAction
}

// notifier is the interface's state: the daemon notifications it
// created, both ways, and the ones it shows to ask the user something,
// each waiting for its answer.
type notifier struct {
	conn     *dbus.Conn
	mu       sync.Mutex
	byDaemon map[uint32]shown
	byKey    map[portalKey]uint32
	asks     map[uint32]chan string
	// tokens are the activation tokens the daemon announced, by its
	// notification id, for the ActionInvoked that follows.
	tokens map[uint32]string
	// listening is whether the daemon's signals reach handle; without
	// them no ask could be answered.
	listening atomic.Bool
	sounds    *soundCache
	// options is SupportedOptions for the capabilities the daemon last
	// answered with, none before any daemon did; learning lets one ask at a
	// time. A read asks nobody: the portal frontend reads it while starting,
	// and a read that started the daemon would wait on the session the
	// frontend is part of.
	options  *dbusx.Published[Vardict, Vardict]
	learning sync.Mutex
}

func newNotifier(conn *dbus.Conn) *notifier {
	return &notifier{conn: conn, byDaemon: map[uint32]shown{}, byKey: map[portalKey]uint32{}, asks: map[uint32]chan string{}, tokens: map[uint32]string{}, sounds: newSoundCache(), options: dbusx.NewPublished(dbusx.Plain[Vardict]("SupportedOptions"), supportedOptions(nil))}
}

func (n *notifier) iface() dbusx.Interface {
	return dbusx.Interface{
		Name:       NotificationIface,
		Methods:    notificationObject{n},
		Properties: dbusx.Getters{"version": func() any { return uint32(2) }},
		Published:  []dbusx.PublishedProperty{n.options},
		Signals:    []dbusx.SignalDecl{notificationActionInvoked},
	}
}

// neverExpires keeps a notification up until the user acts on it.
const neverExpires = -time.Nanosecond

// close withdraws the daemon's notification daemonID.
func (n *notifier) close(daemonID uint32) error {
	ctx, cancel := context.WithTimeout(context.Background(), shellCallTimeout)
	defer cancel()
	return fdnotify.Close(ctx, n.conn, daemonID)
}

// forget drops a daemon notification from both maps.
func (n *notifier) forget(daemonID uint32) {
	n.mu.Lock()
	defer n.mu.Unlock()
	s, ok := n.byDaemon[daemonID]
	if !ok {
		return
	}
	delete(n.byDaemon, daemonID)
	delete(n.tokens, daemonID)
	if n.byKey[s.key] == daemonID {
		delete(n.byKey, s.key)
	}
}

// forward re-emits the daemon's ActionInvoked for the notifications
// this portal created, and forgets them when the daemon closes them;
// the returned func stops it.
func (n *notifier) forward() (stop func(), err error) {
	watch, err := dbusx.WatchSignals(context.Background(), n.conn, dbusx.FromOwner(fdnotify.Interface),
		func(err error) { warnf("notification: %v", err) },
		dbusx.On(fdnotify.ActivationToken, fdnotify.Path, n.activationToken),
		dbusx.On(fdnotify.ActionInvoked, fdnotify.Path, n.actionInvoked),
		dbusx.On(notifications.NotificationReplied, fdnotify.Path, n.replied),
		dbusx.On(fdnotify.NotificationClosed, fdnotify.Path, n.closed))
	if err != nil {
		return nil, err
	}
	n.listening.Store(true)
	return func() {
		n.listening.Store(false)
		if err := watch.Stop(); err != nil && !errors.Is(err, dbusx.ErrDisconnected) {
			warnf("notification: %v", err)
		}
	}, nil
}

func (n *notifier) activationToken(grant fdnotify.TokenGrant, _ dbus.Sequence) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if _, ok := n.byDaemon[grant.ID]; ok && grant.Token != "" {
		n.tokens[grant.ID] = grant.Token
	}
	return nil
}

func (n *notifier) actionInvoked(invoked fdnotify.ActionInvocation, _ dbus.Sequence) error {
	id, key := invoked.ID, invoked.Key
	n.mu.Lock()
	token := n.tokens[id]
	delete(n.tokens, id)
	n.mu.Unlock()
	if n.answer(id, key) {
		return nil
	}
	n.mu.Lock()
	sh, ok := n.byDaemon[id]
	action, known := sh.actions[key]
	n.mu.Unlock()
	if !ok || !known {
		return nil
	}
	parameter := []dbus.Variant{}
	if action.target != nil {
		parameter = append(parameter, *action.target)
	}
	if token != "" {
		parameter = append(parameter, dbus.MakeVariant(Vardict{"activation-token": dbus.MakeVariant(token)}))
	}
	announce(n.conn, ObjectPath, notificationActionInvoked, appActionInvocation{AppID: sh.key.appID, ID: sh.key.id, Action: action.name, Parameter: parameter})
	return nil
}

func (n *notifier) replied(reply notifications.InlineReply, _ dbus.Sequence) error {
	n.mu.Lock()
	sh, ok := n.byDaemon[reply.ID]
	action, known := sh.actions[notifymodel.InlineReplyActionID]
	n.mu.Unlock()
	if ok && known {
		announce(n.conn, ObjectPath, notificationActionInvoked, appActionInvocation{AppID: sh.key.appID, ID: sh.key.id, Action: action.name, Parameter: []dbus.Variant{dbus.MakeVariant(reply.Text)}})
	}
	return nil
}

func (n *notifier) closed(closure fdnotify.Closure, _ dbus.Sequence) error {
	n.answer(closure.ID, "")
	n.forget(closure.ID)
	return nil
}

// answer hands key to the ask waiting on daemon notification id;
// false when no ask is.
func (n *notifier) answer(id uint32, key string) bool {
	n.mu.Lock()
	ch, ok := n.asks[id]
	delete(n.asks, id)
	n.mu.Unlock()
	if ok {
		ch <- key
	}
	return ok
}

// question is what the portal asks the user about an app in a
// persistent notification: its title and body, and the actions offered.
type question struct {
	appID, title, body string
	actions            []fdnotify.Action
}

// ask shows q and waits for the user: the key of the action they pick,
// "" when the notification closes unanswered. When ctx ends first the
// notification is withdrawn and ctx's error returned.
func (n *notifier) ask(ctx context.Context, q question) (string, error) {
	if !n.listening.Load() {
		return "", errors.New("not subscribed to the notification daemon's signals")
	}
	answer := make(chan string, 1)
	notifyCtx, cancel := context.WithTimeout(ctx, shellCallTimeout)
	defer cancel()
	hints := map[string]dbus.Variant{fdnotify.DesktopEntryHint: dbus.MakeVariant(q.appID)}
	// The lock spans the call so the answer cannot arrive before the
	// ask is registered under its id.
	n.mu.Lock()
	posted, err := fdnotify.Notify(notifyCtx, n.conn, fdnotify.Message{
		AppName: q.appID, Summary: q.title, Body: q.body, Actions: q.actions, Hints: hints, Timeout: neverExpires,
	})
	if err == nil {
		n.asks[posted.ID] = answer
	}
	n.mu.Unlock()
	if err != nil {
		return "", err
	}
	select {
	case key := <-answer:
		return key, nil
	case <-ctx.Done():
	}
	n.mu.Lock()
	delete(n.asks, posted.ID)
	n.mu.Unlock()
	if err := n.close(posted.ID); err != nil {
		warnf("notification: %v", err)
	}
	return "", ctx.Err()
}

// notificationObject carries the interface's D-Bus methods.
type notificationObject struct{ n *notifier }

// AddNotification shows a notification, or updates the one the app
// showed under the same id (replacing it outright with show-as-new).
// A daemon that refuses it fails the call.
func (o notificationObject) AddNotification(appID, id string, sent Vardict) *dbus.Error {
	notification := readOptions("notification", appID, sent)
	key := portalKey{appID, id}
	buttons := notificationActions(notification)
	iconName, img, err := notificationIcon(notification)
	if err != nil {
		warnf("notification: icon for %s: %v", appID, err)
	}
	hints := o.n.notificationHints(appID, notification, buttons, img)
	o.n.mu.Lock()
	replaces := o.n.byKey[key]
	o.n.mu.Unlock()
	if replaces != 0 && slices.Contains(vardict.Value[[]string](notification, "display-hint"), "show-as-new") {
		if err := o.n.close(replaces); err != nil {
			warnf("notification: show-as-new: %v", err)
		}
		o.n.forget(replaces)
		replaces = 0
	}
	var expire time.Duration
	if slices.Contains(vardict.Value[[]string](notification, "display-hint"), "persistent") || ringing(notification) {
		expire = neverExpires
	}
	ctx, cancel := context.WithTimeout(context.Background(), shellCallTimeout)
	defer cancel()
	posted, err := fdnotify.Notify(ctx, o.n.conn, fdnotify.Message{
		AppName: appID, ReplacesID: replaces, AppIcon: iconName,
		Summary: vardict.Or(notification, "title", appID), Body: notificationBody(notification),
		Actions: buttons.shown, Hints: hints, Timeout: expire,
	})
	if err != nil {
		return dbusx.Failed(err.Error())
	}
	daemonID := posted.ID
	o.n.mu.Lock()
	if replaces != 0 && replaces != daemonID {
		delete(o.n.byDaemon, replaces)
	}
	o.n.byDaemon[daemonID] = shown{key: key, actions: buttons.actions}
	o.n.byKey[key] = daemonID
	o.n.mu.Unlock()
	return nil
}

// RemoveNotification closes a notification this portal showed.
func (o notificationObject) RemoveNotification(appID, id string) *dbus.Error {
	o.n.mu.Lock()
	daemonID, found := o.n.byKey[portalKey{appID, id}]
	o.n.mu.Unlock()
	if !found {
		return nil
	}
	o.n.forget(daemonID)
	if err := o.n.close(daemonID); err != nil {
		warnf("notification: %v", err)
	}
	return nil
}

// notificationButtons is a portal notification's actions as the daemon
// takes them: what each key stands for, the buttons it shows, the
// purposes of the keys that have one, and the reply field's placeholder.
type notificationButtons struct {
	actions     map[string]portalAction
	shown       []fdnotify.Action
	purposes    map[string]string
	placeholder string
}

// notificationActions maps the default action to the daemon's body-click
// key "default", an im.reply-with-text button to its inline-reply action
// (the label becoming the field's placeholder), and each other labelled
// button to a key of its own, its purpose kept. A button without a label
// (a purpose-only one, such as system.custom-alert) is not shown.
func notificationActions(notification *vardict.Dict) notificationButtons {
	actions := map[string]portalAction{}
	shown := []fdnotify.Action{}
	purposes := map[string]string{}
	placeholder := ""
	if def, ok := vardict.Lookup[string](notification, "default-action"); ok && def != "" {
		actions[notifymodel.DefaultActionID] = portalAction{name: def, target: optVariant(notification, "default-action-target")}
		shown = append(shown, fdnotify.Action{Key: notifymodel.DefaultActionID})
	}
	for i, b := range notification.List("buttons") {
		action, okA := vardict.Lookup[string](b, "action")
		label, okL := vardict.Lookup[string](b, "label")
		if !okA || !okL || action == "" || label == "" {
			continue
		}
		key := "button-" + strconv.Itoa(i)
		purpose := vardict.Value[string](b, "purpose")
		if purpose == replyPurpose {
			key, placeholder = notifymodel.InlineReplyActionID, label
		} else if purpose != "" {
			purposes[key] = purpose
		}
		actions[key] = portalAction{name: action, target: optVariant(b, "target")}
		shown = append(shown, fdnotify.Action{Key: key, Label: label})
	}
	return notificationButtons{actions: actions, shown: shown, purposes: purposes, placeholder: placeholder}
}

// optVariant is a v option, nil when absent.
func optVariant(options *vardict.Dict, key string) *dbus.Variant {
	if v, ok := vardict.Lookup[dbus.Variant](options, key); ok {
		return &v
	}
	return nil
}

// notificationBody is markup-body (the frontend already cut it to the
// subset the daemon renders) or the plain body escaped, since the daemon
// reads every body as markup.
func notificationBody(notification *vardict.Dict) string {
	if markup, ok := vardict.Lookup[string](notification, "markup-body"); ok {
		return markup
	}
	return html.EscapeString(vardict.Value[string](notification, "body"))
}

// notificationHints carries the portal's options as freedesktop hints:
// the app for grouping, priority as urgency, the category, the transient
// and persistent display hints, a silent sound, and a file or bytes icon
// as image-data.
func (n *notifier) notificationHints(appID string, notification *vardict.Dict, buttons notificationButtons, img image.Image) map[string]dbus.Variant {
	hints := map[string]dbus.Variant{}
	if buttons.placeholder != "" {
		hints["x-kde-reply-placeholder-text"] = dbus.MakeVariant(buttons.placeholder)
	}
	if len(buttons.purposes) > 0 {
		hints[notifications.ActionPurposesHint] = dbus.MakeVariant(buttons.purposes)
	}
	if appID != "" {
		hints[fdnotify.DesktopEntryHint] = dbus.MakeVariant(appID)
	}
	if priority, ok := vardict.Lookup[string](notification, "priority"); ok {
		hints[fdnotify.UrgencyHint] = dbus.MakeVariant(priorityUrgency(priority).Byte())
	}
	if category, ok := vardict.Lookup[string](notification, "category"); ok && category != "" {
		hints["category"] = dbus.MakeVariant(category)
	}
	display := vardict.Value[[]string](notification, "display-hint")
	if slices.Contains(display, "transient") {
		hints["transient"] = dbus.MakeVariant(true)
	}
	if slices.Contains(display, "persistent") || ringing(notification) {
		hints["resident"] = dbus.MakeVariant(true)
	}
	if ringing(notification) {
		hints[fdnotify.UrgencyHint] = dbus.MakeVariant(fdnotify.UrgencyCritical.Byte())
	}
	n.soundHints(appID, notification, hints)
	if img != nil {
		if data, err := imageDataOf(img); err != nil {
			warnf("notification: icon for %s: %v", appID, err)
		} else {
			hints["image-data"] = dbus.MakeVariant(data)
		}
	}
	return hints
}

// priorityUrgency is the urgency of a portal priority: normal and high
// are both normal.
func priorityUrgency(priority string) fdnotify.Urgency {
	switch priority {
	case "low":
		return fdnotify.UrgencyLow
	case "urgent":
		return fdnotify.UrgencyCritical
	}
	return fdnotify.UrgencyNormal
}

// notificationIcon is a notification's icon: a name, bare or the first of
// a serialized themed icon ('themed', <['name', ...]>), or the image of a
// ('file-descriptor', <h>) or ('bytes', <ay>) one; neither without one.
func notificationIcon(notification *vardict.Dict) (name string, img image.Image, err error) {
	v, ok := vardict.Lookup[dbus.Variant](notification, "icon")
	if !ok {
		return "", nil, nil
	}
	if name, ok := v.Value().(string); ok {
		return name, nil, nil
	}
	icon, err := dbusx.VariantAs[serialized](v)
	if err != nil {
		return "", nil, err
	}
	if icon.Kind != "themed" {
		img, err = iconImage(icon)
		return "", img, err
	}
	names, err := dbusx.VariantAs[[]string](icon.Value)
	if err != nil {
		return "", nil, fmt.Errorf("a themed icon: %w", err)
	}
	if len(names) == 0 {
		return "", nil, errors.New("a themed icon without a name")
	}
	return names[0], nil, nil
}

func iconImage(icon serialized) (image.Image, error) {
	var data []byte
	switch icon.Kind {
	case "file-descriptor":
		fd, ok := icon.Value.Value().(dbus.UnixFD)
		if !ok {
			return nil, errors.New("a file-descriptor icon without a descriptor")
		}
		f, err := dbusx.File(fd, "icon")
		if err != nil {
			return nil, err
		}
		defer func() { _ = f.Close() }()
		b, err := io.ReadAll(io.LimitReader(f, maxIconBytes+1))
		if err != nil {
			return nil, fmt.Errorf("read the icon: %w", err)
		}
		data = b
	case "bytes":
		b, err := iconBytes(icon)
		if err != nil {
			return nil, err
		}
		data = b
	default:
		return nil, fmt.Errorf("an icon of the unknown kind %q", icon.Kind)
	}
	if len(data) > maxIconBytes {
		return nil, fmt.Errorf("icon larger than %d bytes", maxIconBytes)
	}
	return decodeIcon(data)
}

// decodeIcon decodes PNG, JPEG or SVG bytes, scaled to fit maxIconSize.
func decodeIcon(data []byte) (image.Image, error) {
	if img, err := helped.Decode(data); err == nil {
		return fitIcon(img), nil
	}
	icon, err := render.LoadSVG(data, svgIconSize, svgIconSize)
	if err != nil {
		return nil, fmt.Errorf("neither a raster image nor an SVG: %w", err)
	}
	w, h := icon.Size()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, icon.At(x, y))
		}
	}
	return img, nil
}

func fitIcon(img image.Image) image.Image {
	b := img.Bounds()
	if b.Dx() <= maxIconSize && b.Dy() <= maxIconSize {
		return img
	}
	scale := float64(maxIconSize) / float64(max(b.Dx(), b.Dy()))
	dst := image.NewNRGBA(image.Rect(0, 0, max(int(float64(b.Dx())*scale), 1), max(int(float64(b.Dy())*scale), 1)))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}

// imageDataOf is img as straight RGBA, 8 bits.
func imageDataOf(img image.Image) (notifications.ImageData, error) {
	b := img.Bounds()
	nrgba := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(nrgba, nrgba.Bounds(), img, b.Min, draw.Src)
	width, errW := intconv.Exact[int32](b.Dx())
	height, errH := intconv.Exact[int32](b.Dy())
	stride, errS := intconv.Exact[int32](nrgba.Stride)
	if err := errors.Join(errW, errH, errS); err != nil {
		return notifications.ImageData{}, fmt.Errorf("a %dx%d icon: %w", b.Dx(), b.Dy(), err)
	}
	return notifications.ImageData{
		Width: width, Height: height, Rowstride: stride,
		HasAlpha: true, BitsPerSample: 8, Channels: 4, Data: nrgba.Pix,
	}, nil
}
