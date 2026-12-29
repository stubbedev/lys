package client

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
)

// change is one that can be taken back, told as text.
type change struct {
	text  string
	token calendarapi.Token
	taken bool
}

// history is what was changed in the window, to undo and to do again.
type history struct {
	c             *Client
	undos, redone []*change
}

// add remembers a change and tells of it.
func (h *history) add(text string, token calendarapi.Token) {
	h.redone = nil
	h.did(text, token)
}

func (h *history) did(text string, token calendarapi.Token) {
	d := &change{text: text, token: token}
	h.undos = append(h.undos, d)
	h.c.cfg.Host.Toast(text, func() { h.take(d) })
}

func last(list *[]*change) (*change, bool) {
	for len(*list) > 0 {
		d := (*list)[len(*list)-1]
		*list = (*list)[:len(*list)-1]
		if !d.taken {
			return d, true
		}
	}
	return nil, false
}

func (h *history) undo() {
	if d, ok := last(&h.undos); ok {
		h.take(d)
	}
}

func (h *history) take(d *change) {
	h.run(d, func(back calendarapi.Token) {
		h.redone = append(h.redone, &change{text: d.text, token: back})
	})
}

func (h *history) redo() {
	if d, ok := last(&h.redone); ok {
		h.run(d, func(back calendarapi.Token) { h.did(d.text, back) })
	}
}

func (h *history) run(d *change, then func(back calendarapi.Token)) {
	if d.taken {
		return
	}
	d.taken = true
	ask(h.c, func(ctx context.Context) (calendarapi.Token, error) { return h.c.cfg.Service.Undo(ctx, d.token) },
		func(back calendarapi.Token, err error) {
			switch {
			case errors.Is(err, calendarapi.ErrChanged), errors.Is(err, calendarapi.ErrNoUndo):
				h.c.cfg.Log.Printf("calendar: %v", err)
				h.c.cfg.Host.Toast(locale.T().Get("calendar-undo-changed"), nil)
			case err != nil:
				d.taken = false
				h.c.failed(locale.T().Get("calendar-undo-failed"), err, func() { h.run(d, then) })
			default:
				then(back)
				h.c.reread()
			}
		})
}
