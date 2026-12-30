package quickadd

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
)

func zone(t testing.TB) *time.Location {
	t.Helper()
	z, err := time.LoadLocation("Europe/Copenhagen")
	if err != nil {
		t.Fatal(err)
	}
	return z
}

// written is an entry as the tables have it: what it is called, from when to
// when, how it repeats after a *, and where after an @.
func written(e Entry, z *time.Location) string {
	when := func(m calendarapi.Moment) string {
		layout := "0102T1504"
		if m.Kind == calendarapi.Day {
			layout = "0102"
		}
		at := m.In(z)
		if at.Year() != 2026 {
			layout = "2006" + layout
		}
		return at.Format(layout)
	}
	out := []string{e.Summary}
	if !e.Start.IsZero() {
		out = append(out, when(e.Start))
	}
	if !e.End.IsZero() {
		out = append(out, "- "+when(e.End))
	}
	if e.Rule != "" {
		out = append(out, "*"+strings.TrimSuffix(strings.TrimPrefix(e.Rule, "FREQ="), ";WKST=MO"))
	}
	if e.Location != "" {
		out = append(out, "@"+e.Location)
	}
	return strings.Join(out, " ")
}

// The tables are written at ten on Tuesday, June 2 2026.
func TestAnEntryIsReadInEachLanguage(t *testing.T) {
	z := zone(t)
	now := time.Date(2026, 6, 2, 10, 0, 0, 0, z)
	for locale, sentences := range map[string]map[string]string{
		"en-US": {
			"lunch with Ana friday 12:30 at Noma":               "lunch with Ana 0605T1230 @Noma",
			"Dentist tomorrow at 9am":                           "Dentist 0603T0900",
			"dinner tonight":                                    "dinner 0602T1900",
			"dinner at 7":                                       "dinner 0602T0700+1",
			"coffee at 3":                                       "coffee 0602T1500",
			"coffee at 3:30 pm at Joe's":                        "coffee 0602T1530 @Joe's",
			"meeting on june 12th from 10 to 11:30 in room 4":   "meeting 0612T1000 - 0612T1130 @room 4",
			"workshop 2-4pm thursday":                           "workshop 0604T1400 - 0604T1600",
			"party 6/12 8pm":                                    "party 0612T2000",
			"holiday june 12-14":                                "holiday 0612 - 0615",
			"trip friday to monday":                             "trip 0605 - 0609",
			"stand up every weekday 9:15":                       "stand up 0603T0915 *WEEKLY;BYDAY=MO,TU,WE,TH,FR",
			"yoga every monday and wednesday at 18:00 for 1h30": "yoga 0603T1800 - 0603T1930 *WEEKLY;BYDAY=MO,WE",
			"rent monthly":                                      "rent 0602 *MONTHLY",
			"water plants every 3 days until july 1":            "water plants 0602 *DAILY;INTERVAL=3;UNTIL=20260701",
			"call Bob in 20 minutes":                            "call Bob 0602T1020",
			"visit in two weeks":                                "visit 0616",
			"review next tuesday":                               "review 0609",
			"review tuesday":                                    "review 0609",
			"review tuesday 11:00":                              "review 0602T1100",
			"review tuesday 9:00":                               "review 0609T0900",
			"birthday january 3":                                "birthday 20270103",
			"birthday jan 3, 2028":                              "birthday 20280103",
			"flight 2026-07-01 06:05":                           "flight 0701T0605",
			"lunch at noon tomorrow":                            "lunch 0603T1200",
			"the day after tomorrow all day conference":         "conference 0604",
			"call mum tomorrow afternoon":                       "call mum 0603T1400",
			"night shift from 10pm to 6am":                      "night shift 0602T2200 - 0603T0600",
			`"Friday Night Lights" tomorrow 8pm`:                "Friday Night Lights 0603T2000",
			"watch the sun":                                     "watch the sun",
			"lunch fri":                                         "lunch 0605",
			"watch the sun rise":                                "watch the sun rise",
			"buy 3 apples":                                      "buy 3 apples",
			"May plan with April":                               "May plan with April",
			"plan Berlin trip":                                  "plan Berlin trip",
			"at Noma":                                           "at Noma",
			"meet in Berlin":                                    "meet @Berlin",
			"":                                                  "",
		},
		"de": {
			"Mittagessen mit Ana Freitag 12:30 im Noma": "Mittagessen mit Ana 0605T1230 @Noma",
			"Zahnarzt morgen um 9 Uhr":                  "Zahnarzt 0603T0900",
			"Zahnarzt übermorgen 14.30 Uhr":             "Zahnarzt 0604T1430",
			"Treffen am 12. Juni von 10 bis 11:30":      "Treffen 0612T1000 - 0612T1130",
			"Kino heute um halb acht abends":            "Kino 0602T1930",
			"Yoga jeden Montag und Mittwoch 18 Uhr":     "Yoga 0603T1800 *WEEKLY;BYDAY=MO,WE",
			"Pflanzen gießen alle 3 Tage":               "Pflanzen gießen 0602 *DAILY;INTERVAL=3",
			"Anruf in zwei Stunden":                     "Anruf 0602T1200",
			"Urlaub 12.6. bis 14.6.":                    "Urlaub 0612 - 0615",
			"Bericht nächsten Dienstag":                 "Bericht 0609",
			"Geburtstag 3. Januar 2027":                 "Geburtstag 20270103",
			"Workshop Do. 9-12 Uhr":                     "Workshop 0604T0900 - 0604T1200",
			"Miete monatlich":                           "Miete 0602 *MONTHLY",
			"Essen heute Abend":                         "Essen 0602T1900",
			"Team täglich 9:15 für 15 Minuten":          "Team 0603T0915 - 0603T0930 *DAILY",
			"so wie immer":                              "so wie immer",
		},
		"es": {
			"comida con Ana el viernes a las 12:30 en Noma": "comida con Ana 0605T1230 @Noma",
			"dentista mañana a las 9":                       "dentista 0603T0900",
			"dentista pasado mañana a las 5 de la tarde":    "dentista 0604T1700",
			"reunión el 12 de junio de 10 a 11:30":          "reunión 0612T1000 - 0612T1130",
			"cena esta noche":                               "cena 0602T1900",
			"yoga todos los lunes y miércoles a las 18:00":  "yoga 0603T1800 *WEEKLY;BYDAY=MO,WE",
			"regar cada 3 días":                             "regar 0602 *DAILY;INTERVAL=3",
			"llamar a Bob en 20 minutos":                    "llamar a Bob 0602T1020",
			"cumpleaños 3 de enero de 2027":                 "cumpleaños 20270103",
			"informe el próximo martes":                     "informe 0609",
			"fiesta 12/6 a las 20h":                         "fiesta 0612T2000",
			"almuerzo al mediodía mañana durante 2 horas":   "almuerzo 0603T1200 - 0603T1400",
			"alquiler mensual":                              "alquiler 0602 *MONTHLY",
		},
		"fr": {
			"déjeuner avec Ana vendredi 12h30 chez Noma": "déjeuner avec Ana 0605T1230 @Noma",
			"dentiste demain à 9h":                       "dentiste 0603T0900",
			"dentiste après-demain à 14 h 30":            "dentiste 0604T1430",
			"réunion le 12 juin de 10h à 11h30":          "réunion 0612T1000 - 0612T1130",
			"dîner ce soir":                              "dîner 0602T1900",
			"yoga tous les lundis et mercredis à 18h":    "yoga 0603T1800 *WEEKLY;BYDAY=MO,WE",
			"arroser tous les 3 jours":                   "arroser 0602 *DAILY;INTERVAL=3",
			"appeler Bob dans 20 minutes":                "appeler Bob 0602T1020",
			"anniversaire 1er janvier 2027":              "anniversaire 20270101",
			"rapport mardi prochain":                     "rapport 0609",
			"fête 12/06 à 20h pendant 2 heures":          "fête 0612T2000 - 0612T2200",
			"déjeuner à midi aujourd’hui":                "déjeuner 0602T1200",
			"loyer mensuel":                              "loyer 0602 *MONTHLY",
		},
		"it": {
			"pranzo con Ana venerdì alle 12:30 da Noma": "pranzo con Ana 0605T1230 @Noma",
			"dentista domani alle 9":                    "dentista 0603T0900",
			"dentista dopodomani alle 14.30":            "dentista 0604T1430",
			"riunione il 12 giugno dalle 10 alle 11:30": "riunione 0612T1000 - 0612T1130",
			"cena stasera":                              "cena 0602T1900",
			"yoga ogni lunedì e mercoledì alle 18":      "yoga 0603T1800 *WEEKLY;BYDAY=MO,WE",
			"annaffiare ogni 3 giorni":                  "annaffiare 0602 *DAILY;INTERVAL=3",
			"chiamare Bob tra 20 minuti":                "chiamare Bob 0602T1020",
			"compleanno 3 gennaio 2027":                 "compleanno 20270103",
			"relazione martedì prossimo":                "relazione 0609",
			"festa 12/6 alle 20 per 2 ore":              "festa 0612T2000 - 0612T2200",
			"pranzo domani a mezzogiorno":               "pranzo 0603T1200",
			"affitto mensile":                           "affitto 0602 *MONTHLY",
		},
		"nl": {
			"lunch met Ana vrijdag 12:30 bij Noma":    "lunch met Ana 0605T1230 @Noma",
			"tandarts morgen om 9 uur":                "tandarts 0603T0900",
			"tandarts overmorgen 14.30 uur":           "tandarts 0604T1430",
			"overleg op 12 juni van 10 tot 11:30":     "overleg 0612T1000 - 0612T1130",
			"film vandaag om half acht 's avonds":     "film 0602T1930",
			"eten vanavond":                           "eten 0602T1900",
			"yoga elke maandag en woensdag om 18 uur": "yoga 0603T1800 *WEEKLY;BYDAY=MO,WE",
			"planten water geven elke 3 dagen":        "planten water geven 0602 *DAILY;INTERVAL=3",
			"Bob bellen over 20 minuten":              "Bob bellen 0602T1020",
			"verjaardag 3 januari 2027":               "verjaardag 20270103",
			"verslag volgende dinsdag":                "verslag 0609",
			"feest 12/6 om 20u gedurende 2 uur":       "feest 0612T2000 - 0612T2200",
			"huur maandelijks":                        "huur 0602 *MONTHLY",
		},
		"pt-BR": {
			"almoço com Ana sexta às 12:30 no Noma":     "almoço com Ana 0605T1230 @Noma",
			"dentista amanhã às 9":                      "dentista 0603T0900",
			"dentista depois de amanhã às 14h30":        "dentista 0604T1430",
			"reunião 12 de junho das 10 às 11:30":       "reunião 0612T1000 - 0612T1130",
			"jantar hoje à noite":                       "jantar 0602T1900",
			"ioga toda segunda-feira e quarta às 18:00": "ioga 0603T1800 *WEEKLY;BYDAY=MO,WE",
			"regar a cada 3 dias":                       "regar a 0602 *DAILY;INTERVAL=3",
			"ligar para Bob em 20 minutos":              "ligar para Bob 0602T1020",
			"aniversário 3 de janeiro de 2027":          "aniversário 20270103",
			"relatório próxima terça":                   "relatório 0609",
			"festa 12/6 às 20h durante 2 horas":         "festa 0612T2000 - 0612T2200",
			"almoço amanhã ao meio-dia":                 "almoço 0603T1200",
			"aluguel mensal":                            "aluguel 0602 *MONTHLY",
		},
	} {
		r := For(locale)
		for text, want := range sentences {
			if rest, ok := strings.CutSuffix(want, "0602T0700+1"); ok {
				want = rest + "0603T0700"
			}
			if got := written(r.Read(text, now), z); got != want {
				t.Errorf("%s: %q is\n\t%s, want\n\t%s", locale, text, got, want)
			}
		}
	}
}

func TestATimeWithoutADayIsOfTheDayItWasBegunOn(t *testing.T) {
	z := zone(t)
	now := time.Date(2026, 6, 2, 10, 0, 0, 0, z)
	for _, c := range []struct {
		text  string
		begun int
		want  string
	}{
		{"x 9:00", 2, "x 0603T0900"},
		{"x 9:00", 5, "x 0605T0900"},
		{"x 9:00", 1, "x 0601T0900"},
		{"x tomorrow 9:00", 5, "x 0603T0900"},
		{"x every monday 9:00", 5, "x 0608T0900 *WEEKLY;BYDAY=MO"},
		{"x every day", 5, "x 0605 *DAILY"},
		{"x", 5, "x"},
	} {
		if got := written(For("en").ReadOn(c.text, now, time.Date(2026, 6, c.begun, 17, 0, 0, 0, z)), z); got != c.want {
			t.Errorf("%q begun on %d June is %s, want %s", c.text, c.begun, got, c.want)
		}
	}
}

func TestMarksAreOfEveryLanguage(t *testing.T) {
	now := time.Date(2026, 6, 2, 10, 0, 0, 0, zone(t))
	for text, want := range map[string]int64{"milk !!!": 1, "milk !!": 5, "! milk": 9, "milk!": 0, "milk !High": 1, "!medium milk": 5, "milk !low": 9, "milk !tall": 0} {
		got := For("nb").Read(text+" #errand #2", now)
		if got.Priority != want || !slices.Equal(got.Categories, []string{"errand"}) {
			t.Errorf("%q: %+v", text, got)
		}
	}
	for locale, text := range map[string]string{"de": "Milch !hoch", "es": "leche !alta", "fr": "lait !haute", "it": "latte !alta", "nl": "melk !hoog", "pt": "leite !alta"} {
		if got := For(locale).Read(text, now); got.Priority != 1 || strings.Contains(got.Summary, "!") {
			t.Errorf("%s: %+v", locale, got)
		}
	}
}

var meanings = map[Meaning]string{OfWhen: "when", OfRepeat: "repeat", OfPriority: "priority", OfCategory: "category", OfList: "list", OfPlace: "place"}

// The words that something was read from are those of the text itself, however
// they were written, and what is taken literally is part of the summary.
func TestTheWordsThatWereReadAreKnown(t *testing.T) {
	now := time.Date(2026, 6, 2, 10, 0, 0, 0, zone(t))
	for _, c := range []struct {
		text    string
		literal []string
		want    string
	}{
		{"Call Ana tomorrow 9:00 !high #work", nil, "Call Ana|when:tomorrow|when:9:00|priority:!high|category:#work"},
		{"Lunch  friday, 12:30 at  Noma", nil, "Lunch|when:friday|when:12:30|place:at  Noma"},
		{"Lunch @Noma every monday until june 30", nil, "Lunch|place:@Noma|repeat:every monday|repeat:until june 30"},
		{`"Friday" plan friday`, nil, "Friday plan|when:friday"},
		{"Café à Orléans friday", nil, "Café à Orléans|when:friday"},
		{"nothing", nil, "nothing"},
		{"Read March 12 friday", []string{"march 12"}, "Read March 12|when:friday"},
		{"Watch Friday friday", []string{"friday"}, "Watch Friday friday"},
		{`Read " March 12 " friday`, nil, "Read March 12|when:friday"},
		{"Think !high", []string{"!HIGH"}, "Think !high"},
		{"Meet at Noma", []string{"at Noma"}, "Meet at Noma"},
		{"Call Ana tomorrow", []string{"friday"}, "Call Ana|when:tomorrow"},
	} {
		e := For("en").Literally(c.literal...).Read(c.text, now)
		got := []string{e.Summary}
		for _, s := range e.Said {
			got = append(got, meanings[s.Meaning]+":"+c.text[s.From:s.To])
		}
		if strings.Join(got, "|") != c.want {
			t.Errorf("%q but %q: %q, want %q", c.text, c.literal, strings.Join(got, "|"), c.want)
		}
	}
}

func TestAWordNamesAList(t *testing.T) {
	now := time.Date(2026, 6, 2, 10, 0, 0, 0, zone(t))
	list := func(id calendarapi.CalendarID, name string) calendarapi.Calendar {
		return calendarapi.Calendar{ID: id, Look: calendarapi.Look{Name: name}}
	}
	r := For("en").Among([]calendarapi.Calendar{list("w", "Work"), list("h", "Home Office"), list("c", "Café"), list("w2", "work")})
	for text, want := range map[string]string{
		"x #work": "w []", "x #HomeOffice #urgent": "h [urgent]", "x #home-office": "h []",
		"x #cafe #work": "c [work]", "x #home": " [home]", "x work": " []", `x "#work"`: " []", "x #": " []",
	} {
		if e := r.Read(text, now); fmt.Sprintf("%s %v", e.List, e.Categories) != want {
			t.Errorf("%q names %q and %q, want %q", text, e.List, e.Categories, want)
		}
	}
}

func TestAnEventHasAnEnd(t *testing.T) {
	z := zone(t)
	now := time.Date(2026, 6, 2, 10, 0, 0, 0, z)
	for text, want := range map[string]string{"x": "0602 0603", "x tomorrow": "0603 0604", "x 11:00": "0602T11 0602T12", "x 11:00-13:00": "0602T11 0602T13"} {
		e := For("en").Read(text, now).Event(now, time.Hour)
		layout := "0102T15"
		if e.Start.Kind == calendarapi.Day {
			layout = "0102"
		}
		if got := e.Start.In(z).Format(layout) + " " + e.End.In(z).Format(layout); got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
	if d := For("en").Read("milk friday !!", now).Todo(); d.Summary != "milk" || d.Due.In(z).Day() != 5 || d.Priority != 5 {
		t.Errorf("a todo: %+v", d)
	}
}

func FuzzRead(f *testing.F) {
	for _, text := range []string{"lunch with Ana friday 12:30 at Noma", "a, b \"c 12-14 june\" every", "31/2 24:59 12-", "in 999 years half", "every monday and"} {
		f.Add(text)
	}
	now := time.Date(2026, 6, 2, 10, 0, 0, 0, zone(f))
	var readers []Reader
	for _, name := range []string{"de", "en", "es", "fr", "it", "nl", "pt"} {
		readers = append(readers, For(name))
	}
	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > 300 {
			return
		}
		for _, r := range readers {
			e := r.Read(text, now)
			if !e.End.IsZero() && e.End.In(now.Location()).Before(e.Start.In(now.Location())) {
				t.Errorf("%q ends before it starts: %+v", text, e)
			}
			at := 0
			for _, s := range e.Said {
				if s.From < at || s.To <= s.From || s.To > len(text) || strings.TrimSpace(text[s.From:s.To]) != text[s.From:s.To] {
					t.Fatalf("%q was read from %+v", text, e.Said)
				}
				at = s.To
			}
		}
	})
}
