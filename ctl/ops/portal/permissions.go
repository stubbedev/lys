package portal

import (
	"cmp"
	"context"
	"slices"

	"github.com/stubbedev/lys/ctl/locale"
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
	{Label: "ctl-label-app", Value: func(p Permission) op.Value { return op.Text(p.App) }},
	{Label: "portal-label-table", Value: func(p Permission) op.Value { return op.Text(p.Table) }},
	{Label: "portal-label-entry", Value: func(p Permission) op.Value { return op.Text(p.Entry) }},
	{Label: "portal-label-granted", Value: func(p Permission) op.Value { return op.Text(p.Granted) }},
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
		Summary: locale.Key("portal-list-permissions"),
		Help:    locale.Key("portal-list-permissions-help"),
		Run:     func(ctx context.Context, s store, _ op.None) ([]Permission, error) { return permissionsOf(ctx, s) },
		View:    permissionFields.Table(locale.Key("portal-list-permissions-empty"), nil),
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
	return op.Answer(op.Message(locale.Key("portal-revoked")), op.Count(r.Revoked), op.Message(locale.Say("portal-permissions", locale.Int("count", r.Revoked))))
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
		Summary: locale.Key("portal-revoke-permission"),
		Help:    locale.Key("portal-revoke-permission-help"),
		Examples: []op.Example{
			{Args: "org.mozilla.firefox devices camera", Does: locale.Key("portal-revoke-permission-example-1")},
			{Args: "com.obsproject.Studio screencast", Does: locale.Key("portal-revoke-permission-example-2")},
		},
		Params: func(p *revokeParams) []op.Param {
			return []op.Param{
				op.Arg("app", &p.App, locale.Key("portal-revoke-permission-app")).
					Completing(completing(on, func(Permission) bool { return true }, func(g Permission) string { return g.App })),
				op.Arg("table", &p.Table, locale.Key("portal-revoke-permission-table")),
				op.OptionalArg("entry", &p.Entry, locale.Key("portal-revoke-permission-entry")).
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
