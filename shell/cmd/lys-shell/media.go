package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/shell/internal/cli"
)

const shuffleToggle = "toggle"

func mediaCommand() *cli.Command {
	player := func(help string) *cli.Arg {
		return &cli.Arg{ID: "player", ValueName: "PLAYER_ID", Help: help}
	}
	const playerHelp = "Player identifier (number or partial name match)"
	return &cli.Command{
		Name:  "media",
		About: "Media player control commands",
		Subcommands: []*cli.Command{
			{Name: "list", About: "List all available media players", Run: withMedia(mediaList)},
			{Name: "play-pause", About: "Toggle play/pause for a media player", Args: []*cli.Arg{player(playerHelp)}, Run: withMedia(mediaTransport("toggle play/pause", (*mpris.Client).PlayPause))},
			{Name: "stop", About: "Stop playback for a media player", Args: []*cli.Arg{player(playerHelp)}, Run: withMedia(mediaTransport("stop playback", (*mpris.Client).Stop))},
			{Name: "next", About: "Skip to next track", Args: []*cli.Arg{player(playerHelp)}, Run: withMedia(mediaTransport("skip to next track", (*mpris.Client).Next))},
			{Name: "previous", About: "Go to previous track", Args: []*cli.Arg{player(playerHelp)}, Run: withMedia(mediaTransport("go to previous track", (*mpris.Client).Previous))},
			{
				Name:  "shuffle",
				About: "Toggle or set shuffle mode",
				Args: []*cli.Arg{
					{ID: "state", ValueName: "SHUFFLE_STATE", Help: "Shuffle state", Value: cli.Enum(
						cli.PossibleValue{Name: mpris.ShuffleOn.String(), Help: "Enable shuffle"},
						cli.PossibleValue{Name: mpris.ShuffleOff.String(), Help: "Disable shuffle"},
						cli.PossibleValue{Name: shuffleToggle, Help: "Toggle shuffle state"},
					)},
					player(playerHelp),
				},
				Run: withMedia(mediaShuffle),
			},
			{
				Name:  "loop",
				About: "Set loop/repeat mode",
				Args: []*cli.Arg{
					{ID: "mode", Required: true, Help: "Loop mode", Value: cli.Enum(
						cli.PossibleValue{Name: mpris.LoopNone.String(), Help: "No looping"},
						cli.PossibleValue{Name: mpris.LoopTrack.String(), Help: "Loop current track"},
						cli.PossibleValue{Name: mpris.LoopPlaylist.String(), Help: "Loop entire playlist"},
					)},
					player(playerHelp),
				},
				Run: withMedia(mediaLoop),
			},
			{Name: "active", About: "Get or set the active media player", Args: []*cli.Arg{player("Player to set as active (number or partial name match)")}, Run: withMedia(mediaActive)},
			{Name: "info", About: "Display detailed information about a media player", Args: []*cli.Arg{player(playerHelp)}, Run: withMedia(mediaInfo)},
		},
	}
}

// mediaService is the shell's media service as the CLI asks it.
type mediaService struct {
	*daemonProxy
	client *mpris.Client
}

func withMedia(run func(*cli.Matches, mediaService) error) func(*cli.Matches) error {
	return withDaemon(daemon{label: "Media", address: mpris.Address}, func(m *cli.Matches, p *daemonProxy) error {
		return run(m, mediaService{daemonProxy: p, client: mpris.NewClient(p.conn)})
	})
}

func (s mediaService) players() (mpris.Players, error) {
	return ask(s.daemonProxy, "list players", s.client.Players)
}

func (s mediaService) do(op string, call func(context.Context) error) error {
	_, err := ask(s.daemonProxy, op, func(ctx context.Context) (struct{}, error) { return struct{}{}, call(ctx) })
	return err
}

// target is the id of the player input means; see choosePlayer.
func (s mediaService) target(input string) (string, error) {
	if input == "" {
		return "", nil
	}
	players, err := s.players()
	if err != nil {
		return "", err
	}
	player, err := choosePlayer(players, input)
	return player.ID, err
}

// choosePlayer is the player with a 1-based number or with a part of its
// id or identity, whatever its case; "" is the active one.
func choosePlayer(players mpris.Players, input string) (mpris.PlayerState, error) {
	if input == "" {
		return players.Named("")
	}
	if len(players.All) == 0 {
		return mpris.PlayerState{}, cliMessage("No media players available")
	}
	if number, err := strconv.ParseUint(input, 10, 64); err == nil {
		if number == 0 {
			return mpris.PlayerState{}, cliMessage("Player numbers start at 1")
		}
		if number <= uint64(len(players.All)) {
			return players.All[number-1], nil
		}
		return mpris.PlayerState{}, cliMessage(fmt.Sprintf("Player %d not found (available: 1-%d)", number, len(players.All)))
	}
	needle := strings.ToLower(input)
	available := make([]string, len(players.All))
	for i, p := range players.All {
		if strings.Contains(strings.ToLower(p.ID), needle) || strings.Contains(strings.ToLower(p.Identity), needle) {
			return p, nil
		}
		available[i] = fmt.Sprintf("%d. %s", i+1, p.Identity)
	}
	return mpris.PlayerState{}, cliMessage(fmt.Sprintf("No player matching '%s'\nAvailable players:\n  %s", input, strings.Join(available, "\n  ")))
}

func playerArg(m *cli.Matches) string {
	player, _ := cli.Value[string](m, "player")
	return player
}

func mediaList(m *cli.Matches, s mediaService) error {
	players, err := s.players()
	if err != nil {
		return err
	}
	if len(players.All) == 0 {
		fmt.Fprintln(m.Stdout(), "No media players found")
		return nil
	}
	fmt.Fprintln(m.Stdout(), "Available media players:")
	for i, p := range players.All {
		fmt.Fprintf(m.Stdout(), "  %d. %s (%s) [%s]\n", i+1, p.Identity, p.ID, p.State)
	}
	return nil
}

func mediaTransport(op string, control func(*mpris.Client, context.Context, string) error) func(*cli.Matches, mediaService) error {
	return func(m *cli.Matches, s mediaService) error {
		player, err := s.target(playerArg(m))
		if err != nil {
			return err
		}
		return s.do(op, func(ctx context.Context) error { return control(s.client, ctx, player) })
	}
}

func mediaShuffle(m *cli.Matches, s mediaService) error {
	player, err := s.target(playerArg(m))
	if err != nil {
		return err
	}
	state, set := cli.Value[string](m, "state")
	return s.do("set shuffle", func(ctx context.Context) error {
		if !set || state == shuffleToggle {
			return s.client.ToggleShuffle(ctx, player)
		}
		return s.client.SetShuffle(ctx, player, state == mpris.ShuffleOn.String())
	})
}

func mediaLoop(m *cli.Matches, s mediaService) error {
	word, _ := cli.Value[string](m, "mode")
	var mode mpris.LoopMode
	if err := mode.UnmarshalText([]byte(word)); err != nil {
		return err
	}
	player, err := s.target(playerArg(m))
	if err != nil {
		return err
	}
	if err := s.do("set loop mode", func(ctx context.Context) error { return s.client.SetLoop(ctx, player, mode) }); err != nil {
		return err
	}
	fmt.Fprintf(m.Stdout(), "Loop mode set to %s\n", mode)
	return nil
}

func mediaActive(m *cli.Matches, s mediaService) error {
	if input := playerArg(m); input != "" {
		player, err := s.target(input)
		if err != nil {
			return err
		}
		if err := s.do("set active player", func(ctx context.Context) error { return s.client.SetActivePlayer(ctx, player) }); err != nil {
			return err
		}
		fmt.Fprintf(m.Stdout(), "Set active player to: %s\n", player)
		return nil
	}
	players, err := s.players()
	if err != nil {
		return err
	}
	if players.Active == "" {
		fmt.Fprintln(m.Stdout(), "No active player set")
		return nil
	}
	active, err := players.Named("")
	if err != nil {
		return err
	}
	fmt.Fprintf(m.Stdout(), "Active player: %s - %s [%s]\n", active.Identity, active.Title, active.State)
	return nil
}

func mediaInfo(m *cli.Matches, s mediaService) error {
	players, err := s.players()
	if err != nil {
		return err
	}
	player, err := choosePlayer(players, playerArg(m))
	if err != nil {
		return err
	}
	fmt.Fprintln(m.Stdout(), strings.Join(playerLines(player), "\n"))
	return nil
}

func playerLines(p mpris.PlayerState) []string {
	lines := []string{
		"Player: " + p.Identity,
		"Status: " + p.State.String(),
		"Title: " + p.Title,
		"Artist: " + p.Artist,
		"Album: " + p.Album,
	}
	if p.Length > 0 {
		seconds := int64(p.Length / time.Second)
		lines = append(lines, fmt.Sprintf("Length: %02d:%02d", seconds/60, seconds%60))
	}
	lines = append(lines, "Volume: "+strconv.FormatFloat(p.Volume, 'f', 0, 64)+"%")
	if p.Shuffle != mpris.ShuffleUnsupported {
		lines = append(lines, "Shuffle: "+p.Shuffle.String())
	}
	if p.Loop != mpris.LoopUnsupported {
		lines = append(lines, "Loop: "+p.Loop.String())
	}
	var able []string
	for _, c := range []struct {
		can  bool
		what string
	}{{p.CanSeek, "Seek"}, {p.CanGoNext, "Next"}, {p.CanGoPrevious, "Previous"}} {
		if c.can {
			able = append(able, c.what)
		}
	}
	if len(able) > 0 {
		lines = append(lines, "Capabilities: "+strings.Join(able, ", "))
	}
	return lines
}
