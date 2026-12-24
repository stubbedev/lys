package locale

import (
	"github.com/stubbedev/lys/desktop/i18n"
)

type Text interface {
	In(l *i18n.Loader) string
}

type Key string

func (k Key) In(l *i18n.Loader) string { return l.Get(string(k)) }

type Verbatim string

func (v Verbatim) In(*i18n.Loader) string { return string(v) }

type Arg func(*i18n.Loader) i18n.Arg

type message struct {
	key  Key
	args []Arg
}

func Say(key Key, args ...Arg) Text { return message{key: key, args: args} }

func (m message) In(l *i18n.Loader) string {
	args := make([]i18n.Arg, len(m.args))
	for i, arg := range m.args {
		args[i] = arg(l)
	}
	return i18n.Unisolated(l.Get(string(m.key), args...))
}

func Str(name, value string) Arg {
	return func(*i18n.Loader) i18n.Arg { return i18n.Str(name, value) }
}

func Int[N ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64](name string, n N) Arg {
	return func(*i18n.Loader) i18n.Arg { return i18n.Int(name, int64(n)) }
}

func Float(name string, f float64) Arg {
	return func(*i18n.Loader) i18n.Arg { return i18n.Float(name, f) }
}

func Said(name string, t Text) Arg {
	return func(l *i18n.Loader) i18n.Arg { return i18n.Str(name, t.In(l)) }
}

func Because(what Text, err error) Text {
	return Say("ctl-cause", Said("what", what), func(l *i18n.Loader) i18n.Arg { return i18n.Str("detail", ErrorIn(err, l)) })
}

type Error struct {
	Text Text
	Err  error
}

func Fail(key Key, args ...Arg) error { return &Error{Text: Say(key, args...)} }

func Wrap(err error, key Key, args ...Arg) error {
	return &Error{Text: Say(key, args...), Err: err}
}

func (e *Error) Unwrap() error { return e.Err }

func (e *Error) Error() string { return e.In(English()) }

func (e *Error) In(l *i18n.Loader) string {
	if e.Err == nil {
		return e.Text.In(l)
	}
	return Because(e.Text, e.Err).In(l)
}

func ErrorIn(err error, l *i18n.Loader) string {
	if t, ok := err.(Text); ok {
		return t.In(l)
	}
	return err.Error()
}

func In(t Text, l *i18n.Loader) string {
	if t == nil {
		return ""
	}
	return t.In(l)
}
