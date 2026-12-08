package imagedecode

import "slices"

// confined are the picture formats decoded only in lys-docthumb, by
// package imagedecode/confined, never in a long-running process: their
// MIME types and extensions. The process that previews or thumbnails
// one asks the helper for its pixels (dochelper.PictureRequest).
var confined = []struct {
	mimeType string
	exts     []string
}{
	{"image/vnd.adobe.photoshop", []string{"psd", "psb"}},
}

// ConfinedTypes are the MIME types of the formats decoded only in
// lys-docthumb.
func ConfinedTypes() []string {
	out := make([]string, len(confined))
	for i, c := range confined {
		out[i] = c.mimeType
	}
	return out
}

// ConfinedExtensions are the file extensions of the formats decoded only
// in lys-docthumb, lower case and without their dot.
func ConfinedExtensions() []string {
	var out []string
	for _, c := range confined {
		out = append(out, c.exts...)
	}
	return slices.Clip(out)
}
