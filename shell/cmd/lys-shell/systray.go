package main

import (
	"fmt"

	"github.com/stubbedev/lys/shell/internal/cli"
	"github.com/stubbedev/lys/shell/service/trayipc"
)

func systrayCommand() *cli.Command {
	return &cli.Command{
		Name:  "systray",
		About: "System tray commands",
		Subcommands: []*cli.Command{
			{Name: "list", About: "List all system tray items", Run: withSystray(systrayList)},
			{
				Name:  "activate",
				About: "Activate a tray item by ID",
				Args: []*cli.Arg{
					{ID: "id", ValueName: "ID", Required: true, Help: "Tray item ID to activate"},
				},
				Run: withSystray(systrayActivate),
			},
			{Name: "status", About: "Show system tray status", Run: withSystray(systrayStatus)},
		},
	}
}

func withSystray(run func(*cli.Matches, *daemonProxy) error) func(*cli.Matches) error {
	return withDaemon(daemon{label: "System tray", address: trayipc.Address}, run)
}

func trayItems(p *daemonProxy) (items []trayipc.Item, err error) {
	err = p.prop("list tray items", "Items", &items)
	return items, err
}

func systrayList(m *cli.Matches, p *daemonProxy) error {
	items, err := trayItems(p)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		fmt.Fprintln(m.Stdout(), "No system tray items")
		return nil
	}
	fmt.Fprintln(m.Stdout(), "System tray items:")
	for _, it := range items {
		title := ""
		if it.Title != "" && it.Title != it.ID {
			title = " \"" + it.Title + "\""
		}
		icon := ""
		if it.Icon != "" {
			icon = " (" + it.Icon + ")"
		}
		fmt.Fprintf(m.Stdout(), "  %s%s%s [%s]\n", it.ID, title, icon, it.Status)
	}
	return nil
}

func systrayActivate(m *cli.Matches, p *daemonProxy) error {
	id, _ := cli.Value[string](m, "id")
	if err := p.call("activate tray item", "Activate", nil, id); err != nil {
		return err
	}
	fmt.Fprintf(m.Stdout(), "Activated: %s\n", id)
	return nil
}

func systrayStatus(m *cli.Matches, p *daemonProxy) error {
	items, err := trayItems(p)
	if err != nil {
		return err
	}
	fmt.Fprintf(m.Stdout(), "Tray items: %d\n", len(items))
	return nil
}
