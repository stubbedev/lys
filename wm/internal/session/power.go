package session

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/stubbedev/lys/lib/logind"
)

type lidKind uint8

const (
	lidDesktop lidKind = iota
	lidIgnore
	lidLogind
	lidSleep
)

type LidAction struct {
	kind  lidKind
	sleep logind.PowerAction
}

var DefaultLidAction = LidAction{kind: lidDesktop}

func LidActions() []LidAction {
	sleeps := logind.SleepActions()
	out := make([]LidAction, 0, len(sleeps)+3)
	out = append(out, LidAction{kind: lidDesktop}, LidAction{kind: lidIgnore}, LidAction{kind: lidLogind})
	for _, s := range sleeps {
		out = append(out, LidAction{kind: lidSleep, sleep: s})
	}
	return out
}

func (a LidAction) String() string {
	switch a.kind {
	case lidDesktop:
		return "desktop"
	case lidIgnore:
		return "ignore"
	case lidLogind:
		return "logind"
	case lidSleep:
		return a.sleep.String()
	}
	panic(fmt.Sprintf("session: lid action kind %d", a.kind))
}

func (a LidAction) Sleep(desktop logind.PowerAction) (logind.PowerAction, bool) {
	switch a.kind {
	case lidDesktop:
		return desktop, true
	case lidSleep:
		return a.sleep, true
	}
	return 0, false
}

func (a LidAction) LeftToLogind() bool {
	return a.kind == lidLogind
}

func OnBattery(roots Roots) (bool, error) {
	battery, err := onBattery(os.DirFS(roots.Sys))
	if err != nil {
		return false, fmt.Errorf("session: read the power supplies under %s: %w", roots.Sys, err)
	}
	return battery, nil
}

func onBattery(sys fs.FS) (bool, error) {
	dir := path.Join("class", string(PowerSupply))
	entries, err := fs.ReadDir(sys, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	external := false
	for _, e := range entries {
		s, err := readSupply(sys, path.Join(dir, e.Name()))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		if s.online {
			return false, nil
		}
		external = external || s.external
	}
	return external, nil
}

type supply struct {
	external bool
	online   bool
}

func readSupply(sys fs.FS, dir string) (supply, error) {
	kind, err := attribute(sys, dir, "type")
	if err != nil || (kind != "Mains" && kind != "USB") {
		return supply{}, err
	}
	online, err := attribute(sys, dir, "online")
	if err != nil {
		return supply{}, err
	}
	return supply{external: true, online: online == "1"}, nil
}

func attribute(sys fs.FS, dir, name string) (string, error) {
	b, err := fs.ReadFile(sys, path.Join(dir, name))
	return strings.TrimSpace(string(b)), err
}
