package mcp

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/stubbedev/lys/lib/portaldialogs"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/shell/dialogqueue"
)

type DBusConfirmer struct {
	conn *dbus.Conn
	seq  atomic.Uint64
}

func NewDBusConfirmer(conn *dbus.Conn) *DBusConfirmer {
	return &DBusConfirmer{conn: conn}
}

func (c *DBusConfirmer) Confirm(ctx context.Context, tool, action string) (Decision, error) {
	if c.conn == nil {
		return DecisionDeny, errors.New("no session bus")
	}
	chatID := PolicyOf(ctx).Chat.ChatID()
	req := dialogqueue.ConfirmRequest{
		Title:          "Allow " + tool + "?",
		Body:           action,
		GrantLabel:     "Allow",
		DenyLabel:      "Deny",
		Tool:           tool,
		ChatID:         chatID,
		AllowChatLabel: "Always for this chat",
	}
	client := dialogqueue.NewConfirmClient(c.conn)
	if chatID != "" {
		decision, err := client.Decide(ctx, req)
		if err == nil {
			return decisionFromDialogQueue(decision), nil
		}
		if !isUnowned(err) {
			return DecisionDeny, err
		}
		return c.portalAccess(ctx, tool, action, req, true)
	}
	ok, err := client.Confirm(ctx, req)
	if err == nil {
		if ok {
			return DecisionAllowOnce, nil
		}
		return DecisionDeny, nil
	}
	if !isUnowned(err) {
		return DecisionDeny, err
	}
	return c.portalAccess(ctx, tool, action, req, false)
}

func decisionFromDialogQueue(d dialogqueue.Decision) Decision {
	switch d {
	case dialogqueue.DecisionAllowChat:
		return DecisionAllowChat
	case dialogqueue.DecisionAllowOnce:
		return DecisionAllowOnce
	default:
		return DecisionDeny
	}
}

func (c *DBusConfirmer) portalAccess(ctx context.Context, tool, action string, req dialogqueue.ConfirmRequest, chatScoped bool) (Decision, error) {
	n := c.seq.Add(1)
	caller := portaldialogs.Caller{
		Handle: fmt.Sprintf("/dev/stubbe/lys/mcp/confirm/%d", n),
		AppID:  "dev.stubbe.lys.mcp",
		Modal:  true,
	}
	access := portaldialogs.AccessRequest{
		Title:      req.Title,
		Subtitle:   tool,
		Body:       action,
		GrantLabel: req.GrantLabel,
		DenyLabel:  req.DenyLabel,
	}
	if chatScoped {
		access.Choices = []portaldialogs.Choice{{
			ID:    "decision",
			Label: "Permission",
			Options: []portaldialogs.Option{
				{ID: string(DecisionAllowOnce), Label: "Allow once"},
				{ID: string(DecisionAllowChat), Label: "Always for this chat"},
			},
			Initial: string(DecisionAllowOnce),
		}}
	}
	granted, picked, aerr := portaldialogs.NewClient(c.conn).Access(ctx, caller, access)
	if aerr != nil {
		if isUnowned(aerr) {
			return DecisionDeny, errors.New("no shell dialog")
		}
		return DecisionDeny, aerr
	}
	if !granted {
		return DecisionDeny, nil
	}
	if chatScoped {
		for _, selection := range picked {
			if selection.ID == "decision" && selection.Value == string(DecisionAllowChat) {
				return DecisionAllowChat, nil
			}
		}
	}
	return DecisionAllowOnce, nil
}

func isUnowned(err error) bool {
	de, ok := errors.AsType[dbus.Error](err)
	if !ok {
		return false
	}
	switch de.Name {
	case "org.freedesktop.DBus.Error.ServiceUnknown",
		"org.freedesktop.DBus.Error.NameHasNoOwner",
		"org.freedesktop.DBus.Error.UnknownMethod",
		"org.freedesktop.DBus.Error.UnknownObject",
		"org.freedesktop.DBus.Error.UnknownInterface",
		"org.freedesktop.DBus.Error.NoReply":
		return true
	}
	return false
}
