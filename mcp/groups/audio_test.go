package groups

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/mcp"
)

type fakeAudio struct {
	outputs, inputs []pulse.DeviceState
	calls           []string
}

func (f *fakeAudio) record(call string, args ...any) {
	f.calls = append(f.calls, fmt.Sprintf("%s%v", call, args))
}

func (f *fakeAudio) Devices(_ context.Context, t pulse.DeviceType) ([]pulse.DeviceState, error) {
	if t == pulse.DeviceInput {
		return f.inputs, nil
	}
	return f.outputs, nil
}

func (f *fakeAudio) SetVolume(_ context.Context, t pulse.DeviceType, device string, percent float64) (float64, error) {
	f.record("SetVolume", string(t)+"/"+device, percent)
	return percent, nil
}

func (f *fakeAudio) AdjustVolume(_ context.Context, t pulse.DeviceType, device string, by float64) (float64, error) {
	f.record("AdjustVolume", string(t)+"/"+device, by)
	return 50 + by, nil
}

func (f *fakeAudio) SetMuted(_ context.Context, t pulse.DeviceType, device string, muted bool) error {
	f.record("SetMuted", string(t)+"/"+device, muted)
	return nil
}

func (f *fakeAudio) ToggleMuted(_ context.Context, t pulse.DeviceType, device string) (bool, error) {
	f.record("ToggleMuted", string(t)+"/"+device)
	return true, nil
}

func (f *fakeAudio) SetDefault(_ context.Context, t pulse.DeviceType, device string) error {
	f.record("SetDefault", string(t)+"/"+device)
	return nil
}

func TestAudioToolsReachTheDeviceTheyName(t *testing.T) {
	speakers := pulse.DeviceState{Name: "speakers", State: pulse.StateIdle, Volume: 40, Default: true}
	audio := &fakeAudio{outputs: []pulse.DeviceState{{Name: "hdmi"}, speakers}}
	g := NewAudioGroup(audio)
	for _, tc := range []struct {
		tool, args string
		want       any
		call       string
	}{
		{"audio.status", `{}`, audioStatus{DefaultOutput: &speakers, OutputCount: 2}, ""},
		{"audio.outputs", `{}`, audio.outputs, ""},
		{"audio.default_output", `{}`, &speakers, ""},
		{"audio.set_volume", `{"percent":30}`, map[string]any{"volume": 30.0}, "SetVolume[output/ 30]"},
		{"audio.set_volume", `{"percent":30,"target":"input","device":"mic"}`, map[string]any{"volume": 30.0}, "SetVolume[input/mic 30]"},
		{"audio.adjust_volume", `{"delta":-5,"target":"output"}`, map[string]any{"volume": 45.0}, "AdjustVolume[output/ -5]"},
		{"audio.set_mute", `{"muted":true,"device":"hdmi"}`, map[string]any{"muted": true}, "SetMuted[output/hdmi true]"},
		{"audio.toggle_mute", `{"target":"input"}`, map[string]any{"muted": true}, "ToggleMuted[input/]"},
		{"audio.choose_output", `{"device":"hdmi"}`, map[string]any{"device": "hdmi"}, "SetDefault[output/hdmi]"},
		{"audio.choose_input", `{"device":"mic"}`, map[string]any{"device": "mic"}, "SetDefault[input/mic]"},
	} {
		audio.calls = nil
		got, err := callTool(t, g, mcp.DefaultSettings(), nil, tc.tool, tc.args)
		if err != nil || !reflect.DeepEqual(got.Data, tc.want) {
			t.Errorf("%s %s: got %+v, %v; want %+v", tc.tool, tc.args, got.Data, err, tc.want)
		}
		if tc.call != "" && !slices.Equal(audio.calls, []string{tc.call}) {
			t.Errorf("%s %s: called %v, want %s", tc.tool, tc.args, audio.calls, tc.call)
		}
	}
	audio.calls = nil
	for tool, args := range map[string]string{
		"audio.default_input": `{}`, "audio.set_mute": `{"muted":true,"target":"speakers"}`, "audio.choose_output": `{"device":""}`,
	} {
		if got, err := callTool(t, g, mcp.DefaultSettings(), nil, tool, args); err == nil {
			t.Errorf("%s %s: got %+v, want an error", tool, args, got.Data)
		}
	}
	if len(audio.calls) != 0 {
		t.Errorf("a refused tool called %v", audio.calls)
	}
}
