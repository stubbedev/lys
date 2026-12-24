package op

import (
	"context"
	"encoding"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"math"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/ctl/locale"
)

// Type is the JSON type of a parameter's value.
type Type string

// The types of a value.
const (
	String  Type = "string"
	Boolean Type = "boolean"
	Integer Type = "integer"
	Number  Type = "number"
)

// Candidate is one completion of a parameter.
type Candidate struct {
	Value string
	Help  locale.Text
}

// Enumerated is a type whose values are few and known. A parameter of
// such a type takes no other.
type Enumerated interface{ Values() []string }

// Param is one parameter of an operation, bound to the field that takes
// its value.
type Param struct {
	Name      string
	Shorthand string
	Help      locale.Text
	// Positional is an argument without a name on the command line; any
	// other parameter is a flag.
	Positional bool
	Required   bool
	// Repeats marks a parameter that takes any number of values.
	Repeats bool
	Type    Type
	// Values is every value the parameter takes, nil when any will do.
	Values []string
	// Default is the value of a parameter that is not given, empty when
	// that is none.
	Default string
	// Stdin marks a parameter that a command line may leave to standard
	// input, by giving it as "-".
	Stdin bool
	// Secret marks a value that is never shown, which a command line takes
	// only as "-".
	Secret bool
	// Files marks the path of a file.
	Files bool
	// Complete lists what the parameter could be, given the parameters
	// before it; nil when nobody knows.
	Complete func(context.Context) ([]Candidate, error)

	into  reflect.Value
	given bool
}

// Arg is a required argument. T is a string, boolean, number, duration,
// File, Secret, encoding.TextUnmarshaler or Enumerated string type, a slice
// of one, which takes every argument that is left, or a pointer to one,
// which stays nil when the argument is not given.
func Arg[T any](name string, into *T, help locale.Text) Param {
	p := param(name, into, help)
	p.Positional, p.Required = true, true
	return p
}

// OptionalArg is an argument that may be left out.
func OptionalArg[T any](name string, into *T, help locale.Text) Param {
	p := Arg(name, into, help)
	p.Required = false
	return p
}

// Flag is an optional parameter with a name.
func Flag[T any](name string, into *T, help locale.Text) Param { return param(name, into, help) }

// Short gives a flag a one-letter name too.
func (p Param) Short(letter rune) Param {
	p.Shorthand = string(letter)
	return p
}

// OrStdin lets a command line leave the value to standard input.
func (p Param) OrStdin() Param {
	p.Stdin = true
	return p
}

// Completing completes the parameter with what list returns.
func (p Param) Completing(list func(context.Context) ([]Candidate, error)) Param {
	p.Complete = list
	return p
}

// CompletingFrom is the completion that asks service.
func CompletingFrom[S any](service Service[S], list func(context.Context, S) ([]Candidate, error)) func(context.Context) ([]Candidate, error) {
	return func(ctx context.Context) ([]Candidate, error) {
		client, err := service.Dial(ctx)
		if err != nil {
			return nil, err
		}
		return list(ctx, client)
	}
}

// Label is the parameter as help and errors write it: NAME or --name.
func (p *Param) Label() string {
	if p.Positional {
		return strings.ToUpper(p.Name)
	}
	return "--" + p.Name
}

// Property is the parameter's name in JSON.
func (p *Param) Property() string { return strings.ReplaceAll(p.Name, "-", "_") }

// Set gives the parameter the value text says; one that repeats gets
// another.
func (p *Param) Set(text string) error {
	if err := p.set(text); err != nil {
		return &locale.Error{Text: locale.Verbatim(p.Label()), Err: err}
	}
	return nil
}

func (p *Param) set(text string) error {
	target, commit := p.target()
	if err := p.parse(target, text); err != nil {
		return err
	}
	commit()
	p.given = true
	return nil
}

func param(name string, into any, help locale.Text) Param {
	p := Param{Name: name, Help: help, into: reflect.ValueOf(into).Elem()}
	scalar := p.into.Type()
	if scalar.Kind() == reflect.Slice {
		p.Repeats = true
		scalar = scalar.Elem()
	}
	if scalar.Kind() == reflect.Pointer {
		scalar = scalar.Elem()
	}
	zero := reflect.New(scalar).Interface()
	p.Type = typeOf(name, zero)
	if enumerated, ok := zero.(Enumerated); ok {
		p.Values = enumerated.Values()
	}
	_, p.Files = zero.(*File)
	_, p.Secret = zero.(*Secret)
	p.Stdin = p.Secret
	if !p.Repeats && !p.into.IsZero() {
		p.Default = fmt.Sprint(reflect.Indirect(p.into).Interface())
	}
	return p
}

func typeOf(name string, zero any) Type {
	switch zero.(type) {
	case encoding.TextUnmarshaler, *time.Duration:
		return String
	}
	t := reflect.TypeOf(zero).Elem()
	basic, ok := basicType(t)
	if !ok {
		panic(fmt.Sprintf("op: parameter %s is a %s, which has no text form", name, t))
	}
	return basic
}

// basicType is the type of t's kind, false when it is none of the types.
func basicType(t reflect.Type) (Type, bool) {
	switch t.Kind() {
	case reflect.String:
		return String, true
	case reflect.Bool:
		return Boolean, true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return Integer, true
	case reflect.Float32, reflect.Float64:
		return Number, true
	default:
		return "", false
	}
}

func (p *Param) target() (value reflect.Value, commit func()) {
	field := p.into
	element := field.Type()
	if p.Repeats {
		element = element.Elem()
	}
	fresh := reflect.New(element).Elem()
	value = fresh
	if element.Kind() == reflect.Pointer {
		fresh.Set(reflect.New(element.Elem()))
		value = fresh.Elem()
	}
	return value, func() {
		if p.Repeats {
			field.Set(reflect.Append(field, fresh))
			return
		}
		field.Set(fresh)
	}
}

func (p *Param) parse(value reflect.Value, text string) error {
	if p.Values != nil && !slices.Contains(p.Values, text) {
		return locale.Fail("ctl-error-not-one-of", quoted(text), locale.Str("values", strings.Join(p.Values, ", ")))
	}
	switch v := value.Addr().Interface().(type) {
	case encoding.TextUnmarshaler:
		return v.UnmarshalText([]byte(text))
	case *time.Duration:
		d, err := time.ParseDuration(text)
		if err != nil {
			return locale.Fail("ctl-error-not-duration", quoted(text))
		}
		*v = d
		return nil
	default:
		return parseScalar(value, text)
	}
}

func parseScalar(value reflect.Value, text string) error {
	bits := func() int { return value.Type().Bits() }
	switch value.Kind() {
	case reflect.String:
		if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
			return locale.Fail("ctl-error-not-utf8")
		}
		value.SetString(text)
	case reflect.Bool:
		b, err := strconv.ParseBool(text)
		if err != nil {
			return locale.Fail("ctl-error-not-boolean", quoted(text))
		}
		value.SetBool(b)
	case reflect.Float32, reflect.Float64:
		f, err := strconv.ParseFloat(text, bits())
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return locale.Fail("ctl-error-not-number", quoted(text))
		}
		value.SetFloat(f)
	default:
		if value.CanUint() {
			u, err := strconv.ParseUint(text, 10, bits())
			if err != nil {
				return locale.Fail("ctl-error-not-natural", quoted(text), locale.Str("largest", strconv.FormatUint(uint64(math.MaxUint64)>>(64-bits()), 10)))
			}
			value.SetUint(u)
			return nil
		}
		i, err := strconv.ParseInt(text, 10, bits())
		if err != nil {
			return locale.Fail("ctl-error-not-integer", quoted(text))
		}
		value.SetInt(i)
	}
	return nil
}

func (p *Param) decode(raw jsontext.Value) error {
	if !p.Repeats {
		return p.decodeOne(raw)
	}
	var items []jsontext.Value
	if err := json.Unmarshal(raw, &items); err != nil {
		return locale.Fail("ctl-error-not-array", locale.Str("name", p.Property()), p.quote(raw))
	}
	for _, item := range items {
		if err := p.decodeOne(item); err != nil {
			return err
		}
	}
	return nil
}

func (p *Param) decodeOne(raw jsontext.Value) error {
	wrong := func() error {
		return locale.Fail("ctl-error-not-json-type", locale.Str("name", p.Property()), p.quote(raw), locale.Str("type", string(p.Type)))
	}
	text := string(raw)
	switch raw.Kind() {
	case jsontext.KindString:
		if p.Type != String {
			return wrong()
		}
		if err := json.Unmarshal(raw, &text); err != nil {
			return &locale.Error{Text: locale.Verbatim(p.Property()), Err: err}
		}
	case jsontext.KindTrue, jsontext.KindFalse:
		if p.Type != Boolean {
			return wrong()
		}
	case jsontext.KindNumber:
		if p.Type != Integer && p.Type != Number {
			return wrong()
		}
	default:
		return wrong()
	}
	if err := p.set(text); err != nil {
		return &locale.Error{Text: locale.Verbatim(p.Property()), Err: err}
	}
	return nil
}

// quote is raw as an error may repeat it.
func (p *Param) quote(raw jsontext.Value) locale.Arg {
	if p.Secret {
		return locale.Said("value", locale.Key("ctl-secret-value"))
	}
	return locale.Str("value", string(raw))
}

// quoted is text as an error repeats it.
func quoted(text string) locale.Arg { return locale.Str("value", strconv.Quote(text)) }

// File is the path of a file. A relative path becomes absolute, since the
// service that opens it runs elsewhere.
type File string

// UnmarshalText reads a path.
func (f *File) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		return locale.Fail("ctl-error-no-path")
	}
	path, err := filepath.Abs(string(text))
	if err != nil {
		return locale.Wrap(err, "ctl-error-find-file", quoted(string(text)))
	}
	*f = File(path)
	return nil
}

// Strings is the values of a parameter that repeats as plain strings.
func Strings[T ~string](values []T) []string {
	plain := make([]string, len(values))
	for i, value := range values {
		plain[i] = string(value)
	}
	return plain
}
