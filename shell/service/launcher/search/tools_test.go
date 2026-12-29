package search

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/colorformat"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/shell/service/contacts"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// answerTitles are the titles of rows.
func answerTitles(rows []Entry) []string {
	out := make([]string, len(rows))
	for i, e := range rows {
		out[i] = e.Title
	}
	return out
}

// copied runs a row's first action and is the text it copies.
func copied(t *testing.T, actions []Action) string {
	t.Helper()
	if len(actions) == 0 {
		t.Fatal("no actions")
	}
	o, ok := actions[0].Run(context.Background()).(Copy)
	if !ok {
		t.Fatalf("the first action does not copy: %#v", o)
	}
	return o.Text
}

func TestEncodingAnswersBothWays(t *testing.T) {
	e := NewEncoding()
	for _, tc := range []struct{ query, encoded, decoded string }{
		{"base64 hello world", "aGVsbG8gd29ybGQ=", ""},
		{"base64 aGVsbG8gd29ybGQ=", "YUdWc2JHOGdkMjl5YkdRPQ==", "hello world"},
		{"base64 aGVsbG8gd29ybGQ", "YUdWc2JHOGdkMjl5YkdR", "hello world"},
		{"url a b&c", "a+b%26c", ""},
		{"url a%20b%26c", "a%2520b%2526c", "a b&c"},
		{"hex hi", "6869", ""},
		{"hex 6869", "36383639", "hi"},
	} {
		rows := e.Answer(tc.query)
		want := []string{tc.encoded}
		if tc.decoded != "" {
			want = append(want, tc.decoded)
		}
		if got := answerTitles(rows); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", tc.query, got, want)
			continue
		}
		if got := copied(t, e.Actions(rows[0])); got != tc.encoded {
			t.Errorf("%q: Enter copies %q, want %q", tc.query, got, tc.encoded)
		}
		if rows[0].LargeType != tc.encoded {
			t.Errorf("%q: Large Type shows %q", tc.query, rows[0].LargeType)
		}
	}
}

func TestEncodingDecodesOnlyToReadableText(t *testing.T) {
	e := NewEncoding()
	for _, q := range []string{"base64 AAEC", "hex 000102", "hex 6", "base64 !!!"} {
		if rows := e.Answer(q); len(rows) != 1 {
			t.Errorf("%q: %q, want the encoding alone", q, answerTitles(rows))
		}
	}
	for _, q := range []string{"base64", "base64 ", "url", "firefox", "basement 1"} {
		if rows := e.Answer(q); rows != nil {
			t.Errorf("%q answered %q", q, answerTitles(rows))
		}
	}
}

const jwtFixture = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c"

func TestAJWTShowsItsHeaderAndClaimsUnverified(t *testing.T) {
	rows := NewEncoding().Answer("jwt " + jwtFixture)
	if len(rows) != 2 {
		t.Fatalf("rows %q, want the header and the claims", answerTitles(rows))
	}
	header, claims := rows[0], rows[1]
	if !strings.Contains(header.Title, `"alg": "HS256"`) || header.Subtitle != shelllocale.T("launcher-jwt-header") {
		t.Errorf("header row %q under %q", header.Title, header.Subtitle)
	}
	if !strings.Contains(claims.Title, `"name": "John Doe"`) || claims.Subtitle != shelllocale.T("launcher-jwt-claims") {
		t.Errorf("claims row %q under %q", claims.Title, claims.Subtitle)
	}
	if !strings.HasPrefix(claims.Preview.Text, shelllocale.T("launcher-jwt-unverified")) {
		t.Errorf("the pane %q does not say the signature is unverified", claims.Preview.Text)
	}
}

func TestWhatIsNoJWTShowsNothing(t *testing.T) {
	parts := strings.Split(jwtFixture, ".")
	for _, token := range []string{
		"abc", parts[0] + "." + parts[1], jwtFixture + ".x", "!!!." + parts[1] + "." + parts[2],
		"WzEsMl0." + parts[1] + "." + parts[2],
	} {
		if rows := NewEncoding().Answer("jwt " + token); rows != nil {
			t.Errorf("%q answered %q", token, answerTitles(rows))
		}
	}
}

func TestHashesOfTypedText(t *testing.T) {
	h := NewHashes()
	for q, want := range map[string]string{
		"sha256 abc": "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
		"md5 abc":    "900150983cd24fb0d6963f7d28e17f72",
		"sha1 abc":   "a9993e364706816aba3e25717850c26c9cd0d89d",
	} {
		rows := h.Answer(q)
		if got := answerTitles(rows); !slices.Equal(got, []string{want}) {
			t.Errorf("%q: %q, want %s", q, got, want)
			continue
		}
		if got := copied(t, h.Actions(rows[0])); got != want {
			t.Errorf("%q copies %q", q, got)
		}
	}
	for _, q := range []string{"sha256", "md5 ", "sha", "firefox"} {
		if rows := h.Answer(q); rows != nil {
			t.Errorf("%q answered %q", q, answerTitles(rows))
		}
	}
}

func TestAFilesHashesAreCopiedFromItsActions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "abc.txt")
	if err := os.WriteFile(path, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	actions := FileHashActions(path)
	want := []string{
		shelllocale.T("launcher-action-copy-hash", i18n.Str("hash", "SHA-256")),
		shelllocale.T("launcher-action-copy-hash", i18n.Str("hash", "MD5")),
	}
	if got := actionTitles(actions); !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q", got, want)
	}
	if got := copied(t, actions); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("SHA-256 copies %q", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	o, ok := actions[1].Run(context.Background()).(Failed)
	if !ok || o.Summary != shelllocale.T("launcher-path-gone", i18n.Str("path", path)) {
		t.Errorf("a file gone since: %#v, want it said", o)
	}
}

func TestAFileRowOffersItsHashesOnlyWithTheHashesSource(t *testing.T) {
	data := &fileData{path: "/tmp/x.txt"}
	row := Entry{Data: data}
	title := shelllocale.T("launcher-action-copy-hash", i18n.Str("hash", "SHA-256"))
	with := NewFiles(Env{}, FilesConfig{Hash: FileHashActions}).Actions(row)
	if !slices.Contains(actionTitles(with), title) {
		t.Errorf("actions %q lack %q", actionTitles(with), title)
	}
	without := NewFiles(Env{}, FilesConfig{}).Actions(row)
	if slices.Contains(actionTitles(without), title) {
		t.Errorf("actions %q offer hashes without the source", actionTitles(without))
	}
	folder := NewFiles(Env{}, FilesConfig{Hash: FileHashActions}).Actions(Entry{Data: &fileData{path: "/tmp", dir: true}})
	if slices.Contains(actionTitles(folder), title) {
		t.Error("a folder offers hashes")
	}
}

// countingReader is random bytes counting up, so each draw differs.
type countingReader struct{ next byte }

func (r *countingReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = r.next
		r.next++
	}
	return len(p), nil
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("no entropy") }

func TestAUUIDIsVersion4AndStaysWhileTheQueryDoes(t *testing.T) {
	g := NewGenerators(&countingReader{})
	rows := g.Answer("uuid")
	if len(rows) != 1 {
		t.Fatalf("rows %q", answerTitles(rows))
	}
	id := rows[0].Title
	if len(id) != 36 || id[14] != '4' || !strings.ContainsRune("89ab", rune(id[19])) || strings.Count(id, "-") != 4 {
		t.Errorf("%q is not a version 4 UUID", id)
	}
	if again := g.Answer("uuid"); again[0].Title != id {
		t.Errorf("the same query drew %q after %q", again[0].Title, id)
	}
	if copied(t, g.Actions(rows[0])) != id {
		t.Error("Enter does not copy the UUID shown")
	}
	g.Answer("firefox")
	if fresh := g.Answer("uuid ")[0].Title; fresh == id {
		t.Error("a new query drew the same UUID")
	}
}

func TestAPasswordHasTheLengthAsked(t *testing.T) {
	g := NewGenerators(&countingReader{})
	for q, n := range map[string]int{"password": defaultPasswordLength, "password 32": 32, "password 5": 5} {
		rows := g.Answer(q)
		if len(rows) != 1 || len(rows[0].Title) != n {
			t.Errorf("%q: %q, want %d characters", q, answerTitles(rows), n)
		}
	}
	for _, q := range []string{"password 4", "password 129", "password x", "uuid now", "passwords"} {
		if rows := g.Answer(q); rows != nil {
			t.Errorf("%q answered %q", q, answerTitles(rows))
		}
	}
	if rows := NewGenerators(failingReader{}).Answer("uuid"); rows != nil {
		t.Errorf("no randomness answered %q", answerTitles(rows))
	}
}

func TestATimestampShowsTheOtherForms(t *testing.T) {
	zone := time.FixedZone("CET", 3600)
	ts := NewTimestamps(func() time.Time { return time.Date(2026, 3, 1, 12, 0, 0, 0, zone) })
	for q, want := range map[string][]string{
		"1700000000":           {"2023-11-14T22:13:20Z", "2023-11-14T23:13:20+01:00"},
		"1700000000000":        {"2023-11-14T22:13:20Z", "2023-11-14T23:13:20+01:00"},
		"unix 1700000000":      {"2023-11-14T22:13:20Z", "2023-11-14T23:13:20+01:00"},
		"2023-11-14T22:13:20Z": {"1700000000", "2023-11-14T22:13:20Z", "2023-11-14T23:13:20+01:00"},
		"2023-11-14 23:13:20":  {"1700000000", "2023-11-14T22:13:20Z", "2023-11-14T23:13:20+01:00"},
		"unix":                 {"1772362800", "2026-03-01T11:00:00Z", "2026-03-01T12:00:00+01:00"},
	} {
		if got := answerTitles(ts.Answer(q)); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", q, got, want)
		}
	}
	for _, q := range []string{"12345", "17000000001", "2023-11-14", "2023-11-14T25:00", "unix x", "1.7e9"} {
		if rows := ts.Answer(q); rows != nil {
			t.Errorf("%q answered %q", q, answerTitles(rows))
		}
	}
}

func TestAColorIsShownInTheOtherFormsWithItsContrast(t *testing.T) {
	white := func() (colorformat.RGB, bool) { return colorformat.RGB{R: 255, G: 255, B: 255}, true }
	rows := NewColors(white).Answer("#ff8800")
	if got, want := answerTitles(rows), []string{"rgb(255, 136, 0)", "hsl(32, 100%, 50%)", "oklch(73.20% 0.1772 56.10)"}; !slices.Equal(got[:2], want[:2]) || len(got) != 3 || !strings.HasPrefix(got[2], "oklch(") {
		t.Fatalf("rows %q, want %q", got, want)
	}
	facts := rows[0].Preview.Facts
	if !slices.Contains(facts, launcher.PreviewFact{Label: shelllocale.T("launcher-color-contrast"), Value: contrastText(colorformat.RGB{R: 255, G: 136}.Contrast(colorformat.RGB{R: 255, G: 255, B: 255}))}) {
		t.Errorf("facts %+v lack the contrast", facts)
	}
	img, err := rows[0].Preview.Image(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := color.RGBAModel.Convert(img.At(1, 1)).(color.RGBA); got != (color.RGBA{R: 255, G: 136, A: 255}) {
		t.Errorf("the swatch is %v", got)
	}
	if got := answerTitles(NewColors(nil).Answer("rgb(255, 136, 0)")); got[0] != "#FF8800" {
		t.Errorf("rgb() rows %q, want hex first", got)
	}
	for _, f := range NewColors(nil).Answer("#ff8800")[0].Preview.Facts {
		if f.Label == shelllocale.T("launcher-color-contrast") {
			t.Error("a contrast shown without a background")
		}
	}
	clipped := NewColors(nil).Answer("oklch(70% 0.4 150)")[0].Preview.Facts
	if !slices.Contains(clipped, launcher.PreviewFact{Label: shelllocale.T("launcher-color-gamut"), Value: shelllocale.T("launcher-color-clipped")}) {
		t.Errorf("an out-of-gamut color's facts %+v do not say so", clipped)
	}
	for _, q := range []string{"#ff88", "rgb(300, 0, 0)", "red", "#"} {
		if rows := NewColors(white).Answer(q); rows != nil {
			t.Errorf("%q answered %q", q, answerTitles(rows))
		}
	}
}

func TestTheContrastNamesTheLevelItMeets(t *testing.T) {
	for _, tc := range []struct {
		ratio float64
		key   string
		shown string
	}{
		{21, "launcher-color-contrast-aaa", "21.00"},
		{7, "launcher-color-contrast-aaa", "7.00"},
		{4.5, "launcher-color-contrast-aa", "4.50"},
		{4.49, "launcher-color-contrast-aa-large", "4.49"},
		{3, "launcher-color-contrast-aa-large", "3.00"},
		{2.99, "launcher-color-contrast-fails", "2.99"},
	} {
		if got, want := contrastText(tc.ratio), shelllocale.T(tc.key, i18n.Str("ratio", tc.shown)); got != want {
			t.Errorf("%v: %q, want %q", tc.ratio, got, want)
		}
	}
}

func TestTextTransformsOfTheQuery(t *testing.T) {
	tr := NewTextTransforms(nil)
	for q, want := range map[string]string{
		"upper hello world":         "HELLO WORLD",
		"lower Hello World":         "hello world",
		"title hello wORLD":         "Hello World",
		"snake HTTPServer startsUp": "http_server_starts_up",
		"kebab some_value-here":     "some-value-here",
		"camel hello big world":     "helloBigWorld",
		`json {"a":1,"b":[2]}`:      "{\n  \"a\": 1,\n  \"b\": [\n    2\n  ]\n}",
		`minify { "a" : 1 }`:        `{"a":1}`,
		"trim   padded  ":           "padded",
		"sort b":                    "b",
	} {
		rows := tr.Answer(q)
		if got := answerTitles(rows); !slices.Equal(got, []string{want}) {
			t.Errorf("%q: %q, want %q", q, got, want)
		}
	}
	for _, q := range []string{"json {", "minify nope", "upper", "uppercase x", "firefox"} {
		if rows := tr.Answer(q); rows != nil {
			t.Errorf("%q answered %q", q, answerTitles(rows))
		}
	}
}

func TestATransformWordAloneTakesTheClipboardsNewestText(t *testing.T) {
	text := "b\na\n"
	tr := NewTextTransforms(func() (string, bool) { return text, true })
	rows := tr.Answer("sort")
	if got := answerTitles(rows); !slices.Equal(got, []string{"a\nb"}) {
		t.Fatalf("rows %q", got)
	}
	if want := shelllocale.T("launcher-transform-of-clipboard", i18n.Str("transform", shelllocale.T("launcher-transform-sort"))); rows[0].Subtitle != want {
		t.Errorf("subtitle %q, want %q", rows[0].Subtitle, want)
	}
	if rows := NewTextTransforms(func() (string, bool) { return "", false }).Answer("upper"); rows != nil {
		t.Errorf("a clipboard without text answered %q", answerTitles(rows))
	}
	if rows := NewTextTransforms(func() (string, bool) { return strings.Repeat("x", transformMaxBytes+1), true }).Answer("upper"); rows != nil {
		t.Error("a clipboard text past the bound was transformed")
	}
}

func TestTheClipboardsNewestTextIsReadFromTheHistory(t *testing.T) {
	newest := NewestClipboardText(newFakeHistory(t, [2]string{mediatype.Text, "older"}, [2]string{mediatype.Text, "newest"}))
	if got, ok := newest(); !ok || got != "newest" {
		t.Errorf("newest %q, %t", got, ok)
	}
	if _, ok := NewestClipboardText(newFakeHistory(t, [2]string{mediatype.PNG, "\x89PNG"}))(); ok {
		t.Error("an image counted as text")
	}
	if _, ok := NewestClipboardText(newFakeHistory(t))(); ok {
		t.Error("an empty history had text")
	}
}

func TestWordsSplitAtCaseAndPunctuation(t *testing.T) {
	for in, want := range map[string][]string{
		"HTTPServer":      {"HTTP", "Server"},
		"helloWorld2Go":   {"hello", "World2", "Go"},
		"some_value-here": {"some", "value", "here"},
		"  ":              nil,
	} {
		if got := words(in); !slices.Equal(got, want) {
			t.Errorf("words(%q) = %q, want %q", in, got, want)
		}
	}
}

// Every typed tool reads and allocates nothing for a query it does not
// answer.
func TestTheToolsAllocateNothingOnAQueryTheyDoNotAnswer(t *testing.T) {
	reads := 0
	answerers := map[string]Answerer{
		"encoding": NewEncoding(), "hashes": NewHashes(), "generators": NewGenerators(&countingReader{}),
		"timestamps": NewTimestamps(time.Now), "colors": NewColors(nil),
		"transforms": NewTextTransforms(func() (string, bool) { reads++; return "x", true }),
		"timers":     NewTimerAnswer(&fakeTimers{}), "reminders": NewReminderAnswer(&fakeReminders{}, time.Now),
	}
	for name, a := range answerers {
		for _, q := range []string{"firefox", "f", "base", "sha", "uui", "1234", "#", "rg", "upp", "tim", "2023-11"} {
			if got := testbuild.AllocsPerRun(20, func() { a.Answer(q) }); got != 0 {
				t.Errorf("%s, %q: %v allocations", name, q, got)
			}
		}
	}
	if reads != 0 {
		t.Errorf("typing read the clipboard %d times", reads)
	}
}

func TestLargeTypeIsTheTextARowStandsFor(t *testing.T) {
	if e := textAnswer("x", "", iconCalc, "abc"); e.LargeType != "abc" {
		t.Errorf("a text answer's Large Type %q", e.LargeType)
	}
	if e := textAnswer("x", "", iconCalc, strings.Repeat("a", largeTypeMaxBytes+1)); e.LargeType != "" {
		t.Error("a text past the bound has Large Type")
	}
	calc := testCalculator(t, nil).Answer("2+2")[0]
	if calc.LargeType != calc.Title {
		t.Errorf("a calculator answer's Large Type %q, want %q", calc.LargeType, calc.Title)
	}
	phone := contactEntry(contacts.Contact{Name: "Ada", Emails: []string{"ada@example.org"}, Phones: []string{"+45 12 34 56 78"}})
	if phone.LargeType != "+45 12 34 56 78" {
		t.Errorf("a contact's Large Type %q, want its phone", phone.LargeType)
	}
	clip := NewClipboard(newFakeHistory(t, [2]string{mediatype.Text, "line one\nline two"}, [2]string{mediatype.PNG, "\x89PNG"}), false).read()
	if clip[1].LargeType != "line one\nline two" || clip[0].LargeType != "" {
		t.Errorf("clipboard Large Type %q and %q, want the text's whole and none for the image", clip[1].LargeType, clip[0].LargeType)
	}
	snippet := config.LauncherSnippet{Name: "Address", Text: "1 Road\nTown"}
	var snippets []Entry
	NewSnippets(SnippetsDeps{Snippets: []config.LauncherSnippet{snippet}}).Load(context.Background(), func(e []Entry) { snippets = e })
	if snippets[0].LargeType != snippet.Text {
		t.Errorf("a snippet's Large Type %q", snippets[0].LargeType)
	}
}

func TestEnteringAJSONTransformCopiesIt(t *testing.T) {
	rows := NewTextTransforms(nil).Answer(`minify {"a": 1}`)
	actions := NewTextTransforms(nil).Actions(rows[0])
	if got := actionTitles(actions); !slices.Equal(got, []string{shelllocale.T("launcher-action-copy"), shelllocale.T("launcher-action-type")}) {
		t.Fatalf("actions %q", got)
	}
	if o, ok := actions[1].Run(context.Background()).(Type); !ok || !bytes.Equal([]byte(o.Text), []byte(`{"a":1}`)) {
		t.Errorf("insert: %#v", o)
	}
}

func TestTheToolSourcesFollowTheConfigAndTheirServices(t *testing.T) {
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{
		config.SearchEncoding, config.SearchHashes, config.SearchGenerators, config.SearchTimestamps, config.SearchColors,
		config.SearchTextTransforms, config.SearchTimers, config.SearchCalculatorHistory,
	}
	full := Deps{Getenv: os.Getenv, Now: time.Now, Random: &countingReader{}, Timers: &fakeTimers{}, Calculations: &fakeCalculations{}}
	kinds := func(root *Level) []string {
		var out []string
		for _, p := range root.Providers {
			out = append(out, strings.TrimPrefix(fmt.Sprintf("%T", p), "*search."))
		}
		return out
	}
	want := []string{"Encoding", "Hashes", "Timestamps", "Colors", "Generators", "TextTransforms", "TimerAnswer", "RunningTimers", "Pickers"}
	if got := kinds(NewRoot(cfg, config.DefaultsPower(), full, t.TempDir())); !slices.Equal(got, want) {
		t.Errorf("providers %q, want %q", got, want)
	}
	without := Deps{Getenv: os.Getenv, Now: time.Now}
	if got, want := kinds(NewRoot(cfg, config.DefaultsPower(), without, t.TempDir())), []string{"Encoding", "Hashes", "Timestamps", "Colors", "TextTransforms"}; !slices.Equal(got, want) {
		t.Errorf("providers without the services %q, want %q", got, want)
	}
	cfg.Providers = []config.LauncherSearchProvider{config.SearchCalculator}
	if got := kinds(NewRoot(cfg, config.DefaultsPower(), full, t.TempDir())); !slices.Equal(got, []string{"Calculator"}) {
		t.Errorf("the calculator alone brings %q", got)
	}
}
