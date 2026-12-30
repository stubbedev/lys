package catalogue

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
)

func TestTheSnapshotIsReadWhole(t *testing.T) {
	offers, models := 0, 0
	for line := range strings.Lines(snapshot) {
		line = strings.TrimSuffix(line, "\n")
		if addresses, ok := strings.CutPrefix(line, AddressMark); ok {
			offers++
			for _, a := range strings.FieldsSeq(addresses) {
				if Address(a) != a {
					t.Errorf("%q is looked up as %q", a, Address(a))
				}
			}
			continue
		}
		models++
		m, err := parse(line)
		if err != nil {
			t.Error(err)
			continue
		}
		if m.Line() != line {
			t.Errorf("%q is written as %q", line, m.Line())
		}
	}
	if offers < 100 || models < 1000 {
		t.Errorf("it has %d models of %d offers", models, offers)
	}
}

// with has test see another snapshot.
func with(t *testing.T, lines ...string) {
	t.Helper()
	was := all
	all = func() offers { return index(strings.Join(lines, "\n") + "\n") }
	t.Cleanup(func() { all = was })
}

func TestAModelIsFoundByTheAddressOfWhoOffersIt(t *testing.T) {
	with(t,
		">https://api.one.example https://one.example/openai",
		"big\t200000\t64000\tvtr\tlow,high\t3/15/0.3/3.75;200000:6/22.5/0.6/7.5",
		"small\t8192\t0\tt\t\t",
		">https://plan.example",
		"big\t200000\t64000\tt\t\t0/0/0/0",
	)
	rates := func(in, out, read, write float64) agentsapi.Rates {
		return agentsapi.Rates{Input: agentsapi.Dollars(in), Output: agentsapi.Dollars(out), CacheRead: agentsapi.Dollars(read), CacheWrite: agentsapi.Dollars(write)}
	}
	big := Model{
		ID: "big", Window: 200000, MaxOutput: 64000, Sees: true, Calls: true, Thinks: true, Efforts: []agentsapi.Effort{agentsapi.EffortLow, agentsapi.EffortHigh},
		Price: &agentsapi.Price{Rates: rates(3, 15, 0.3, 3.75), Above: []agentsapi.RatesAbove{{Tokens: 200000, Rates: rates(6, 22.5, 0.6, 7.5)}}},
	}
	for _, tc := range []struct {
		address, id string
		want        Model
		known       bool
	}{
		{"https://api.one.example/v1", "big", big, true},
		{" HTTPS://One.example/openai/v1/ ", "big", big, true},
		{"https://api.one.example", "small", Model{ID: "small", Window: 8192, Calls: true, Efforts: []agentsapi.Effort{}}, true},
		{"https://plan.example/v1", "big", Model{ID: "big", Window: 200000, MaxOutput: 64000, Calls: true, Efforts: []agentsapi.Effort{}, Price: &agentsapi.Price{}}, true},
		{"https://api.one.example/v1", "bi", Model{}, false},
		{"https://api.two.example", "big", Model{}, false},
		{"https://api.one.example/v1/more", "big", Model{}, false},
		{"", "big", Model{}, false},
	} {
		if got, known := Find(tc.address, tc.id); !reflect.DeepEqual(got, tc.want) || known != tc.known {
			t.Errorf("%s at %q is %+v, %v", tc.id, tc.address, got, known)
		}
	}
	ids := func(all []Model) (out []string) {
		for _, m := range all {
			out = append(out, m.ID)
		}
		return out
	}
	if got := ids(At("https://one.example/openai/v1")); !slices.Equal(got, []string{"big", "small"}) {
		t.Errorf("offered are %q", got)
	}
	if got := At("https://nowhere.example"); got != nil {
		t.Errorf("nobody offers %+v", got)
	}
}

func TestAPriceThatTwoOffersTellOtherwiseIsUnknown(t *testing.T) {
	with(t,
		">https://one.example", "big\t10\t5\t\t\t1/2/1/1", "same\t10\t5\t\t\t1/2/1/1",
		">https://one.example", "big\t10\t5\t\t\t0/0/0/0", "same\t10\t5\t\t\t1/2/1/1", "third\t1\t1\t\t\t1/1/1/1",
	)
	for id, priced := range map[string]bool{"big": false, "same": true, "third": true} {
		m, known := Find("https://one.example", id)
		listed := slices.IndexFunc(At("https://one.example"), func(x Model) bool { return reflect.DeepEqual(x, m) })
		if !known || (m.Price != nil) != priced || listed < 0 {
			t.Errorf("%s: %+v, %v, listed at %d", id, m, known, listed)
		}
	}
}

func FuzzALineIsReadOrRefused(f *testing.F) {
	f.Add("a\t1\t2\tvtr\tlow\t1/2/3/4;5:1/2/3/4")
	f.Fuzz(func(t *testing.T, line string) {
		if len(line) > 1<<10 {
			return
		}
		if m, err := parse(line); err == nil && !strings.Contains(m.ID, "\n") {
			if again, err := parse(m.Line()); err != nil || again.ID != m.ID || again.Window != m.Window {
				t.Errorf("%q becomes %+v, %v", line, again, err)
			}
		}
	})
}
