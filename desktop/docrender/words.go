package docrender

import (
	"fmt"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/eventwords"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	libi18n "github.com/stubbedev/lys/lib/i18n"
	"github.com/stubbedev/lys/lib/third_party/folio/html"
)

// Options are what a document composes rather than reads, such as a
// calendar's labels and dates, said in the first of langs the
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
	l, err := i18n.Select(shelllocale.Assets(), langs)
	if err != nil {
		return words{}, fmt.Errorf("docrender: the languages %v: %w", langs, err)
	}
	names := make([]string, len(langs))
	for i, id := range langs {
		names[i] = strings.ReplaceAll(id.String(), "-", "_")
	}
	return words{Words: eventwords.In(l), l: l, locales: libi18n.LocalesOf(names)}, nil
}

// words are folio's words in a loader's language, and the locales of the
// reader's languages, as asked for, a file's localized values are chosen
// by, as POSIX names them (de_AT, de).
type words struct {
	eventwords.Words
	l       *i18n.Loader
	locales []string
}

// labelMessages are the messages labelling an event's lines, a
// contact's and a certificate's, and naming what a certificate file
// holds besides certificates.
var labelMessages = map[html.Label]string{
	html.LabelWhen:        eventwords.When,
	html.LabelLocation:    eventwords.Location,
	html.LabelRepeats:     eventwords.Repeats,
	html.LabelOrganizer:   eventwords.Organizer,
	html.LabelAttendees:   eventwords.Attendees,
	html.LabelCancelled:   eventwords.Cancelled,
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
	return w.Say(id)
}

func (w words) Day(t time.Time) string { return w.l.Date(t) }

func (w words) Label(l html.Label) string {
	id, ok := labelMessages[l]
	if !ok {
		panic(fmt.Sprintf("docrender: label %d has no message", l))
	}
	return w.Say(id)
}

// Localized is key's value among a desktop entry's entries for the
// reader's languages, as the desktop entry parser localizes it.
func (w words) Localized(key string, entries map[string]string) string {
	v, _ := desktopentry.Localized(entries, key, w.locales)
	return v
}
