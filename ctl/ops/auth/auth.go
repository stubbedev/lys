// Package auth is the operations on admin authorizations: the ones
// polkit retains after a password was entered, and giving them up.
package auth

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
)

func Noun(c *dial.Connections) op.Noun { return noun(onPolkit1(c)) }

func noun(on op.Service[agent]) op.Noun {
	return op.Noun{
		Name:    "auth",
		Area:    op.System,
		Summary: locale.Key("auth-summary"),
		Declare: func() []op.Operation { return []op.Operation{list(on), revoke(on)} },
	}
}

type Authorization struct {
	ID       string    `json:"id"`
	Action   string    `json:"action"`
	Obtained time.Time `json:"obtained"`
	Expires  time.Time `json:"expires"`
}

var authorizationFields = op.Fields[Authorization]{
	{Label: "auth-label-action", Value: func(a Authorization) op.Value { return op.Text(a.Action) }},
	{Label: "auth-label-obtained", Value: func(a Authorization) op.Value { return op.Time(a.Obtained.Local()) }},
	{Label: "auth-label-expires", Value: func(a Authorization) op.Value { return op.Time(a.Expires.Local()) }},
	{Label: "ctl-label-id", Value: func(a Authorization) op.Value { return op.Text(a.ID).In(op.Muted) }},
}

func list(on op.Service[agent]) op.Operation {
	return op.New(on, op.Spec[agent, op.None, []Authorization]{
		Verb: "list", Effect: op.Read,
		Summary: locale.Key("auth-list"),
		Run:     func(ctx context.Context, a agent, _ op.None) ([]Authorization, error) { return a.Retained(ctx) },
		View:    authorizationFields.Table(locale.Key("auth-list-empty"), nil),
	})
}

type revokeParams struct{ ID string }

func revoke(on op.Service[agent]) op.Operation {
	return op.New(on, op.Spec[agent, revokeParams, []Authorization]{
		Verb: "revoke", Effect: op.Write,
		Summary: locale.Key("auth-revoke"),
		Help:    locale.Key("auth-revoke-help"),
		Params: func(p *revokeParams) []op.Param {
			return []op.Param{op.OptionalArg("id", &p.ID, locale.Key("auth-revoke-id")).Completing(op.CompletingFrom(on, candidates))}
		},
		Run: func(ctx context.Context, a agent, p revokeParams) ([]Authorization, error) {
			return giveUp(ctx, a, p.ID)
		},
		View: authorizationFields.Table(locale.Key("auth-revoke-empty"), nil),
	})
}

func giveUp(ctx context.Context, a agent, id string) ([]Authorization, error) {
	retained, err := a.Retained(ctx)
	if err != nil {
		return nil, err
	}
	if id == "" {
		return retained, a.RevokeAll(ctx)
	}
	i := slices.IndexFunc(retained, func(a Authorization) bool { return a.ID == id })
	if i < 0 {
		return nil, locale.Fail("auth-error-not-retained", locale.Str("id", strconv.Quote(id)))
	}
	return retained[i : i+1], a.Revoke(ctx, id)
}

func candidates(ctx context.Context, a agent) ([]op.Candidate, error) {
	retained, err := a.Retained(ctx)
	if err != nil {
		return nil, err
	}
	candidates := make([]op.Candidate, len(retained))
	for i, authorization := range retained {
		candidates[i] = op.Candidate{Value: authorization.ID, Help: locale.Verbatim(authorization.Action)}
	}
	return candidates, nil
}
