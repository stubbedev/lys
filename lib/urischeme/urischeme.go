// Package urischeme is what URIs of the schemes lys knows begin with.
package urischeme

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
