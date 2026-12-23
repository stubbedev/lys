package mcp

import (
	"context"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

// DBusConfirmer asks through the shell's dialog queue.
type DBusConfirmer struct {
	conn *dbus.Conn
}

func NewDBusConfirmer(conn *dbus.Conn) *DBusConfirmer {
	return &DBusConfirmer{conn: conn}
}

// Confirm asks the user in the name of the policy's client. They may allow
// tool for the rest of the chat when the call names one. It denies with an
// error when the shell does not answer.
func (c *DBusConfirmer) Confirm(ctx context.Context, tool, action string) (dialogqueueipc.Decision, error) {
	policy := PolicyOf(ctx)
	return dialogqueueipc.NewClient(c.conn).Decide(ctx, policy.Client, dialogqueueipc.Request{
		Title:          "Allow " + tool + "?",
		Body:           action,
		GrantLabel:     "Allow",
		DenyLabel:      "Deny",
		Tool:           tool,
		ChatID:         policy.Chat.ChatID(),
		AllowChatLabel: "Always for this chat",
	})
}
