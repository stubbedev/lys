// Package called names people by their addresses as the contacts of the user
// call them, for windows that show names of others' choosing.
package called

import (
	"cmp"
	"context"
	"errors"
	"log"
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/shell/offloop"
	"github.com/stubbedev/lys/lib/dbusx"
)

// Book knows whose an address is; a contactsapi.Client does.
type Book interface {
	ByAddress(ctx context.Context, addresses []string) ([]contactsapi.Known, error)
}

// Config is what Names are made of.
type Config struct {
	Book Book
	// Life is for how long the contacts are asked, and Loop where the answers
	// are heard and everything of Names is called.
	Life context.Context
	Loop offloop.Loop
	Log  *log.Logger
	// Learned hears, unless it is nil, that Of names some otherwise.
	Learned func()
}

// Names are the names of addresses, each asked for when it is first needed.
type Names struct {
	cfg Config
	// names are by address in small letters, "" for one that nobody has or that
	// is being asked for.
	names map[string]string
	// wanted are to be asked for, and who hears the answer.
	wanted map[string][]func(name string)
}

// New is Names that know nobody yet.
func New(cfg Config) *Names {
	return &Names{cfg: cfg, names: map[string]string{}, wanted: map[string][]func(string){}}
}

// Of is what the contacts call who has an address, and otherwise while that is
// not known or nobody has it.
func (n *Names) Of(address, otherwise string) string {
	key := strings.ToLower(address)
	name, asked := n.names[key]
	if !asked && key != "" {
		n.names[key] = ""
		n.want(key)
	}
	return cmp.Or(name, otherwise)
}

// Tell gives set the name that Of has, and the one of the contacts once that is
// known to be another.
func (n *Names) Tell(address, otherwise string, set func(name string)) {
	set(n.Of(address, otherwise))
	key := strings.ToLower(address)
	if told, asking := n.wanted[key]; asking {
		n.wanted[key] = append(told, set)
	}
}

// Renew asks for every name again, as the contacts are others.
func (n *Names) Renew() {
	for key := range n.names {
		n.want(key)
	}
}

// want has key asked for with the others that this turn of the loop needs.
func (n *Names) want(key string) {
	if _, asking := n.wanted[key]; asking {
		return
	}
	n.wanted[key] = nil
	if len(n.wanted) == 1 {
		n.cfg.Loop.Invoke(n.ask)
	}
}

func (n *Names) ask() {
	told := n.wanted
	n.wanted = map[string][]func(string){}
	wanted := slices.Sorted(maps.Keys(told))
	offloop.Call(n.cfg.Life, n.cfg.Loop, dbusx.AnswerTimeout, func(ctx context.Context) ([]contactsapi.Known, error) {
		return n.cfg.Book.ByAddress(ctx, wanted)
	}, func(found []contactsapi.Known, err error) {
		if err != nil {
			n.unanswered(wanted, err)
			return
		}
		now := make(map[string]string, len(found))
		for _, k := range found {
			now[k.Address] = k.Summary.Name
		}
		learned := false
		for _, key := range wanted {
			if name := now[key]; name != n.names[key] {
				n.names[key], learned = name, true
			}
			if name := n.names[key]; name != "" {
				for _, set := range told[key] {
					set(name)
				}
			}
		}
		if learned && n.cfg.Learned != nil {
			n.cfg.Learned()
		}
	})
}

// unanswered has those that nobody is known to have asked for again when they
// are next needed.
func (n *Names) unanswered(wanted []string, err error) {
	if !errors.Is(err, dbusx.ErrNotRunning) {
		n.cfg.Log.Printf("name %d addresses from the contacts: %v", len(wanted), err)
	}
	for _, key := range wanted {
		if n.names[key] == "" {
			delete(n.names, key)
		}
	}
}
