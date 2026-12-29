package contactsapi

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func TestADayComesAgain(t *testing.T) {
	for _, c := range []struct {
		name  string
		day   Day
		now   string
		at    string
		years int
	}{
		{"later this year", Day{Year: 1990, Month: 12, Day: 24}, "2026-03-04", "2026-12-24", 36},
		{"today", Day{Year: 1990, Month: 3, Day: 4}, "2026-03-04", "2026-03-04", 36},
		{"yesterday", Day{Year: 1990, Month: 3, Day: 3}, "2026-03-04", "2027-03-03", 37},
		{"of no known year", Day{Month: 3, Day: 5}, "2026-03-04", "2026-03-05", 0},
		{"a leap day in a year without", Day{Year: 2000, Month: 2, Day: 29}, "2026-02-01", "2026-02-28", 26},
		{"a leap day in a year with", Day{Year: 2000, Month: 2, Day: 29}, "2028-02-28", "2028-02-29", 28},
		{"a leap day that was", Day{Year: 2000, Month: 2, Day: 29}, "2027-03-01", "2028-02-29", 28},
		{"of a year that is to come", Day{Year: 2030, Month: 5, Day: 1}, "2026-03-04", "2026-05-01", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			now, err := time.Parse(time.DateOnly, c.now)
			if err != nil {
				t.Fatal(err)
			}
			at, years := c.day.Next(now.Add(23 * time.Hour))
			if got := at.Format(time.DateOnly); got != c.at || years != c.years {
				t.Errorf("%s, %d years, want %s, %d", got, years, c.at, c.years)
			}
		})
	}
}

func TestASectionIsTheLetterANameBeginsWith(t *testing.T) {
	for sort, want := range map[string]string{"ada lovelace": "A", "ørsted": "Ø", "3m": "#", "": "#", "中村": "#"} {
		if got := (Summary{Sort: sort}).Section(); got != want {
			t.Errorf("%q is under %q, want %q", sort, got, want)
		}
	}
}

func TestAnUntitledNameHasTheWordsItIsListedBy(t *testing.T) {
	for _, tt := range []struct{ name, sort, want string }{
		{"Dr. Nora Castellanos", "nora castellanos", "Nora Castellanos"},
		{"Prof. Dr. Søren Ørsted", "soren orsted", "Søren Ørsted"},
		{"Ada Lovelace", "ada lovelace", "Ada Lovelace"},
		{"Dr. Nora Castellanos", "dr. nora castellanos", "Dr. Nora Castellanos"},
		{"Sam Stranger", "", "Sam Stranger"},
	} {
		if got := (Summary{Name: tt.name, Sort: tt.sort}).Untitled(); got != tt.want {
			t.Errorf("%q, listed by %q, is %q without titles, want %q", tt.name, tt.sort, got, tt.want)
		}
	}
}
