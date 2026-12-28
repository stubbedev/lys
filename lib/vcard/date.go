package vcard

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
)

// Date is a day a card remembers: each part zero for not known, the year most
// often; or Text, what a card says that is no date.
type Date struct {
	Year  int
	Month time.Month
	Day   int
	Text  string
}

// IsZero reports no date at all.
func (d Date) IsZero() bool { return d == Date{} }

// String is the date as ISO 8601 has it, --04-12 for one of no year.
func (d Date) String() string { return d.format("-") }

func (d Date) format(sep string) string {
	switch {
	case d.Text != "":
		return d.Text
	case d.Year == 0 && d.Month == 0:
		return fmt.Sprintf("---%02d", d.Day)
	case d.Year == 0 && d.Day == 0:
		return fmt.Sprintf("--%02d", int(d.Month))
	case d.Year == 0:
		return fmt.Sprintf("--%02d%s%02d", int(d.Month), sep, d.Day)
	case d.Month == 0:
		return fmt.Sprintf("%04d", d.Year)
	case d.Day == 0:
		return fmt.Sprintf("%04d-%02d", d.Year, int(d.Month))
	}
	return fmt.Sprintf("%04d%s%02d%s%02d", d.Year, sep, int(d.Month), sep, d.Day)
}

// valid reports a date that a calendar has.
func (d Date) valid() bool {
	if d.Text != "" {
		return d == Date{Text: d.Text}
	}
	year := d.Year
	if year == 0 {
		year = noYear
	}
	if d.Year < 0 || d.Year > 9999 || d.Month < 0 || d.Month > time.December || d.Day < 0 || d.Year != 0 && d.Month == 0 && d.Day != 0 {
		return false
	}
	if d.Month == 0 {
		return d.Day <= 31
	}
	return d.Day <= time.Date(year, d.Month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// dateLayouts are how a date is written, each digit's part by its letter: basic
// before extended, a full one before one that lacks a part.
func dateLayouts() [9]string {
	return [...]string{"YYYYMMDD", "YYYY-MM-DD", "--MMDD", "--MM-DD", "---DD", "YYYY-MM", "YYYYMM", "--MM", "YYYY"}
}

// parseDate reads a date, a time of day after it left out.
func parseDate(v string) (Date, bool) {
	v = strings.TrimSpace(v)
	if day, _, ok := strings.Cut(v, "T"); ok {
		v = day
	}
	for _, layout := range dateLayouts() {
		if d, ok := parseLayout(v, layout); ok && !d.IsZero() && d.valid() {
			return d, true
		}
	}
	return Date{}, false
}

func parseLayout(v, layout string) (Date, bool) {
	if len(v) != len(layout) {
		return Date{}, false
	}
	var d Date
	for i := range len(v) {
		digit := int(v[i]) - '0'
		if layout[i] == '-' {
			if v[i] != '-' {
				return Date{}, false
			}
			continue
		}
		if digit < 0 || digit > 9 {
			return Date{}, false
		}
		switch layout[i] {
		case 'Y':
			d.Year = d.Year*10 + digit
		case 'M':
			d.Month = d.Month*10 + time.Month(digit)
		case 'D':
			d.Day = d.Day*10 + digit
		}
	}
	return d, true
}

func dateOf(l contentline.Line) Date {
	text := strings.TrimSpace(contentline.Text(l.Value))
	d, ok := parseDate(text)
	if !ok || strings.EqualFold(l.Param(contentline.ParamValue), valueText) {
		return Date{Text: text}
	}
	if omitted, ok := parseLayout(l.Param(paramOmitYear), "YYYY"); ok && omitted.Year == d.Year {
		d.Year = 0
	}
	return d
}

// line is the date as l says it, in version.
func (d Date) line(l contentline.Line, version Version) contentline.Line {
	l = l.WithParam(contentline.ParamValue).WithParam(paramOmitYear)
	switch {
	case d.Text != "":
		l.Value = contentline.Escape(d.Text)
		return l.WithParam(contentline.ParamValue, valueText)
	case version == V4:
		l.Value = d.format("")
	case d.Year == 0 && d.Month != 0 && d.Day != 0:
		d.Year = noYear
		l.Value = d.String()
		return l.WithParam(paramOmitYear, strconv.Itoa(noYear))
	default:
		l.Value = d.String()
	}
	return l
}
