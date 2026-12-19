// Package limit holds the one sentinel every public package's limit error
// matches, so errors.Is(err, onehtml.ErrLimit) answers the same question for
// a document, a selector, a stylesheet and a decoder.
package limit

import "errors"

// Err is the sentinel behind onehtml.ErrLimit, css.ErrLimit and
// encoding.ErrLimit: all three are this value.
var Err = errors.New("onehtml: limit exceeded")
