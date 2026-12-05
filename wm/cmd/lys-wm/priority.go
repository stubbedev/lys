package main

import (
	"fmt"
	"os"

	"github.com/stubbedev/lys/lib/threadprio"
)

const (
	compositorThread threadprio.Thread = "the compositor thread"
	inputThread      threadprio.Thread = "the input thread"
)

func sayLine(line string) { fmt.Fprintf(os.Stderr, "lys-wm: %s\n", line) }

func raise(name threadprio.Thread, systemBus string, hand threadprio.Hand) threadprio.Raised {
	r, err := name.Realtime(systemBus, hand, sayLine)
	if r.Level != threadprio.Normal {
		sayLine(fmt.Sprintf("%s runs at %s", name, r.Level))
	}
	if err != nil {
		sayLine(err.Error())
	}
	return r
}
