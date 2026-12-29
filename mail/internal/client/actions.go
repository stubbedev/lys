package client

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/apphost"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
)

type picked struct {
	ids     []int64
	account string
	folder  string
}

func (c *Client) picked() (picked, bool) {
	m := c.messages
	i := m.list.Selected()
	if i < 0 || i >= len(m.rows.All()) {
		return picked{}, false
	}
	r := m.rows.All()[i]
	ids := []int64{r.ID}
	if m.view == Threaded && r.thread() && !r.child {
		ids = m.cur.thread(r.Thread)
	}
	src := m.source()
	return picked{ids: ids, account: src.Account(), folder: src.Folder()}, true
}

func (c *Client) folderRole(account, folder string) mailapi.Role {
	at := slices.IndexFunc(c.folders[account], func(f mailapi.Folder) bool { return f.Name == folder })
	if at < 0 {
		return mailapi.RoleNone
	}
	return c.folders[account][at].Role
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
	if c.folderRole(p.account, p.folder) == mailapi.RoleTrash {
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
	off(c, func(ctx context.Context) (string, error) {
		if p.account != "" {
			return p.account, nil
		}
		env, err := c.cfg.Mail.Envelope(ctx, p.ids[0])
		return env.Account, err
	}, func(account string, err error) {
		if err != nil {
			c.fail(locale.T().Get("mail-action-failed"), err)
			return
		}
		var names, labels []string
		for _, f := range slices.SortedFunc(slices.Values(c.folders[account]), folderOrder) {
			if f.Name == p.folder {
				continue
			}
			names, labels = append(names, f.Name), append(labels, folderName(f))
		}
		if len(names) == 0 {
			return
		}
		c.cfg.Host.Choose(locale.T().Get("mail-move-title"), labels, func(i int) {
			c.moveAway(p, func(ctx context.Context, ids []int64) ([]mailapi.Moved, error) {
				return c.cfg.Mail.Move(ctx, ids, names[i])
			},
				"mail-moved")
		})
	})
}
