package file

import (
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/desktop/i18n"
)

// advice is an error and what to do about it, said after it: the message
// takes the error's words as its $detail.
type advice struct {
	err  error
	key  locale.Key
	args []locale.Arg
}

func advised(err error, key locale.Key, args ...locale.Arg) error {
	return &advice{err: err, key: key, args: args}
}

func (a *advice) Unwrap() error { return a.err }

func (a *advice) Error() string { return a.In(locale.English()) }

func (a *advice) In(l *i18n.Loader) string {
	detail := func(l *i18n.Loader) i18n.Arg { return i18n.Str("detail", locale.ErrorIn(a.err, l)) }
	return locale.Say(a.key, append([]locale.Arg{detail}, a.args...)...).In(l)
}
