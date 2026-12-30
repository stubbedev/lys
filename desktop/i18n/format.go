package i18n

import (
	"fmt"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	nbsp       = "\u00a0"
	narrowNBSP = "\u202f"
)

type dateOrder int

const (
	monthDayYear dateOrder = iota
	dayMonthYear
)

type byteUnits [7]string

type unitSystems struct{ binary, decimal byteUnits }

var (
	byteUnitSystems = unitSystems{
		binary:  byteUnits{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"},
		decimal: byteUnits{"B", "kB", "MB", "GB", "TB", "PB", "EB"},
	}
	octetUnitSystems = unitSystems{
		binary:  byteUnits{"o", "Kio", "Mio", "Gio", "Tio", "Pio", "Eio"},
		decimal: byteUnits{"o", "ko", "Mo", "Go", "To", "Po", "Eo"},
	}
	amPMMarkers = [2]string{"AM", "PM"}
)

type localeFormats struct {
	decimal, group    string
	minimumGrouping   int
	units             unitSystems
	unitSpace         string
	order             dateOrder
	dateSeparator     string
	padDate           bool
	hour12            bool
	padHour           bool
	dateTimeSeparator string
	medium            mediumDate
	weekdayDate       weekdayDate
}

// mediumDate is CLDR's medium date pattern: day and month in order,
// the month by its abbreviated name (or its two digits, where the
// pattern is numeric), each followed by its separator, then the year.
type mediumDate struct {
	order      dateOrder
	months     [12]string
	padDay     bool
	separators [2]string
}

// weekdayDate is CLDR's medium date led by the weekday's full name:
// the name, its separator, then the date, whose own separators can
// differ from the plain medium date's ("sábado, 7 de nov de 2026" in
// es, where the medium date reads "7 nov 2026").
type weekdayDate struct {
	weekdays  [7]string
	separator string
	date      mediumDate
	// short is how many letters of a weekday's name its short form keeps,
	// and shortEnd what ends that.
	short    int
	shortEnd string
}

func formatsFor(catalogue LangID) (localeFormats, error) {
	switch catalogue.String() {
	case "en-US":
		medium := mediumDate{
			order:      monthDayYear,
			months:     [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
			separators: [2]string{" ", ", "},
		}
		return localeFormats{
			decimal: ".", group: ",", minimumGrouping: 1, units: byteUnitSystems, unitSpace: " ",
			order: monthDayYear, dateSeparator: "/", hour12: true, dateTimeSeparator: ", ",
			medium: medium,
			weekdayDate: weekdayDate{
				weekdays:  [7]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"},
				separator: ", ",
				date:      medium,
				short:     3,
			},
		}, nil
	case "de":
		medium := mediumDate{
			order:      dayMonthYear,
			months:     [12]string{"01", "02", "03", "04", "05", "06", "07", "08", "09", "10", "11", "12"},
			padDay:     true,
			separators: [2]string{".", "."},
		}
		return localeFormats{
			decimal: ",", group: ".", minimumGrouping: 1, units: byteUnitSystems, unitSpace: " ",
			order: dayMonthYear, dateSeparator: ".", padHour: true, dateTimeSeparator: ", ",
			medium: medium,
			weekdayDate: weekdayDate{
				weekdays:  [7]string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"},
				separator: ", ",
				date:      medium,
				short:     2,
			},
		}, nil
	case "es":
		medium := mediumDate{
			order:      dayMonthYear,
			months:     [12]string{"ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sept", "oct", "nov", "dic"},
			separators: [2]string{" ", " "},
		}
		weekdayMedium := medium
		weekdayMedium.separators = [2]string{" de ", " de "}
		return localeFormats{
			decimal: ",", group: ".", minimumGrouping: 2, units: byteUnitSystems, unitSpace: " ",
			order: dayMonthYear, dateSeparator: "/", dateTimeSeparator: ", ",
			medium: medium,
			weekdayDate: weekdayDate{
				weekdays:  [7]string{"domingo", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado"},
				separator: ", ",
				date:      weekdayMedium,
				short:     3,
			},
		}, nil
	case "fr":
		medium := mediumDate{
			order:      dayMonthYear,
			months:     [12]string{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."},
			separators: [2]string{" ", " "},
		}
		return localeFormats{
			decimal: ",", group: narrowNBSP, minimumGrouping: 1, units: octetUnitSystems, unitSpace: narrowNBSP,
			order: dayMonthYear, dateSeparator: "/", padDate: true, padHour: true, dateTimeSeparator: " ",
			medium: medium,
			weekdayDate: weekdayDate{
				weekdays:  [7]string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"},
				separator: " ",
				date:      medium,
				short:     3,
				shortEnd:  ".",
			},
		}, nil
	case "it":
		medium := mediumDate{
			order:      dayMonthYear,
			months:     [12]string{"gen", "feb", "mar", "apr", "mag", "giu", "lug", "ago", "set", "ott", "nov", "dic"},
			separators: [2]string{" ", " "},
		}
		return localeFormats{
			decimal: ",", group: ".", minimumGrouping: 2, units: byteUnitSystems, unitSpace: " ",
			order: dayMonthYear, dateSeparator: "/", padDate: true, padHour: true, dateTimeSeparator: ", ",
			medium: medium,
			weekdayDate: weekdayDate{
				weekdays:  [7]string{"domenica", "lunedì", "martedì", "mercoledì", "giovedì", "venerdì", "sabato"},
				separator: " ",
				date:      medium,
				short:     3,
			},
		}, nil
	case "nl":
		medium := mediumDate{
			order:      dayMonthYear,
			months:     [12]string{"jan", "feb", "mrt", "apr", "mei", "jun", "jul", "aug", "sep", "okt", "nov", "dec"},
			separators: [2]string{" ", " "},
		}
		return localeFormats{
			decimal: ",", group: ".", minimumGrouping: 1, units: byteUnitSystems, unitSpace: " ",
			order: dayMonthYear, dateSeparator: "-", padHour: true, dateTimeSeparator: ", ",
			medium: medium,
			weekdayDate: weekdayDate{
				weekdays:  [7]string{"zondag", "maandag", "dinsdag", "woensdag", "donderdag", "vrijdag", "zaterdag"},
				separator: " ",
				date:      medium,
				short:     2,
			},
		}, nil
	case "pt":
		medium := mediumDate{
			order:      dayMonthYear,
			months:     [12]string{"01", "02", "03", "04", "05", "06", "07", "08", "09", "10", "11", "12"},
			padDay:     true,
			separators: [2]string{"/", "/"},
		}
		return localeFormats{
			decimal: ",", group: nbsp, minimumGrouping: 2, units: byteUnitSystems, unitSpace: " ",
			order: dayMonthYear, dateSeparator: "/", padDate: true, padHour: true, dateTimeSeparator: ", ",
			medium: medium,
			weekdayDate: weekdayDate{
				weekdays:  [7]string{"domingo", "segunda-feira", "terça-feira", "quarta-feira", "quinta-feira", "sexta-feira", "sábado"},
				separator: ", ",
				date:      medium,
				short:     3,
				shortEnd:  ".",
			},
		}, nil
	}
	return localeFormats{}, fmt.Errorf("i18n: catalogue %s has no number and date formats", catalogue)
}

func (f localeFormats) localize(ascii string) string {
	sign, digits := "", ascii
	if rest, ok := strings.CutPrefix(ascii, "-"); ok {
		sign, digits = "-", rest
	}
	whole, fraction, hasFraction := strings.Cut(digits, ".")
	var b strings.Builder
	b.WriteString(sign)
	grouped := len(whole) >= 3+f.minimumGrouping
	for i := range len(whole) {
		if grouped && i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteString(f.group)
		}
		b.WriteByte(whole[i])
	}
	if hasFraction {
		b.WriteString(f.decimal)
		b.WriteString(fraction)
	}
	return b.String()
}

func pad2(n int, pad bool) string {
	if pad && n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// arrange puts a date's day and month in the order's sequence.
func (o dateOrder) arrange(day, month string) (first, second string) {
	if o == monthDayYear {
		return month, day
	}
	return day, month
}

func (f localeFormats) date(t time.Time) string {
	first, second := f.order.arrange(pad2(t.Day(), f.padDate), pad2(int(t.Month()), f.padDate))
	return first + f.dateSeparator + second + f.dateSeparator + strconv.Itoa(t.Year())
}

func (m mediumDate) format(t time.Time) string {
	first, second := m.order.arrange(pad2(t.Day(), m.padDay), m.months[t.Month()-time.January])
	return first + m.separators[0] + second + m.separators[1] + strconv.Itoa(t.Year())
}

// withoutYear is the pattern up to its year, with what ends an ordinal.
func (m mediumDate) withoutYear(t time.Time) string {
	first, second := m.order.arrange(pad2(t.Day(), m.padDay), m.months[t.Month()-time.January])
	return strings.TrimRight(first+m.separators[0]+second+m.separators[1], " ,/")
}

func (w weekdayDate) shortWeekday(t time.Time) string {
	return string([]rune(w.weekdays[t.Weekday()])[:w.short]) + w.shortEnd
}

func (w weekdayDate) format(t time.Time) string {
	return w.weekdays[t.Weekday()] + w.separator + w.date.format(t)
}

func (f localeFormats) time(t time.Time) string {
	minutes := pad2(t.Minute(), true)
	if !f.hour12 {
		return pad2(t.Hour(), f.padHour) + ":" + minutes
	}
	hour := t.Hour() % 12
	if hour == 0 {
		hour = 12
	}
	return pad2(hour, f.padHour) + ":" + minutes + narrowNBSP + amPMMarkers[t.Hour()/12]
}

func (l *Loader) formats() localeFormats { return l.bundles[0].formats }

// Integer is n in the negotiated locale's digits: "10,000" in en-US,
// "10.000" in de, "10 000" (narrow no-break space) in fr.
func (l *Loader) Integer(n int64) string {
	return l.formats().localize(strconv.FormatInt(n, 10))
}

// Decimal is x rounded to at most maxFraction decimals, trailing
// zeros dropped, in the locale's decimal and grouping separators:
// "1,234.5" in en-US, "1.234,5" in de, "1 234,5" (narrow no-break
// space) in fr, "1234,5" in es, whose groups start at five digits.
func (l *Loader) Decimal(x float64, maxFraction int) string {
	s := strconv.FormatFloat(x, 'f', maxFraction, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return l.formats().localize(s)
}

// FixedDecimal is x exactly, rounded to fraction decimals and keeping
// their trailing zeros, in the locale's separators: "1,234.50" in
// en-US, "1.234,50" in de. Money is shown so.
func (l *Loader) FixedDecimal(x *big.Rat, fraction int) string {
	return l.formats().localize(x.FloatString(fraction))
}

// byteSize is n in powers of base named by units, with one decimal,
// plain bytes below base. A size that would round up to base steps to
// the next unit, so 1,048,575 bytes are "1.0 MiB", never "1024.0 KiB".
func (f localeFormats) byteSize(n, base uint64, units byteUnits) string {
	if n < base {
		return f.withUnit(f.localize(strconv.FormatUint(n, 10)), units[0])
	}
	size, unit := float64(n), 0
	for unit < len(units)-1 && math.Round(size*10)/10 >= float64(base) {
		size /= float64(base)
		unit++
	}
	return f.withUnit(f.localize(strconv.FormatFloat(size, 'f', 1, 64)), units[unit])
}

func (f localeFormats) withUnit(number, unit string) string { return number + f.unitSpace + unit }

// WithUnit is number, already in the locale's digits, followed by
// unit, spaced from it as the locale spaces a unit: "3.1 mi" in en-US,
// "3,1 mi" (no-break space) in fr.
func (l *Loader) WithUnit(number, unit string) string { return l.formats().withUnit(number, unit) }

// ByteSize is a byte count in binary (1024-based) units with one
// decimal, plain bytes below a kibibyte: "1.5 KiB" in en-US, "1,5 KiB"
// in de, "1,5 Kio" in fr. Memory and files are measured so.
func (l *Loader) ByteSize(n uint64) string {
	f := l.formats()
	return f.byteSize(n, 1024, f.units.binary)
}

// DecimalByteSize is a byte count in decimal (1000-based) units with
// one decimal, plain bytes below a kilobyte: "500.1 GB" in en-US,
// "500,1 GB" in de, "500,1 Go" in fr. Drives are sold so.
func (l *Loader) DecimalByteSize(n uint64) string {
	f := l.formats()
	return f.byteSize(n, 1000, f.units.decimal)
}

// Time is t's hour and minute in t's location, in the locale's hour
// cycle: "5:06 AM" in en-US, "05:06" in de and fr.
func (l *Loader) Time(t time.Time) string { return l.formats().time(t) }

// Date is t's day in t's location, in the locale's CLDR medium date
// pattern, which names the month where the locale does so a day and a
// month never read the wrong way round: "Nov 7, 2026" in en-US,
// "07.11.2026" in de, "7 nov. 2026" in fr, "07/11/2026" in pt (pt-PT).
func (l *Loader) Date(t time.Time) string { return l.formats().medium.format(t) }

// weekDays is how many days, today with them, go by the name of their weekday.
const weekDays = 7

// RecentDays are when today began, and the first day of the last week.
func RecentDays(now time.Time) (today, week time.Time) {
	y, mo, d := now.Date()
	today = time.Date(y, mo, d, 0, 0, 0, 0, now.Location())
	return today, today.AddDate(0, 0, 1-weekDays)
}

// Recent writes when something was: today by its time, in the last week by the
// weekday, and else by the date.
func (l *Loader) Recent(t, now time.Time) string {
	return l.recent(t, now, l.Weekday, l.Date)
}

// RecentShort is Recent where there is little room: the weekday shortened, and
// the year only when it is not this one.
func (l *Loader) RecentShort(t, now time.Time) string {
	f := l.formats()
	return l.recent(t, now, f.weekdayDate.shortWeekday, func(t time.Time) string {
		if t.Year() == now.Year() {
			return f.medium.withoutYear(t)
		}
		return f.medium.format(t)
	})
}

func (l *Loader) recent(t, now time.Time, weekday, date func(time.Time) string) string {
	today, week := RecentDays(now)
	switch {
	case !t.Before(today) && t.Before(today.AddDate(0, 0, 1)):
		return l.Time(t)
	case !t.Before(week) && t.Before(today):
		return weekday(t)
	}
	return date(t)
}

// WeekdayDate is t's day in t's location, named by its weekday and the
// locale's CLDR medium date, joined as the locale's pattern joins them:
// "Saturday, Nov 7, 2026" in en-US, "Samstag, 07.11.2026" in de,
// "sábado, 7 de nov de 2026" in es, "samedi 7 nov. 2026" in fr.
func (l *Loader) WeekdayDate(t time.Time) string { return l.formats().weekdayDate.format(t) }

// WeekdayDateTime is t's WeekdayDate and its Time, in t's location,
// joined as the locale's DateTime joins a date and a time: "Saturday,
// Nov 7, 2026, 5:06 AM" in en-US, "Samstag, 07.11.2026, 05:06" in de,
// "samedi 7 nov. 2026 05:06" in fr.
func (l *Loader) WeekdayDateTime(t time.Time) string {
	f := l.formats()
	return f.weekdayDate.format(t) + f.dateTimeSeparator + f.time(t)
}

// Weekday is the full name of t's weekday in t's location, as the
// locale's WeekdayDate names it: "Saturday" in en-US, "Samstag" in de,
// "sábado" in es.
func (l *Loader) Weekday(t time.Time) string { return l.formats().weekdayDate.weekdays[t.Weekday()] }

// DateTime is t's numeric date and its time, in t's location:
// "3/4/2026, 5:06 AM" in en-US, "4.3.2026, 05:06" in de, "04/03/2026
// 05:06" in fr.
func (l *Loader) DateTime(t time.Time) string {
	f := l.formats()
	return f.date(t) + f.dateTimeSeparator + f.time(t)
}

// Detail is the line that tells more of what a title names: its parts, set
// apart, without the empty ones.
func Detail(parts ...string) string {
	said := func(part string) bool { return part != "" }
	if i := slices.IndexFunc(parts, said); i >= 0 && !slices.ContainsFunc(parts[i+1:], said) {
		return parts[i]
	}
	var line strings.Builder
	for _, part := range parts {
		if part == "" {
			continue
		}
		if line.Len() > 0 {
			line.WriteString(" · ")
		}
		line.WriteString(part)
	}
	return line.String()
}

// Range is from one value to another, as a person reads it.
func Range(from, to string) string { return from + " – " + to }
