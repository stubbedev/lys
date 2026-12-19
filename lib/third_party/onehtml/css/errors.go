package css

import (
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/limit"
)

// ErrLimit matches (with errors.Is) every error that reports input beyond a
// limit; the concrete error is a *[LimitError]. It is the same value as
// onehtml.ErrLimit and encoding.ErrLimit.
var ErrLimit = limit.Err

// The names a [LimitError.Limit] can hold.
const (
	// LimitInputSize is the size of the source in bytes ([WithMaxInput]; the
	// functions that take no options hold the default of 16 MiB).
	LimitInputSize = "input size"
	// LimitTokens is the number of tokens in the source ([WithMaxTokens]).
	LimitTokens = "token count"
)

// The outcomes other than success of the single-item parsers ([ParseRule],
// [ParseDeclaration], [ParseValue]), and of the value functions
// ([ParseColor], [ParseQuantity], [NewColor], [Color.Convert],
// [SubstituteVars]). The first three follow CSS Syntax 5.4.
var (
	// ErrEmpty means the input holds nothing but whitespace and comments.
	ErrEmpty = errors.New("css: empty input")
	// ErrInvalid means the input is not the item asked for: not a rule, a
	// declaration or one component value, or text that is not a valid number,
	// colour, colour space or substitution.
	ErrInvalid = errors.New("css: invalid input")
	// ErrExtraInput means the item is followed by more input.
	ErrExtraInput = errors.New("css: extra input after the item")
)

// LimitError reports input that exceeds a limit: one set with
// [WithMaxInput] or [WithMaxTokens], or the default input limit. It matches
// [ErrLimit].
type LimitError struct {
	// Limit names the limit: one of the Limit constants.
	Limit string
	// Max is the value that was exceeded.
	Max int
}

// Error implements error.
func (e *LimitError) Error() string {
	return fmt.Sprintf("css: %s exceeds the limit of %d", e.Limit, e.Max)
}

// Is reports whether target is [ErrLimit].
func (e *LimitError) Is(target error) bool { return target == ErrLimit }
