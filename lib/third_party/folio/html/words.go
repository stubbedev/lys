package html

import (
	"strconv"
	"time"
)

// Options are how a document says what it composes rather than reads,
// such as a message's header labels and date: the time zone its times
// show in, and its words.
type Options struct {
	Zone  *time.Location
	Words Words
}

// Words say what a document composes, in its reader's language.
type Words interface {
	// Field is the label of a message's header field, such as "From:".
	Field(f Field) string
	// DateTime is a moment, in the zone it is in, with its weekday.
	DateTime(t time.Time) string
	// Size is a file's size, of n bytes.
	Size(n int) string
}

// Field is a header field of a message a page shows.
type Field int

// The header fields a message's page shows, in the order it shows them.
const (
	FieldFrom Field = iota
	FieldTo
	FieldCc
	FieldSubject
	FieldDate
)

// fields are the header fields a message's page shows, in order, by the
// names the message's header gives them.
var fields = [...]struct {
	field Field
	name  string
}{{FieldFrom, "From"}, {FieldTo, "To"}, {FieldCc, "Cc"}, {FieldSubject, "Subject"}, {FieldDate, "Date"}}

// Plain are the options of a reader of no language: times in UTC, a
// header field labelled by its own name, a moment as RFC 3339 has it to
// the minute, with its weekday, and a size in decimal units.
var Plain = Options{Zone: time.UTC, Words: plainWords{}}

type plainWords struct{}

func (plainWords) Field(f Field) string { return fields[f].name + ":" }

func (plainWords) DateTime(t time.Time) string { return t.Format("Monday 2006-01-02 15:04") }

func (plainWords) Size(n int) string { return byteSize(n) }

// byteSize is a size in bytes as a person reads it, in decimal units.
func byteSize(n int) string {
	switch {
	case n < 1000:
		return strconv.Itoa(n) + " bytes"
	case n < 1000*1000:
		return strconv.Itoa((n+500)/1000) + " KB"
	}
	return strconv.FormatFloat(float64(float64(n)/1e6), 'f', 1, 64) + " MB"
}
