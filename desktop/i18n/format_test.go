package i18n

import (
	"math/big"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func shippedLoader(t *testing.T, requested ...string) *Loader {
	t.Helper()
	var ids []LangID
	for _, r := range requested {
		ids = append(ids, MustLangID(r))
	}
	l, err := Select(shippedAssets(1, 1), ids)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestIntegerGroupsDigitsByLocale(t *testing.T) {
	for _, c := range []struct {
		locale string
		n      int64
		want   string
	}{
		{"en-US", 10_000, "10,000"},
		{"en-US", 1_000, "1,000"},
		{"en-US", 999, "999"},
		{"en-US", -1_234_567, "-1,234,567"},
		{"de", 10_000, "10.000"},
		{"de", 1_000, "1.000"},
		{"fr", 10_000, "10 000"},
		{"fr", 1_234_567, "1 234 567"},
		{"es", 1_000, "1000"},
		{"es", 10_000, "10.000"},
		{"pt", 1_000, "1000"},
		{"pt", 10_000, "10 000"},
		{"it", 1_000, "1000"},
		{"it", 10_000, "10.000"},
		{"nl", 1_000, "1.000"},
		{"nl", 10_000, "10.000"},
	} {
		if got := shippedLoader(t, c.locale).Integer(c.n); got != c.want {
			t.Errorf("%s Integer(%d) = %q, want %q", c.locale, c.n, got, c.want)
		}
	}
}

func TestDecimalUsesTheLocalesSeparatorsAndDropsTrailingZeros(t *testing.T) {
	for _, c := range []struct {
		locale      string
		x           float64
		maxFraction int
		want        string
	}{
		{"en-US", 1234.5, 10, "1,234.5"},
		{"en-US", -1_234_567.125, 10, "-1,234,567.125"},
		{"en-US", 1.0 / 3.0, 10, "0.3333333333"},
		{"en-US", 2.5, 10, "2.5"},
		{"en-US", 42, 10, "42"},
		{"en-US", 1000, 10, "1,000"},
		{"en-US", 0.1 + 0.2, 10, "0.3"},
		{"en-US", 2.75, 1, "2.8"},
		{"en-US", 2.75, 0, "3"},
		{"de", 1234.5, 10, "1.234,5"},
		{"de", 1.0 / 3.0, 10, "0,3333333333"},
		{"fr", 1234.5, 10, "1\u202f234,5"},
		{"fr", -1_234_567.125, 10, "-1\u202f234\u202f567,125"},
		{"es", 1234.5, 10, "1234,5"},
		{"es", 12345.5, 10, "12.345,5"},
		{"it", 1234.5, 10, "1234,5"},
		{"it", 12345.5, 10, "12.345,5"},
		{"nl", 1234.5, 10, "1.234,5"},
		{"pt", 1234.5, 10, "1234,5"},
		{"pt", 12345.5, 10, "12\u00a0345,5"},
	} {
		got := shippedLoader(t, c.locale).Decimal(c.x, c.maxFraction)
		if got != c.want {
			t.Errorf("%s Decimal(%v, %d) = %q, want %q", c.locale, c.x, c.maxFraction, got, c.want)
		}
		if c.locale != "en-US" && got == shippedLoader(t, "en-US").Decimal(c.x, c.maxFraction) && strings.ContainsAny(got, ".,") {
			t.Errorf("%s Decimal(%v, %d) = %q, the same as en-US's", c.locale, c.x, c.maxFraction, got)
		}
	}
}

func TestADecimalWholeNumberReadsAsTheIntegerDoes(t *testing.T) {
	for _, locale := range parseLangs(t, shipped) {
		l := shippedLoader(t, locale.String())
		for _, n := range []int64{0, 7, 1_000, 10_000, -1_234_567} {
			if d, i := l.Decimal(float64(n), 10), l.Integer(n); d != i {
				t.Errorf("%s Decimal(%d) = %q, Integer = %q", locale, n, d, i)
			}
		}
	}
}

func TestFixedDecimalKeepsItsDigitsExactly(t *testing.T) {
	rat := func(s string) *big.Rat {
		t.Helper()
		r, ok := new(big.Rat).SetString(s)
		if !ok {
			t.Fatalf("%q is not a decimal", s)
		}
		return r
	}
	for _, c := range []struct {
		locale   string
		x        string
		fraction int
		want     string
	}{
		{"en-US", "92.4", 2, "92.40"},
		{"en-US", "162310001.62", 2, "162,310,001.62"},
		{"en-US", "12345678901234567.89", 2, "12,345,678,901,234,567.89"},
		{"en-US", "0.000059", 6, "0.000059"},
		{"en-US", "7", 0, "7"},
		{"de", "162310001.62", 2, "162.310.001,62"},
		{"de", "92.4", 2, "92,40"},
		{"fr", "1234.5", 2, "1\u202f234,50"},
		{"es", "1234.5", 2, "1234,50"},
	} {
		if got := shippedLoader(t, c.locale).FixedDecimal(rat(c.x), c.fraction); got != c.want {
			t.Errorf("%s FixedDecimal(%s, %d) = %q, want %q", c.locale, c.x, c.fraction, got, c.want)
		}
	}
}

func TestByteSizeLocalizesNumberAndUnit(t *testing.T) {
	for _, c := range []struct {
		locale string
		n      uint64
		want   string
	}{
		{"en-US", 0, "0 B"},
		{"en-US", 512, "512 B"},
		{"en-US", 1023, "1,023 B"},
		{"en-US", 1024, "1.0 KiB"},
		{"en-US", 1536, "1.5 KiB"},
		{"en-US", 3 << 30, "3.0 GiB"},
		{"en-US", 1 << 63, "8.0 EiB"},
		{"de", 1536, "1,5 KiB"},
		{"de", 1023, "1.023 B"},
		{"de", 1500 << 20, "1,5 GiB"},
		{"fr", 512, "512 o"},
		{"fr", 1536, "1,5 Kio"},
		{"fr", 5 << 20, "5,0 Mio"},
		{"es", 1023, "1023 B"},
	} {
		if got := shippedLoader(t, c.locale).ByteSize(c.n); got != c.want {
			t.Errorf("%s ByteSize(%d) = %q, want %q", c.locale, c.n, got, c.want)
		}
	}
}

func TestAByteSizeAboutToRoundUpStepsToTheNextUnit(t *testing.T) {
	for _, c := range []struct {
		n    uint64
		want string
	}{
		{1<<20 - 1, "1.0 MiB"},
		{1<<20 - 60, "1,023.9 KiB"},
		{1<<30 - 1, "1.0 GiB"},
	} {
		if got := shippedLoader(t, "en-US").ByteSize(c.n); got != c.want {
			t.Errorf("ByteSize(%d) = %q, want %q", c.n, got, c.want)
		}
	}
}

func TestDecimalByteSizeCountsInThousandsAndLocalizes(t *testing.T) {
	for _, c := range []struct {
		locale string
		n      uint64
		want   string
	}{
		{"en-US", 0, "0 B"},
		{"en-US", 999, "999 B"},
		{"en-US", 1000, "1.0 kB"},
		{"en-US", 1024, "1.0 kB"},
		{"en-US", 1500, "1.5 kB"},
		{"en-US", 999_999, "1.0 MB"},
		{"en-US", 16_000_000_000, "16.0 GB"},
		{"en-US", 500_107_862_016, "500.1 GB"},
		{"en-US", 2_000_000_000_000, "2.0 TB"},
		{"en-US", 1 << 63, "9.2 EB"},
		{"de", 500_107_862_016, "500,1 GB"},
		{"de", 999, "999 B"},
		{"fr", 500_107_862_016, "500,1\u202fGo"},
		{"fr", 1500, "1,5\u202fko"},
		{"fr", 512, "512\u202fo"},
		{"nl", 4_700_000_000, "4,7 GB"},
	} {
		if got := shippedLoader(t, c.locale).DecimalByteSize(c.n); got != c.want {
			t.Errorf("%s DecimalByteSize(%d) = %q, want %q", c.locale, c.n, got, c.want)
		}
	}
}

func TestBinaryAndDecimalSizesDisagreeAboveAThousand(t *testing.T) {
	l := shippedLoader(t, "en-US")
	if binary, decimal := l.ByteSize(1_000_000), l.DecimalByteSize(1_000_000); binary != "976.6 KiB" || decimal != "1.0 MB" {
		t.Errorf("a million bytes = %q binary, %q decimal, want 976.6 KiB and 1.0 MB", binary, decimal)
	}
	if binary, decimal := l.ByteSize(999), l.DecimalByteSize(999); binary != decimal {
		t.Errorf("999 bytes = %q binary, %q decimal, want the same plain bytes", binary, decimal)
	}
}

func TestWithUnitSpacesTheUnitAsTheLocalesByteSizesDo(t *testing.T) {
	for _, c := range []struct {
		locale, want string
	}{
		{"en-US", "3.5 mi"},
		{"de", "3,5 mi"},
		{"fr", "3,5\u202fmi"},
		{"pt", "3,5 mi"},
	} {
		l := shippedLoader(t, c.locale)
		if got := l.WithUnit(l.Decimal(3.5, 1), "mi"); got != c.want {
			t.Errorf("%s WithUnit = %q, want %q", c.locale, got, c.want)
		}
		size := l.ByteSize(512)
		if got := l.WithUnit(l.Integer(512), size[len(size)-1:]); got != size {
			t.Errorf("%s WithUnit = %q, want the space ByteSize puts in %q", c.locale, got, size)
		}
	}
}

func TestDateTimeFollowsTheLocalePatterns(t *testing.T) {
	morning := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	evening := time.Date(2026, 11, 24, 17, 30, 0, 0, time.UTC)
	midnight := time.Date(2026, 1, 1, 0, 5, 0, 0, time.UTC)
	for _, c := range []struct {
		locale string
		at     time.Time
		want   string
	}{
		{"en-US", morning, "3/4/2026, 5:06 AM"},
		{"en-US", evening, "11/24/2026, 5:30 PM"},
		{"en-US", midnight, "1/1/2026, 12:05 AM"},
		{"de", morning, "4.3.2026, 05:06"},
		{"de", evening, "24.11.2026, 17:30"},
		{"fr", morning, "04/03/2026 05:06"},
		{"fr", evening, "24/11/2026 17:30"},
		{"es", morning, "4/3/2026, 5:06"},
		{"it", morning, "04/03/2026, 05:06"},
		{"nl", morning, "4-3-2026, 05:06"},
		{"pt", morning, "04/03/2026, 05:06"},
	} {
		if got := shippedLoader(t, c.locale).DateTime(c.at); got != c.want {
			t.Errorf("%s DateTime(%v) = %q, want %q", c.locale, c.at, got, c.want)
		}
	}
}

func TestDateIsTheLocalesMediumDate(t *testing.T) {
	early := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	late := time.Date(2026, 11, 24, 23, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		locale string
		at     time.Time
		want   string
	}{
		{"en-US", early, "Mar 4, 2026"},
		{"en-US", late, "Nov 24, 2026"},
		{"de", early, "04.03.2026"},
		{"de", late, "24.11.2026"},
		{"es", early, "4 mar 2026"},
		{"es", time.Date(2026, 9, 4, 0, 0, 0, 0, time.UTC), "4 sept 2026"},
		{"fr", early, "4 mars 2026"},
		{"fr", late, "24 nov. 2026"},
		{"it", early, "4 mar 2026"},
		{"it", time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC), "4 gen 2026"},
		{"nl", early, "4 mrt 2026"},
		{"pt", early, "04/03/2026"},
		{"pt", time.Date(2026, 11, 7, 0, 0, 0, 0, time.UTC), "07/11/2026"},
		{"pt", time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), "31/12/2026"},
	} {
		if got := shippedLoader(t, c.locale).Date(c.at); got != c.want {
			t.Errorf("%s Date(%v) = %q, want %q", c.locale, c.at, got, c.want)
		}
	}
}

func TestDateNamesEveryMonthApartAndKeepsTheTimesDay(t *testing.T) {
	for _, locale := range parseLangs(t, shipped) {
		l := shippedLoader(t, locale.String())
		seen := map[string]time.Month{}
		for m := time.January; m <= time.December; m++ {
			got := l.Date(time.Date(2026, m, 15, 12, 0, 0, 0, time.UTC))
			if prev, dup := seen[got]; dup {
				t.Errorf("%s: %s and %s both read %q", locale, prev, m, got)
			}
			seen[got] = m
			if !strings.Contains(got, "15") || !strings.Contains(got, "2026") {
				t.Errorf("%s: %s 15 reads %q, want its day and year", locale, m, got)
			}
		}
	}
	zone := time.FixedZone("UTC+9", 9*60*60)
	at := time.Date(2026, 3, 4, 20, 0, 0, 0, time.UTC).In(zone)
	if got := shippedLoader(t, "en-US").Date(at); got != "Mar 5, 2026" {
		t.Errorf("Date in UTC+9 = %q, want the zone's own day", got)
	}
}

func TestWeekdayDateJoinsTheWeekdayAsTheLocalesPatternDoes(t *testing.T) {
	saturday := time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)
	thursday := time.Date(2026, 9, 3, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		locale string
		at     time.Time
		want   string
	}{
		{"en-US", saturday, "Saturday, Nov 7, 2026"},
		{"en-US", thursday, "Thursday, Sep 3, 2026"},
		{"de", saturday, "Samstag, 07.11.2026"},
		{"de", thursday, "Donnerstag, 03.09.2026"},
		{"es", saturday, "sábado, 7 de nov de 2026"},
		{"es", thursday, "jueves, 3 de sept de 2026"},
		{"fr", saturday, "samedi 7 nov. 2026"},
		{"fr", thursday, "jeudi 3 sept. 2026"},
		{"it", saturday, "sabato 7 nov 2026"},
		{"it", thursday, "giovedì 3 set 2026"},
		{"nl", saturday, "zaterdag 7 nov 2026"},
		{"nl", thursday, "donderdag 3 sep 2026"},
		{"pt", saturday, "sábado, 07/11/2026"},
		{"pt", thursday, "quinta-feira, 03/09/2026"},
	} {
		if got := shippedLoader(t, c.locale).WeekdayDate(c.at); got != c.want {
			t.Errorf("%s WeekdayDate(%v) = %q, want %q", c.locale, c.at, got, c.want)
		}
	}
}

func TestWeekdayDateTimeJoinsTheTimeAsDateTimeDoes(t *testing.T) {
	at := time.Date(2026, 11, 7, 17, 6, 0, 0, time.UTC)
	for _, c := range []struct{ locale, want string }{
		{"en-US", "Saturday, Nov 7, 2026, 5:06\u202fPM"},
		{"de", "Samstag, 07.11.2026, 17:06"},
		{"es", "sábado, 7 de nov de 2026, 17:06"},
		{"fr", "samedi 7 nov. 2026 17:06"},
		{"it", "sabato 7 nov 2026, 17:06"},
		{"nl", "zaterdag 7 nov 2026, 17:06"},
		{"pt", "sábado, 07/11/2026, 17:06"},
	} {
		if got := shippedLoader(t, c.locale).WeekdayDateTime(at); got != c.want {
			t.Errorf("%s WeekdayDateTime(%v) = %q, want %q", c.locale, at, got, c.want)
		}
	}
	at9 := time.Date(2026, 11, 7, 23, 30, 0, 0, time.UTC).In(time.FixedZone("UTC+9", 9*60*60))
	if got := shippedLoader(t, "de").WeekdayDateTime(at9); got != "Sonntag, 08.11.2026, 08:30" {
		t.Errorf("WeekdayDateTime in UTC+9 = %q, want the zone's own day and hour", got)
	}
}

func TestWeekdayDateNamesEveryWeekdayApartAndKeepsTheTimesDay(t *testing.T) {
	for _, locale := range parseLangs(t, shipped) {
		l := shippedLoader(t, locale.String())
		seen := map[string]time.Weekday{}
		for day := 1; day <= 7; day++ {
			at := time.Date(2026, 11, day, 12, 0, 0, 0, time.UTC)
			got := l.WeekdayDate(at)
			name := strings.FieldsFunc(got, func(r rune) bool { return r == ' ' || r == ',' })[0]
			if prev, dup := seen[name]; dup {
				t.Errorf("%s: %s and %s are both named %q", locale, prev, at.Weekday(), name)
			}
			seen[name] = at.Weekday()
			if !strings.Contains(got, strconv.Itoa(day)) || !strings.Contains(got, "2026") {
				t.Errorf("%s: %s reads %q, want its day and year", locale, at.Weekday(), got)
			}
		}
	}
	zone := time.FixedZone("UTC+9", 9*60*60)
	at := time.Date(2026, 11, 6, 20, 0, 0, 0, time.UTC).In(zone)
	if got := shippedLoader(t, "en-US").WeekdayDate(at); got != "Saturday, Nov 7, 2026" {
		t.Errorf("WeekdayDate in UTC+9 = %q, want the zone's own day", got)
	}
}

func TestWeekdayIsTheNameWeekdayDateLeadsWith(t *testing.T) {
	for _, locale := range parseLangs(t, shipped) {
		l := shippedLoader(t, locale.String())
		seen := map[string]bool{}
		for day := 1; day <= 7; day++ {
			at := time.Date(2026, 11, day, 12, 0, 0, 0, time.UTC)
			name := l.Weekday(at)
			if name == "" || seen[name] || !strings.HasPrefix(l.WeekdayDate(at), name) {
				t.Errorf("%s: %s is named %q, want a name of its own leading %q", locale, at.Weekday(), name, l.WeekdayDate(at))
			}
			seen[name] = true
		}
	}
	zone := time.FixedZone("UTC+9", 9*60*60)
	at := time.Date(2026, 11, 6, 20, 0, 0, 0, time.UTC).In(zone)
	if got := shippedLoader(t, "en-US").Weekday(at); got != "Saturday" {
		t.Errorf("Weekday in UTC+9 = %q, want the zone's own Saturday", got)
	}
	if got := shippedLoader(t, "de").Weekday(at.In(time.UTC)); got != "Freitag" {
		t.Errorf("Weekday in UTC = %q, want Freitag", got)
	}
}

func TestTimeFollowsTheLocaleHourCycle(t *testing.T) {
	at := time.Date(2026, 3, 4, 17, 6, 0, 0, time.UTC)
	for locale, want := range map[string]string{"en-US": "5:06 PM", "de": "17:06", "fr": "17:06"} {
		if got := shippedLoader(t, locale).Time(at); got != want {
			t.Errorf("%s Time = %q, want %q", locale, got, want)
		}
	}
}

func TestDateTimeKeepsTheTimesLocation(t *testing.T) {
	zone := time.FixedZone("UTC+9", 9*60*60)
	at := time.Date(2026, 3, 4, 20, 0, 0, 0, time.UTC).In(zone)
	if got := shippedLoader(t, "de").DateTime(at); got != "5.3.2026, 05:00" {
		t.Errorf("DateTime in UTC+9 = %q, want the zone's own day and hour", got)
	}
}

func TestFormatsFollowTheMostPreferredCatalogue(t *testing.T) {
	if got := shippedLoader(t, "de-AT", "fr").Integer(10_000); got != "10.000" {
		t.Errorf("de-AT before fr formats %q, want de's", got)
	}
	if got := shippedLoader(t, "pt-BR").ByteSize(1536); got != "1,5 KiB" {
		t.Errorf("pt-BR formats %q, want pt's", got)
	}
}

func TestAnUnservedLocaleFormatsAsTheFallback(t *testing.T) {
	for _, requested := range [][]string{{"ja"}, nil} {
		l := shippedLoader(t, requested...)
		if got := l.Integer(10_000); got != "10,000" {
			t.Errorf("%v: Integer = %q, want en-US's", requested, got)
		}
		if got := l.ByteSize(1536); got != "1.5 KiB" {
			t.Errorf("%v: ByteSize = %q, want en-US's", requested, got)
		}
		if got := l.DecimalByteSize(1500); got != "1.5 kB" {
			t.Errorf("%v: DecimalByteSize = %q, want en-US's", requested, got)
		}
	}
}

func TestEveryCatalogueHasItsFormats(t *testing.T) {
	for _, locale := range parseLangs(t, shipped) {
		if _, err := formatsFor(locale); err != nil {
			t.Error(err)
		}
	}
	for _, unknown := range []string{"pt-BR", "de-AT", "en", "ja"} {
		_, err := formatsFor(MustLangID(unknown))
		if err == nil || !strings.Contains(err.Error(), unknown) {
			t.Errorf("%s: err = %v, want one naming it", unknown, err)
		}
	}
}

func TestADetailSetsItsPartsApartWithoutTheEmptyOnes(t *testing.T) {
	for _, tc := range []struct {
		parts []string
		want  string
	}{
		{nil, ""},
		{[]string{"", ""}, ""},
		{[]string{"PNG image"}, "PNG image"},
		{[]string{"PNG image", "", "64 × 32"}, "PNG image · 64 × 32"},
		{[]string{"", "a", "b", "c", ""}, "a · b · c"},
	} {
		given := slices.Clone(tc.parts)
		if got := Detail(tc.parts...); got != tc.want || !slices.Equal(tc.parts, given) {
			t.Errorf("%q: got %q and left %q, want %q", given, got, tc.parts, tc.want)
		}
	}
}

func TestARangeReadsFromOneValueToTheOther(t *testing.T) {
	if got := Range("09:00", "10:30"); got != "09:00 – 10:30" {
		t.Errorf("got %q", got)
	}
}

func TestDatesReadRelativeToTodayAndThisWeek(t *testing.T) {
	now := time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)
	at := func(d time.Duration) time.Time { return now.Add(d) }
	midnight := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	l := shippedLoader(t, "en-US")
	for _, tc := range []struct {
		name string
		t    time.Time
		want string
	}{
		{"this morning", at(-3 * time.Hour), l.Time(at(-3 * time.Hour))},
		{"just after midnight", midnight, l.Time(midnight)},
		{"yesterday", at(-24 * time.Hour), l.Weekday(at(-24 * time.Hour))},
		{"six days ago", at(-6 * 24 * time.Hour), l.Weekday(at(-6 * 24 * time.Hour))},
		{"a week ago", at(-7 * 24 * time.Hour), l.Date(at(-7 * 24 * time.Hour))},
		{"tomorrow", at(24 * time.Hour), l.Date(at(24 * time.Hour))},
	} {
		if got := l.Recent(tc.t, now); got != tc.want {
			t.Errorf("%s reads %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestAShortDateLeavesOutTheYearThatItIs(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	for locale, want := range map[string][3]string{
		"en-US": {"Mon", "Nov 7", "Nov 7, 2025"},
		"de":    {"Mo", "07.11.", "07.11.2025"},
		"es":    {"lun", "7 nov", "7 nov 2025"},
		"fr":    {"lun.", "7 nov.", "7 nov. 2025"},
		"it":    {"lun", "7 nov", "7 nov 2025"},
		"nl":    {"ma", "7 nov", "7 nov 2025"},
		"pt":    {"seg.", "07/11", "07/11/2025"},
	} {
		l := shippedLoader(t, locale)
		if got := l.RecentShort(now, now); got != l.Time(now) {
			t.Errorf("%s: today reads %q", locale, got)
		}
		for i, at := range []time.Time{now.AddDate(0, 0, -2), time.Date(2026, 11, 7, 9, 0, 0, 0, time.UTC), time.Date(2025, 11, 7, 9, 0, 0, 0, time.UTC)} {
			if got := l.RecentShort(at, now); got != want[i] {
				t.Errorf("%s: %s reads %q, want %q", locale, at.Format(time.DateOnly), got, want[i])
			}
		}
	}
}
