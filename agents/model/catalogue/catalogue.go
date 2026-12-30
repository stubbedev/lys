// Package catalogue is what models cost, hold and can do, by the address of
// who offers them. It is a snapshot of models.dev, which the recipe
// `just agents::catalogue` renews: nothing is fetched while lys runs.
package catalogue

import (
	_ "embed"
	"fmt"
	"iter"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/stubbedev/lys/agents/agentsapi"
)

//go:embed models.tsv
var snapshot string

// Model is what is known of a model.
type Model struct {
	ID string
	// Window is how many tokens a request and its answer may hold together, and
	// MaxOutput the longest answer; 0 is unknown.
	Window, MaxOutput int
	// Sees is that it reads pictures, Calls that it calls tools, and Thinks
	// that it can think before it answers.
	Sees, Calls, Thinks bool
	// Efforts are the efforts it takes, nil when unknown.
	Efforts []agentsapi.Effort
	// Price is what it costs, all zero for one that is not charged for by the
	// token, and nil when unknown.
	Price *agentsapi.Price
}

const (
	// AddressMark begins the line with the addresses of an offer, which the lines
	// of its models follow.
	AddressMark = ">"
	// The signs of what a model can do.
	seesSign, callsSign, thinksSign = "v", "t", "r"
)

// Address is an address as the snapshot has it: whoever speaks to a provider
// adds the version of its interface, or not.
func Address(address string) string {
	return strings.TrimSuffix(strings.TrimRight(strings.ToLower(strings.TrimSpace(address)), "/"), "/v1")
}

// At are the models that are offered at an address, by their ids, none for one
// that is not known.
func At(address string) []Model {
	var out []Model
	for line := range offered(address) {
		m := read(line)
		i, known := slices.BinarySearchFunc(out, m, func(a, b Model) int { return strings.Compare(a.ID, b.ID) })
		if !known {
			out = slices.Insert(out, i, m)
			continue
		}
		out[i] = both(out[i], m)
	}
	return out
}

// Find is the model with id at an address, false for one that is not known.
func Find(address, id string) (Model, bool) {
	var found Model
	known := false
	for line := range offered(address) {
		if name, _, _ := strings.Cut(line, "\t"); name != id {
			continue
		}
		m := read(line)
		if known {
			m = both(found, m)
		}
		found, known = m, true
	}
	return found, known
}

// both is a model that two offers at one address have, as a plan at a flat rate
// and one by the token. Which of them is meant is unknown, and so is the price.
func both(a, b Model) Model {
	if a.Price == nil || b.Price == nil || !a.Price.Same(*b.Price) {
		a.Price = nil
	}
	return a
}

// offers are the lines of the models of each offer, by its addresses.
type offers map[string][]string

func index(snapshot string) offers {
	out := offers{}
	for block := range strings.SplitSeq(snapshot, "\n"+AddressMark) {
		addresses, lines, _ := strings.Cut(strings.TrimPrefix(block, AddressMark), "\n")
		for address := range strings.FieldsSeq(addresses) {
			out[address] = append(out[address], lines)
		}
	}
	return out
}

var all = sync.OnceValue(func() offers { return index(snapshot) })

// offered are the lines of the models at an address.
func offered(address string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for _, lines := range all()[Address(address)] {
			for line := range strings.Lines(lines) {
				if !yield(strings.TrimSuffix(line, "\n")) {
					return
				}
			}
		}
	}
}

// Line is m as the snapshot has it.
func (m Model) Line() string {
	var can strings.Builder
	for _, one := range []struct {
		does bool
		sign string
	}{{m.Sees, seesSign}, {m.Calls, callsSign}, {m.Thinks, thinksSign}} {
		if one.does {
			can.WriteString(one.sign)
		}
	}
	efforts := make([]string, len(m.Efforts))
	for i, e := range m.Efforts {
		efforts[i] = string(e)
	}
	var price strings.Builder
	if m.Price != nil {
		price.WriteString(written(m.Price.Rates))
		for _, a := range m.Price.Above {
			fmt.Fprintf(&price, ";%d:%s", a.Tokens, written(a.Rates))
		}
	}
	return strings.Join([]string{m.ID, strconv.Itoa(m.Window), strconv.Itoa(m.MaxOutput), can.String(), strings.Join(efforts, ","), price.String()}, "\t")
}

func written(r agentsapi.Rates) string {
	all := make([]string, 0, 4)
	for _, m := range []agentsapi.Money{r.Input, r.Output, r.CacheRead, r.CacheWrite} {
		all = append(all, strconv.FormatFloat(m.Dollars(), 'f', -1, 64))
	}
	return strings.Join(all, "/")
}

// read is the model of a line. One that cannot be read is a fault of the
// snapshot, which its test reads whole.
func read(line string) Model {
	m, err := parse(line)
	if err != nil {
		panic(err)
	}
	return m
}

func parse(line string) (Model, error) {
	fields := strings.Split(line, "\t")
	if len(fields) != 6 {
		return Model{}, fmt.Errorf("the catalogue line %q has %d fields", line, len(fields))
	}
	m := Model{ID: fields[0], Sees: strings.Contains(fields[3], seesSign), Calls: strings.Contains(fields[3], callsSign), Thinks: strings.Contains(fields[3], thinksSign)}
	var err error
	if m.Window, err = strconv.Atoi(fields[1]); err != nil {
		return Model{}, fmt.Errorf("the catalogue line %q: %w", line, err)
	}
	if m.MaxOutput, err = strconv.Atoi(fields[2]); err != nil {
		return Model{}, fmt.Errorf("the catalogue line %q: %w", line, err)
	}
	if !m.Thinks {
		m.Efforts = []agentsapi.Effort{}
	}
	for e := range strings.SplitSeq(fields[4], ",") {
		if e != "" {
			m.Efforts = append(m.Efforts, agentsapi.Effort(e))
		}
	}
	if m.Price, err = parsePrice(fields[5]); err != nil {
		return Model{}, fmt.Errorf("the catalogue line %q: %w", line, err)
	}
	return m, nil
}

// parsePrice reads the rates of a price, nil for "": those of any request, and
// after each ";" those of one that holds more tokens than the number before
// the ":".
func parsePrice(text string) (*agentsapi.Price, error) {
	if text == "" {
		return nil, nil
	}
	all := strings.Split(text, ";")
	rates, err := parseRates(all[0])
	if err != nil {
		return nil, err
	}
	price := &agentsapi.Price{Rates: rates}
	for _, one := range all[1:] {
		most, text, _ := strings.Cut(one, ":")
		over, err := strconv.ParseInt(most, 10, 64)
		if err != nil {
			return nil, err
		}
		if rates, err = parseRates(text); err != nil {
			return nil, err
		}
		price.Above = append(price.Above, agentsapi.RatesAbove{Tokens: over, Rates: rates})
	}
	return price, nil
}

func parseRates(text string) (agentsapi.Rates, error) {
	var each [4]agentsapi.Money
	all := strings.Split(text, "/")
	if len(all) != len(each) {
		return agentsapi.Rates{}, fmt.Errorf("the rates %q are not %d", text, len(each))
	}
	for i, one := range all {
		dollars, err := strconv.ParseFloat(one, 64)
		if err != nil {
			return agentsapi.Rates{}, err
		}
		each[i] = agentsapi.Dollars(dollars)
	}
	return agentsapi.Rates{Input: each[0], Output: each[1], CacheRead: each[2], CacheWrite: each[3]}, nil
}
