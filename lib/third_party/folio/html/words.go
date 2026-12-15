package html

import "time"

// Options are how a document says what it composes rather than reads,
// such as a calendar's labels and dates: the time zone its times
// show in, its words, and the moment it is read at, which a
// certificate's validity is told against; zero for none known, when it
// is not told.
type Options struct {
	Zone  *time.Location
	Words Words
	Now   time.Time
}

// Words say what a document composes, in its reader's language.
type Words interface {
	// Label is the label of a line of an event, a contact or a
	// certificate, such as "Location:".
	Label(l Label) string
	// DateTime is a moment, in the zone it is in, with its weekday.
	DateTime(t time.Time) string
	// Date is a day, with its weekday.
	Date(t time.Time) string
	// Day is a day, without its weekday, such as a birthday.
	Day(t time.Time) string
	// Time is a moment's hour and minute, in the zone it is in.
	Time(t time.Time) string
	// Repeats is how an event repeats, in the zone its times show in.
	Repeats(r Recurrence, zone *time.Location) string
	// Place is whose a contact's phone, address or other line is.
	Place(p Place) string
	// Localized is key's value among a group of a desktop entry's
	// entries, as written, in the reader's language: its variant
	// key[locale] for it (key[de_DE], key[de]), else its own.
	Localized(key string, entries map[string]string) string
}

// Place is whose a line of a contact is: a home's or a work's.
type Place int

// The places a contact's line is of.
const (
	PlaceHome Place = iota
	PlaceWork
)

// Label is a line of an event, a contact or a certificate a page
// shows, or, bare, a thing or a value one names.
type Label int

// The lines of an event, a contact and a certificate, then the bare
// ones.
const (
	LabelWhen Label = iota
	LabelLocation
	LabelRepeats
	LabelOrganizer
	LabelAttendees
	LabelPhone
	LabelMobile
	LabelFax
	LabelEmail
	LabelAddress
	LabelWebsite
	LabelBirthday
	LabelSubjectName
	LabelIssuerName
	LabelSerial
	LabelVersion
	LabelSignature
	LabelNotBefore
	LabelNotAfter
	LabelPublicKey
	LabelKeyUsage
	LabelExtKeyUsage
	LabelAltNames
	LabelAuthority
	LabelSHA256
	LabelSHA1
	LabelPrivateKey
	LabelRequest
	LabelProtected
	LabelYes
	LabelNo
	LabelStatus
	LabelValid
	LabelExpired
	LabelNotYetValid
)

// labelNames are each label's line by the name the file gives it: an
// event's property, a contact's, a certificate's field.
var labelNames = [...]string{
	LabelWhen: "DTSTART", LabelLocation: "LOCATION", LabelRepeats: "RRULE", LabelOrganizer: "ORGANIZER", LabelAttendees: "ATTENDEE",
	LabelPhone: "TEL", LabelMobile: "TEL CELL", LabelFax: "TEL FAX", LabelEmail: "EMAIL", LabelAddress: "ADR", LabelWebsite: "URL", LabelBirthday: "BDAY",
	LabelSubjectName: "Subject", LabelIssuerName: "Issuer", LabelSerial: "Serial Number", LabelVersion: "Version", LabelSignature: "Signature Algorithm",
	LabelNotBefore: "Not Before", LabelNotAfter: "Not After", LabelPublicKey: "Subject Public Key Info", LabelKeyUsage: "Key Usage",
	LabelExtKeyUsage: "Extended Key Usage", LabelAltNames: "Subject Alternative Name", LabelAuthority: "CA", LabelSHA256: "SHA-256",
	LabelSHA1: "SHA-1", LabelPrivateKey: "PRIVATE KEY", LabelRequest: "CERTIFICATE REQUEST", LabelProtected: "ENCRYPTED",
	LabelYes: "TRUE", LabelNo: "FALSE", LabelStatus: "Status", LabelValid: "VALID", LabelExpired: "EXPIRED", LabelNotYetValid: "NOT YET VALID",
}

// bareLabels are the labels that name a thing or a value, said without
// the colon of a line's label.
var bareLabels = map[Label]bool{
	LabelPrivateKey: true, LabelRequest: true, LabelProtected: true, LabelYes: true, LabelNo: true,
	LabelValid: true, LabelExpired: true, LabelNotYetValid: true,
}

// placeNames are each place by the TYPE a vCard gives it.
var placeNames = [...]string{PlaceHome: "HOME", PlaceWork: "WORK"}

// Frequency is how often an event repeats, before its interval.
type Frequency int

// The frequencies an event repeats at, and RepeatsCustom for a rule
// Recurrence says no more of than that it repeats.
const (
	RepeatsCustom Frequency = iota
	RepeatsDaily
	RepeatsWeekly
	RepeatsMonthly
	RepeatsYearly
)

// Recurrence is how an event repeats, as its rule (RRULE) says: every
// Interval days, weeks, months or years (Every), on Weekdays of the
// week, or, monthly, on the Nth (-1 the last) of its one weekday or on
// day MonthDay; Count times, or until Until, a day where UntilDay. Rule
// is the rule as written.
type Recurrence struct {
	Rule     string
	Every    Frequency
	Interval int
	Weekdays []time.Weekday
	Nth      int
	MonthDay int
	Count    int
	Until    time.Time
	UntilDay bool
}

// Plain are the options of a reader of no language: times in UTC, a
// line labelled by the name the file gives it, a moment as RFC 3339 has
// it to the minute, with its weekday, a repeating event's rule as
// written, a contact's place by its TYPE, and a localized value's own.
var Plain = Options{Zone: time.UTC, Words: plainWords{}}

type plainWords struct{}

func (plainWords) Label(l Label) string {
	if bareLabels[l] {
		return labelNames[l]
	}
	return labelNames[l] + ":"
}

func (plainWords) DateTime(t time.Time) string { return t.Format("Monday 2006-01-02 15:04") }

func (plainWords) Date(t time.Time) string { return t.Format("Monday 2006-01-02") }

func (plainWords) Time(t time.Time) string { return t.Format("15:04") }

func (plainWords) Day(t time.Time) string { return t.Format("2006-01-02") }

func (plainWords) Place(p Place) string { return placeNames[p] }

func (plainWords) Localized(key string, entries map[string]string) string { return entries[key] }

func (plainWords) Repeats(r Recurrence, _ *time.Location) string { return r.Rule }
