package wmipc

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func filled(t *testing.T, e any) reflect.Value {
	t.Helper()
	v := reflect.New(reflect.TypeOf(e)).Elem()
	fill(t, v)
	return v
}

func fill(t *testing.T, v reflect.Value) {
	t.Helper()
	switch v.Kind() {
	case reflect.Struct:
		for _, field := range v.Fields() {
			fill(t, field)
		}
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(t, v.Elem())
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 2, 2))
		fill(t, v.Index(0))
		fill(t, v.Index(1))
	case reflect.String:
		v.SetString("a \"quoted\" <" + v.Type().Name() + ">")
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int32, reflect.Int64:
		v.SetInt(-7)
	case reflect.Uint8:
		v.SetUint(1)
	case reflect.Uint, reflect.Uint32, reflect.Uint64:
		v.SetUint(7)
	case reflect.Float64:
		v.SetFloat(1.25)
	default:
		t.Fatalf("cannot fill a %s", v.Type())
	}
}

func TestEveryEventComesBackFromItsLine(t *testing.T) {
	for _, d := range eventDecoders {
		zero, err := d.decode([]byte(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		want := filled(t, zero).Interface().(Event)
		line, err := AppendEvent(nil, want)
		if err != nil {
			t.Fatal(err)
		}
		kind, err := EventKindOf(line)
		if err != nil || kind != want.kind() || kind != d.kind {
			t.Fatalf("%s reads as a %s event, %v; want %s", line, kind, err, d.kind)
		}
		got, known, err := DecodeEvent(kind, line)
		if err != nil || !known || !reflect.DeepEqual(got, want) {
			t.Errorf("%s came back as %+v, %v, %v; want %+v", line, got, known, err, want)
		}
	}
}

func TestEveryCaptureEventComesBackFromItsLine(t *testing.T) {
	for _, d := range captureEventDecoders {
		zero, err := d.decode([]byte(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		want := filled(t, zero).Interface().(CaptureEvent)
		if want.kind() != d.kind {
			t.Errorf("%T is decoded for a %s event", want, d.kind)
		}
		line, err := AppendCaptureEvent(nil, want)
		if err != nil {
			t.Fatal(err)
		}
		got, known, err := DecodeCaptureEvent(line)
		if err != nil || !known || !reflect.DeepEqual(got, want) {
			t.Errorf("%s came back as %+v, %v, %v; want %+v", line, got, known, err, want)
		}
	}
}

func TestEveryDeclaredEventKindIsDecoded(t *testing.T) {
	for file, c := range map[string]struct {
		kind string
		want int
	}{"event.go": {" EventKind = \"", len(eventDecoders)}, "capture.go": {" CaptureEventKind = \"", len(captureEventDecoders)}} {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if got := bytes.Count(source, []byte(c.kind)); got != c.want {
			t.Errorf("%s declares %d event kinds, %d are decoded", file, got, c.want)
		}
	}
}

func TestAnUndeclaredEventIsNotKnown(t *testing.T) {
	line := []byte(`{"event":"moonrise","phase":3}` + "\n")
	kind, err := EventKindOf(line)
	if err != nil || kind != "moonrise" {
		t.Fatalf("EventKindOf = %q, %v", kind, err)
	}
	if e, known, err := DecodeEvent(kind, line); e != nil || known || err != nil {
		t.Errorf("DecodeEvent = %v, %v, %v; want an unknown event", e, known, err)
	}
	if e, known, err := DecodeCaptureEvent(line); e != nil || known || err != nil {
		t.Errorf("DecodeCaptureEvent = %v, %v, %v; want an unknown event", e, known, err)
	}
}

func TestALineThatIsNoEventIsAnError(t *testing.T) {
	for _, line := range []string{"", "not json", `{"version":2}`, `{"event":"title`} {
		if kind, err := EventKindOf([]byte(line)); err == nil {
			t.Errorf("%q reads as a %q event", line, kind)
		}
		if _, _, err := DecodeCaptureEvent([]byte(line)); err == nil {
			t.Errorf("%q decodes as a capture event", line)
		}
	}
	if _, _, err := DecodeEvent(EventTitle, []byte(`{"event":"title","window":"seven"}`)); err == nil || !strings.Contains(err.Error(), "seven") {
		t.Errorf("a title event whose window is a string: %v", err)
	}
}

func TestHandEncodedEventsMatchEncodingJSON(t *testing.T) {
	names := []string{"", "bar", `quo"te\back`, "<html>&amp;", "tab\tnew\nline\r\b\f\x00\x1f\x7f", "ünïcødé ✓", "\u2028\u2029", "bad\xffutf8\xc3"}
	rng := rand.New(rand.NewPCG(1, 2))
	for range 200 {
		b := make([]byte, rng.IntN(12))
		for i := range b {
			b[i] = byte(rng.IntN(256))
		}
		names = append(names, string(b))
	}
	for _, n := range names {
		for _, e := range []Event{
			LayerEvent{Change: LayerOpened, ID: 7, Namespace: n, Output: n, Layer: LayerTop},
			ModeEvent{Window: 3, Floating: true, Maximized: len(n)%2 == 0},
			TitleEvent{Window: 3, Title: n},
			RectEvent{Window: 3, Output: n, Rect: Rect{X: -len(n), Y: 1 << 40, Width: len(n)}},
		} {
			if _, hand := e.(fieldAppender); !hand {
				t.Fatalf("%T is not encoded by hand", e)
			}
			got, err := AppendEvent(nil, e)
			if err != nil {
				t.Fatal(err)
			}
			body, err := json.Marshal(e)
			if err != nil {
				t.Fatal(err)
			}
			if want := eventPrefix + string(e.kind()) + `",` + string(body[1:]) + "\n"; string(got) != want {
				t.Fatalf("%T with %q encodes as %s, encoding/json as %s", e, n, got, want)
			}
		}
	}
}

func TestEncodingAnEventAllocatesNoMoreThanItsJSON(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	id := WindowID(5)
	buf := make([]byte, 0, 512)
	for _, c := range []struct {
		event Event
		most  float64
	}{
		{ModeEvent{Window: 9, Floating: true, Fullscreen: true}, 0},
		{LayerEvent{Change: LayerClosed, ID: 2, Namespace: "waybar", Output: "DP-1", Layer: LayerTop}, 0},
		{TitleEvent{Window: 7, Title: "a title"}, 0},
		{FocusEvent{Window: &id}, 2},
		{RectEvent{Window: 7, Output: "DP-1", Rect: Rect{Width: 4, Height: 5}}, 0},
	} {
		if n := testbuild.AllocsPerRun(100, func() {
			var err error
			if buf, err = AppendEvent(buf[:0], c.event); err != nil {
				t.Fatal(err)
			}
		}); n > c.most {
			t.Errorf("encoding a %s event allocates %v times, want at most %v", c.event.kind(), n, c.most)
		}
	}
}

func TestReadingAnEventsKindAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	line := []byte(`{"event":"switcher","open":false,"selected":null,"title":""}` + "\n")
	if n := testbuild.AllocsPerRun(100, func() {
		if kind, err := EventKindOf(line); err != nil || kind != EventSwitcher {
			t.Fatal(kind, err)
		}
	}); n != 0 {
		t.Errorf("EventKindOf allocates %v times", n)
	}
}

func TestDecodingAnEventAllocatesNoMoreThanBeforeItWasTyped(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	for text, most := range map[string]float64{
		`{"event":"title","window":7,"title":"a title"}`:                                                             4,
		`{"event":"rect","window":7,"output":"DP-1","rect":{"x":1,"y":2,"width":3,"height":4}}`:                      5,
		`{"event":"stack","window":7,"stack":3}`:                                                                     4,
		`{"event":"focus","window":4}`:                                                                               3,
		`{"event":"mode","window":7,"floating":true,"fullscreen":false,"maximized":false,"client_fullscreen":false}`: 3,
	} {
		line := []byte(text)
		if n := testbuild.AllocsPerRun(100, func() {
			kind, err := EventKindOf(line)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := DecodeEvent(kind, line); err != nil {
				t.Fatal(err)
			}
		}); n > most {
			t.Errorf("decoding %s allocates %v times, want at most %v", line, n, most)
		}
	}
}

func TestAChoiceOfEvents(t *testing.T) {
	some := Kinds{EventTitle, EventRect}
	if !some.Include(EventTitle) || some.Include(EventOutput) || !Kinds(nil).Include("moonrise") {
		t.Errorf("%v or every event includes the wrong ones", some)
	}
	for _, tc := range []struct {
		of   []Kinds
		want Kinds
	}{
		{nil, nil},
		{[]Kinds{some, {EventTitle, EventOutput}}, Kinds{EventOutput, EventRect, EventTitle}},
		{[]Kinds{some, nil, {EventOutput}}, nil},
	} {
		if got := Union(slices.Values(tc.of)); !slices.Equal(got, tc.want) {
			t.Errorf("the union of %v is %v, want %v", tc.of, got, tc.want)
		}
	}
	for _, kind := range EventKinds() {
		if !kind.Declared() {
			t.Errorf("%s is not declared", kind)
		}
	}
	if EventKind("moonrise").Declared() {
		t.Error("moonrise is declared")
	}
}
