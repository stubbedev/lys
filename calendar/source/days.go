package source

import (
	"context"
	"fmt"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
)

// Contacts know the days of the people they have; a contactsapi.Client does.
type Contacts interface {
	Days(ctx context.Context) ([]contactsapi.Day, error)
}

// Days is a calendar of the birthdays and anniversaries of the user's contacts,
// which change where the contacts do.
type Days struct {
	another
	contacts Contacts
	product  string
	title    func(contactsapi.Day) string
}

// NewDays are the days that contacts know, each called title, in a calendar
// made by product.
func NewDays(contacts Contacts, product string, title func(contactsapi.Day) string) Days {
	return Days{another: another{"the calendar of the contacts"}, contacts: contacts, product: product, title: title}
}

// unknownYear is a leap year long ago, the first of a day whose year nobody
// knows.
const unknownYear = 1904

// Changes implements itemsync.Remote.
func (d Days) Changes(ctx context.Context, _ itemsync.Token) (itemsync.Changes, error) {
	days, err := d.contacts.Days(ctx)
	if err != nil {
		return itemsync.Changes{}, fmt.Errorf("read the birthdays of the contacts: %w", err)
	}
	entries := make([]ical.Entry, len(days))
	for i, day := range days {
		entries[i] = d.entry(day)
	}
	all, err := ical.New(d.product, time.UTC, entries...)
	if err != nil {
		return itemsync.Changes{}, fmt.Errorf("the birthdays of the contacts: %w", err)
	}
	return whole(all, ""), nil
}

func (d Days) entry(day contactsapi.Day) ical.Entry {
	year := int(day.Year)
	if year == 0 {
		year = unknownYear
	}
	month := time.Month(day.Month)
	first := time.Date(year, month, int(day.Day), 0, 0, 0, 0, time.UTC)
	every := ical.Repeat(ical.Yearly)
	if month == time.February && day.Day == 29 {
		every.ByMonth, every.ByMonthDay = []time.Month{month}, []int{-1}
	}
	return ical.Entry{
		Type: ical.Event, UID: string(day.Occasion) + "-" + string(day.Person), Summary: d.title(day),
		Start: ical.DayOf(first), End: ical.DayOf(first.AddDate(0, 0, 1)), Rule: &every, Free: true, Stamp: time.Unix(0, 0).UTC(),
	}
}
