package account

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/ctl/op"
)

// limited is the accounts within the limits.
type limited struct {
	keeper

	limits op.Limits
}

func (l limited) require(id accountsapi.ID) error { return l.limits.Require(op.Account, string(id)) }

func (l limited) past(id accountsapi.ID) bool { return !l.limits(op.Account, string(id)) }

func (l limited) Accounts(ctx context.Context) ([]accountsapi.Account, error) {
	all, err := l.keeper.Accounts(ctx)
	return slices.DeleteFunc(all, func(a accountsapi.Account) bool { return l.past(a.ID) }), err
}

func (l limited) Status(ctx context.Context) ([]accountsapi.Status, error) {
	all, err := l.keeper.Status(ctx)
	return slices.DeleteFunc(all, func(s accountsapi.Status) bool { return l.past(s.Account) }), err
}

func (l limited) Save(ctx context.Context, a accountsapi.Account, password []byte) error {
	if err := l.require(a.ID); err != nil {
		return err
	}
	return l.keeper.Save(ctx, a, password)
}

func (l limited) Remove(ctx context.Context, id accountsapi.ID) error {
	if err := l.require(id); err != nil {
		return err
	}
	return l.keeper.Remove(ctx, id)
}

func (l limited) SetPassword(ctx context.Context, id accountsapi.ID, own accountsapi.Service, password []byte) error {
	if err := l.require(id); err != nil {
		return err
	}
	return l.keeper.SetPassword(ctx, id, own, password)
}

func (l limited) SignIn(ctx context.Context, id accountsapi.ID) (string, error) {
	if err := l.require(id); err != nil {
		return "", err
	}
	return l.keeper.SignIn(ctx, id)
}

func (l limited) Sync(ctx context.Context, id accountsapi.ID) error {
	if err := l.require(id); err != nil {
		return err
	}
	return l.keeper.Sync(ctx, id)
}
