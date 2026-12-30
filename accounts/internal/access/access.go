// Package access decides which programs lys-accounts gives passwords and
// tokens to, and takes changes from: those of lys, each for what it does with
// an account.
package access

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/contacts/contactsapi"
	ctl "github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/lib/buspeer"
	"github.com/stubbedev/lys/mail/mailapi"
	mcp "github.com/stubbedev/lys/mcp/identity"
)

// use is what a program does with the accounts: it runs services of theirs,
// or changes the accounts for the user.
type use struct {
	runs    []accountsapi.Service
	manages bool
}

var uses = map[string]use{
	accountsapi.Program:  {manages: true},
	settingspage.Program: {manages: true},
	ctl.Name:             {manages: true},
	mcp.Name:             {manages: true},
	mailapi.Program:      {runs: []accountsapi.Service{accountsapi.ServiceMail}},
	contactsapi.Program:  {runs: []accountsapi.Service{accountsapi.ServiceContacts}},
	calendarapi.Program:  {runs: []accountsapi.Service{accountsapi.ServiceCalendar, accountsapi.ServiceTodos}},
}

// replaced is what the kernel puts behind the path of an executable that was
// deleted or, in an update, replaced while it ran.
const replaced = " (deleted)"

// Peers tells who is behind a connection; a *buspeer.Peers does.
type Peers interface {
	Identify(sender string) buspeer.Peer
	Forget(sender string)
}

// Programs are the executables that may use the accounts.
type Programs struct {
	peers       Peers
	directories []string
	log         func(error)

	mu      sync.Mutex
	known   map[buspeer.Program]use
	refused map[buspeer.Program]struct{}
}

// New allows the programs of lys in directories, by what each leads to there:
// a program may be a link that an update has point elsewhere. log hears of
// each program once that is refused.
func New(peers Peers, directories []string, log func(error)) (*Programs, error) {
	if i := slices.IndexFunc(directories, func(d string) bool { return !filepath.IsAbs(d) }); i >= 0 {
		return nil, fmt.Errorf("the programs in %q: want a full path", directories[i])
	}
	p := &Programs{peers: peers, directories: directories, log: log, known: map[buspeer.Program]use{}, refused: map[buspeer.Program]struct{}{}}
	return p, p.resolveLocked()
}

// resolveLocked adds what the programs lead to now to what they led to
// before, since one from before an update may still run.
func (p *Programs) resolveLocked() error {
	for _, dir := range p.directories {
		for name, u := range uses {
			at, err := filepath.EvalSymlinks(filepath.Join(dir, name))
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return fmt.Errorf("find %s: %w", name, err)
			}
			if filepath.Base(at) != name {
				continue
			}
			p.known[buspeer.Program(at)] = u
			p.known[buspeer.Program(wrapped(at))] = u
		}
	}
	return nil
}

// wrapped is where makeWrapper of nixpkgs moves the program at path, to run
// it from a script in its place.
func wrapped(path string) string {
	dir, name := filepath.Split(path)
	return dir + "." + name + "-wrapped"
}

func (p *Programs) useOf(program buspeer.Program) (use, error) {
	program = buspeer.Program(strings.TrimSuffix(string(program), replaced))
	p.mu.Lock()
	defer p.mu.Unlock()
	if u, ok := p.known[program]; ok {
		return u, nil
	}
	err := p.resolveLocked()
	return p.known[program], err
}

// Runs refuses sender unless it is a program that runs service.
func (p *Programs) Runs(sender string, service accountsapi.Service) error {
	return p.allow(sender, "act for the "+string(service)+" of an account", func(u use) bool { return slices.Contains(u.runs, service) })
}

// Manages refuses sender unless it is a program that changes the accounts for
// the user.
func (p *Programs) Manages(sender string) error {
	return p.allow(sender, "change the accounts", func(u use) bool { return u.manages })
}

func (p *Programs) allow(sender, what string, may func(use) bool) error {
	peer := p.peers.Identify(sender)
	if peer.Left {
		return accountsapi.ErrRefused.Errorf("a program that left the bus may not %s", what)
	}
	program := peer.Program
	if program == "" {
		p.peers.Forget(sender)
		return p.refuse(program, accountsapi.ErrRefused.Errorf("a program that cannot be identified may not %s", what))
	}
	u, err := p.useOf(program)
	if err != nil {
		return p.refuse(program, accountsapi.ErrRefused.Errorf("%s may not %s: %v", program, what, err))
	}
	if !may(u) {
		return p.refuse(program, accountsapi.ErrRefused.Errorf("%s may not %s%s", program, what, hint(program)))
	}
	return nil
}

// hint says what to do about a program that is refused for where it is.
func hint(program buspeer.Program) string {
	base := filepath.Base(strings.TrimSuffix(string(program), replaced))
	for name := range uses {
		if base == name || base == filepath.Base(wrapped(name)) {
			return "; if lys was just updated, start the program again or log in again"
		}
	}
	return ""
}

func (p *Programs) refuse(program buspeer.Program, refusal error) error {
	p.mu.Lock()
	_, already := p.refused[program]
	p.refused[program] = struct{}{}
	p.mu.Unlock()
	if !already {
		p.log(refusal)
	}
	return refusal
}

// Left forgets sender, which left the bus.
func (p *Programs) Left(sender string) { p.peers.Forget(sender) }
