package bar

import (
	"fmt"

	"github.com/stubbedev/lys/desktop/config"
)

// changeConfig makes a change through ctx.WriteConfig and hands done its
// outcome on the loop: the error that refused or lost it, or nil once it
// is saved. done hears it even when the write itself remounted the bars
// and so retired the context's generation.
func (c ModuleContext) changeConfig(change config.Change, done func(error)) {
	if c.WriteConfig == nil {
		done(fmt.Errorf("config: set %s: the shell runs without a config service", change.Path))
		return
	}
	savedOnLoop(c.WriteConfig, c.onLoop)([]config.Change{change}, done)
}

// configWrite makes config changes and saves them, off the loop, then
// hands done the error that refused or lost them, or nil once they are
// saved.
type configWrite = func(changes []config.Change, done func(error))

// savedOnLoop is write with each outcome handed to its done through
// invoke, which must run it on the loop whatever generation is mounted.
func savedOnLoop(write configWrite, invoke func(func())) configWrite {
	return func(changes []config.Change, done func(error)) {
		write(changes, func(err error) { invoke(func() { done(err) }) })
	}
}
