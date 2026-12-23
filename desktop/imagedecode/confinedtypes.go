package imagedecode

import (
	"slices"

	"github.com/stubbedev/lys/lib/mediatype"
)

// confined are the picture formats decoded only in lys-docthumb, by
// package imagedecode/confined, never in a long-running process: their
// MIME types and extensions. The process that previews or thumbnails
// one asks the helper for its pixels (dochelper.PictureRequest).
var confined = []struct {
	mimeType string
	exts     []string
}{
	{"image/vnd.adobe.photoshop", []string{"psd", "psb"}},
	{"image/x-adobe-dng", []string{"dng"}},
	{"image/x-canon-cr2", []string{"cr2"}},
	{"image/x-canon-cr3", []string{"cr3"}},
	{"image/x-nikon-nef", []string{"nef"}},
	{"image/x-nikon-nrw", []string{"nrw"}},
	{"image/x-sony-arw", []string{"arw"}},
	{"image/x-sony-srf", []string{"srf"}},
	{"image/x-sony-sr2", []string{"sr2"}},
	{"image/x-fuji-raf", []string{"raf"}},
	{"image/x-olympus-orf", []string{"orf"}},
	{"image/x-panasonic-rw2", []string{"rw2"}},
	{"image/x-pentax-pef", []string{"pef"}},
	{"image/x-samsung-srw", []string{"srw"}},
	{"image/x-hasselblad-3fr", []string{"3fr"}},
	{"image/x-phaseone-iiq", []string{"iiq"}},
	{"image/x-sigma-x3f", []string{"x3f"}},
	{mediatype.ICO, []string{"ico"}},
	{"image/x-win-bitmap", []string{"cur"}},
	{"image/x-icns", []string{"icns"}},
	{"image/x-exr", []string{"exr"}},
	{"image/vnd.radiance", []string{"hdr", "pic"}},
	{"image/jp2", []string{"jp2", "jpg2"}},
	{"image/jpx", []string{"jpx", "jpf"}},
	{"image/x-jp2-codestream", []string{"j2k", "j2c", "jpc"}},
	{"image/vnd.ms-dds", []string{"dds"}},
	{"image/ktx", []string{"ktx"}},
	{"image/ktx2", []string{"ktx2"}},
	{"image/astc", []string{"astc"}},
	{"image/qoi", []string{"qoi"}},
	{"image/x-sgi", []string{"sgi"}},
	{"image/x-rgb", []string{"rgb"}},
	{"image/vnd.zbrush.pcx", []string{"pcx"}},
	{"image/x-xpixmap", []string{"xpm"}},
	{"image/x-xbitmap", []string{"xbm"}},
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
