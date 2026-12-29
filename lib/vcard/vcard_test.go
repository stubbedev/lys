package vcard

import (
	"bytes"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
	"github.com/stubbedev/lys/lib/mediatype"
)

func card(lines ...string) string {
	return "BEGIN:VCARD\r\n" + strings.Join(lines, "\r\n") + "\r\nEND:VCARD\r\n"
}

func readOne(t testing.TB, text string) Card {
	t.Helper()
	cards, err := Read([]byte(text))
	if err != nil || len(cards) != 1 {
		t.Fatalf("%d cards, %v in\n%s", len(cards), err, text)
	}
	return cards[0]
}

func encode(t testing.TB, c Card) string {
	t.Helper()
	b, err := Encode(c)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// apple is a card as Apple's address book writes one.
func apple() string {
	return card("VERSION:3.0", "PRODID:-//Apple Inc.//iOS//EN", "N:Lovelace;Ada;King;Lady;", "FN:Lady Ada King Lovelace", "X-PHONETIC-LAST-NAME:luhv", "NICKNAME:Ada\\, Countess,A",
		"ORG:Analytical Engines;Research;", "TITLE:Analyst", "item1.EMAIL;type=INTERNET;type=pref:ada@example.org", "item1.X-ABLabel:Letters", "EMAIL;type=INTERNET;type=HOME;X-FOO=bar:ada@home.example",
		"TEL;type=CELL;type=VOICE:+44 20 7946 0000", "item2.URL;type=pref:https\\://example.org/a", "item2.X-ABLabel:_$!<HomePage>!$_",
		"item3.ADR;type=WORK:;;1 Main St\\nFloor 2;London;;W1;UK", "item3.X-ABADR:gb", "IMPP;X-SERVICE-TYPE=Jabber;type=HOME:xmpp:ada@chat.example", "X-SKYPE:ada.l",
		"BDAY;X-APPLE-OMIT-YEAR=1604;VALUE=date:1604-12-10", "item4.X-ABDATE;type=pref:1835-07-08", "item4.X-ABLabel:_$!<Anniversary>!$_",
		"PHOTO;ENCODING=b;TYPE=JPEG:/9j/4A==", "NOTE:First\\nprogrammer", "CATEGORIES:friends,work", "UID:u-1", "REV:2026-01-02T03:04:05Z")
}

func appleCard() Card {
	return Card{
		Version: V3, UID: "u-1", FullName: "Lady Ada King Lovelace", Name: Name{"Lovelace", "Ada", "King", "Lady", ""}, Nicknames: []string{"Ada, Countess", "A"},
		Organization: "Analytical Engines", Units: []string{"Research"}, Title: "Analyst",
		Emails:    []Field{{"ada@example.org", Tag{[]string{"internet"}, "Letters", true}}, {"ada@home.example", Tag{Types: []string{"internet", Home}}}},
		Phones:    []Field{{"+44 20 7946 0000", Tag{Types: []string{Mobile, "voice"}}}},
		Links:     []Field{{"https://example.org/a", Tag{Label: "HomePage", Preferred: true}}},
		Handles:   []Handle{{"Jabber", "ada@chat.example", Tag{Types: []string{Home}}}, {"Skype", "ada.l", Tag{}}},
		Addresses: []Address{{Street: "1 Main St\nFloor 2", City: "London", Code: "W1", Country: "UK", Types: []string{Work}}},
		Birthday:  Date{Month: time.December, Day: 10}, Anniversary: Date{Year: 1835, Month: time.July, Day: 8},
		Photo: NewPhoto(mediatype.JPEG, []byte{0xff, 0xd8, 0xff, 0xe0}), Note: "First\nprogrammer", Categories: []string{"friends", "work"},
		Modified: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}
}

func bare(c Card) Card {
	c.from = nil
	return c
}

func TestACardReads(t *testing.T) {
	if got := bare(readOne(t, apple())); !reflect.DeepEqual(got, appleCard()) {
		t.Errorf("Apple's card is\n%+v, want\n%+v", got, appleCard())
	}
	got := bare(readOne(t, card("VERSION:4.0", "KIND:individual", "FN:Bea", "N:B\\;C;Bea;;;", "EMAIL;TYPE=work;PREF=1:bea@example.org", "TEL;VALUE=uri;TYPE=\"voice,home\":tel:+1-555",
		"IMPP;PREF=2:matrix:u/bea:example.org", "BDAY:--0412", "ANNIVERSARY;VALUE=text:last spring", "PHOTO;MEDIATYPE=image/png:https://example.org/b.png", "UID:urn:uuid:b", "REV:20260102T030405Z")))
	want := Card{
		Version: V4, Kind: Individual, UID: "urn:uuid:b", FullName: "Bea", Name: Name{Family: "B;C", Given: "Bea"},
		Emails: []Field{{"bea@example.org", Tag{Types: []string{Work}, Preferred: true}}}, Phones: []Field{{"+1-555", Tag{Types: []string{"voice", Home}}}},
		Handles: []Handle{{"matrix", "u/bea:example.org", Tag{}}}, Birthday: Date{Month: time.April, Day: 12}, Anniversary: Date{Text: "last spring"},
		Photo: Photo{Type: mediatype.PNG, URL: "https://example.org/b.png"}, Modified: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("a card of version 4 is\n%+v, want\n%+v", got, want)
	}
	old := readOne(t, card("VERSION:2.1", "N;CHARSET=ISO-8859-1;ENCODING=QUOTED-PRINTABLE:M=FCller;J=FCrgen", "TEL;HOME;VOICE;PREF:1", "NOTE;QUOTED-PRINTABLE:a=0D=0Ab=", "c", "X-GTALK:j"))
	if old.Name != (Name{Family: "Müller", Given: "Jürgen"}) || old.DisplayName() != "Jürgen Müller" || old.Note != "a\nbc" || !old.Phones[0].Preferred || old.Handles[0].Service != "GoogleTalk" {
		t.Errorf("a card of version 2.1 is %+v", old)
	}
}

func TestAFileOfNoWholeCard(t *testing.T) {
	for text, want := range map[string]int{"": 0, "FN:Outside\r\n": 0, "BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n": 0, apple() + "BEGIN:VCARD\r\nFN:Never ends": 2} {
		cards, err := Read([]byte(text))
		if err != nil || len(cards) != want {
			t.Errorf("%q has %d cards, %v; want %d", text, len(cards), err, want)
			continue
		}
		if want == 0 {
			continue
		}
		if cards[0].Err != nil || !errors.Is(cards[1].Err, contentline.ErrUnclosed) || cards[1].FullName != "Never ends" {
			t.Errorf("a card cut short: %+v", cards)
		}
		if _, err := Encode(cards[1]); !errors.Is(err, ErrCard) {
			t.Errorf("a card cut short is written: %v", err)
		}
	}
	if _, err := Read([]byte(strings.Repeat("BEGIN:VCARD\r\n", contentline.MaxDepth+1))); !errors.Is(err, contentline.ErrTooLarge) {
		t.Errorf("a file nested past the bound: %v", err)
	}
	if !Is([]byte("\r\nbegin:vcard\r\n")) || Is([]byte("See BEGIN:VCARD")) {
		t.Error("the head of a vCard file is not told from text")
	}
}

func TestDatesReadAndAreWritten(t *testing.T) {
	for text, want := range map[string]Date{
		"19900412": {1990, 4, 12, ""}, "1990-04-12": {1990, 4, 12, ""}, "1990-04-12T00:00:00Z": {1990, 4, 12, ""}, "--0229": {0, 2, 29, ""}, "--02-29": {0, 2, 29, ""},
		"---12": {0, 0, 12, ""}, "--04": {0, 4, 0, ""}, "1990-04": {1990, 4, 0, ""}, "1990": {1990, 0, 0, ""},
		"circa 1800": {Text: "circa 1800"}, "19900231": {Text: "19900231"}, "1990-13-01": {Text: "1990-13-01"},
	} {
		got := dateOf(contentline.Line{Value: text})
		if got != want {
			t.Errorf("%s is %+v, want %+v", text, got, want)
		}
		for _, version := range []Version{V3, V4} {
			if again := dateOf(want.line(contentline.Line{}, version)); again != want {
				t.Errorf("%s is written %+v in %s", text, want.line(contentline.Line{}, version), version)
			}
		}
	}
}

func TestACardReadsAsItWasWritten(t *testing.T) {
	group := Card{UID: "g", Kind: Group, FullName: "Friends", Members: []string{"u-1", "mailto:bea@example.org"}}
	odd := Card{
		FullName: "Odd", Links: []Field{{`https://example.org/a,b;c\d`, Tag{}}}, Handles: []Handle{{"Some Chat", "me", Tag{}}, {"irc", "x", Tag{Preferred: true}}},
		Photo: Photo{URL: "https://example.org/p.png"}, Anniversary: Date{Month: 4, Day: 1},
	}
	for _, version := range []Version{V3, V4} {
		for _, c := range []Card{appleCard(), group, odd} {
			c.Version = version
			text := encode(t, c)
			if got := bare(readOne(t, text)); !reflect.DeepEqual(got, c) {
				t.Errorf("%s reads as\n%+v, want\n%+v\n%s", c.FullName, got, c, text)
			}
			if version == V4 && (strings.Contains(text, "X-ADDRESS") || strings.Contains(text, propAppleDate)) || version == V3 && (strings.Contains(text, "\r\nKIND") || !strings.Contains(text, "\r\nN:")) {
				t.Errorf("%s in version %s:\n%s", c.FullName, version, text)
			}
		}
	}
	if text := encode(t, Card{Emails: []Field{{Value: "a@b"}}}); !strings.HasPrefix(text, "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:a@b\r\n") {
		t.Errorf("a card of no name is %s", text)
	}
}

func TestAnEditChangesWhatItIsOfAlone(t *testing.T) {
	text := func(from string, replace ...string) string { return strings.NewReplacer(replace...).Replace(from) }
	read := apple()
	for _, c := range []struct {
		name   string
		change func(*Card)
		want   string
	}{
		{"nothing", func(*Card) {}, read},
		{"a note", func(c *Card) { c.Note = "x, y" }, text(read, `First\nprogrammer`, `x\, y`)},
		{"no title", func(c *Card) { c.Title = "" }, text(read, "TITLE:Analyst\r\n", "")},
		{"a name", func(c *Card) { c.Name.Given = "A;" }, text(read, "N:Lovelace;Ada;", `N:Lovelace;A\;;`)},
		{"an address of mail", func(c *Card) { c.Emails[1].Value = "a@b" }, text(read, "EMAIL;type=INTERNET;type=HOME;X-FOO=bar:ada@home.example", "EMAIL;TYPE=INTERNET;TYPE=HOME;X-FOO=bar:a@b")},
		{"what one is for", func(c *Card) { c.Emails[1].Types = []string{Work} }, text(read, "EMAIL;type=INTERNET;type=HOME;X-FOO=bar", "EMAIL;TYPE=work;X-FOO=bar")},
		{"a label", func(c *Card) { c.Emails[0].Label = "Post" }, text(read, "X-ABLabel:Letters", "X-ABLABEL:Post")},
		{"no label", func(c *Card) { c.Emails[0].Label = "" }, text(read, "item1.X-ABLabel:Letters\r\n", "")},
		{"one with a label gone", func(c *Card) { c.Emails = c.Emails[1:] }, text(read, "item1.EMAIL;type=INTERNET;type=pref:ada@example.org\r\n", "", "item1.X-ABLabel:Letters\r\n", "")},
		{
			"the other way around", func(c *Card) { slices.Reverse(c.Handles) },
			text(read, "IMPP;X-SERVICE-TYPE=Jabber;type=HOME:xmpp:ada@chat.example\r\nX-SKYPE:ada.l\r\n", "X-SKYPE:ada.l\r\nIMPP;X-SERVICE-TYPE=Jabber;type=HOME:xmpp:ada@chat.example\r\n"),
		},
		{"another service", func(c *Card) { c.Handles[1] = Handle{Service: "Signal", Name: "+1"} }, text(read, "X-SKYPE:ada.l", "IMPP;X-SERVICE-TYPE=Signal:signal:+1")},
		{"no postal address", func(c *Card) { c.Addresses = nil }, text(read, "item3.ADR;type=WORK:;;1 Main St\\nFloor 2;London;;W1;UK\r\n", "", "item3.X-ABADR:gb\r\n", "")},
		{
			"a link more", func(c *Card) { c.Links = append(c.Links, Field{"https://b", Tag{Label: "Blog"}}) },
			text(read, "https\\://example.org/a\r\n", "https\\://example.org/a\r\nitem5.URL:https://b\r\n", "END:VCARD", "item5.X-ABLABEL:Blog\r\nEND:VCARD"),
		},
		{"a birthday with its year", func(c *Card) { c.Birthday.Year = 1815 }, text(read, "BDAY;X-APPLE-OMIT-YEAR=1604;VALUE=date:1604", "BDAY:1815")},
		{"no anniversary", func(c *Card) { c.Anniversary = Date{} }, text(read, "item4.X-ABDATE;type=pref:1835-07-08\r\n", "", "item4.X-ABLabel:_$!<Anniversary>!$_\r\n", "")},
		{"no photo", func(c *Card) { c.Photo = Photo{} }, text(read, "PHOTO;ENCODING=b;TYPE=JPEG:/9j/4A==\r\n", "")},
		{"a category less", func(c *Card) { c.Categories = c.Categories[:1] }, text(read, "friends,work", "friends")},
		{"when it changed", func(c *Card) { c.Modified = c.Modified.Add(time.Second) }, text(read, "REV:2026-01-02T03:04:05Z", "REV:20260102T030406Z")},
	} {
		edited := readOne(t, apple())
		c.change(&edited)
		if got := encode(t, edited); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", c.name, got, c.want)
		}
	}
}

func TestACardOfVersion21StaysOne(t *testing.T) {
	old := card("VERSION:2.1", "FN;CHARSET=ISO-8859-1;ENCODING=QUOTED-PRINTABLE:J=FCrgen", "NOTE;ENCODING=QUOTED-PRINTABLE:a=0Ab", "TEL;WORK;VOICE:1", "PHOTO;ENCODING=BASE64;TYPE=PNG:iVBORw0K", "N:;J;;;")
	c := readOne(t, old)
	if got := encode(t, c); got != old {
		t.Errorf("unchanged it is\n%s", got)
	}
	c.Title = "Chef"
	if got, want := encode(t, c), strings.Replace(old, "END:", "TITLE:Chef\r\nEND:", 1); got != want {
		t.Errorf("changed it is\n%s\nwant\n%s", got, want)
	}
	c.Note, c.Phones[0].Types = "Ü=\n\\n"+strings.Repeat("é", 40), []string{Home, "voice"}
	c.Photo = NewPhoto(mediatype.PNG, []byte("x"))
	text := encode(t, c)
	for _, want := range []string{"NOTE;ENCODING=QUOTED-PRINTABLE;CHARSET=UTF-8:=C3=9C=3D=0D=0A", "TEL;TYPE=home;TYPE=voice:1", "PHOTO;ENCODING=BASE64;TYPE=PNG:eA=="} {
		if !strings.Contains(strings.ReplaceAll(text, "CHARSET=UTF-8;ENCODING=QUOTED-PRINTABLE", "ENCODING=QUOTED-PRINTABLE;CHARSET=UTF-8"), want) {
			t.Errorf("there is no %s in\n%s", want, text)
		}
	}
	if again := readOne(t, text); again.Note != c.Note || again.Photo != c.Photo {
		t.Errorf("it reads as %+v", again)
	}
	modern := readOne(t, encode(t, c.Modern()))
	if modern.Version != V3 || modern.FullName != "Jürgen" || modern.Note != c.Note || modern.Photo != c.Photo || !slices.Equal(modern.Phones[0].Types, c.Phones[0].Types) {
		t.Errorf("as version 3 it is %+v", modern)
	}
}

// odd are cards as address books in the wild write them.
func odd() map[string]string {
	folded := "NOTE:folded where no\n  other wou\n\tld\n"
	return map[string]string{
		"lines ended by LF":            "BEGIN:VCARD\nVERSION:3.0\nFN:Ada\nN:;Ada;;;\n" + folded + "X-Odd;x=\"a,b\";Y=c:keep  \nEND:VCARD\n",
		"small letters":                "begin:vcard\r\nversion:3.0\r\nfn:Ada\r\nn:;Ada;;;\r\nx-evolution-file-as:Ada\\, L\r\nend:vcard\r\n",
		"empty lines and a stray one":  "\r\nBEGIN:VCARD\r\nVERSION:3.0\r\n\r\nFN:Ada\r\nN:;Ada;;;\r\nno property\r\n\r\nEND:VCARD\r\n\r\n",
		"no line break at the end":     "BEGIN:VCARD\r\nVERSION:4.0\r\nFN:Ada\r\nX-A;P=\"^n\":b\r\nEND:VCARD",
		"another outside":              "X-OUT:1\r\nBEGIN:VCARD\r\nVERSION:3.0\r\nFN:Ada\r\nN:Ada\r\nEND:VCARD\r\nX-OUT:2\r\n",
		"2.1 with bare types":          "BEGIN:VCARD\r\nVERSION:2.1\r\nN:Lovelace;Ada\r\nFN:Ada\r\nTEL;CELL;PREF:1\r\nADR;HOME;ENCODING=QUOTED-PRINTABLE:;;1 Main=20=\r\nSt;London\r\nX-IRMC-LUID:7\r\nEND:VCARD\r\n",
		"a photo folded by its writer": "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Ada\r\nN:;Ada;;;\r\nPHOTO;TYPE=JPEG;ENCODING=b:/9j/\r\n  4AAQ\r\n  SkZJ\r\nitem1.X-ABRELATEDNAMES:Bo\r\nitem1.X-ABLabel:_$!<Friend>!$_\r\nEND:VCARD\r\n",
		"4.0 with groups":              "BEGIN:VCARD\r\nVERSION:4.0\r\nFN;ALTID=1;LANGUAGE=en:Ada\r\nFN;ALTID=1;LANGUAGE=da:Ada L\r\nG1.TEL;VALUE=uri;TYPE=\"voice,home\":tel:+1;ext=2\r\nG1.X-NOTE:x\r\nCLIENTPIDMAP:1;urn:uuid:5\r\nRELATED;TYPE=friend:urn:uuid:6\r\nEND:VCARD\r\n",
	}
}

func TestWhatACardHasAndNobodyEditedStaysByteForByte(t *testing.T) {
	for name, text := range odd() {
		file, err := ReadFile([]byte(text))
		if err != nil || len(file.Cards) != 1 {
			t.Fatalf("%s: %d cards, %v", name, len(file.Cards), err)
		}
		c := file.Cards[0]
		if got, err := file.With(0, c); err != nil || string(got) != text {
			t.Errorf("%s: untouched it is\n%q, %v; want\n%q", name, got, err, text)
		}
		c.Title = "Analyst"
		got, err := file.With(0, c)
		brk := "\r\n"
		if !strings.Contains(text, brk) {
			brk = "\n"
		}
		if left := strings.Replace(string(got), "TITLE:Analyst"+brk, "", 1); err != nil || left != text {
			t.Errorf("%s: with a title it is\n%q, %v; want one line more than\n%q", name, got, err, text)
		}
	}
}

func TestAFileOfSeveralCardsKeepsTheOthers(t *testing.T) {
	a, b := "BEGIN:VCARD\nVERSION:3.0\nFN:A\nN:A\nEND:VCARD\n\n", "BEGIN:VCARD\r\nversion:2.1\r\nN:B\r\nEND:VCARD"
	file, err := ReadFile([]byte(a + b))
	if err != nil || len(file.Cards) != 2 {
		t.Fatal(file, err)
	}
	c := file.Cards[1]
	c.Title = "x"
	if got, err := file.With(1, c); err != nil || string(got) != a+strings.Replace(b, "END:", "FN:B\r\nTITLE:x\r\nEND:", 1) {
		t.Errorf("the second changed: %q, %v", got, err)
	}
	if got := string(file.Without(0)); got != b {
		t.Errorf("without the first it is %q", got)
	}
	if _, err := file.With(0, Card{}); !errors.Is(err, ErrCard) {
		t.Errorf("a card of no name in it: %v", err)
	}
}

func TestWhatIsNoCardIsNotWritten(t *testing.T) {
	read := readOne(t, apple())
	read.Version = V4
	for name, c := range map[string]Card{
		"no name":             {Note: "x"},
		"version 2.1":         {FullName: "x", Version: "2.1"},
		"another version":     read,
		"members of a person": {FullName: "x", Members: []string{"y"}},
		"a day of no month":   {FullName: "x", Birthday: Date{Month: time.February, Day: 30}},
		"a date in two ways":  {FullName: "x", Anniversary: Date{Year: 1990, Text: "x"}},
	} {
		if _, err := Encode(c); !errors.Is(err, ErrCard) {
			t.Errorf("%s: %v, want ErrCard", name, err)
		}
	}
}

func TestAGroupKnowsItsMembers(t *testing.T) {
	for _, lines := range [][]string{
		{"VERSION:3.0", "N:G;;;;", "FN:G", "X-ADDRESSBOOKSERVER-KIND:group", "X-ADDRESSBOOKSERVER-MEMBER:urn:uuid:A"},
		{"VERSION:4.0", "FN:G", "KIND:group", "MEMBER:urn:uuid:A"},
	} {
		g := readOne(t, card(lines...))
		if g.Kind != Group || !g.Includes(Card{UID: "a"}) || !g.Includes(Card{UID: "urn:uuid:A"}) || g.Includes(Card{UID: "b"}) || g.Includes(Card{}) {
			t.Errorf("%+v", g)
		}
		g.Members = append(g.Members, "b")
		if got, want := encode(t, g), card(append(lines, strings.Replace(lines[len(lines)-1], ":A", ":b", 1))...); got != want {
			t.Errorf("with another it is\n%s\nwant\n%s", got, want)
		}
	}
}

func TestAPhotoIsItsBytesOrWhereItIs(t *testing.T) {
	data := []byte("\x89PNG")
	for line, want := range map[string]string{
		"PHOTO;ENCODING=b;TYPE=PNG:iVBO\r\n Rw==":        mediatype.PNG,
		"PHOTO;TYPE=PNG;ENCODING=BASE64:iVBORw":          mediatype.PNG,
		"PHOTO;TYPE=home:DATA:image/png;base64,iVBORw==": mediatype.PNG,
		"PHOTO;ENCODING=b:iVBORw==":                      "",
	} {
		p := readOne(t, card("FN:x", line)).Photo
		if got, err := p.Data(); err != nil || !bytes.Equal(got, data) || p.Type != want || p.URL != "" {
			t.Errorf("%s is %q of %q at %q, %v", line, got, p.Type, p.URL, err)
		}
	}
	if p := readOne(t, card("FN:x", "PHOTO;ENCODING=b:!")).Photo; p.IsZero() {
		t.Error("a photo that does not read is none")
	} else if _, err := p.Data(); err == nil {
		t.Error("a photo that does not read gives no error")
	}
	if got, err := (Photo{URL: "https://example.org"}).Data(); got != nil || err != nil {
		t.Errorf("a photo elsewhere holds %q, %v", got, err)
	}
}

func FuzzRead(f *testing.F) {
	f.Add([]byte(apple()))
	f.Add([]byte(card("VERSION:2.1", "N;CHARSET=ISO-8859-1;ENCODING=QUOTED-PRINTABLE:M=FCller;J=FCrgen", "TEL;HOME:1", "BDAY:--0412")))
	f.Add([]byte(card("VERSION:4.0", "FN:G", "KIND:group", "MEMBER:urn:uuid:A", "a.TEL;PREF=1:2", "a.X-ABLABEL:x", "IMPP:x:y")))
	f.Fuzz(func(t *testing.T, data []byte) {
		cards, err := Read(data)
		if err != nil {
			return
		}
		for _, c := range cards {
			if c.Err != nil || c.DisplayName() == "" {
				continue
			}
			again := readOne(t, encode(t, c))
			if !reflect.DeepEqual(again, c) {
				t.Fatalf("%q reads as another card once written:\n%+v, want\n%+v", data, again, c)
			}
			c.Note += "x"
			c.Phones = append(c.Phones, Field{"1", Tag{Types: []string{Work}, Label: "l", Preferred: true}})
			c.Emails = c.Emails[min(1, len(c.Emails)):]
			b, err := Encode(c)
			if err != nil {
				continue
			}
			edited := readOne(t, string(b))
			lines := strings.NewReplacer("\r\n", "\n", "\r", "\n")
			if edited.Note != lines.Replace(c.Note) || !slices.EqualFunc(edited.Emails, c.Emails, func(a, b Field) bool { return a.Value == b.Value }) ||
				!slices.EqualFunc(edited.Phones, c.Phones, func(a, b Field) bool { return a.Value == b.Value }) {
				t.Fatalf("%q edited reads as\n%+v, want\n%+v\n%s", data, edited, c, b)
			}
		}
	})
}
