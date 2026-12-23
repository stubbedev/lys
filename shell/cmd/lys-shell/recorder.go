package main

import (
	"context"
	"fmt"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	shelllocales "github.com/stubbedev/lys/desktop/i18n/locales/shell"
	"github.com/stubbedev/lys/shell/internal/cli"
	"github.com/stubbedev/lys/shell/internal/dbuscli"
	"github.com/stubbedev/lys/shell/service/recorderipc"
)

func recorderCommand() *cli.Command {
	return &cli.Command{
		Name:  "recorder",
		About: "Screen recorder control commands",
		Subcommands: []*cli.Command{
			{Name: "start", About: "Start recording", Run: withRecorder(recorderAction("start recording", started, "Recording started"))},
			{Name: "stop", About: "Stop recording", Run: withRecorder(recorderAction("stop recording", stopped, "Recording stopped"))},
			{Name: "toggle", About: "Toggle recording on/off", Run: withRecorder(recorderToggle)},
			{Name: "pause", About: "Pause the active recording", Run: withRecorder(recorderAction("pause recording", (*recorderipc.Client).Pause, "Paused"))},
			{Name: "resume", About: "Resume a paused recording", Run: withRecorder(recorderAction("resume recording", (*recorderipc.Client).Resume, "Resumed"))},
			{Name: "status", About: "Show current recorder status", Run: withRecorder(recorderStatus)},
			{
				Name:  "replay",
				About: "Instant replay: keep the last seconds in memory and save them on demand",
				Subcommands: []*cli.Command{
					{Name: "start", About: "Arm the instant replay", Run: withRecorder(recorderAction("arm the instant replay", (*recorderipc.Client).StartReplay, "Instant replay armed"))},
					{Name: "stop", About: "Disarm the instant replay and free its memory", Run: withRecorder(recorderAction("disarm the instant replay", (*recorderipc.Client).StopReplay, "Instant replay stopped"))},
					{Name: "save", About: "Save the last seconds to a file and print its path", Run: withRecorder(recorderReplaySave)},
				},
			},
		},
	}
}

const recorderLabel = "Recorder"

func withRecorder(run func(*cli.Matches, *recorderipc.Client) error) func(*cli.Matches) error {
	return withDaemon(daemon{label: recorderLabel, address: recorderipc.Address}, func(m *cli.Matches, p *daemonProxy) error {
		return run(m, recorderipc.NewClient(p.conn))
	})
}

func started(c *recorderipc.Client, ctx context.Context) error {
	_, err := c.Start(ctx)
	return err
}

func stopped(c *recorderipc.Client, ctx context.Context) error {
	_, err := c.Stop(ctx)
	return err
}

// recorderAction does act and prints done. It has no time limit: a
// recording starts once the user picked what to record, and stops once
// its file is written.
func recorderAction(op string, act func(*recorderipc.Client, context.Context) error, done string) func(*cli.Matches, *recorderipc.Client) error {
	return func(m *cli.Matches, c *recorderipc.Client) error {
		if err := act(c, context.Background()); err != nil {
			return dbuscli.FormatError(recorderLabel, op, err)
		}
		fmt.Fprintln(m.Stdout(), done)
		return nil
	}
}

func readRecorder(c *recorderipc.Client) (recorderipc.Status, error) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	now, err := c.Status(ctx)
	if err != nil {
		return recorderipc.Status{}, dbuscli.FormatPropertyError(recorderLabel, "get the recorder state", err)
	}
	return now, nil
}

func recorderToggle(m *cli.Matches, c *recorderipc.Client) error {
	now, err := readRecorder(c)
	if err != nil {
		return err
	}
	if now.State == recorderipc.Idle {
		return recorderAction("toggle recording", started, "Recording started")(m, c)
	}
	return recorderAction("toggle recording", stopped, "Recording stopped")(m, c)
}

func recorderStatus(m *cli.Matches, c *recorderipc.Client) error {
	now, err := readRecorder(c)
	if err != nil {
		return err
	}
	if now.Replay == recorderipc.ReplayArmed {
		status, err := replayArmedStatus(now.ReplayBytes)
		if err != nil {
			return err
		}
		fmt.Fprintln(m.Stdout(), status)
	}
	switch now.State {
	case recorderipc.Idle, recorderipc.Stopping:
		fmt.Fprintln(m.Stdout(), "Idle")
	case recorderipc.Starting:
		fmt.Fprintln(m.Stdout(), "Starting")
	case recorderipc.Recording:
		printRecording(m, "Recording", now)
	case recorderipc.Paused:
		printRecording(m, "Paused", now)
	}
	return nil
}

func printRecording(m *cli.Matches, state string, now recorderipc.Status) {
	elapsed := int(now.Elapsed(time.Now()) / time.Second)
	fmt.Fprintf(m.Stdout(), "%s (%d:%02d) -> %s\n", state, elapsed/60, elapsed%60, now.File)
}

// replayArmedStatus is the status line of an armed instant replay
// holding held bytes. The CLI speaks English, as its help, errors and
// the rest of this status do, so its byte size is en-US's too.
func replayArmedStatus(held uint64) (string, error) {
	english, err := i18n.Select(i18n.NewAssets(shelllocales.FS), []i18n.LangID{i18n.MustLangID("en-US")})
	if err != nil {
		return "", fmt.Errorf("format the instant replay's %d bytes: %w", held, err)
	}
	return "Instant replay armed (" + english.ByteSize(held) + ")", nil
}

func recorderReplaySave(m *cli.Matches, c *recorderipc.Client) error {
	path, err := c.SaveReplay(context.Background())
	if err != nil {
		return dbuscli.FormatError(recorderLabel, "save the instant replay", err)
	}
	fmt.Fprintln(m.Stdout(), path)
	return nil
}
