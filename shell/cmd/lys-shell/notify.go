package main

import (
	"context"
	"fmt"
	"time"

	"github.com/stubbedev/lys/desktop/service/notifications/notifypolicy"
	"github.com/stubbedev/lys/shell/internal/cli"
	"github.com/stubbedev/lys/shell/internal/dbuscli"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
)

func notifyCommand() *cli.Command {
	return &cli.Command{
		Name:  "notify",
		About: "Notification control commands",
		Subcommands: []*cli.Command{
			{Name: "list", About: "List all notifications", Run: withNotify(notifyList)},
			{
				Name:  "dismiss",
				About: "Dismiss a notification by ID",
				Args: []*cli.Arg{
					{ID: "id", ValueName: "ID", Required: true, Value: cli.U32, Help: "Notification ID to dismiss"},
				},
				Run: withNotify(notifyDismiss),
			},
			{Name: "dismiss-all", About: "Dismiss all notifications", Run: withNotify(notifyDismissAll)},
			{
				Name:  "dnd",
				About: "Toggle Do Not Disturb mode",
				Args: []*cli.Arg{
					{ID: "until", Short: 'u', Long: "until", ValueName: "TIME", Value: cli.String, Help: "Turn it on until a time of day (HH:MM) or for a while (30m, 1h)"},
				},
				Run: withNotify(notifyDND),
			},
			{Name: "status", About: "Show notification status", Run: withNotify(notifyStatus)},
		},
	}
}

func withNotify(run func(context.Context, *cli.Matches, *notificationsipc.Client) error) func(*cli.Matches) error {
	return withDaemon(daemon{label: "Notification", address: notificationsipc.Address}, func(m *cli.Matches, p *daemonProxy) error {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		return run(ctx, m, notificationsipc.NewClient(p.conn))
	})
}

func notifyFailed(op string, err error) error {
	return dbuscli.FormatError("Notification", op, err)
}

func notifyList(ctx context.Context, m *cli.Matches, client *notificationsipc.Client) error {
	listed := false
	for e, err := range client.History(ctx, notificationsipc.MaxPage) {
		if err != nil {
			return notifyFailed("list notifications", err)
		}
		if !listed {
			fmt.Fprintln(m.Stdout(), "Notifications:")
			listed = true
		}
		fmt.Fprintf(m.Stdout(), "  [%d] %s: %s\n", e.ID, e.App, e.Summary)
		if e.Body != "" {
			fmt.Fprintf(m.Stdout(), "      %s\n", e.Body)
		}
	}
	if !listed {
		fmt.Fprintln(m.Stdout(), "No notifications")
	}
	return nil
}

func notifyDismiss(ctx context.Context, m *cli.Matches, client *notificationsipc.Client) error {
	id, _ := cli.Value[uint32](m, "id")
	if err := client.Dismiss(ctx, id); err != nil {
		return notifyFailed("dismiss notification", err)
	}
	fmt.Fprintf(m.Stdout(), "Dismissed notification %d\n", id)
	return nil
}

func notifyDismissAll(ctx context.Context, m *cli.Matches, client *notificationsipc.Client) error {
	if err := client.Clear(ctx); err != nil {
		return notifyFailed("dismiss notifications", err)
	}
	fmt.Fprintln(m.Stdout(), "Dismissed all notifications")
	return nil
}

func notifyDND(ctx context.Context, m *cli.Matches, client *notificationsipc.Client) error {
	if raw, ok := cli.Value[string](m, "until"); ok {
		until, err := notifypolicy.ParseUntil(raw, time.Now())
		if err != nil {
			return err
		}
		if err := client.SetDndUntil(ctx, until); err != nil {
			return notifyFailed("set DND", err)
		}
		fmt.Fprintf(m.Stdout(), "Do Not Disturb: enabled until %s\n", until.Format("15:04"))
		return nil
	}
	on, err := client.ToggleDnd(ctx)
	if err != nil {
		return notifyFailed("toggle DND", err)
	}
	fmt.Fprintf(m.Stdout(), "Do Not Disturb: %s\n", enabledWord(on))
	return nil
}

func notifyStatus(ctx context.Context, m *cli.Matches, client *notificationsipc.Client) error {
	status, err := client.Status(ctx)
	if err != nil {
		return notifyFailed("get notification status", err)
	}
	fmt.Fprintf(m.Stdout(), "Notifications: %d\n", status.Count)
	fmt.Fprintf(m.Stdout(), "Active popups: %d\n", status.Popups)
	fmt.Fprintf(m.Stdout(), "Do Not Disturb: %s\n", enabledWord(status.Focus.On))
	return nil
}

func enabledWord(on bool) string {
	if on {
		return "enabled"
	}
	return "disabled"
}
