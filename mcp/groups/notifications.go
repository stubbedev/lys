package groups

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"math"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
)

type NotificationRow struct {
	ID      uint32               `json:"id"`
	Stamp   int64                `json:"stamp"`
	App     string               `json:"app"`
	Summary string               `json:"summary"`
	Body    string               `json:"body"`
	Actions []NotificationAction `json:"actions,omitempty"`
}

type NotificationAction struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

func notificationRow(e notificationsipc.Entry) NotificationRow {
	key := e.Key()
	actions := make([]NotificationAction, len(e.Actions))
	for i, a := range e.Actions {
		actions[i] = NotificationAction(a)
	}
	return NotificationRow{ID: key.ID, Stamp: key.Stamp, App: e.App, Summary: e.Summary, Body: e.Body, Actions: actions}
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
	List(ctx context.Context, before notificationsipc.Key, limit int) ([]notificationsipc.Entry, error)
	History(ctx context.Context, page int) iter.Seq2[notificationsipc.Entry, error]
	Status(context.Context) (notificationsipc.Status, error)
	Dismiss(context.Context, uint32) error
	Clear(context.Context) error
	SetDnd(context.Context, bool) error
	ToggleDnd(context.Context) (bool, error)
	SetDndUntil(context.Context, time.Time) error
	Post(context.Context, NotificationPost, bool, time.Duration) (uint32, string, bool, error)
}

// How far back a search looks, and how much of it at once.
const (
	notificationSearchDepth = 1000
	notificationSearchPage  = 100
)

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
				entries, err := g.svc.List(ctx, before, int(limit))
				if err != nil {
					return mcp.Result{}, err
				}
				rows := make([]NotificationRow, len(entries))
				for i, e := range entries {
					rows[i] = notificationRow(e)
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
				limit := int(capped(a.Limit, 50, 200))
				needle := strings.ToLower(a.Query)
				var out []NotificationRow
				searched := 0
				for e, err := range g.svc.History(ctx, notificationSearchPage) {
					if err != nil {
						return mcp.Result{}, err
					}
					if strings.Contains(strings.ToLower(e.App+"\n"+e.Summary+"\n"+e.Body), needle) {
						out = append(out, notificationRow(e))
					}
					searched++
					if len(out) == limit || searched == notificationSearchDepth {
						break
					}
				}
				return mcp.Result{Data: out}, nil
			},
		},
		{
			Name: "notifications.status", Description: "Read notification counts and do-not-disturb.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				status, err := g.svc.Status(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"count": status.Count, "popups": status.Popups, "dnd": status.Focus.On}}, nil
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
				if err := g.svc.Clear(ctx); err != nil {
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
				on, err := g.setDnd(ctx, a.Enabled)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"dnd": on}}, nil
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
				if err := g.svc.SetDndUntil(ctx, time.Unix(a.Until, 0)); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"dnd_until": a.Until}}, nil
			},
		},
	}
}

func (g *NotificationsGroup) setDnd(ctx context.Context, to *bool) (bool, error) {
	if to == nil {
		return g.svc.ToggleDnd(ctx)
	}
	return *to, g.svc.SetDnd(ctx, *to)
}

type RealNotifications struct {
	*notificationsipc.Client
	conn *dbus.Conn
}

func NewRealNotifications(conn *dbus.Conn) *RealNotifications {
	return &RealNotifications{Client: notificationsipc.NewClient(conn), conn: conn}
}

func (r *RealNotifications) Post(ctx context.Context, post NotificationPost, wait bool, timeout time.Duration) (uint32, string, bool, error) {
	msg := fdnotify.Message{
		AppName: post.AppName, AppIcon: post.Icon, Summary: post.Summary, Body: post.Body, Timeout: post.Timeout,
	}
	for _, a := range post.Actions {
		msg.Actions = append(msg.Actions, fdnotify.Action(a))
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

func notificationBefore(cursor string) (notificationsipc.Key, error) {
	if cursor == "" {
		return notificationsipc.Key{}, nil
	}
	k, err := parseKeyset(cursor)
	if err != nil {
		return notificationsipc.Key{}, err
	}
	if k.Minor < 0 || k.Minor > math.MaxUint32 {
		return notificationsipc.Key{}, fmt.Errorf("invalid cursor: %q", cursor)
	}
	return notificationsipc.Key{Stamp: k.Major, ID: uint32(k.Minor)}, nil
}
