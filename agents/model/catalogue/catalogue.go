// Package catalogue is what models cost, hold and can do, by the address of
// who offers them. It is a snapshot of models.dev, which the recipe
// `just agents::catalogue` renews: nothing is fetched while lys runs.
package catalogue

import (
	"cmp"
	_ "embed"
	"fmt"
	"iter"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/desktop/config"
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
	// Ended is that who offers it is about to stop, or has.
	Ended bool
	// Route is how it is asked where that is not as the others of its offer.
	Route Route
}

// Wire is a format that a model is asked in.
type Wire string

// The formats that a route may name.
const (
	WireChat      Wire = "chat"
	WireResponses Wire = "responses"
	WireMessages  Wire = "messages"
	WireGenerate  Wire = "generate"
)

// Route is how a model is asked: in Wire, and at Base, "" for where the others
// are. A Route without a Wire says nothing.
type Route struct {
	Wire Wire
	Base string
}

// Offer is a provider as models.dev has it, for the user to set up.
type Offer struct {
	ID, Name string
	// Type is what the provider is set up as.
	Type config.LauncherProviderType
	// Base is its address, "" for a provider that has one in each region or
	// account. A part for the user to fill in is written as ${NAME}.
	Base string
	// Models are those it has, the newest first.
	Models []Model
}

const (
	// AddressMark begins the line with the addresses of an offer, which the lines
	// of its models follow.
	AddressMark = ">"
	// The signs of what a model can do, and of one that ended.
	seesSign, callsSign, thinksSign, endedSign = "v", "t", "r", "x"
	// headerFields and modelFields are how many a line has, between tabs. The
	// header of an offer that nobody can set up has its addresses alone.
	headerFields, modelFields = 5, 7
)

// AddressOf is the address that the models of a provider are looked up by, the
// name of its type where each account has another.
func AddressOf(p config.LauncherAIProvider) string {
	switch kind := p.Protocol(); kind {
	case config.ProviderAzure, config.ProviderVertex:
		return string(kind)
	}
	return p.BaseURLOrDefault()
}

// RouteOf is how the model with id is asked at the provider p, where that is
// not as others are. It is known only of a provider that is set up with the type
// of its offer: another speaks the format its user chose.
func RouteOf(p config.LauncherAIProvider, id string) Route {
	for _, o := range all()[Address(AddressOf(p))] {
		if o.kind != p.Protocol() {
			continue
		}
		for line := range o.each {
			if name, _, _ := strings.Cut(line, "\t"); name == id {
				return read(line).Route
			}
		}
	}
	return Route{}
}

// Offers are the providers that can be set up, by their names.
func Offers() []Offer {
	var out []Offer
	for block := range blocks(source()) {
		header, lines, _ := strings.Cut(block, "\n")
		o, err := parseHeader(header)
		if err != nil {
			panic(err)
		}
		if o.ID == "" {
			continue
		}
		for line := range offer(lines).each {
			o.Models = append(o.Models, read(line))
		}
		out = append(out, o)
	}
	slices.SortFunc(out, func(a, b Offer) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ID, b.ID))
	})
	return out
}

// Header is the first line of o, whose models are looked up by addresses.
func (o Offer) Header(addresses []string) string {
	at := AddressMark + strings.Join(addresses, " ")
	if o.ID == "" {
		return at
	}
	return strings.Join([]string{at, o.ID, o.Name, string(o.Type), o.Base}, "\t")
}

func parseHeader(line string) (Offer, error) {
	fields := strings.Split(line, "\t")
	if len(fields) == 1 {
		return Offer{}, nil
	}
	if len(fields) != headerFields {
		return Offer{}, fmt.Errorf("the catalogue header %q has %d fields", line, len(fields))
	}
	return Offer{ID: fields[1], Name: fields[2], Type: config.LauncherProviderType(fields[3]), Base: fields[4]}, nil
}

// V1 ends the address of the first version of an interface.
const V1 = "/v1"

// Address is an address as the snapshot has it: whoever speaks to a provider
// adds the version of its interface, or not.
func Address(address string) string {
	return strings.TrimSuffix(strings.TrimRight(strings.ToLower(strings.TrimSpace(address)), "/"), V1)
}

// At are the models that are offered at an address, the newest of each offer
// first, none for one that is not known.
func At(address string) []Model {
	var out []Model
	at := map[string]int{}
	for line := range offeredAt(address) {
		m := read(line)
		i, known := at[m.ID]
		if !known {
			at[m.ID], out = len(out), append(out, m)
			continue
		}
		out[i] = both(out[i], m)
	}
	return out
}

// Usual are the models of the provider p that a chat with tools would use, the
// first of them when nothing else is said. Nobody knows those of a server that
// the user runs.
func Usual(p config.LauncherAIProvider) []Model {
	if p.OwnServer() {
		return nil
	}
	return slices.DeleteFunc(At(AddressOf(p)), func(m Model) bool { return !m.Useful() })
}

// Useful is whether m calls tools and is there to stay.
func (m Model) Useful() bool { return m.Calls && !m.Ended }

// Find is the model with id at an address, false for one that is not known.
func Find(address, id string) (Model, bool) {
	var found Model
	known := false
	for line := range offeredAt(address) {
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

// offered is what one offer has at an address: the lines of its models, and the
// type it is set up with.
type offered struct {
	offer
	kind config.LauncherProviderType
}

// offer is the lines of the models of an offer.
type offer string

func (o offer) each(yield func(string) bool) {
	for line := range strings.Lines(string(o)) {
		if !yield(strings.TrimSuffix(line, "\n")) {
			return
		}
	}
}

func blocks(snapshot string) iter.Seq[string] {
	return strings.SplitSeq(strings.TrimPrefix(snapshot, AddressMark), "\n"+AddressMark)
}

func index(snapshot string) map[string][]offered {
	out := map[string][]offered{}
	for block := range blocks(snapshot) {
		header, lines, _ := strings.Cut(block, "\n")
		o, err := parseHeader(header)
		if err != nil {
			panic(err)
		}
		addresses, _, _ := strings.Cut(header, "\t")
		for address := range strings.FieldsSeq(addresses) {
			out[address] = append(out[address], offered{offer: offer(lines), kind: o.Type})
		}
	}
	return out
}

var (
	source = func() string { return snapshot }
	all    = sync.OnceValue(func() map[string][]offered { return index(source()) })
)

// offeredAt are the lines of the models at an address.
func offeredAt(address string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for _, o := range all()[Address(address)] {
			for line := range o.each {
				if !yield(line) {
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
	}{{m.Sees, seesSign}, {m.Calls, callsSign}, {m.Thinks, thinksSign}, {m.Ended, endedSign}} {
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
	return strings.Join([]string{m.ID, strconv.Itoa(m.Window), strconv.Itoa(m.MaxOutput), can.String(), strings.Join(efforts, ","), price.String(), m.Route.String()}, "\t")
}

// String is the route as a line has it, "" for one that says nothing.
func (r Route) String() string { return strings.TrimSpace(string(r.Wire) + " " + r.Base) }

func parseRoute(text string) (Route, error) {
	wire, base, _ := strings.Cut(text, " ")
	switch r := (Route{Wire: Wire(wire), Base: base}); r.Wire {
	case WireChat, WireResponses, WireMessages, WireGenerate:
		return r, nil
	case "":
		if base == "" {
			return r, nil
		}
	}
	return Route{}, fmt.Errorf("unknown route %q", text)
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
	if len(fields) != modelFields {
		return Model{}, fmt.Errorf("the catalogue line %q has %d fields", line, len(fields))
	}
	m := Model{ID: fields[0], Sees: strings.Contains(fields[3], seesSign), Calls: strings.Contains(fields[3], callsSign), Thinks: strings.Contains(fields[3], thinksSign), Ended: strings.Contains(fields[3], endedSign)}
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
	if m.Route, err = parseRoute(fields[6]); err != nil {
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
