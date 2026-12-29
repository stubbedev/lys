// Package urischeme is what URIs of the schemes lys knows begin with.
package urischeme

import (
	"slices"
	"strings"
)

// The beginnings. CID names a part of the message that holds the link, and
// Data holds the contents in the URI itself. File is a file by its path as lys
// writes it, AnyFile also one without the slashes, as others do. MTP is a
// phone or a camera, and Trash what was deleted, as GVfs has them. SMS is a
// text message to a number, and Webcal a calendar to subscribe to. Lys is
// something in an app of lys, as lib/link has it.
const (
	CID     = "cid:"
	Data    = "data:"
	File    = "file://"
	AnyFile = "file:"
	HTTP    = "http://"
	HTTPS   = "https://"
	Lys     = "lys:"
	Mailto  = "mailto:"
	MTP     = "mtp://"
	SMS     = "sms:"
	Trash   = "trash://"
	Tel     = "tel:"
	Webcal  = "webcal://"
)

// A picture written in the URI itself begins with Picture, and Base64 ends the
// type of one whose contents are encoded so.
const (
	Picture = Data + "image/"
	Base64  = ";base64"
)

// Cut is uri after scheme, one of the beginnings, which it may write in any
// case; false, and uri itself, where it is of another.
func Cut(uri, scheme string) (rest string, ok bool) {
	if len(uri) < len(scheme) || !strings.EqualFold(uri[:len(scheme)], scheme) {
		return uri, false
	}
	return uri[len(scheme):], true
}

// FromStranger reports a link that may open at a click though whoever wrote
// it is not known, as a model: one to the web or to write a mail, never to a
// file or a program.
func FromStranger(link string) bool {
	return slices.ContainsFunc([]string{HTTP, HTTPS, Mailto}, func(scheme string) bool {
		_, ok := Cut(link, scheme)
		return ok
	})
}
