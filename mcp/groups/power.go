package groups

import (
	"context"
	"encoding/json"
	"time"

	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/sleep"
)

type PowerService interface {
	ActiveProfile(context.Context) (string, error)
	ListProfiles(context.Context) ([]string, error)
	SetProfile(context.Context, string) error
	ChargeState(context.Context) (charge.State, error)
	SetChargeLimit(context.Context, uint8) error
	ChargeFull(context.Context) error
	SleepReports(context.Context) ([]sleep.Report, error)
	// Lock returns once the session is locked, or with why it is not.
	Lock(context.Context) error
	Suspend(context.Context) error
	Logout(context.Context) error
	Reboot(context.Context) error
	Shutdown(context.Context) error
}

type PowerGroup struct {
	svc PowerService
}

func NewPowerGroup(svc PowerService) *PowerGroup { return &PowerGroup{svc: svc} }

func (g *PowerGroup) Name() string              { return "power" }
func (g *PowerGroup) Resources() []mcp.Resource { return nil }

func (g *PowerGroup) Tools() []mcp.Tool {
	actionTool := func(name, action, desc string, effect mcp.Effect, run func(context.Context) error) mcp.Tool {
		return mcp.Tool{
			Name: name, Description: desc, Effect: effect,
			InputSchema: mcp.Schema(map[string]any{}),
			Summary: func(json.RawMessage) string {
				return "power action: " + action
			},
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				if err := run(ctx); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"action": action}}, nil
			},
		}
	}
	return []mcp.Tool{
		{
			Name: "power.status", Description: "Read power profile and charge policy.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				profile, err := g.svc.ActiveProfile(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				profiles, err := g.svc.ListProfiles(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				out := map[string]any{"profile": profile, "profiles": profiles}
				if st, err := g.svc.ChargeState(ctx); err == nil {
					out["charge"] = chargeView(st)
				}
				return mcp.Result{Data: out}, nil
			},
		},
		{
			Name: "power.set_profile", Description: "Set the power profile: power-saver, balanced or performance.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"profile": mcp.Str("Profile")}, "profile"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Profile string `json:"profile"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.svc.SetProfile(ctx, a.Profile); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"profile": a.Profile}}, nil
			},
		},
		{
			Name: "power.charge", Description: "Read the charge policy.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				st, err := g.svc.ChargeState(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: chargeView(st)}, nil
			},
		},
		{
			Name: "power.set_charge_limit", Description: "Set the charge limit to 80, 85, 90, 95 or 100 percent.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"limit": mcp.Int("Percent")}, "limit"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Limit uint8 `json:"limit"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.svc.SetChargeLimit(ctx, a.Limit); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"limit": a.Limit}}, nil
			},
		},
		{
			Name: "power.charge_full", Description: "Charge to full once until the next unplug.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				if err := g.svc.ChargeFull(ctx); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"charge_full": true}}, nil
			},
		},
		{
			Name: "power.sleep_report", Description: "Read recent sleep reports.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{"limit": mcp.Int("Count")}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Limit uint32 `json:"limit"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				limit := capped(a.Limit, 10, 10)
				reports, err := g.svc.SleepReports(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				if len(reports) > int(limit) {
					reports = reports[:limit]
				}
				type row struct {
					Slept      time.Time `json:"slept"`
					Woke       time.Time `json:"woke"`
					Asleep     string    `json:"asleep"`
					Depth      string    `json:"depth"`
					Wake       string    `json:"wake"`
					Hibernated string    `json:"hibernated"`
				}
				out := make([]row, len(reports))
				for i, r := range reports {
					out[i] = row{
						Slept: r.Slept, Woke: r.Woke, Asleep: r.Asleep().String(), Depth: r.Depth.String(),
						Wake: r.Wake.String(), Hibernated: r.Hibernated.String(),
					}
				}
				return mcp.Result{Data: out}, nil
			},
		},
		actionTool("power.lock", "lock", "Lock the session through lys-shell. It answers once the session is locked, or with why it is not.", mcp.EffectWrite, g.svc.Lock),
		actionTool("power.suspend", "suspend", "Suspend the system.", mcp.EffectDestructive, g.svc.Suspend),
		actionTool("power.logout", "logout", "Log out of the session.", mcp.EffectDestructive, g.svc.Logout),
		actionTool("power.reboot", "reboot", "Reboot the system.", mcp.EffectDestructive, g.svc.Reboot),
		actionTool("power.shutdown", "shutdown", "Shut the system down.", mcp.EffectDestructive, g.svc.Shutdown),
	}
}

type chargeRow struct {
	Limit  int        `json:"limit"`
	Reason string     `json:"reason"`
	FullBy *time.Time `json:"full_by,omitempty"`
	Dock   string     `json:"dock"`
}

func chargeView(st charge.State) chargeRow {
	row := chargeRow{Limit: st.Limit.Percent(), Reason: st.Reason.String(), Dock: st.Dock.String()}
	if !st.FullBy.IsZero() {
		row.FullBy = &st.FullBy
	}
	return row
}
