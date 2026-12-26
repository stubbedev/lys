package portal

import (
	"fmt"
	"math"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portaldialogs"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/internal/vardict"
)

// Vardict is a portal a{sv}: every interactive method's options and
// results.
type Vardict = map[string]dbus.Variant

// readOptions is the a{sv} that who sent in a request what serves, whose
// mistyped entries are logged and read as absent.
func readOptions(what, who string, sent Vardict) *vardict.Dict {
	return vardict.New(sent, func(err error) { warnf("%s: %s: %v", what, who, err) })
}

// optU32 reads a u32 option, also accepting a u64 that fits.
func optU32(options *vardict.Dict, key string) (uint32, bool) {
	if held, ok := vardict.Lookup[dbus.Variant](options, key); ok {
		if wide, ok := held.Value().(uint64); ok && wide <= math.MaxUint32 {
			return uint32(wide), true
		}
	}
	return vardict.Lookup[uint32](options, key)
}

// serialized is what g_icon_serialize() makes, (sv): a kind and its value.
type serialized struct {
	Kind  string
	Value dbus.Variant
}

// optChoices reads a choices option, a(ssa(ss)s); a malformed one, or
// a list choice without options' ids and labels, is an error.
func optChoices(sent Vardict) ([]portaldialogs.Choice, error) {
	choices, _, err := dbusx.Entry[[]portaldialogs.Choice](sent, "choices")
	if err != nil {
		return nil, fmt.Errorf("malformed %w", err)
	}
	for _, c := range choices {
		if c.ID == "" || c.Label == "" {
			return nil, fmt.Errorf("a choice without an id or label: %+v", c)
		}
		for _, o := range c.Options {
			if o.ID == "" || o.Label == "" {
				return nil, fmt.Errorf("choice %s has an option without an id or label", c.ID)
			}
		}
	}
	return choices, nil
}
