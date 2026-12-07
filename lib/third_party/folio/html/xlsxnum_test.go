package html

import (
	"testing"
	"time"
)

var excelEpoch = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)

func testPalette(i int) string { return xlsxIndexed[i] }

// Numbers come out as Excel writes them in each kind of format code:
// sections by sign and zero, conditions, colours, grouping, scaling,
// percentages, scientific notation, fractions, dates, times and elapsed
// time, currencies and literals.
func TestNumberFormatsWriteAsExcelDoes(t *testing.T) {
	for _, c := range []struct {
		code  string
		n     float64
		want  string
		color string
	}{
		{"General", 1234.5, "1234.5", ""},
		{"General", 0.1 + 0.2, "0.3", ""},
		{"General", 123456789012, "1.23457E+11", ""},
		{"General", 1.0 / 3, "0.333333333", ""},
		{"General", -42, "-42", ""},
		{"0.00", 3.14159, "3.14", ""},
		{"0.00", -3.14159, "-3.14", ""},
		{"#,##0", 1234567.8, "1,234,568", ""},
		{"#,##0.00;[Red]-#,##0.00", -1234.5, "-1,234.50", "#ff0000"},
		{"#,##0.00;[Red]-#,##0.00", 1234.5, "1,234.50", ""},
		{"0.00;(0.00)", -2.5, "(2.50)", ""},
		{`0;-0;"zero"`, 0, "zero", ""},
		{"0%", 0.256, "26%", ""},
		{"0.0%", -0.5, "-50.0%", ""},
		{"0.00E+00", 12345, "1.23E+04", ""},
		{"0.00E+00", 0.00012345, "1.23E-04", ""},
		{"##0.0E+0", 12345, "12.3E+3", ""},
		{"# ?/?", 1.25, "1 1/4", ""},
		{"?/8", 0.4, "3/8", ""},
		{"# ?/?", 3, "3", ""},
		{"[h]:mm", 1.5, "36:00", ""},
		{"[mm]:ss", 0.0625, "90:00", ""},
		{"mm:ss", 5.0 / 1440, "05:00", ""},
		{"h:mm:ss.00", 0.5 + 1.25/86400, "12:00:01.25", ""},
		{"yyyy-mm-dd", 45000, "2023-03-15", ""},
		{"d mmm yyyy", 45000, "15 Mar 2023", ""},
		{"dddd, mmmm d", 45000, "Wednesday, March 15", ""},
		{"mmmmm", 45000, "M", ""},
		{"h:mm AM/PM", 0.75, "6:00 PM", ""},
		{"h:mm a/p", 0.25, "6:00 a", ""},
		{`[>=100]"big";[<100]"small"`, 150, "big", ""},
		{`[>=100]"big";[<100]"small"`, 5, "small", ""},
		{"[Blue][<=0]0;[Color 10]0", 7, "7", "#008000"},
		{"[Blue][<=0]0;[Color 10]0", -7, "-7", "#0000ff"},
		{"[$€-407] #,##0.00", 1234, "€ 1,234.00", ""},
		{`0.0,,"M"`, 12345678, "12.3M", ""},
		{"0_);(0)", 5, "5 ", ""},
		{`#,##0.00 "kr"`, 2, "2.00 kr", ""},
		{"00000", 123, "00123", ""},
		{"#.##", 0.5, ".5", ""},
		{"0.0#", 2, "2.0", ""},
		{"0.0?", 2, "2.0 ", ""},
		{`\$0.00`, 3, "$3.00", ""},
		{"0.00*-", 3, "3.00", ""},
		{"@", 12, "12", ""},
	} {
		got := parseNumFormat(c.code, testPalette).number(c.n, excelEpoch)
		if got.text != c.want || got.color != c.color {
			t.Errorf("%g in %q is %q in %q, want %q in %q", c.n, c.code, got.text, got.color, c.want, c.color)
		}
	}
}

// Text takes a code's text section, @ standing for it, or else shows as
// it is.
func TestTextFormatsWriteTheText(t *testing.T) {
	for _, c := range []struct{ code, text, want string }{
		{`@" units"`, "five", "five units"},
		{`0;-0;0;"<"@">"`, "x", "<x>"},
		{"0.00", "plain", "plain"},
		{"General", "plain", "plain"},
	} {
		if got := parseNumFormat(c.code, testPalette).text(c.text); got.text != c.want {
			t.Errorf("%q in %q is %q, want %q", c.text, c.code, got.text, c.want)
		}
	}
}

// No code, however malformed, makes formatting fail.
func FuzzNumberFormat(f *testing.F) {
	for _, s := range []string{"General", "#,##0.00;[Red]-#,##0.00", "# ??/??", "[h]:mm:ss", `"a`, "[", "0E+", "*", "_", `\`, "yyyy;;;;"} {
		f.Add(s, 1234.5)
	}
	f.Fuzz(func(t *testing.T, code string, n float64) {
		if len(code) > xlsxMaxFormat {
			return
		}
		format := parseNumFormat(code, testPalette)
		format.number(n, excelEpoch)
		format.text("x")
	})
}
