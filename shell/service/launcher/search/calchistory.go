package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/xdg"
)

// Calculation is one answer of the calculator that was copied or
// inserted: what was typed, the answer as shown, and the value a new
// calculation continues with.
type Calculation struct {
	Expression string    `json:"expression"`
	Shown      string    `json:"shown"`
	Value      string    `json:"value"`
	At         time.Time `json:"at"`
}

// CalculatorHistory keeps the calculations used, newest first.
type CalculatorHistory interface {
	Record(c Calculation) error
	List() ([]Calculation, error)
}

// The calculator history's file under the state directory, its format
// version, and how many calculations it keeps.
const (
	calcHistoryFileName = "launcher-calculator-history.json"
	calcHistoryVersion  = 1
	calcHistoryMax      = 100
)

// CalcHistoryPath is where the calculations are kept, under env's state
// directory.
func CalcHistoryPath(env xdg.Env) (string, bool) {
	dir, ok := env.StateDir(identity.Name)
	if !ok {
		return "", false
	}
	return filepath.Join(dir, calcHistoryFileName), true
}

// CalcHistory is the calculator history in a file replaced atomically,
// read on first use and kept in memory for the shell's lifetime. A
// calculation used again moves to the top rather than repeating.
type CalcHistory struct {
	path string
	now  func() time.Time

	mu     sync.Mutex
	loaded bool
	list   []Calculation
}

type calcHistoryFile struct {
	Version      int           `json:"version"`
	Calculations []Calculation `json:"calculations"`
}

// NewCalcHistory keeps the calculations at path, stamped by now; nothing
// is read until the history is first used.
func NewCalcHistory(path string, now func() time.Time) *CalcHistory {
	return &CalcHistory{path: path, now: now}
}

// load reads the file once; a missing one is an empty history, an
// unreadable one an error that leaves it unread.
func (h *CalcHistory) load() error {
	if h.loaded {
		return nil
	}
	data, err := os.ReadFile(h.path)
	if errors.Is(err, fs.ErrNotExist) {
		h.loaded = true
		return nil
	}
	if err != nil {
		return fmt.Errorf("calculator history: read %s: %w", h.path, err)
	}
	var file calcHistoryFile
	if err := json.Unmarshal(data, &file); err != nil {
		return fmt.Errorf("calculator history: parse %s: %w", h.path, err)
	}
	if file.Version != calcHistoryVersion {
		return fmt.Errorf("calculator history: %s has version %d, want %d", h.path, file.Version, calcHistoryVersion)
	}
	h.list, h.loaded = file.Calculations, true
	return nil
}

// Record implements CalculatorHistory: c, stamped now, at the top.
func (h *CalcHistory) Record(c Calculation) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.load(); err != nil {
		return err
	}
	c.At = h.now().UTC()
	list := slices.DeleteFunc(h.list, func(o Calculation) bool { return o.Expression == c.Expression && o.Shown == c.Shown })
	list = slices.Insert(list, 0, c)
	if len(list) > calcHistoryMax {
		list = list[:calcHistoryMax]
	}
	h.list = list
	return h.save()
}

// List implements CalculatorHistory.
func (h *CalcHistory) List() ([]Calculation, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.load(); err != nil {
		return nil, err
	}
	return slices.Clone(h.list), nil
}

func (h *CalcHistory) save() error {
	data, err := json.Marshal(calcHistoryFile{Version: calcHistoryVersion, Calculations: h.list})
	if err != nil {
		return fmt.Errorf("calculator history: encode: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(h.path), 0o700); err != nil {
		return fmt.Errorf("calculator history: create the state directory: %w", err)
	}
	if err := atomicfile.WriteFile(h.path, data, 0o600); err != nil {
		return fmt.Errorf("calculator history: write %s: %w", h.path, err)
	}
	return nil
}

// Calculations lists the calculator history, searchable by expression
// and answer: Copy, and Use in New Calculation, which goes back to the
// search with the answer typed.
type Calculations struct{ history CalculatorHistory }

// CalculationsLevel is the Calculator History level over history.
func CalculationsLevel(history CalculatorHistory) *Level {
	return &Level{
		Title: shelllocale.T("launcher-picker-calculator-history"), Placeholder: shelllocale.T("launcher-placeholder-filter"),
		Providers: []Provider{&Calculations{history: history}},
	}
}

// Spec implements Provider.
func (*Calculations) Spec() Spec { return Spec{Section: SectionNone} }

// Load implements Loader: the history, or nothing when it cannot be
// read, which is logged.
func (c *Calculations) Load(ctx context.Context, publish func([]Entry)) {
	list, err := c.history.List()
	if err != nil {
		logRead(ctx, "the calculator history", err)
		return
	}
	out := make([]Entry, len(list))
	for i, calc := range list {
		out[i] = Entry{
			ID: "calculation:" + strconv.Itoa(i), Title: calc.Shown, Subtitle: calc.Expression, Icon: iconCalc,
			LargeType: calc.Shown, Rank: len(list) - i, Data: calc,
		}
	}
	publish(out)
}

// Actions implements Provider.
func (c *Calculations) Actions(e Entry) []Action {
	calc, ok := e.Data.(Calculation)
	if !ok {
		return nil
	}
	return []Action{
		recordedCopy(c.history, shelllocale.T("launcher-action-copy"), calc.Shown, calc),
		{Title: shelllocale.T("launcher-action-use-in-calculation"), Icon: symbolic.CornerDownLeft, Run: func(context.Context) Outcome {
			return RootQuery{Text: calc.Value}
		}},
	}
}

// recordedCopy copies text, and keeps calc in history first (nil keeps
// nothing); a history that cannot be written still copies, and logs.
func recordedCopy(history CalculatorHistory, title, text string, calc Calculation) Action {
	return recordedAction(history, title, symbolic.Copy, calc, Copy{Text: text})
}

// recordedAction keeps calc in history, then ends with then.
func recordedAction(history CalculatorHistory, title, icon string, calc Calculation, then Ending) Action {
	return Action{Title: title, Icon: icon, Run: func(context.Context) Outcome {
		if history != nil {
			if err := history.Record(calc); err != nil {
				log.Printf("launcher: keep %q in the calculator history: %v", calc.Expression, err)
			}
		}
		return then
	}}
}
