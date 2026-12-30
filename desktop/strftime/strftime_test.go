package strftime

import (
	"testing"
	"time"
)

var ref = time.Date(2026, 9, 29, 14, 5, 9, 0, time.UTC)

func TestFormatDocumentedSpecifiers(t *testing.T) {
	for _, tc := range []struct {
		format string
		want   string
	}{
		{"%Y-%m-%d %H:%M", "2026-09-29 14:05"},
		{"%a %b %d %I:%M %p", "Tue Sep 29 02:05 PM"},
		{"%A %B %e", "Tuesday September 29"},
		{"%H:%M:%S", "14:05:09"},
		{"%y", "26"},
		{"%j", "272"},
		{"%u", "2"},
		{"%w", "2"},
		{"%F", "2026-09-29"},
		{"%T", "14:05:09"},
		{"%z", "+0000"},
		{"100%% sure", "100% sure"},
		{"literal text only", "literal text only"},
		{"trailing percent %", "trailing percent %"},
	} {
		layout, err := Compile(tc.format)
		if err != nil {
			t.Errorf("Compile(%q): %v", tc.format, err)
			continue
		}
		if got := layout.Format(ref); got != tc.want {
			t.Errorf("Format(%q) = %q, want %q", tc.format, got, tc.want)
		}
	}
}

func TestFormatEpochSeconds(t *testing.T) {
	layout, err := Compile("%s")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := layout.Format(ref), "1790690709"; got != want {
		t.Errorf("%%s = %q, want %q", got, want)
	}
}

func TestCompileRejectsUnsupportedSpecifier(t *testing.T) {
	if _, err := Compile("%Q"); err == nil {
		t.Fatal("Compile(%Q): want error, got nil")
	}
}

func TestCompileRejectsEverySpecifierItFormats(t *testing.T) {
	// Guard against a format the compiler accepts but Format then
	// renders literally: every accepted specifier must have a handler.
	for spec := range layouts {
		if _, err := Compile("%" + string(spec)); err != nil {
			t.Errorf("specifier %q accepted by the layout table fails Compile: %v", string(spec), err)
		}
	}
	for spec := range custom {
		if _, err := Compile("%" + string(spec)); err != nil {
			t.Errorf("specifier %q accepted by the custom table fails Compile: %v", string(spec), err)
		}
	}
	for spec := range named {
		if _, err := Compile("%" + string(spec)); err != nil {
			t.Errorf("specifier %q accepted by the named table fails Compile: %v", string(spec), err)
		}
	}
}

// TestPaddingFlags pins chrono's padding modifiers, which the lock
// screen's default date format ("%A, %B %-d") depends on: "-" drops
// the padding, "_" pads with spaces, "0" with zeros, and text fields
// ignore the flag.
func TestPaddingFlags(t *testing.T) {
	early := time.Date(2026, 3, 5, 7, 4, 9, 0, time.UTC)
	for _, tc := range []struct {
		format string
		want   string
	}{
		{"%A, %B %-d", "Thursday, March 5"},
		{"%-m/%-d %-H:%M", "3/5 7:04"},
		{"%_d|%_H", " 5| 7"},
		{"%0e", "05"},
		{"%-j", "64"},
		{"%-M", "4"},
		{"%-A", "Thursday"},
		{"%-%", "%"},
		{"%d", "05"},
	} {
		layout, err := Compile(tc.format)
		if err != nil {
			t.Errorf("Compile(%q): %v", tc.format, err)
			continue
		}
		if got := layout.Format(early); got != tc.want {
			t.Errorf("Format(%q) = %q, want %q", tc.format, got, tc.want)
		}
	}
	zero := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	layout, _ := Compile("%-H:%-M")
	if got := layout.Format(zero); got != "0:0" {
		t.Errorf("unpadded zero fields = %q, want 0:0", got)
	}
}

// TestPaddingFlagsStillValidate: a flag does not smuggle an
// unsupported specifier past Compile, and a dangling flag renders
// literally.
func TestPaddingFlagsStillValidate(t *testing.T) {
	if _, err := Compile("%-Q"); err == nil {
		t.Error("Compile(%-Q): want error, got nil")
	}
	layout, err := Compile("%H%-")
	if err != nil {
		t.Fatal(err)
	}
	if got := layout.Format(ref); got != "14%-" {
		t.Errorf("dangling flag renders = %q, want 14%%-", got)
	}
}

func TestFormatPreservesLiteralPercentAtEnd(t *testing.T) {
	layout, err := Compile("%H%")
	if err != nil {
		t.Fatal(err)
	}
	if got := layout.Format(ref); got != "14%" {
		t.Errorf("dangling %% renders = %q, want 14%%", got)
	}
}

func TestResolutionFollowsTheSecondsFields(t *testing.T) {
	for format, want := range map[string]time.Duration{
		"%H:%M":          time.Minute,
		"%Y-%m-%d %H:%M": time.Minute,
		"%A %%S":         time.Minute,
		"%H:%M:%S":       time.Second,
		"%T":             time.Second,
		"%s":             time.Second,
		"%-S":            time.Second,
	} {
		layout, err := Compile(format)
		if err != nil {
			t.Fatal(err)
		}
		if got := layout.Resolution(); got != want {
			t.Errorf("%q: resolution %v, want %v", format, got, want)
		}
	}
}

func TestFormatInRendersTheGivenNames(t *testing.T) {
	names := English
	names.Weekdays[time.Tuesday], names.ShortWeekdays[time.Tuesday] = "mardi", "mar."
	names.Months[time.September-1], names.ShortMonths[time.September-1] = "septembre", "sept."
	layout, err := Compile("%A %-d %B, %a %b %Y")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := layout.FormatIn(ref, names), "mardi 29 septembre, mar. sept. 2026"; got != want {
		t.Errorf("FormatIn = %q, want %q", got, want)
	}
	if got, want := layout.Format(ref), "Tuesday 29 September, Tue Sep 2026"; got != want {
		t.Errorf("Format = %q, want %q", got, want)
	}
}

func TestFormatInRendersTheGivenPeriods(t *testing.T) {
	names := English
	names.AM, names.PM = "a. m.", "p. m."
	layout := MustCompile("%-I:%M %p")
	for _, tc := range []struct {
		at               time.Time
		given, inEnglish string
	}{
		{time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC), "12:00 a. m.", "12:00 AM"},
		{time.Date(2026, 9, 29, 11, 59, 0, 0, time.UTC), "11:59 a. m.", "11:59 AM"},
		{time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC), "12:00 p. m.", "12:00 PM"},
		{time.Date(2026, 9, 29, 23, 59, 0, 0, time.UTC), "11:59 p. m.", "11:59 PM"},
	} {
		if got := layout.FormatIn(tc.at, names); got != tc.given {
			t.Errorf("FormatIn(%v) = %q, want %q", tc.at, got, tc.given)
		}
		if got := layout.Format(tc.at); got != tc.inEnglish {
			t.Errorf("Format(%v) = %q, want %q", tc.at, got, tc.inEnglish)
		}
	}
}

func TestMustCompilePanicsOnAnUnsupportedSpecifier(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("MustCompile(%Q) did not panic")
		}
	}()
	MustCompile("%Q")
}

func TestAFormatWithAnHourOfTwelveOrAPeriodIsOfATwelveHourClock(t *testing.T) {
	for format, want := range map[string]bool{"%I:%M": true, "%-I:%M": true, "%H:%M %p": true, "%H:%M": false, "%a %d %b": false, "%%I": false} {
		if got := MustCompile(format).TwelveHour(); got != want {
			t.Errorf("%q is of a 12-hour clock: %v, want %v", format, got, want)
		}
	}
	at := time.Date(2026, time.March, 4, 15, 7, 0, 0, time.UTC)
	for twelve, want := range map[bool]string{true: "3:07 PM", false: "15:07"} {
		if got := HourAndMinute(twelve).Format(at); got != want {
			t.Errorf("on a 12-hour clock %v: %q, want %q", twelve, got, want)
		}
	}
}
