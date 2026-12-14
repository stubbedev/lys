package client

import (
	"context"
	"log"
	"strings"

	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
)

const recipientSuggestions = 8

type recipientCompletion struct {
	owner runner
	mail  Mail
	log   *log.Logger
	entry *widget.Entry
	asked string
	term  string
	found []mailapi.Address
}

func lastRecipient(text string) (head, term string) {
	at := strings.LastIndexByte(text, ',')
	if at < 0 {
		return "", strings.TrimSpace(text)
	}
	return text[:at+1] + " ", strings.TrimSpace(text[at+1:])
}

func (c *recipientCompletion) complete(text string) []string {
	head, term := lastRecipient(text)
	if term == "" {
		return nil
	}
	if term != c.asked {
		c.ask(term)
	}
	if term != c.term {
		return nil
	}
	out := make([]string, len(c.found))
	for i, a := range c.found {
		out[i] = head + mailto.Format([]mailapi.Address{a})
	}
	return out
}

func (c *recipientCompletion) ask(term string) {
	c.asked = term
	off(c.owner, func(ctx context.Context) ([]mailapi.Address, error) {
		return c.mail.Addresses(ctx, term, recipientSuggestions)
	}, func(found []mailapi.Address, err error) {
		if err != nil {
			c.log.Printf("mail: complete recipient %q: %v", term, err)
			return
		}
		if term != c.asked {
			return
		}
		c.term, c.found = term, found
		c.entry.RefreshCompletion()
	})
}
