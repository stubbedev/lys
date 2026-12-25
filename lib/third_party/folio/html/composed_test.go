package html

import (
	"cmp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/ical"
)

// pageLinks are the addresses a page's links lead out to.
func pageLinks(t *testing.T, d *Document, i int) []string {
	t.Helper()
	p, err := d.Page(i)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range p.Links() {
		out = append(out, l.URI)
	}
	return out
}

// shoutingWords label and date in capitals, and a repeating event by
// its frequency's number.
type shoutingWords struct{}

func (shoutingWords) Label(l Label) string { return strings.ToUpper(labelNames[l]) + ":" }

func (shoutingWords) DateTime(t time.Time) string {
	return strings.ToUpper(t.Format("Mon Jan 2 15:04"))
}

func (shoutingWords) Date(t time.Time) string { return strings.ToUpper(t.Format("Mon Jan 2")) }

func (shoutingWords) Time(t time.Time) string { return t.Format("15.04") }

func (shoutingWords) Day(t time.Time) string { return strings.ToUpper(t.Format("Jan 2 2006")) }

func (shoutingWords) Place(p Place) string { return strings.ToLower(placeNames[p]) }

func (shoutingWords) Localized(key string, entries map[string]string) string {
	return cmp.Or(entries[key+"[en]"], entries[key])
}

func (shoutingWords) Repeats(r ical.Recurrence, _ *time.Location) string {
	return "REPEATS " + strconv.Itoa(int(r.Every))
}
