// Package auth is the operations on admin authorizations: the ones
// polkit retains after a password was entered, and giving them up.
package auth

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
)

func Noun(c *dial.Connections) op.Noun { return noun(onPolkit1(c)) }

func noun(on op.Service[agent]) op.Noun {
	return op.Noun{
		Name:    "auth",
		Area:    op.System,
		Summary: "The admin authorizations that are in force without asking again",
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
	{Label: "Action", Value: func(a Authorization) op.Value { return op.Text(a.Action) }},
	{Label: "Obtained", Value: func(a Authorization) op.Value { return op.Time(a.Obtained.Local()) }},
	{Label: "Expires", Value: func(a Authorization) op.Value { return op.Time(a.Expires.Local()) }},
	{Label: "ID", Value: func(a Authorization) op.Value { return op.Text(a.ID).In(op.Muted) }},
}

func list(on op.Service[agent]) op.Operation {
	return op.New(on, op.Spec[agent, op.None, []Authorization]{
		Verb: "list", Effect: op.Read,
		Summary: "List the retained authorizations and when they expire",
		Run:     func(ctx context.Context, a agent, _ op.None) ([]Authorization, error) { return a.Retained(ctx) },
		View:    authorizationFields.Table("No authorization is retained.", nil),
	})
}

type revokeParams struct{ ID string }

func revoke(on op.Service[agent]) op.Operation {
	return op.New(on, op.Spec[agent, revokeParams, []Authorization]{
		Verb: "revoke", Effect: op.Write,
		Summary: "Give up one retained authorization or all of them",
		Help:    "Without ID every one is given up. The next action that needs one asks for the password again. The authorizations given up are listed.",
		Params: func(p *revokeParams) []op.Param {
			return []op.Param{op.OptionalArg("id", &p.ID, "The authorization, as list shows it").Completing(op.CompletingFrom(on, candidates))}
		},
		Run: func(ctx context.Context, a agent, p revokeParams) ([]Authorization, error) {
			return giveUp(ctx, a, p.ID)
		},
		View: authorizationFields.Table("No authorization was retained.", nil),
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
		return nil, fmt.Errorf("no authorization %q is retained", id)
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
		candidates[i] = op.Candidate{Value: authorization.ID, Help: authorization.Action}
	}
	return candidates, nil
}
