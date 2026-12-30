// Package strftime formats lys-shell's strftime-style format strings.
// The clock and other time-bearing modules take user formats in
// strftime syntax; Go layouts are never user-facing.
package strftime

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Layout is a compiled strftime format: validated once at load, then
// formatted per tick without re-parsing.
type Layout struct {
	src string
}

// Compile validates a strftime format. Unsupported or dangling
// specifiers are errors — a bad format fails at load instead of
// rendering garbage at runtime.
func Compile(format string) (*Layout, error) {
	for _, spec := range specs(format) {
		_, inLayouts := layouts[spec]
		_, inCustom := custom[spec]
		_, inNamed := named[spec]
		if !inLayouts && !inCustom && !inNamed {
			return nil, fmt.Errorf("strftime: unsupported specifier %q in %q", "%"+string(spec), format)
		}
	}
	return &Layout{src: format}, nil
}

// MustCompile is Compile for a format fixed in the source, panicking
// when it is invalid.
func MustCompile(format string) *Layout {
	l, err := Compile(format)
	if err != nil {
		panic(err)
	}
	return l
}

// Resolution is how often the rendered text can change: a second with
// a seconds field in the format, otherwise a minute.
func (l *Layout) Resolution() time.Duration {
	for _, spec := range specs(l.src) {
		if spec == 'S' || spec == 'T' || spec == 's' {
			return time.Second
		}
	}
	return time.Minute
}

// TwelveHour reports whether the format shows the hours of a 12-hour clock or
// the period of one.
func (l *Layout) TwelveHour() bool {
	return slices.ContainsFunc(specs(l.src), func(spec byte) bool { return spec == 'I' || spec == 'p' })
}

var (
	twelveHourTime     = MustCompile("%-I:%M %p")
	twentyFourHourTime = MustCompile("%H:%M")
)

// HourAndMinute is a time of day on a 12-hour or a 24-hour clock: "3:07 PM" or
// "15:07".
func HourAndMinute(twelveHour bool) *Layout {
	if twelveHour {
		return twelveHourTime
	}
	return twentyFourHourTime
}

// String returns the source format.
func (l *Layout) String() string { return l.src }

// Format renders t through the compiled format with English names.
func (l *Layout) Format(t time.Time) string { return l.FormatIn(t, English) }

// Names are the weekday and month names %A, %a, %B and %b render,
// indexed by time.Weekday and by time.Month minus one, and the periods
// %p renders before and after noon.
type Names struct {
	Weekdays, ShortWeekdays [7]string
	Months, ShortMonths     [12]string
	AM, PM                  string
}

// English is the C locale's names.
var English = Names{
	Weekdays:      [7]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"},
	ShortWeekdays: [7]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"},
	Months:        [12]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
	ShortMonths:   [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	AM:            "AM",
	PM:            "PM",
}

// FormatIn renders t through the compiled format with the given names.
// Literal text passes through unchanged; "%%" renders a single percent
// sign. A chrono padding flag between the percent and the specifier
// re-pads numeric fields: "-" drops the padding (%-d is "5"), "_" pads
// with spaces, "0" with zeros; on text fields the flag changes nothing,
// as in chrono.
func (l *Layout) FormatIn(t time.Time, names Names) string {
	var b strings.Builder
	for i := 0; i < len(l.src); {
		c := l.src[i]
		if c != '%' {
			b.WriteByte(c)
			i++
			continue
		}
		flag, spec, n := directive(l.src[i:])
		if n == 0 {
			// A dangling percent (or percent-flag) at the end.
			b.WriteString(l.src[i:])
			break
		}
		i += n
		if spec == '%' {
			b.WriteByte('%')
			continue
		}
		b.WriteString(pad(render(spec, t, names), spec, flag))
	}
	return b.String()
}

// render formats one validated specifier.
func render(spec byte, t time.Time, names Names) string {
	if name, ok := named[spec]; ok {
		return name(names, t)
	}
	if goLayout, ok := layouts[spec]; ok {
		return t.Format(goLayout)
	}
	return custom[spec](t)
}

// directive splits "%[flag]spec" at the head of s: the flag byte (0
// when absent), the specifier, and the bytes consumed (0 when s ends
// before a specifier).
func directive(s string) (flag, spec byte, n int) {
	i := 1
	if i < len(s) && isFlag(s[i]) {
		flag = s[i]
		i++
	}
	if i >= len(s) {
		return 0, 0, 0
	}
	return flag, s[i], i + 1
}

// isFlag reports whether c is a chrono padding flag.
func isFlag(c byte) bool { return c == '-' || c == '_' || c == '0' }

// numericWidth is the padded width of the numeric specifiers the
// padding flags act on.
var numericWidth = map[byte]int{
	'd': 2, 'e': 2, 'm': 2, 'y': 2,
	'H': 2, 'I': 2, 'M': 2, 'S': 2,
	'j': 3,
}

// pad applies a padding flag to one rendered field.
func pad(field string, spec, flag byte) string {
	width, numeric := numericWidth[spec]
	if flag == 0 || !numeric {
		return field
	}
	digits := strings.TrimLeft(field, "0 ")
	if digits == "" {
		digits = "0"
	}
	switch flag {
	case '-':
		return digits
	case '_':
		return strings.Repeat(" ", max(0, width-len(digits))) + digits
	default: // '0'
		return strings.Repeat("0", max(0, width-len(digits))) + digits
	}
}

// specs lists the specifier bytes in a format, in order; padding flags
// are skipped.
func specs(format string) []byte {
	var out []byte
	for i := 0; i < len(format); {
		if format[i] != '%' {
			i++
			continue
		}
		_, spec, n := directive(format[i:])
		if n == 0 {
			break
		}
		if spec != '%' {
			out = append(out, spec)
		}
		i += n
	}
	return out
}

// layouts maps specifiers with a direct Go time layout. Everything
// without one lives in custom.
var layouts = map[byte]string{
	'Y': "2006",
	'y': "06",
	'm': "01",
	'd': "02",
	'e': "_2",
	'H': "15",
	'I': "03",
	'M': "04",
	'S': "05",
	'Z': "MST",
	'z': "-0700",
}

// named maps the specifiers that render a weekday, month or period name.
var named = map[byte]func(Names, time.Time) string{
	'a': func(n Names, t time.Time) string { return n.ShortWeekdays[t.Weekday()] },
	'A': func(n Names, t time.Time) string { return n.Weekdays[t.Weekday()] },
	'b': func(n Names, t time.Time) string { return n.ShortMonths[t.Month()-1] },
	'B': func(n Names, t time.Time) string { return n.Months[t.Month()-1] },
	'p': func(n Names, t time.Time) string {
		if t.Hour() < 12 {
			return n.AM
		}
		return n.PM
	},
}

// custom maps specifiers needing arithmetic beyond a Go layout.
var custom = map[byte]func(time.Time) string{
	'j': func(t time.Time) string { return fmt.Sprintf("%03d", t.YearDay()) },
	'Z': func(t time.Time) string { return t.Format("MST") },
	'u': func(t time.Time) string {
		if wd := int(t.Weekday()); wd == 0 {
			return "7"
		} else {
			return strconv.Itoa(wd)
		}
	},
	'w': func(t time.Time) string { return strconv.Itoa(int(t.Weekday())) },
	'F': func(t time.Time) string { return t.Format(time.DateOnly) },
	'T': func(t time.Time) string { return t.Format(time.TimeOnly) },
	's': func(t time.Time) string { return strconv.FormatInt(t.Unix(), 10) },
}
