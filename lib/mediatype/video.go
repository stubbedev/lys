package mediatype

import "strings"

// IsVideo reports whether a file of type t is a film.
func IsVideo(t string) bool { return strings.HasPrefix(t, "video/") || t == ASF }
