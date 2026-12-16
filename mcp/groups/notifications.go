package groups

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mcp"
)

const (
	notifExtName = "dev.stubbe.lys.Notifications1"
	notifExtPath = dbus.ObjectPath("/dev/stubbe/lys/Notifications")
)

type NotificationKey struct {
	Stamp int64
	ID    uint32
}

type NotificationRow struct {
	ID      uint32 `json:"id"`
	Stamp   int64  `json:"stamp"`
	App     string `json:"app"`
	Summary string `json:"summary"`
	Body    string `json:"body"`
}

type NotificationAction struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

type NotificationPost struct {
	AppName string
	Summary string
	Body    string
	Icon    string
	Actions []NotificationAction
	Timeout time.Duration
}

type NotificationService interface {
	List(context.Context, *NotificationKey, uint32) ([]NotificationRow, error)
	Count(context.Context) (uint32, error)
	PopupCount(context.Context) (uint32, error)
	Dnd(context.Context) (bool, error)
	PopupDuration(context.Context) (uint32, error)
	Dismiss(context.Context, uint32) error
	DismissAll(context.Context) error
	SetDnd(context.Context, bool) error
	SetDndUntil(context.Context, int64) error
	Post(context.Context, NotificationPost, bool, time.Duration) (uint32, string, bool, error)
}

type NotificationsGroup struct {
	svc NotificationService
}

func NewNotificationsGroup(svc NotificationService) *NotificationsGroup {
	return &NotificationsGroup{svc: svc}
}

func (g *NotificationsGroup) Name() string              { return "notifications" }
func (g *NotificationsGroup) Resources() []mcp.Resource { return nil }

func (g *NotificationsGroup) Tools() []mcp.Tool {
	return []mcp.Tool{
		{
			Name: "notifications.history", Description: "List notification history newest first, keyset by stamp and id.",
			Effect: mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{
				"limit": mcp.Int("Count"), "cursor": cursorArg,
			}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Limit  uint32 `json:"limit"`
					Cursor string `json:"cursor"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				before, err := notificationBefore(a.Cursor)
				if err != nil {
					return mcp.Result{}, err
				}
				limit := capped(a.Limit, 50, 200)
				rows, err := g.svc.List(ctx, before, limit)
				if err != nil {
					return mcp.Result{}, err
				}
				if len(rows) > int(limit) {
					rows = rows[:limit]
				}
				return mcp.Result{Data: mcp.Page[NotificationRow]{
					Items:      rows,
					NextCursor: keysetNext(rows, limit, notificationKey),
				}}, nil
			},
		},
		{
			Name: "notifications.search", Description: "Search notification history.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{"query": mcp.Str("Text to match"), "limit": mcp.Int("Count")}, "query"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Query string `json:"query"`
					Limit uint32 `json:"limit"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				limit := capped(a.Limit, 50, 200)
				needle := strings.ToLower(a.Query)
				var out []NotificationRow
				var before *NotificationKey
				for page := 0; page < 10 && len(out) < int(limit); page++ {
					rows, err := g.svc.List(ctx, before, 100)
					if err != nil {
						return mcp.Result{}, err
					}
					for _, row := range rows {
						hay := strings.ToLower(row.App + "\n" + row.Summary + "\n" + row.Body)
						if strings.Contains(hay, needle) {
							out = append(out, row)
							if len(out) >= int(limit) {
								break
							}
						}
					}
					if len(rows) < 100 {
						break
					}
					last := rows[len(rows)-1]
					before = &NotificationKey{Stamp: last.Stamp, ID: last.ID}
				}
				return mcp.Result{Data: out}, nil
			},
		},
		{
			Name: "notifications.status", Description: "Read notification counts, do-not-disturb and popup duration.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				count, err := g.svc.Count(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				popups, err := g.svc.PopupCount(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				dnd, err := g.svc.Dnd(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				duration, err := g.svc.PopupDuration(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"count": count, "popups": popups, "dnd": dnd, "popup_duration_ms": duration}}, nil
			},
		},
		{
			Name: "notifications.post", Description: "Post a notification, optionally with actions and waiting for an action.",
			Effect: mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{
				"summary": mcp.Str("Summary"), "body": mcp.Str("Body"), "app_name": mcp.Str("Application name"),
				"icon": mcp.Str("Icon name or path"), "actions": map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
				"wait": mcp.Bool("Wait for an action"), "timeout_seconds": mcp.Int("Wait timeout"),
			}, "summary"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Summary        string               `json:"summary"`
					Body           string               `json:"body"`
					AppName        string               `json:"app_name"`
					Icon           string               `json:"icon"`
					Actions        []NotificationAction `json:"actions"`
					Wait           bool                 `json:"wait"`
					TimeoutSeconds int                  `json:"timeout_seconds"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.TimeoutSeconds <= 0 {
					a.TimeoutSeconds = 60
				}
				id, key, pressed, err := g.svc.Post(ctx, NotificationPost{
					AppName: a.AppName, Summary: a.Summary, Body: a.Body, Icon: a.Icon,
					Actions: a.Actions, Timeout: time.Duration(a.TimeoutSeconds) * time.Second,
				}, a.Wait, time.Duration(a.TimeoutSeconds)*time.Second)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"id": id, "action": key, "pressed": pressed}}, nil
			},
		},
		{
			Name: "notifications.dismiss", Description: "Dismiss a notification by id.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"id": mcp.Int("Notification id")}, "id"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					ID uint32 `json:"id"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.svc.Dismiss(ctx, a.ID); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"dismissed": a.ID}}, nil
			},
		},
		{
			Name: "notifications.clear", Description: "Clear all notifications.",
			Effect:      mcp.EffectDestructive,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				if err := g.svc.DismissAll(ctx); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"cleared": true}}, nil
			},
		},
		{
			Name: "notifications.dnd", Description: "Read, set or toggle do-not-disturb.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"enabled": mcp.Bool("State; omit to toggle")}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Enabled *bool `json:"enabled"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				cur, err := g.svc.Dnd(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				next := !cur
				if a.Enabled != nil {
					next = *a.Enabled
				}
				if err := g.svc.SetDnd(ctx, next); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"dnd": next}}, nil
			},
		},
		{
			Name: "notifications.dnd_until", Description: "Turn do-not-disturb on until a Unix time in seconds.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"until": mcp.Int("Unix seconds")}, "until"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Until int64 `json:"until"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.svc.SetDndUntil(ctx, a.Until); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"dnd_until": a.Until}}, nil
			},
		},
	}
}

type RealNotifications struct {
	conn *dbus.Conn
}

func NewRealNotifications(conn *dbus.Conn) *RealNotifications {
	return &RealNotifications{conn: conn}
}

func (r *RealNotifications) call(ctx context.Context, method string, out any, args ...any) error {
	call := r.conn.Object(notifExtName, notifExtPath).CallWithContext(ctx, notifExtName+"."+method, 0, args...)
	if call.Err != nil {
		return call.Err
	}
	if out != nil {
		return call.Store(out)
	}
	return nil
}

func (r *RealNotifications) prop(ctx context.Context, name string, out any) error {
	var v dbus.Variant
	if err := r.conn.Object(notifExtName, notifExtPath).CallWithContext(ctx, dbusx.PropertiesInterface+".Get", 0, notifExtName, name).Store(&v); err != nil {
		return err
	}
	b, err := json.Marshal(v.Value())
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

func (r *RealNotifications) List(ctx context.Context, before *NotificationKey, limit uint32) ([]NotificationRow, error) {
	var rows []struct {
		ID      uint32
		Stamp   int64
		App     string
		Summary string
		Body    string
	}
	var err error
	if before == nil {
		err = r.call(ctx, "List", &rows, limit)
	} else {
		err = r.call(ctx, "ListBefore", &rows, before.Stamp, before.ID, limit)
	}
	if err != nil {
		return nil, err
	}
	out := make([]NotificationRow, len(rows))
	for i, row := range rows {
		out[i] = NotificationRow{ID: row.ID, Stamp: row.Stamp, App: row.App, Summary: row.Summary, Body: row.Body}
	}
	return out, nil
}

func (r *RealNotifications) Count(ctx context.Context) (uint32, error) {
	var n uint32
	return n, r.prop(ctx, "Count", &n)
}

func (r *RealNotifications) PopupCount(ctx context.Context) (uint32, error) {
	var n uint32
	return n, r.prop(ctx, "PopupCount", &n)
}

func (r *RealNotifications) Dnd(ctx context.Context) (bool, error) {
	var b bool
	return b, r.prop(ctx, "Dnd", &b)
}

func (r *RealNotifications) PopupDuration(ctx context.Context) (uint32, error) {
	var n uint32
	return n, r.prop(ctx, "PopupDuration", &n)
}

func (r *RealNotifications) Dismiss(ctx context.Context, id uint32) error {
	return r.call(ctx, "Dismiss", nil, id)
}

func (r *RealNotifications) DismissAll(ctx context.Context) error {
	return r.call(ctx, "DismissAll", nil)
}

func (r *RealNotifications) SetDnd(ctx context.Context, enabled bool) error {
	return r.call(ctx, "SetDnd", nil, enabled)
}

func (r *RealNotifications) SetDndUntil(ctx context.Context, until int64) error {
	return r.call(ctx, "SetDndUntil", nil, until)
}

func (r *RealNotifications) Post(ctx context.Context, post NotificationPost, wait bool, timeout time.Duration) (uint32, string, bool, error) {
	msg := fdnotify.Message{
		AppName: post.AppName, AppIcon: post.Icon, Summary: post.Summary, Body: post.Body, Timeout: post.Timeout,
	}
	for _, a := range post.Actions {
		msg.Actions = append(msg.Actions, fdnotify.Action{Key: a.Key, Label: a.Label})
	}
	if !wait {
		posted, err := fdnotify.Notify(ctx, r.conn, msg)
		return posted.ID, "", false, err
	}
	waitCtx, cancel := context.WithTimeout(ctx, timeout+5*time.Second)
	defer cancel()
	keys := make(chan string, 4)
	closed := make(chan struct{}, 1)
	var postedID uint32
	watch, err := dbusx.WatchSignals(waitCtx, r.conn, dbusx.FromOwner(fdnotify.Interface), nil,
		dbusx.On(fdnotify.ActionInvoked, fdnotify.Path, func(inv fdnotify.ActionInvocation, _ dbus.Sequence) error {
			select {
			case keys <- inv.Key:
			default:
			}
			return nil
		}),
		dbusx.On(fdnotify.NotificationClosed, fdnotify.Path, func(c fdnotify.Closure, _ dbus.Sequence) error {
			select {
			case closed <- struct{}{}:
			default:
			}
			return nil
		}))
	if err != nil {
		return 0, "", false, err
	}
	defer func() { _ = watch.Stop() }()
	posted, err := fdnotify.Notify(ctx, r.conn, msg)
	if err != nil {
		return 0, "", false, err
	}
	postedID = posted.ID
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case key := <-keys:
			return postedID, key, true, nil
		case <-closed:
			return postedID, "", false, nil
		case <-timer.C:
			return postedID, "", false, nil
		case <-ctx.Done():
			return postedID, "", false, ctx.Err()
		}
	}
}

func notificationKey(row NotificationRow) keyset {
	return keyset{Major: row.Stamp, Minor: int64(row.ID)}
}

func notificationBefore(cursor string) (*NotificationKey, error) {
	if cursor == "" {
		return nil, nil
	}
	k, err := parseKeyset(cursor)
	if err != nil {
		return nil, err
	}
	if k.Minor < 0 || k.Minor > math.MaxUint32 {
		return nil, fmt.Errorf("invalid cursor: %q", cursor)
	}
	return &NotificationKey{Stamp: k.Major, ID: uint32(k.Minor)}, nil
}
