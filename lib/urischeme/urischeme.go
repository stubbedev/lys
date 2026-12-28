// Package urischeme is what URIs of the schemes lys knows begin with.
package urischeme

import "strings"

// The beginnings. CID names a part of the message that holds the link, and
// Data holds the contents in the URI itself. File is a file by its path as lys
// writes it, AnyFile also one without the slashes, as others do. MTP is a
// phone or a camera, and Trash what was deleted, as GVfs has them. SMS is a
// text message to a number, and Webcal a calendar to subscribe to.
const (
	CID     = "cid:"
	Data    = "data:"
	File    = "file://"
	AnyFile = "file:"
	HTTP    = "http://"
	HTTPS   = "https://"
	Mailto  = "mailto:"
	MTP     = "mtp://"
	SMS     = "sms:"
	Trash   = "trash://"
	Tel     = "tel:"
	Webcal  = "webcal://"
)

// Cut is uri after scheme, one of the beginnings, which it may write in any
// case; false, and uri itself, where it is of another.
func Cut(uri, scheme string) (rest string, ok bool) {
	if len(uri) < len(scheme) || !strings.EqualFold(uri[:len(scheme)], scheme) {
		return uri, false
	}
	return uri[len(scheme):], true
}
