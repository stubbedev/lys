package config

import (
	"reflect"
	"testing"
)

func TestDecodedReadsWhatEncodeWrites(t *testing.T) {
	want := []AgentHook{{Event: AgentHookPreToolUse, Command: []string{"check", "--strict"}, Matcher: "edit|write", TimeoutSeconds: 5}}
	got, err := Decoded[[]AgentHook](Encode(want))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("read back %+v, want %+v", got, want)
	}
}

func TestDecodedRefusesWhatTheTypeDoesNotHold(t *testing.T) {
	for name, v := range map[string]any{
		"not a list":       "check",
		"an unknown event": []any{map[string]any{"event": "Sometimes", "command": []any{"check"}}},
		"a mistyped value": []any{map[string]any{"event": string(AgentHookStop), "command": int64(3)}},
	} {
		if got, err := Decoded[[]AgentHook](v); err == nil {
			t.Errorf("%s was read as %+v", name, got)
		}
	}
}
