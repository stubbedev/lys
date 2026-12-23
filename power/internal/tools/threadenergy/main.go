// Command threadenergy measures what every app uses, with the wakeups of
// each of its threads, over a window and prints it as JSON, for the idle
// gate: it samples beside lys-power, whose own measuring would wake it, and
// lys-power publishes no threads. Run it as root to read every process.
//
//	threadenergy -for 15s
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/stubbedev/lys/power/energy"
	"github.com/stubbedev/lys/power/internal/config"
	"github.com/stubbedev/lys/power/internal/energyd"
)

func main() {
	over := flag.Duration("for", 0, "how long to measure")
	flag.Parse()
	if err := run(*over); err != nil {
		fmt.Fprintln(os.Stderr, "threadenergy:", err)
		os.Exit(1)
	}
}

func run(over time.Duration) error {
	meter := config.LoadPaths(os.Getenv).Meter(nil)
	meter.Battery = nil
	report, err := measure(meter, over, time.Sleep)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(report)
}

func measure(m energyd.Sampler, over time.Duration, sleep func(time.Duration)) (energy.Report, error) {
	if over <= 0 {
		return energy.Report{}, fmt.Errorf("a window of %s: want a positive duration", over)
	}
	first, err := m.Sample(time.Now)
	if err != nil {
		return energy.Report{}, err
	}
	sleep(over)
	second, err := m.Sample(time.Now)
	if err != nil {
		return energy.Report{}, err
	}
	interval, err := energy.Measure(first, second)
	if err != nil {
		return energy.Report{}, err
	}
	return energy.Attribute([]energy.Interval{interval}), nil
}
