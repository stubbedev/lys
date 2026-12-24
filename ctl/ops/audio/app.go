package audio

import (
	"context"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/desktop/service/pulse"
)

// App is the sound that an app plays or records. An app can have several.
type App struct {
	Volume

	ID     uint32 `json:"id"`
	App    string `json:"app"`
	Device string `json:"device"`
}

var appFields = op.Fields[App]{
	{Label: "ctl-label-id", Value: func(a App) op.Value { return op.Count(a.ID) }},
	{Label: "ctl-label-app", Value: func(a App) op.Value { return op.Text(a.App) }},
	{Label: "ctl-label-volume", Value: func(a App) op.Value { return op.Percent(a.Volume.Volume) }},
	{Label: "ctl-label-muted", Value: func(a App) op.Value { return op.YesNo(a.Muted) }},
	{Label: "ctl-label-device", Value: func(a App) op.Value { return op.Text(a.Device).In(op.Muted) }},
}

// streams is what apps play, or record.
func streams(ctx context.Context, s sound, kind pulse.DeviceType) ([]pulse.StreamState, error) {
	all, err := s.Streams(ctx)
	if err != nil {
		return nil, err
	}
	var on []pulse.StreamState
	for _, stream := range all {
		if stream.Direction == kind {
			on = append(on, stream)
		}
	}
	return on, nil
}

func apps(on op.Service[sound]) op.Operation {
	return op.New(on, op.Spec[sound, side, []App]{
		Verb: "apps", Effect: op.Read, Public: true,
		Summary: locale.Key("audio-apps"),
		Params:  func(p *side) []op.Param { return []op.Param{p.param()} },
		Run: func(ctx context.Context, s sound, p side) ([]App, error) {
			found, err := streams(ctx, s, p.kind())
			if err != nil {
				return nil, err
			}
			listed := make([]App, len(found))
			for i, stream := range found {
				listed[i] = App{Volume: volumeOf(stream.Volume, stream.Muted), ID: stream.ID, App: stream.App, Device: stream.Device}
			}
			return listed, nil
		},
		View: appFields.Table(locale.Key("audio-apps-empty"), nil),
	})
}

const appHelp locale.Key = "audio-param-app"

func id(stream pulse.StreamState) string { return strconv.FormatUint(uint64(stream.ID), 10) }

func findApp(ctx context.Context, s sound, kind pulse.DeviceType, name string) (pulse.StreamState, error) {
	found, err := streams(ctx, s, kind)
	if err != nil {
		return pulse.StreamState{}, err
	}
	return named.One(named.Kind{NoneCalled: "audio-error-no-app", SeveralCalled: "audio-error-several-apps"}, found, name, func(stream pulse.StreamState, name string) bool {
		return id(stream) == name || strings.EqualFold(stream.App, name)
	})
}

// completingApps completes an app of the side that is asked for: by its
// name, and by the ID where that tells it from another of the name.
func completingApps(on op.Service[sound], of *side) func(context.Context) ([]op.Candidate, error) {
	return op.CompletingFrom(on, func(ctx context.Context, s sound) ([]op.Candidate, error) {
		found, err := streams(ctx, s, of.kind())
		if err != nil {
			return nil, err
		}
		named := map[string]int{}
		for _, stream := range found {
			named[strings.ToLower(stream.App)]++
		}
		candidates := make([]op.Candidate, len(found))
		for i, stream := range found {
			candidates[i] = op.Candidate{Value: stream.App, Help: locale.Verbatim(stream.Device)}
			if named[strings.ToLower(stream.App)] > 1 {
				candidates[i] = op.Candidate{Value: id(stream), Help: locale.Verbatim(stream.App)}
			}
		}
		return candidates, nil
	})
}

type moveParams struct {
	side

	App    string
	Device string
}

func move(on op.Service[sound]) op.Operation {
	return op.New(on, op.Spec[sound, moveParams, Chosen]{
		Verb: "move", Effect: op.Write, Public: true,
		Summary:  locale.Key("audio-move"),
		Examples: []op.Example{{Args: `Firefox "HDMI Audio"`, Does: locale.Key("audio-move-example-1")}},
		Params: func(p *moveParams) []op.Param {
			return []op.Param{
				op.Arg("app", &p.App, appHelp).Completing(completingApps(on, &p.side)),
				op.Arg("device", &p.Device, deviceHelp).Completing(devices(on, &p.side)),
				p.param(),
			}
		},
		Run: func(ctx context.Context, s sound, p moveParams) (Chosen, error) {
			app, err := findApp(ctx, s, p.kind(), p.App)
			if err != nil {
				return Chosen{}, err
			}
			device, err := find(ctx, s, p.kind(), p.Device)
			if err != nil {
				return Chosen{}, err
			}
			return Chosen{Name: device.Name, Description: device.Description}, s.MoveStream(ctx, app.ID, device.Name)
		},
		View: Chosen.view,
	})
}
