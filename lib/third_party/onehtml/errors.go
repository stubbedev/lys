package onehtml

import (
	"fmt"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/limit"
)

// ParseError is a parse error the standard defines. Parse errors never stop
// parsing: the parser recovers as the standard says and records them.
type ParseError struct {
	// Code is the standard's name of the error, for example
	// "unexpected-null-character". Tree construction errors, which the
	// standard does not name individually, use the codes "unexpected-token",
	// "unexpected-start-tag", "unexpected-end-tag", "unexpected-eof",
	// "unexpected-character", "foster-parenting" and "misnested-tag".
	Code string
	// Offset is the byte offset in [Document.Source] of the character being
	// read when the error was detected, or the end of input.
	Offset int
	// TextOffset is the same position as an offset in [Document.Text].
	TextOffset int
	// TreeConstruction is true for an error found by tree construction (a
	// token in the wrong place) and false for one found by the tokenizer or
	// in preparing the input stream, which are the errors the standard names
	// one by one.
	TreeConstruction bool
}

// String returns the error code and the byte offset, for example
// "unexpected-null-character at byte 12".
func (e ParseError) String() string { return fmt.Sprintf("%s at byte %d", e.Code, e.Offset) }

// Error implements error, so a parse error can be reported as one.
func (e ParseError) Error() string { return e.String() }

// ErrLimit is matched by [errors.Is] for every [LimitError].
//
// The same value is css.ErrLimit and encoding.ErrLimit, so one check covers
// every package of the module.
var ErrLimit = limit.Err

// The names a [LimitError.Limit] or [SelectorLimitError.Limit] can hold.
const (
	// LimitInputSize is the size of the input in bytes ([Limits.MaxInputBytes],
	// [SelectorLimits.MaxInput]).
	LimitInputSize = "input size"
	// LimitDepth is the nesting depth of open elements ([Limits.MaxDepth]).
	LimitDepth = "depth"
	// LimitFormatting is the length of the list of active formatting
	// elements ([Limits.MaxFormattingElements]).
	LimitFormatting = "formatting elements"
	// LimitAttributes is the number of attributes of one tag
	// ([Limits.MaxAttributes]).
	LimitAttributes = "attributes"
	// LimitNodes is the number of nodes of a document ([Limits.MaxNodes]).
	LimitNodes = "nodes"
	// LimitTotalAttributes is the number of attributes in a whole document
	// ([Limits.MaxTotalAttributes]).
	LimitTotalAttributes = "total attributes"
	// LimitOffsetRuns is the size of the map from decoded text to input bytes
	// ([Limits.MaxOffsetRuns]).
	LimitOffsetRuns = "offset map runs"
	// LimitText is the size of the text an editor holds.
	LimitText = "text"
	// LimitSelectorNesting is how deep a selector nests
	// ([SelectorLimits.MaxNesting]).
	LimitSelectorNesting = "selector nesting"
	// LimitSelectorList is the number of complex selectors in a list
	// ([SelectorLimits.MaxSelectors]).
	LimitSelectorList = "selectors in a list"
	// LimitSelectorCompounds is the number of compound selectors in one
	// complex selector ([SelectorLimits.MaxCompounds]).
	LimitSelectorCompounds = "compounds in a selector"
	// LimitSelectorSimples is the number of simple selectors in one selector
	// ([SelectorLimits.MaxSimples]).
	LimitSelectorSimples = "simple selectors"
)

// LimitError reports that the input exceeded one of the [Limits]. No
// document is returned.
type LimitError struct {
	// Limit names the limit: one of the Limit constants.
	Limit string
	// Max is the value that was exceeded.
	Max int
}

// Error describes the limit that was exceeded.
func (e *LimitError) Error() string {
	return fmt.Sprintf("onehtml: %s limit of %d exceeded", e.Limit, e.Max)
}

// Is reports a match with [ErrLimit].
func (e *LimitError) Is(target error) bool { return target == ErrLimit }

// InternalError reports a bug in this package: the parser panicked. Input,
// however hostile, must never cause it; if you see one, please report the
// input that did.
type InternalError struct {
	// Value is the value the parser panicked with.
	Value any
}

// Error describes the panic value.
func (e *InternalError) Error() string { return fmt.Sprintf("onehtml: internal error: %v", e.Value) }
