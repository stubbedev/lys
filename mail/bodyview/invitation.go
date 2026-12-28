package bodyview

import (
	"fmt"
	"time"

	"github.com/stubbedev/lys/desktop/eventwords"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/mail/body"
)

// maxCards is how many events of an invitation a message shows.
const maxCards = 10

// invitationCards are the cards of an invitation's events, none for a message
// without one, their times in zone.
func invitationCards(calendar []byte, zone *time.Location, card func(ical.Entry, *time.Location) body.Card) ([]body.Card, error) {
	if calendar == nil {
		return nil, nil
	}
	cal, err := ical.Read(calendar, zone)
	if err != nil {
		return nil, fmt.Errorf("bodyview: the invitation of a message: %w", err)
	}
	events := cal.Events()
	cards := make([]body.Card, min(len(events), maxCards))
	for i := range cards {
		cards[i] = card(events[i], zone)
	}
	return cards, nil
}

// describedCard is summaryCard with what the event says, for a message that
// says nothing itself.
func describedCard(ev ical.Entry, zone *time.Location) body.Card {
	c := summaryCard(ev, zone)
	if ev.Description != "" {
		c.Lines = append(c.Lines, body.CardLine{Text: ev.Description})
	}
	return c
}

func summaryCard(ev ical.Entry, zone *time.Location) body.Card {
	words := eventwords.In(shelllocale.Desktop())
	c := body.Card{Title: ev.Summary}
	add := func(label, text, href string) {
		if text != "" {
			c.Lines = append(c.Lines, body.CardLine{Label: words.Say(label), Text: text, Href: href})
		}
	}
	if ev.Cancelled() {
		c.Lines = append(c.Lines, body.CardLine{Label: words.Say(eventwords.Cancelled)})
	}
	add(eventwords.When, ev.When(words, zone), "")
	add(eventwords.Location, ev.Location, "")
	if ev.Rule != nil {
		add(eventwords.Repeats, words.Repeats(*ev.Rule, zone), "")
	}
	if p := ev.Organizer; p != nil {
		href := ""
		if p.Address != "" {
			href = urischeme.Mailto + p.Address
		}
		add(eventwords.Organizer, p.Name, href)
	}
	return c
}
