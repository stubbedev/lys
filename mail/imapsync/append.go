package imapsync

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/store"
	"github.com/stubbedev/lys/mail/third_party/goimap"
)

func imapFlagList(f store.Flags) []imap.Flag {
	out := make([]imap.Flag, 0, len(imapFlags))
	for _, m := range imapFlags {
		if f&m.store != 0 {
			out = append(out, m.imap)
		}
	}
	return out
}

func (e *Engine) SetAnswered(ctx context.Context, locs []store.Location) error {
	return e.setFlag(ctx, locs, flagChange{flag: store.FlagAnswered, set: true, what: "mark answered"})
}

func (e *Engine) Append(ctx context.Context, role mailapi.Role, raw []byte, flags store.Flags) (store.MessageID, error) {
	what := fmt.Sprintf("save to the %s folder", role)
	dest, ok, err := e.folderWithRole(ctx, role)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, &Error{Account: e.cfg.Account.ID, Op: what, Err: fmt.Errorf("%w: %s (set one with %s: in the account)", ErrNoRole, role, role)}
	}
	var id store.MessageID
	err = e.do(ctx, what, func(ctx context.Context, c *conn) error {
		cmd := c.c.Append(dest.Name, int64(len(raw)), &imap.AppendOptions{Flags: imapFlagList(flags)})
		if _, err := cmd.Write(raw); err != nil {
			_ = cmd.Close()
			return e.fail(dest.Name, what, err)
		}
		if err := cmd.Close(); err != nil {
			return e.fail(dest.Name, what, err)
		}
		data, err := cmd.Wait()
		if err != nil {
			return e.fail(dest.Name, what, err)
		}
		if _, _, err := c.pull(ctx, dest.ID); err != nil {
			return err
		}
		if data.UID == 0 {
			return nil
		}
		ids, err := e.cfg.Store.IDsByUID(ctx, dest.ID, []store.UID{store.UID(data.UID)})
		if err != nil {
			return e.fail(dest.Name, "find the message saved", err)
		}
		id = ids[store.UID(data.UID)]
		return nil
	})
	return id, err
}

func (e *Engine) Expunge(ctx context.Context, locs []store.Location) error {
	groups, err := e.groups(locs)
	if err != nil {
		return err
	}
	return e.do(ctx, "delete for good", func(ctx context.Context, c *conn) error {
		for _, g := range groups {
			if err := e.expunge(ctx, c, g); err != nil {
				return err
			}
		}
		return nil
	})
}
