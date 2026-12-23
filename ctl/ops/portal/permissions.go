package portal

import (
	"cmp"
	"context"
	"slices"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/portal/permissions"
)

// Permission is one thing an app was granted.
type Permission struct {
	App   string            `json:"app"`
	Table permissions.Table `json:"table"`
	// Entry is what the permission is for, as a device or a shortcut.
	Entry string `json:"entry"`
	// Granted is the stored permission, or what a shortcut does.
	Granted string `json:"granted"`
}

var permissionFields = op.Fields[Permission]{
	{Label: "App", Value: func(p Permission) op.Value { return op.Text(p.App) }},
	{Label: "Table", Value: func(p Permission) op.Value { return op.Text(p.Table) }},
	{Label: "Entry", Value: func(p Permission) op.Value { return op.Text(p.Entry) }},
	{Label: "Granted", Value: func(p Permission) op.Value { return op.Text(p.Granted) }},
}

func permissionsOf(ctx context.Context, s store) ([]Permission, error) {
	apps, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	granted := []Permission{}
	for _, app := range apps {
		for _, grant := range app.Grants {
			granted = append(granted, Permission{App: app.ID, Table: grant.Table, Entry: grant.ID, Granted: grant.Value})
		}
	}
	return granted, nil
}

func listPermissions(on op.Service[store]) op.Operation {
	return op.New(on, op.Spec[store, op.None, []Permission]{
		Verb: "list-permissions", Effect: op.Read,
		Summary: "List what each app was granted through the portal",
		Help:    "It lists the screens an app may share again, its devices, its shortcuts, and whatever else it asked for.",
		Run:     func(ctx context.Context, s store, _ op.None) ([]Permission, error) { return permissionsOf(ctx, s) },
		View:    permissionFields.Table("No app was granted anything.", nil),
	})
}

type revokeParams struct {
	App   string
	Table permissions.Table
	Entry string
}

// Revoked is how many permissions were taken back.
type Revoked struct {
	Revoked int `json:"revoked"`
}

func (r Revoked) view() op.Document {
	what := "permissions"
	if r.Revoked == 1 {
		what = "permission"
	}
	return op.Answer(op.Text("revoked"), op.Count(r.Revoked), op.Text(what))
}

// completing lists one field of the permissions that fit what was given
// before it.
func completing(on op.Service[store], fits func(Permission) bool, field func(Permission) string) func(context.Context) ([]op.Candidate, error) {
	return op.CompletingFrom(on, func(ctx context.Context, s store) ([]op.Candidate, error) {
		granted, err := permissionsOf(ctx, s)
		if err != nil {
			return nil, err
		}
		var candidates []op.Candidate
		for _, p := range granted {
			if fits(p) {
				candidates = append(candidates, op.Candidate{Value: field(p)})
			}
		}
		slices.SortFunc(candidates, func(a, b op.Candidate) int { return cmp.Compare(a.Value, b.Value) })
		return slices.Compact(candidates), nil
	})
}

func revokePermission(on op.Service[store]) op.Operation {
	return op.New(on, op.Spec[store, revokeParams, Revoked]{
		Verb: "revoke-permission", Effect: op.Destructive,
		Summary: "Take back what an app was granted",
		Help:    "The app has to ask again. Without an entry it takes back every one of the table.",
		Examples: []op.Example{
			{Args: "org.mozilla.firefox devices camera", Does: "take back the camera"},
			{Args: "com.obsproject.Studio screencast", Does: "take back every screen that may be shared again"},
		},
		Params: func(p *revokeParams) []op.Param {
			return []op.Param{
				op.Arg("app", &p.App, "The ID of an app, as list-permissions shows it").
					Completing(completing(on, func(Permission) bool { return true }, func(g Permission) string { return g.App })),
				op.Arg("table", &p.Table, "The table that the permission is in"),
				op.OptionalArg("entry", &p.Entry, "The entry of the table, as camera").
					Completing(completing(on,
						func(g Permission) bool { return g.App == p.App && g.Table == p.Table },
						func(g Permission) string { return g.Entry })),
			}
		},
		Run: func(ctx context.Context, s store, p revokeParams) (Revoked, error) {
			n, err := s.Revoke(ctx, p.App, p.Table, p.Entry)
			return Revoked{n}, err
		},
		View: Revoked.view,
	})
}
