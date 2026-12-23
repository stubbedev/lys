package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/shell/internal/cli"
	"github.com/stubbedev/lys/shell/service/idleinhibitipc"
)

func idleCommand() *cli.Command {
	adjust := []*cli.Arg{{ID: "value", ValueName: "VALUE", Required: true, Help: "+N to add, -N to subtract, N to set absolute"}}
	return &cli.Command{
		Name:  "idle",
		About: "Idle inhibit control commands",
		Subcommands: []*cli.Command{
			{
				Name:  "on",
				About: "Enable idle inhibition",
				Args: []*cli.Arg{
					{ID: "minutes", ValueName: "MINUTES", Value: cli.U32, Help: "Duration in minutes (omit to use default duration)"},
					{ID: "indefinite", Short: 'i', Long: "indefinite", Help: "Force indefinite mode (ignore default duration)"},
				},
				Run: withIdle(idleOn),
			},
			{Name: "off", About: "Disable idle inhibition", Run: withIdle(idleOff)},
			{Name: "duration", About: "Adjust timer duration (upper limit)", AllowHyphenValues: true, Args: adjust, Run: withIdle(idleDuration)},
			{Name: "remaining", About: "Adjust remaining time on active timer", AllowHyphenValues: true, Args: adjust, Run: withIdle(idleRemaining)},
			{Name: "status", About: "Show current idle inhibit status", Run: withIdle(idleStatus)},
			{
				Name:  "toggle",
				About: "Toggle idle inhibition on/off",
				Args: []*cli.Arg{
					{ID: "indefinite", Short: 'i', Long: "indefinite", Help: "Use indefinite mode when enabling"},
				},
				Run: withIdle(idleToggle),
			},
		},
	}
}

// idleDaemon is the shell's idle inhibition with the CLI's error mapping.
type idleDaemon struct {
	*daemonProxy
	client *idleinhibitipc.Client
}

func withIdle(run func(*cli.Matches, idleDaemon) error) func(*cli.Matches) error {
	return withDaemon(daemon{label: "IdleInhibit", address: idleinhibitipc.Address}, func(m *cli.Matches, p *daemonProxy) error {
		return run(m, idleDaemon{daemonProxy: p, client: idleinhibitipc.NewClient(p.conn)})
	})
}

func (d idleDaemon) status() (idleinhibitipc.Status, error) {
	return ask(d.daemonProxy, "get the idle inhibit state", d.client.Status)
}

func (d idleDaemon) enable(m *cli.Matches, length inhibitduration.Duration) error {
	if err := d.do("enable idle inhibit", func(ctx context.Context) error { return d.client.Enable(ctx, length) }); err != nil {
		return err
	}
	if length.Indefinite() {
		fmt.Fprintln(m.Stdout(), "Enabled (indefinite)")
	} else {
		fmt.Fprintf(m.Stdout(), "Enabled for %d minutes\n", length.Minutes())
	}
	return nil
}

func (d idleDaemon) setDuration(op string, minutes int64) (inhibitduration.Duration, error) {
	length, err := inhibitduration.OfMinutes(minutes)
	if err != nil {
		return length, d.failed(op, err)
	}
	return length, d.do(op, func(ctx context.Context) error { return d.client.SetDuration(ctx, length) })
}

func idleOn(m *cli.Matches, d idleDaemon) error {
	minutes, given := cli.Value[uint32](m, "minutes")
	var length inhibitduration.Duration
	if given {
		set, err := d.setDuration("set duration", int64(minutes))
		if err != nil {
			return err
		}
		length = set
	}
	switch {
	case m.Flag("indefinite"):
		length = inhibitduration.Duration{}
	case !given:
		status, err := d.status()
		if err != nil {
			return err
		}
		length = status.Duration
	}
	return d.enable(m, length)
}

func idleOff(m *cli.Matches, d idleDaemon) error {
	if err := d.do("disable idle inhibit", d.client.Disable); err != nil {
		return err
	}
	fmt.Fprintln(m.Stdout(), "Disabled")
	return nil
}

func idleToggle(m *cli.Matches, d idleDaemon) error {
	status, err := d.status()
	switch {
	case err != nil:
		return err
	case status.Active:
		return idleOff(m, d)
	case m.Flag("indefinite"):
		return d.enable(m, inhibitduration.Duration{})
	}
	return d.enable(m, status.Duration)
}

// minuteChange is what `idle duration` and `idle remaining` take: N sets,
// +N adds, -N subtracts.
type minuteChange struct {
	noun     string
	relative bool
	minutes  int64
}

func parseMinuteChange(m *cli.Matches, noun string) (minuteChange, error) {
	raw, _ := cli.Value[string](m, "value")
	value := strings.TrimSpace(raw)
	if strings.HasPrefix(value, "+") || strings.HasPrefix(value, "-") {
		delta, err := strconv.ParseInt(value, 10, 32)
		if err != nil {
			return minuteChange{}, fmt.Errorf("parse %s delta %q: %w", noun, value, err)
		}
		return minuteChange{noun: noun, relative: true, minutes: delta}, nil
	}
	minutes, err := strconv.ParseUint(value, 10, 32)
	if err != nil {
		return minuteChange{}, fmt.Errorf("parse %s minutes %q: %w", noun, value, err)
	}
	return minuteChange{noun: noun, minutes: int64(minutes)}, nil
}

func (c minuteChange) verb() string {
	if c.relative {
		return "adjust"
	}
	return "set"
}

func (c minuteChange) op() string { return c.verb() + " " + c.noun }

// done says what the change did.
func (c minuteChange) done() string {
	switch {
	case !c.relative:
		return fmt.Sprintf("Set %s to %d minutes", c.noun, c.minutes)
	case c.minutes < 0:
		return fmt.Sprintf("Subtracted %d minutes from %s", -c.minutes, c.noun)
	}
	return fmt.Sprintf("Added %d minutes to %s", c.minutes, c.noun)
}

func idleDuration(m *cli.Matches, d idleDaemon) error {
	change, err := parseMinuteChange(m, "duration")
	if err != nil {
		return err
	}
	minutes := change.minutes
	if change.relative {
		status, err := d.status()
		if err != nil {
			return err
		}
		minutes = max(minutes+int64(status.Duration.Minutes()), 0)
	}
	if _, err := d.setDuration(change.op(), minutes); err != nil {
		return err
	}
	fmt.Fprintln(m.Stdout(), change.done())
	return nil
}

func idleRemaining(m *cli.Matches, d idleDaemon) error {
	change, err := parseMinuteChange(m, "remaining")
	if err != nil {
		return err
	}
	status, err := d.status()
	if err != nil {
		return err
	}
	next, err := change.remaining(status, time.Now())
	if err != nil {
		return d.failed(change.op(), err)
	}
	if next.over {
		return idleOff(m, d)
	}
	if err := d.do(change.op(), func(ctx context.Context) error { return d.client.Enable(ctx, next.length) }); err != nil {
		return err
	}
	if next.capped {
		fmt.Fprintf(m.Stdout(), "Set remaining to the duration, %d minutes\n", next.length.Minutes())
		return nil
	}
	fmt.Fprintln(m.Stdout(), change.done())
	return nil
}

// remainingTime is what a change leaves of a timed inhibition: nothing once
// it is over, or length, which capped says the duration bounds.
type remainingTime struct {
	over   bool
	length inhibitduration.Duration
	capped bool
}

// remaining is what c leaves of the inhibition in status at now. The
// duration bounds one that is within it; one started for longer has no
// bound.
func (c minuteChange) remaining(status idleinhibitipc.Status, now time.Time) (remainingTime, error) {
	switch {
	case !status.Active:
		return remainingTime{}, errors.New("idle inhibit is not active")
	case status.Indefinite():
		return remainingTime{}, fmt.Errorf("cannot %s timer in indefinite mode", c.verb())
	}
	left := int64(status.Remaining(now) / time.Second)
	next := c.minutes * 60
	if c.relative {
		next += left
	}
	if next <= 0 {
		return remainingTime{over: true}, nil
	}
	if bound := int64(status.Duration.Seconds()); bound > 0 && left <= bound && next > bound {
		return remainingTime{length: status.Duration, capped: true}, nil
	}
	length, err := inhibitduration.OfSeconds(intconv.Clamp[uint32](next))
	return remainingTime{length: length}, err
}

func idleStatus(m *cli.Matches, d idleDaemon) error {
	status, err := d.status()
	if err != nil {
		return err
	}
	fmt.Fprintln(m.Stdout(), idleStatusLine(status, time.Now()))
	return nil
}

func idleStatusLine(status idleinhibitipc.Status, now time.Time) string {
	duration := "indefinite"
	if !status.Duration.Indefinite() {
		duration = fmt.Sprintf("%d min", status.Duration.Minutes())
	}
	switch {
	case !status.Active:
		return "Inactive (duration: " + duration + ")"
	case status.Indefinite():
		return "Active (indefinite)"
	}
	left := int64(status.Remaining(now) / time.Second)
	return fmt.Sprintf("Active (%d:%02d remaining, %s duration)", left/60, left%60, duration)
}
