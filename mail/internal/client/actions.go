package client

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/apphost"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
)

func (c *Client) folderRole(src Source) mailapi.Role {
	at := slices.IndexFunc(c.folders[src.Account()], func(f mailapi.Folder) bool { return f.Name == src.Folder() })
	if at < 0 {
		return mailapi.RoleNone
	}
	return c.folders[src.Account()][at].Role
}

type undoable struct {
	run  func()
	done bool
}

func (u *undoable) undo() {
	if u.done {
		return
	}
	u.done = true
	u.run()
}

func (c *Client) remember(text string, run func()) {
	u := &undoable{run: run}
	c.undos = append(c.undos, u)
	c.cfg.Host.Toast(text, u.undo)
}

func (c *Client) undo() {
	for len(c.undos) > 0 {
		last := c.undos[len(c.undos)-1]
		c.undos = c.undos[:len(c.undos)-1]
		if !last.done {
			last.undo()
			return
		}
	}
}

func states(m *messageList, ids []int64, flag mailapi.Flag) (on, off []int64) {
	for _, id := range ids {
		s, ok := m.cur.summary(id)
		if !ok {
			continue
		}
		if slices.Contains(s.Flags, flag) {
			on = append(on, id)
		} else {
			off = append(off, id)
		}
	}
	return on, off
}

func (c *Client) setFlag(ids []int64, flag mailapi.Flag, set bool, then func()) {
	mail := c.cfg.Mail
	c.messages.showFlag(ids, flag, set)
	off(c, func(ctx context.Context) (struct{}, error) {
		if flag == mailapi.FlagSeen {
			return struct{}{}, mail.MarkRead(ctx, ids, set)
		}
		return struct{}{}, mail.Flag(ctx, ids, set)
	}, func(_ struct{}, err error) {
		if err != nil {
			c.messages.showFlag(ids, flag, !set)
			c.fail(locale.T().Get("mail-action-failed"), err)
			return
		}
		if then != nil {
			then()
		}
	})
}

func (c *Client) toggle(flag mailapi.Flag, setKey, clearKey string) {
	p, ok := c.picked()
	if !ok {
		return
	}
	on, offIDs := states(c.messages, p.ids, flag)
	set := len(offIDs) > 0
	changed, key := offIDs, setKey
	if !set {
		changed, key = on, clearKey
	}
	c.setFlag(changed, flag, set, func() {
		c.remember(locale.T().Get(key, i18n.Int("count", int64(len(changed)))), func() { c.setFlag(changed, flag, !set, nil) })
	})
}

func (c *Client) toggleRead() { c.toggle(mailapi.FlagSeen, "mail-marked-read", "mail-marked-unread") }

func (c *Client) toggleFlag() {
	c.toggle(mailapi.FlagFlagged, "mail-flagged-done", "mail-unflagged-done")
}

func (c *Client) markRead(id int64) {
	s, ok := c.messages.cur.summary(id)
	if !ok || slices.Contains(s.Flags, mailapi.FlagSeen) {
		return
	}
	c.setFlag([]int64{id}, mailapi.FlagSeen, true, nil)
}

type mover func(ctx context.Context, ids []int64) ([]mailapi.Moved, error)

func (c *Client) failedAway(ids []int64, err error) {
	c.messages.returned(len(ids))
	c.fail(locale.T().Get("mail-action-failed"), err)
}

func (c *Client) moveAway(p picked, move mover, key string) {
	c.messages.away(p.ids)
	off(c, func(ctx context.Context) ([]mailapi.Moved, error) { return move(ctx, p.ids) },
		func(moved []mailapi.Moved, err error) {
			if err != nil {
				c.failedAway(p.ids, err)
				return
			}
			text := locale.T().Get(key, i18n.Int("count", int64(len(p.ids))))
			if len(moved) == 0 {
				c.cfg.Host.Toast(text, nil)
				return
			}
			c.remember(text, func() { c.moveBack(moved) })
		})
}

func (c *Client) moveBack(moved []mailapi.Moved) {
	back := map[string][]int64{}
	var order []string
	for _, m := range moved {
		if _, ok := back[m.From]; !ok {
			order = append(order, m.From)
		}
		back[m.From] = append(back[m.From], m.ID)
	}
	off(c, func(ctx context.Context) (struct{}, error) {
		for _, from := range order {
			if _, err := c.cfg.Mail.Move(ctx, back[from], from); err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	}, func(_ struct{}, err error) {
		if err != nil {
			c.fail(locale.T().Get("mail-undo-failed"), err)
			return
		}
		c.messages.returned(len(moved))
	})
}

func (c *Client) toRole(role mailapi.Role, key string) {
	p, ok := c.picked()
	if !ok {
		return
	}
	c.moveAway(p, func(ctx context.Context, ids []int64) ([]mailapi.Moved, error) {
		return c.cfg.Mail.MoveTo(ctx, ids, role)
	}, key)
}

func (c *Client) archive() { c.toRole(mailapi.RoleArchive, "mail-archived") }

func (c *Client) trash() {
	p, ok := c.picked()
	if !ok {
		return
	}
	if c.allIn(p, mailapi.RoleTrash) {
		c.confirmDelete(p)
		return
	}
	c.toRole(mailapi.RoleTrash, "mail-trashed")
}

func (c *Client) deleteForever() {
	if p, ok := c.picked(); ok {
		c.confirmDelete(p)
	}
}

func (c *Client) confirmDelete(p picked) {
	t := locale.T()
	c.cfg.Host.Confirm(apphost.Confirmation{
		Title: t.Get("mail-delete-title", i18n.Int("count", int64(len(p.ids)))), Body: t.Get("mail-delete-body"), Verb: t.Get("mail-delete"),
		Yes: func() {
			c.messages.away(p.ids)
			off(c, func(ctx context.Context) (struct{}, error) { return struct{}{}, c.cfg.Mail.Delete(ctx, p.ids) },
				func(_ struct{}, err error) {
					if err != nil {
						c.failedAway(p.ids, err)
						return
					}
					c.cfg.Host.Toast(t.Get("mail-deleted", i18n.Int("count", int64(len(p.ids)))), nil)
				})
		},
	})
}

func (c *Client) moveTo() {
	p, ok := c.picked()
	if !ok {
		return
	}
	to := c.destinations(p)
	if len(to) == 0 {
		c.cfg.Host.Toast(locale.T().Get("mail-move-nowhere"), nil)
		return
	}
	labels := make([]string, len(to))
	for i, f := range to {
		labels[i] = folderName(f)
	}
	c.cfg.Host.Choose(locale.T().Get("mail-move-title"), labels, func(i int) { c.moveInto(p, to[i].Name) })
}

func (c *Client) moveInto(p picked, folder string) {
	c.moveAway(p, func(ctx context.Context, ids []int64) ([]mailapi.Moved, error) {
		return c.cfg.Mail.Move(ctx, ids, folder)
	}, "mail-moved")
}
