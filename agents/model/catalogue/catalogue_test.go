package catalogue

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/desktop/config"
)

func TestTheSnapshotIsReadWhole(t *testing.T) {
	offers, models := 0, 0
	for line := range strings.Lines(snapshot) {
		line = strings.TrimSuffix(line, "\n")
		if header, ok := strings.CutPrefix(line, AddressMark); ok {
			offers++
			addresses, _, _ := strings.Cut(header, "\t")
			if o, err := parseHeader(header); err != nil || o.Header(strings.Fields(addresses)) != line {
				t.Errorf("%q is read as %+v, %v", line, o, err)
			}
			for a := range strings.FieldsSeq(addresses) {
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
	wasSource, wasAll := source, all
	source = func() string { return strings.Join(lines, "\n") + "\n" }
	all = func() map[string][]offered { return index(source()) }
	t.Cleanup(func() { source, all = wasSource, wasAll })
}

func TestAModelIsFoundByTheAddressOfWhoOffersIt(t *testing.T) {
	with(t,
		">https://api.one.example https://one.example/openai",
		"big\t200000\t64000\tvtr\tlow,high\t3/15/0.3/3.75;200000:6/22.5/0.6/7.5\t",
		"small\t8192\t0\tt\t\t\t",
		">https://plan.example",
		"big\t200000\t64000\tt\t\t0/0/0/0\t",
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
		">https://one.example", "big\t10\t5\t\t\t1/2/1/1\t", "same\t10\t5\t\t\t1/2/1/1\t",
		">https://one.example", "big\t10\t5\t\t\t0/0/0/0\t", "same\t10\t5\t\t\t1/2/1/1\t", "third\t1\t1\t\t\t1/1/1/1\t",
	)
	for id, priced := range map[string]bool{"big": false, "same": true, "third": true} {
		m, known := Find("https://one.example", id)
		listed := slices.IndexFunc(At("https://one.example"), func(x Model) bool { return reflect.DeepEqual(x, m) })
		if !known || (m.Price != nil) != priced || listed < 0 {
			t.Errorf("%s: %+v, %v, listed at %d", id, m, known, listed)
		}
	}
}

func TestAModelIsRoutedOnlyForAProviderSetUpAsItsOffer(t *testing.T) {
	with(t,
		">https://one.example\tone\tOne\topenai-compat\thttps://one.example/v1",
		"a\t1\t1\tt\t\t\tresponses",
		"b\t1\t1\tt\t\t\tmessages https://one.example/anthropic",
		"c\t1\t1\tt\t\t\t",
		">azure\tazure\tAzure\tazure\t",
		"d\t1\t1\tt\t\t\tchat",
	)
	one := config.LauncherAIProvider{Type: config.ProviderOpenAICompat, BaseURL: "https://one.example/v1/"}
	for _, tc := range []struct {
		cfg  config.LauncherAIProvider
		id   string
		want Route
	}{
		{one, "a", Route{Wire: WireResponses}},
		{one, "b", Route{Wire: WireMessages, Base: "https://one.example/anthropic"}},
		{one, "c", Route{}},
		{one, "nowhere", Route{}},
		{config.LauncherAIProvider{Type: config.ProviderAnthropic, BaseURL: one.BaseURL}, "a", Route{}},
		{config.LauncherAIProvider{Type: config.ProviderOpenAICompat, BaseURL: "https://two.example/v1"}, "a", Route{}},
		{config.LauncherAIProvider{Type: config.ProviderAzure, BaseURL: "https://mine.openai.azure.com"}, "d", Route{Wire: WireChat}},
	} {
		if got := RouteOf(tc.cfg, tc.id); got != tc.want {
			t.Errorf("%s of %+v goes %+v, want %+v", tc.id, tc.cfg, got, tc.want)
		}
	}
}

func TestTheOffersAreThoseThatCanBeSetUp(t *testing.T) {
	with(t,
		">https://two.example\ttwo\tTwo\tanthropic\thttps://two.example",
		"a\t1\t1\ttx\t\t\t",
		">https://bare.example",
		"b\t1\t1\tt\t\t\t",
		">\tone\tone\topenai-compat\thttps://${ACCOUNT}.example/v1",
		"c\t1\t1\tt\t\t\t",
	)
	got := Offers()
	if len(got) != 2 || got[0].ID != "one" || got[1].ID != "two" {
		t.Fatalf("they are %+v", got)
	}
	if o := got[0]; o.Base != "https://${ACCOUNT}.example/v1" || len(o.Models) != 1 || o.Models[0].ID != "c" || o.Models[0].Ended {
		t.Errorf("the first is %+v", o)
	}
	if o := got[1]; o.Type != config.ProviderAnthropic || !o.Models[0].Ended {
		t.Errorf("the second is %+v", o)
	}
}

func TestEveryOfferOfTheSnapshotCanBeSetUp(t *testing.T) {
	known := map[string]Offer{}
	for _, o := range Offers() {
		known[o.ID] = o
		if !slices.Contains(config.LauncherProviderTypes(), o.Type) || o.Name == "" || len(o.Models) == 0 {
			t.Errorf("%s is %q of type %q with %d models", o.ID, o.Name, o.Type, len(o.Models))
		}
	}
	for id, want := range map[string]config.LauncherProviderType{
		"anthropic": config.ProviderAnthropic, "openai": config.ProviderOpenAI, "google": config.ProviderGemini, "azure": config.ProviderAzure,
		"google-vertex": config.ProviderVertex, "amazon-bedrock": config.ProviderBedrock, "minimax": config.ProviderAnthropic,
		"openrouter": config.ProviderOpenAICompat, "vercel": config.ProviderOpenAICompat, "github-copilot": config.ProviderOpenAICompat,
		"opencode": config.ProviderOpenAICompat, "opencode-go": config.ProviderOpenAICompat,
	} {
		if known[id].Type != want {
			t.Errorf("%s is of type %q, want %q", id, known[id].Type, want)
		}
	}
}

func FuzzALineIsReadOrRefused(f *testing.F) {
	f.Add("a\t1\t2\tvtr\tlow\t1/2/3/4;5:1/2/3/4\tchat https://one.example")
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
