package op

import (
	"strconv"
	"time"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/desktop/i18n"
)

// Tone is what a value says beyond its text.
type Tone uint8

const (
	// Plain is a value like any other.
	Plain Tone = iota
	// Muted is secondary: an identifier, a detail.
	Muted
	// Good, Warn and Bad judge a state.
	Good
	Warn
	Bad
	// Active is the item in use among several.
	Active
)

// Value is a piece of text to show.
type Value struct {
	// Text is somebody else's words, or a number, as they are.
	Text string
	// Said is what is said in the catalogue's words instead, nil for Text.
	Said locale.Text
	Tone Tone
	// Number marks a quantity, which a column aligns by its last digit.
	Number bool
}

// In is the value in a tone.
func (v Value) In(tone Tone) Value {
	v.Tone = tone
	return v
}

// Text is a value that is its own text.
func Text[T ~string](s T) Value { return Value{Text: string(s)} }

// Message is a value in the catalogue's words.
func Message(said locale.Text) Value { return Value{Said: said} }

// Words is the value in l's words.
func (v Value) Words(l *i18n.Loader) string {
	if v.Said == nil {
		return v.Text
	}
	return v.Said.In(l)
}

// Count is a whole number.
func Count[T ~int | ~int32 | ~int64 | ~uint | ~uint32 | ~uint64](n T) Value {
	text := strconv.FormatUint(uint64(n), 10)
	if n < 0 {
		text = strconv.FormatInt(int64(n), 10)
	}
	return Value{Text: text, Number: true}
}

// Percent is a percentage, rounded to a whole one.
func Percent[T ~int | ~float64](p T) Value {
	return Value{Text: strconv.FormatFloat(float64(p), 'f', 0, 64) + "%", Number: true}
}

// YesNo is a condition.
func YesNo(b bool) Value {
	if b {
		return Message(locale.Key("ctl-yes"))
	}
	return Message(locale.Key("ctl-no")).In(Muted)
}

// If is v when the condition holds and an empty value when it does not.
func If(condition bool, v Value) Value {
	if !condition {
		return Value{Number: v.Number}
	}
	return v
}

const byteUnit = 1024

// Bytes is a size, in the largest unit it fills.
func Bytes(n uint64) Value {
	if n < byteUnit {
		return Value{Text: strconv.FormatUint(n, 10) + " B", Number: true}
	}
	size, unit := float64(n)/byteUnit, 0
	const units = "KMGTPE"
	for size >= byteUnit && unit < len(units)-1 {
		size /= byteUnit
		unit++
	}
	return Value{Text: strconv.FormatFloat(size, 'f', 1, 64) + " " + units[unit:unit+1] + "iB", Number: true}
}

// Duration is a length of time, to the second.
func Duration(d time.Duration) Value {
	return Value{Text: d.Round(time.Second).String(), Number: true}
}

// Time is a moment, to the minute, in the location of t.
func Time(t time.Time) Value { return Text(t.Format("2006-01-02 15:04")) }

// Document describes a result: blocks, one under the other.
type Document []Block

// Block is a Table, a Record, a Line, a Prose, a Raw or an Aside.
type Block interface{ block() }

// Table is a list of things alike.
type Table struct {
	Labels []locale.Key
	Rows   []Row
	// Marked says that some row may be the active one, so that the table
	// has a place to mark it.
	Marked bool
	// Empty is what to tell a person when there are no rows, as in "no
	// outputs".
	Empty locale.Text
}

// Row is one thing in a Table, a value for each label.
type Row struct {
	Cells  []Value
	Active bool
}

// Record is one thing, field by field.
type Record struct {
	Labels []locale.Key
	Values []Value
}

// Line is a short answer: a few values on one line. An empty value is
// left out.
type Line []Value

// Prose is text of several lines that somebody wrote, such as a mail.
type Prose string

// Raw is content to pass on exactly as it is, such as the clipboard's; a
// terminal gets the end of its last line too.
type Raw []byte

// Aside is a line for who follows along. It is no part of the result, so it
// goes where the errors go.
type Aside struct{ Said locale.Text }

func (Aside) block()  {}
func (Table) block()  {}
func (Record) block() {}
func (Line) block()   {}
func (Prose) block()  {}
func (Raw) block()    {}

// Field is one labelled value of a T: a column of a table, or a line of a
// record.
type Field[T any] struct {
	Label locale.Key
	Value func(T) Value
}

// Fields is what to show of a T. Declared beside the type, it serves
// every operation that returns one or a list of them.
type Fields[T any] []Field[T]

func (f Fields[T]) labels() []locale.Key {
	labels := make([]locale.Key, len(f))
	for i := range f {
		labels[i] = f[i].Label
	}
	return labels
}

func (f Fields[T]) of(item T) []Value {
	values := make([]Value, len(f))
	for i := range f {
		values[i] = f[i].Value(item)
	}
	return values
}

// Record is the view of one T.
func (f Fields[T]) Record(item T) Document {
	return Document{Record{Labels: f.labels(), Values: f.of(item)}}
}

// Table is the view of a list of Ts. active finds the one in use, nil
// when there is no such thing; empty is what to say of an empty list.
func (f Fields[T]) Table(empty locale.Text, active func(T) bool) func([]T) Document {
	return func(items []T) Document {
		table := Table{Labels: f.labels(), Rows: make([]Row, len(items)), Marked: active != nil, Empty: empty}
		for i, item := range items {
			table.Rows[i] = Row{Cells: f.of(item), Active: active != nil && active(item)}
		}
		return Document{table}
	}
}

// Answer is a one-line document.
func Answer(values ...Value) Document { return Document{Line(values)} }
