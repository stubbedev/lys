package imapclient

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/stubbedev/lys/mail/third_party/goimap"
	"github.com/stubbedev/lys/mail/third_party/goimap/internal"
)

// Select sends a SELECT or EXAMINE command.
//
// A nil options pointer is equivalent to a zero options value.
func (c *Client) Select(mailbox string, options *imap.SelectOptions) *SelectCommand {
	cmdName := "SELECT"
	if options != nil && options.ReadOnly {
		cmdName = "EXAMINE"
	}

	cmd := &SelectCommand{mailbox: mailbox}
	enc := c.beginCommand(cmdName, cmd)
	enc.SP().Mailbox(mailbox)
	switch {
	case options != nil && options.QResync != nil:
		q := options.QResync
		enc.SP().Special('(').Atom("QRESYNC").SP().Special('(').Number(q.UIDValidity).SP().ModSeq(q.ModSeq)
		if len(q.KnownUIDs) > 0 {
			enc.SP().NumSet(q.KnownUIDs)
		}
		enc.Special(')').Special(')')
	case options != nil && options.CondStore:
		enc.SP().Special('(').Atom("CONDSTORE").Special(')')
	}
	enc.end()
	return cmd
}

// Unselect sends an UNSELECT command.
//
// This command requires support for IMAP4rev2 or the UNSELECT extension.
func (c *Client) Unselect() *Command {
	cmd := &unselectCommand{}
	c.beginCommand("UNSELECT", cmd).end()
	return &cmd.Command
}

// UnselectAndExpunge sends a CLOSE command.
//
// CLOSE implicitly performs a silent EXPUNGE command.
func (c *Client) UnselectAndExpunge() *Command {
	cmd := &unselectCommand{}
	c.beginCommand("CLOSE", cmd).end()
	return &cmd.Command
}

func (c *Client) handleFlags() error {
	flags, err := internal.ExpectFlagList(c.dec)
	if err != nil {
		return err
	}

	c.mutex.Lock()
	if c.state == imap.ConnStateSelected {
		c.mailbox = c.mailbox.copy()
		c.mailbox.Flags = flags
	}
	c.mutex.Unlock()

	cmd := findPendingCmdByType[*SelectCommand](c)
	if cmd != nil {
		cmd.data.Flags = flags
	} else if handler := c.options.unilateralDataHandler().Mailbox; handler != nil {
		handler(&UnilateralDataMailbox{Flags: flags})
	}

	return nil
}

func (c *Client) handleExists(num uint32) error {
	cmd := findPendingCmdByType[*SelectCommand](c)
	if cmd != nil {
		cmd.data.NumMessages = num
	} else {
		c.mutex.Lock()
		if c.state == imap.ConnStateSelected {
			c.mailbox = c.mailbox.copy()
			c.mailbox.NumMessages = num
		}
		c.mutex.Unlock()

		if handler := c.options.unilateralDataHandler().Mailbox; handler != nil {
			handler(&UnilateralDataMailbox{NumMessages: &num})
		}
	}
	return nil
}

// SelectCommand is a SELECT command.
type SelectCommand struct {
	commandBase
	mailbox string
	data    imap.SelectData

	changing sync.WaitGroup
	changes  sync.Mutex
	failed   error
}

func (cmd *SelectCommand) Wait() (*imap.SelectData, error) {
	err := cmd.wait()
	cmd.changing.Wait()
	if err == nil {
		err = cmd.failed
	}
	return &cmd.data, err
}

func (cmd *SelectCommand) changed(msg *FetchMessageData) {
	cmd.changing.Go(func() {
		buf, err := msg.Collect()
		cmd.changes.Lock()
		defer cmd.changes.Unlock()
		if err != nil {
			cmd.failed = errors.Join(cmd.failed, fmt.Errorf("imapclient: a message changed since the QRESYNC modseq: %w", err))
			return
		}
		cmd.data.Changed = append(cmd.data.Changed, imap.SelectChange{UID: buf.UID, Flags: buf.Flags, ModSeq: buf.ModSeq})
	})
}

func (c *Client) handleVanished() error {
	earlier := false
	if c.dec.Special('(') {
		var tag string
		if !c.dec.ExpectAtom(&tag) || !c.dec.ExpectSpecial(')') {
			return c.dec.Err()
		}
		if !strings.EqualFold(tag, "EARLIER") {
			return fmt.Errorf("in VANISHED: unknown tag %q", tag)
		}
		earlier = true
		if !c.dec.ExpectSP() {
			return c.dec.Err()
		}
	}
	var uids imap.UIDSet
	if !c.dec.ExpectUIDSet(&uids) {
		return c.dec.Err()
	}
	if uids.Dynamic() {
		return fmt.Errorf("in VANISHED: a set ending in *: %v", uids)
	}
	if earlier {
		if cmd := findPendingCmdByType[*SelectCommand](c); cmd != nil {
			cmd.data.Vanished.AddSet(uids)
			return nil
		}
	} else {
		gone, _ := uids.Nums()
		c.mutex.Lock()
		if c.state == imap.ConnStateSelected {
			c.mailbox = c.mailbox.copy()
			c.mailbox.NumMessages -= min(c.mailbox.NumMessages, uint32(len(gone)))
		}
		c.mutex.Unlock()
	}
	if handler := c.options.unilateralDataHandler().Vanished; handler != nil {
		handler(uids, earlier)
	}
	return nil
}

type unselectCommand struct {
	Command
}
