package wmipc

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

func TestAnErrorMatchesByItsCode(t *testing.T) {
	all := []*Error{ErrInvalid, ErrUnknownRequest, ErrNotFound, ErrRefused, ErrNoOutputLit, ErrLayoutStale, ErrLayoutImpossible}
	for i, sent := range all {
		line, err := json.Marshal(Response[None]{Version: Version, Error: &Error{Code: sent.Code, Message: "something else"}})
		if err != nil {
			t.Fatal(err)
		}
		var got Response[None]
		if err := json.Unmarshal(line, &got); err != nil {
			t.Fatal(err)
		}
		wrapped := fmt.Errorf("lys-wm: dispatch: %w", got.Error)
		for j, target := range all {
			if errors.Is(wrapped, target) != (i == j) {
				t.Errorf("an error of code %s matches ErrX of code %s: %v", sent.Code, target.Code, i != j)
			}
		}
		if wrapped.Error() != "lys-wm: dispatch: something else" {
			t.Errorf("the message reads %q", wrapped)
		}
	}
	if errors.Is(ErrRefused, errors.New("refused")) {
		t.Error("an Error matches an error of another type")
	}
}

func TestARequestWithoutParamsLeavesThemOut(t *testing.T) {
	for want, r := range map[string]any{
		`{"request":"windows"}`:                             Request[None]{Request: KindWindows},
		`{"request":"watch"}`:                               Request[WatchParams]{Request: KindWatch},
		`{"request":"watch","params":{"snapshot":true}}`:    Request[WatchParams]{Request: KindWatch, Params: WatchParams{Snapshot: true}},
		`{"request":"watch","params":{"kinds":["output"]}}`: Request[WatchParams]{Request: KindWatch, Params: WatchParams{Kinds: Kinds{EventOutput}}},
		`{"request":"dispatch","params":{"actions":null}}`:  Request[*DispatchParams]{Request: KindDispatch, Params: &DispatchParams{}},
	} {
		if got, err := json.Marshal(r); err != nil || string(got) != want {
			t.Errorf("%+v encodes as %s, %v; want %s", r, got, err, want)
		}
	}
}

func TestAWindowsDetailsKeepTheWindowsFieldsAtTheTop(t *testing.T) {
	line, err := json.Marshal(WindowDetails{ID: 7, AppID: "foot", Maximized: true})
	if err != nil {
		t.Fatal(err)
	}
	var w Window
	if err := json.Unmarshal(line, &w); err != nil || w != (Window{ID: 7, AppID: "foot"}) {
		t.Fatalf("%s decodes as the window %+v, %v", line, w, err)
	}
	var fields map[string]any
	if err := json.Unmarshal(line, &fields); err != nil || fields["maximized"] != true || fields["icon"] != nil {
		t.Fatalf("%s holds %v, %v", line, fields, err)
	}
	if _, ok := fields["icon"]; !ok {
		t.Errorf("%s leaves the icon out, want null", line)
	}
}

func TestToplevelIdentifiersNameTheWindow(t *testing.T) {
	if got := WindowID(42).ToplevelIdentifier(); got != "lys-wm-42" {
		t.Fatalf("the identifier of window 42 = %q", got)
	}
}
