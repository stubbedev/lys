package main

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/shell/internal/audiolevel"
	"github.com/stubbedev/lys/shell/internal/cli"
)

func audioCommand() *cli.Command {
	level := func() []*cli.Arg {
		return []*cli.Arg{{ID: "level", ValueName: "LEVEL", Help: "Volume level (0-100) or relative adjustment (+5, -10)"}}
	}
	return &cli.Command{
		Name:  "audio",
		About: "Audio control commands",
		Subcommands: []*cli.Command{
			{Name: "output-volume", About: "Get or set output volume level", AllowHyphenValues: true, Args: level(), Run: withAudio(outputSide.volume)},
			{Name: "output-mute", About: "Toggle output mute state", Run: withAudio(outputSide.toggleMute)},
			{Name: "input-volume", About: "Get or set input volume level", AllowHyphenValues: true, Args: level(), Run: withAudio(inputSide.volume)},
			{Name: "input-mute", About: "Toggle input mute state", Run: withAudio(inputSide.toggleMute)},
			{Name: "sinks", About: "List available audio sinks (outputs)", Run: withAudio(outputSide.printList)},
			{Name: "sources", About: "List available audio sources (inputs)", Run: withAudio(inputSide.printList)},
			{Name: "status", About: "Show current audio status", Run: withAudio(audioStatus)},
		},
	}
}

func withAudio(run func(*cli.Matches, *daemonProxy) error) func(*cli.Matches) error {
	return withDaemon(daemon{label: "Audio", address: pulse.Address}, run)
}

// audioSide is the outputs or the inputs, and the words the commands on
// them have for them.
type audioSide struct {
	devices     pulse.DeviceType
	opQualifier string // "" / "input " in the texts of operations
	listed      string
	heading     string
}

var (
	outputSide = audioSide{devices: pulse.DeviceOutput, listed: "sinks", heading: "Audio outputs:"}
	inputSide  = audioSide{devices: pulse.DeviceInput, opQualifier: "input ", listed: "sources", heading: "Audio inputs:"}
)

func (s audioSide) list(p *daemonProxy) ([]pulse.DeviceState, error) {
	return ask(p, "list "+s.listed, func(ctx context.Context) ([]pulse.DeviceState, error) {
		return pulse.NewClient(p.conn).Devices(ctx, s.devices)
	})
}

func (s audioSide) used(p *daemonProxy) (pulse.DeviceState, error) {
	devices, err := s.list(p)
	if err != nil {
		return pulse.DeviceState{}, err
	}
	i := slices.IndexFunc(devices, pulse.DeviceState.IsDefault)
	if i < 0 {
		return pulse.DeviceState{}, cliMessage(fmt.Sprintf("There is no default %s", s.devices))
	}
	return devices[i], nil
}

func printVolume(m *cli.Matches, volume float64, muted bool) {
	suffix := ""
	if muted {
		suffix = " (muted)"
	}
	fmt.Fprintf(m.Stdout(), "Volume: %s%%%s\n", strconv.FormatFloat(volume, 'f', 0, 64), suffix)
}

// volume shows or sets the level: "+N"/"-N" adjust, a bare N sets.
func (s audioSide) volume(m *cli.Matches, p *daemonProxy) error {
	value, set := cli.Value[string](m, "level")
	if !set {
		device, err := s.used(p)
		if err != nil {
			return err
		}
		printVolume(m, device.Volume, device.Muted)
		return nil
	}
	level, err := audiolevel.Parse(value)
	if err != nil {
		return err
	}
	op, change := "set ", pulse.NewClient(p.conn).SetVolume
	if level.Relative {
		op, change = "adjust ", pulse.NewClient(p.conn).AdjustVolume
	}
	next, err := ask(p, op+s.opQualifier+"volume", func(ctx context.Context) (float64, error) {
		return change(ctx, s.devices, "", level.Percent)
	})
	if err != nil {
		return err
	}
	device, err := s.used(p)
	if err != nil {
		return err
	}
	printVolume(m, next, device.Muted)
	return nil
}

func (s audioSide) toggleMute(m *cli.Matches, p *daemonProxy) error {
	muted, err := ask(p, "toggle "+s.opQualifier+"mute", func(ctx context.Context) (bool, error) {
		return pulse.NewClient(p.conn).ToggleMuted(ctx, s.devices, "")
	})
	if err != nil {
		return err
	}
	if muted {
		fmt.Fprintln(m.Stdout(), "Muted")
	} else {
		fmt.Fprintln(m.Stdout(), "Unmuted")
	}
	return nil
}

func (s audioSide) printList(m *cli.Matches, p *daemonProxy) error {
	devices, err := s.list(p)
	if err != nil {
		return err
	}
	if len(devices) == 0 {
		fmt.Fprintf(m.Stdout(), "No audio %s found\n", s.listed)
		return nil
	}
	fmt.Fprintln(m.Stdout(), s.heading)
	for _, device := range devices {
		marker := ""
		if device.Default {
			marker = " *"
		}
		fmt.Fprintf(m.Stdout(), "  %s%s\n", device.Description, marker)
	}
	return nil
}

func audioStatus(m *cli.Matches, p *daemonProxy) error {
	outputs, err := outputSide.list(p)
	if err != nil {
		return err
	}
	inputs, err := inputSide.list(p)
	if err != nil {
		return err
	}
	used := "none"
	if i := slices.IndexFunc(outputs, pulse.DeviceState.IsDefault); i >= 0 {
		used = outputs[i].Name
		printVolume(m, outputs[i].Volume, outputs[i].Muted)
	}
	fmt.Fprintf(m.Stdout(), "Default output: %s\n", used)
	fmt.Fprintf(m.Stdout(), "Outputs: %d, Inputs: %d\n", len(outputs), len(inputs))
	return nil
}
