package launch

import (
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/fileuri"
)

// Reach is the error of opening targets of which a file is past the limits.
func Reach(limits op.Limits, targets []Target) error {
	for _, target := range targets {
		if path, ok := fileuri.Path(string(target)); ok {
			if err := limits.Require(op.Path, path); err != nil {
				return err
			}
		}
	}
	return nil
}
