package docrender

import (
	"fmt"
	"strings"
	"time"

	libi18n "github.com/stubbedev/lys/lib/i18n"
	"github.com/stubbedev/lys/lib/third_party/folio/html"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n"
	shelllocales "github.com/stubbedev/lys/desktop/i18n/locales/shell"
)

// Options are what a document composes rather than reads, such as a
// message's header labels and date, said in the first of langs the
// shell's catalogues have, English without one, with its times in zone;
// the moment it is read at (html.Options.Now) is the caller's to set.
func Options(zone *time.Location, langs []i18n.LangID) (html.Options, error) {
	w, err := wordsOf(langs)
	if err != nil {
		return html.Options{}, err
	}
	return html.Options{Zone: zone, Words: w}, nil
}

// wordsOf are the words of the first of langs the shell's catalogues
// have, English without one.
func wordsOf(langs []i18n.LangID) (words, error) {
	l, err := i18n.Select(i18n.NewAssets(shelllocales.FS), langs)
	if err != nil {
		return words{}, fmt.Errorf("docrender: the languages %v: %w", langs, err)
	}
	names := make([]string, len(langs))
	for i, id := range langs {
		names[i] = strings.ReplaceAll(id.String(), "-", "_")
	}
	return words{l: l, locales: libi18n.LocalesOf(names)}, nil
}

// words are folio's words in a loader's language, and the locales of the
// reader's languages, as asked for, a file's localized values are chosen
// by, as POSIX names them (de_AT, de). The
// isolation marks the loader sets around what it puts into a message are
// left out: a page lays its text out as it is, and its text is searched
// as written.
type words struct {
	l       *i18n.Loader
	locales []string
}

// say is the message id with args, without isolation marks.
func (w words) say(id string, args ...i18n.Arg) string {
	return isolation.Replace(w.l.Get(id, args...))
}

var isolation = strings.NewReplacer("\u2068", "", "\u2069", "")

// labelMessages are the messages labelling a message's header lines, an
// event's, a contact's and a certificate's, and naming what a
// certificate file holds besides certificates.
var labelMessages = map[html.Label]string{
	html.LabelFrom:        "preview-mail-from",
	html.LabelTo:          "preview-mail-to",
	html.LabelCc:          "preview-mail-cc",
	html.LabelSubject:     "preview-mail-subject",
	html.LabelDate:        "preview-mail-date",
	html.LabelWhen:        "preview-event-when",
	html.LabelLocation:    "preview-event-location",
	html.LabelRepeats:     "preview-event-repeats",
	html.LabelOrganizer:   "preview-event-organizer",
	html.LabelAttendees:   "preview-event-attendees",
	html.LabelPhone:       "preview-contact-phone",
	html.LabelMobile:      "preview-contact-mobile",
	html.LabelFax:         "preview-contact-fax",
	html.LabelEmail:       "preview-contact-email",
	html.LabelAddress:     "preview-contact-address",
	html.LabelWebsite:     "preview-contact-website",
	html.LabelBirthday:    "preview-contact-birthday",
	html.LabelSubjectName: "preview-cert-subject",
	html.LabelIssuerName:  "preview-cert-issuer",
	html.LabelSerial:      "preview-cert-serial",
	html.LabelVersion:     "preview-cert-version",
	html.LabelSignature:   "preview-cert-signature",
	html.LabelNotBefore:   "preview-cert-not-before",
	html.LabelNotAfter:    "preview-cert-not-after",
	html.LabelPublicKey:   "preview-cert-public-key",
	html.LabelKeyUsage:    "preview-cert-key-usage",
	html.LabelExtKeyUsage: "preview-cert-ext-key-usage",
	html.LabelAltNames:    "preview-cert-alt-names",
	html.LabelAuthority:   "preview-cert-authority",
	html.LabelSHA256:      "preview-cert-sha256",
	html.LabelSHA1:        "preview-cert-sha1",
	html.LabelPrivateKey:  "preview-cert-private-key",
	html.LabelRequest:     "preview-cert-request",
	html.LabelProtected:   "preview-cert-protected",
	html.LabelYes:         "preview-yes",
	html.LabelNo:          "preview-no",
	html.LabelStatus:      "preview-cert-status",
	html.LabelValid:       "preview-cert-valid",
	html.LabelExpired:     "preview-cert-expired",
	html.LabelNotYetValid: "preview-cert-not-yet-valid",
}

// placeMessages are the messages saying whose a contact's line is.
var placeMessages = map[html.Place]string{
	html.PlaceHome: "preview-place-home",
	html.PlaceWork: "preview-place-work",
}

func (w words) Place(p html.Place) string {
	id, ok := placeMessages[p]
	if !ok {
		panic(fmt.Sprintf("docrender: place %d has no message", p))
	}
	return w.say(id)
}

func (w words) Day(t time.Time) string { return w.l.Date(t) }

func (w words) Label(l html.Label) string {
	id, ok := labelMessages[l]
	if !ok {
		panic(fmt.Sprintf("docrender: label %d has no message", l))
	}
	return w.say(id)
}

func (w words) DateTime(t time.Time) string { return w.l.WeekdayDateTime(t) }

func (w words) Date(t time.Time) string { return w.l.WeekdayDate(t) }

func (w words) Time(t time.Time) string { return w.l.Time(t) }

func (w words) Size(n int) string { return w.l.DecimalByteSize(uint64(max(n, 0))) }

// everyMessages are the messages of each frequency an event repeats at.
var everyMessages = map[html.Frequency]string{
	html.RepeatsDaily:   "preview-repeat-daily",
	html.RepeatsWeekly:  "preview-repeat-weekly",
	html.RepeatsMonthly: "preview-repeat-monthly",
	html.RepeatsYearly:  "preview-repeat-yearly",
}

// nthKeys are the keys of preview-repeat-on-nth for the first to the
// fifth weekday of a month, and the last.
var nthKeys = map[int]string{1: "first", 2: "second", 3: "third", 4: "fourth", 5: "fifth", -1: "last"}

// aWeek are a day of each weekday, Sunday first.
var aWeek = time.Date(2026, time.January, 4, 12, 0, 0, 0, time.UTC)

func (w words) weekday(d time.Weekday) string { return w.l.Weekday(aWeek.AddDate(0, 0, int(d))) }

// Repeats says how an event repeats: every so many days, weeks, months
// or years, on which weekdays or which day of the month, how many times
// or until when, its last day in zone; a rule it cannot say is a custom
// schedule.
func (w words) Repeats(r html.Recurrence, zone *time.Location) string {
	id, ok := everyMessages[r.Every]
	if !ok {
		return w.say("preview-repeat-custom")
	}
	parts := []string{w.say(id, i18n.Int("interval", int64(r.Interval)))}
	switch {
	case len(r.Weekdays) > 0 && r.Nth != 0:
		key, ok := nthKeys[r.Nth]
		if !ok {
			return w.say("preview-repeat-custom")
		}
		parts = append(parts, w.say("preview-repeat-on-nth", i18n.Str("nth", key), i18n.Str("weekday", w.weekday(r.Weekdays[0]))))
	case len(r.Weekdays) > 0:
		days := make([]string, len(r.Weekdays))
		for i, d := range r.Weekdays {
			days[i] = w.weekday(d)
		}
		parts = append(parts, w.say("preview-repeat-on-days", i18n.Str("days", strings.Join(days, ", "))))
	case r.MonthDay > 0:
		parts = append(parts, w.say("preview-repeat-on-day", i18n.Int("day", int64(r.MonthDay))))
	}
	switch {
	case r.Count > 0:
		parts = append(parts, w.say("preview-repeat-times", i18n.Int("count", int64(r.Count))))
	case !r.Until.IsZero():
		until := r.Until
		if !r.UntilDay {
			until = until.In(zone)
		}
		parts = append(parts, w.say("preview-repeat-until", i18n.Str("date", w.l.Date(until))))
	}
	return strings.Join(parts, " ")
}

// Localized is key's value among a desktop entry's entries for the
// reader's languages, as the desktop entry parser localizes it.
func (w words) Localized(key string, entries map[string]string) string {
	v, _ := desktopentry.Localized(entries, key, w.locales)
	return v
}
