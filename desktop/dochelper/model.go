package dochelper

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/mime"
)

// ModelFormat is a format of 3D model the helper draws, as a picture
// of the model seen from in front and above (PictureCommand).
type ModelFormat uint8

// The model formats: Wavefront OBJ (its MTL materials beside it), STL
// (ASCII or binary), PLY (ASCII or binary), glTF 2.0 (JSON or GLB),
// USD (a .usd, .usda or .usdc layer), USDZ (a zip of a layer and its
// textures), COLLADA and Alembic (its Ogawa container).
const (
	OBJ ModelFormat = iota + 1
	STL
	PLY
	GLTF
	USD
	USDZ
	DAE
	ABC
)

func (f ModelFormat) String() string {
	if m, ok := modelFormatInfo(f); ok {
		return m.name
	}
	return "model format " + strconv.Itoa(int(f))
}

// modelKind is a model format the helper draws: its name, the MIME
// types the MIME database gives it where it has them, and the
// extensions its files end in, lower case.
type modelKind struct {
	format    ModelFormat
	name      string
	mimeTypes []string
	exts      []string
}

// modelFormatInfo is what is known of the model format f.
func modelFormatInfo(f ModelFormat) (modelKind, bool) {
	i := slices.IndexFunc(modelFormats, func(m modelKind) bool { return m.format == f })
	if i < 0 {
		return modelKind{}, false
	}
	return modelFormats[i], true
}

// modelFormats are the model formats the helper draws.
var modelFormats = []modelKind{
	{OBJ, "OBJ", []string{"model/obj"}, []string{".obj"}},
	{STL, "STL", []string{"model/stl"}, []string{".stl"}},
	{PLY, "PLY", nil, []string{".ply"}},
	{GLTF, "glTF", []string{"model/gltf+json", "model/gltf-binary"}, []string{".gltf", ".glb"}},
	{USD, "USD", []string{"model/vnd.usda"}, []string{".usd", ".usda", ".usdc"}},
	{USDZ, "USDZ", []string{"model/vnd.usdz+zip"}, []string{".usdz"}},
	{DAE, "COLLADA", []string{"model/vnd.collada+xml"}, []string{".dae"}},
	{ABC, "Alembic", nil, []string{".abc"}},
}

// zipType is a zip archive's type, which the MIME database gives a
// USDZ file where it has no type of its own for one.
const zipType = "application/zip"

// ModelFormatOf is the model format the file at path is by its name,
// false for a name no model format's extension ends.
func ModelFormatOf(path string) (ModelFormat, bool) {
	m, ok := modelKindOf(path)
	return m.format, ok
}

// modelKindOf is the model format the file at path is by its name.
func modelKindOf(path string) (modelKind, bool) {
	ext := strings.ToLower(filepath.Ext(path))
	i := slices.IndexFunc(modelFormats, func(m modelKind) bool { return slices.Contains(m.exts, ext) })
	if i < 0 {
		return modelKind{}, false
	}
	return modelFormats[i], true
}

// ModelTypes are the MIME types of the model formats the helper draws,
// where the MIME database has them.
func ModelTypes() []string {
	var out []string
	for _, m := range modelFormats {
		out = append(out, m.mimeTypes...)
	}
	return slices.Clip(out)
}

// IsModel reports whether files of mimeType, by db's lineage, are
// models the helper draws.
func IsModel(db *mime.Database, mimeType string) bool {
	return slices.ContainsFunc(ModelTypes(), func(t string) bool { return db.IsA(mimeType, t) })
}

// ModelFile reports whether the file at path, of mimeType, is a model
// the helper draws: its name is a model format's, and its type is that
// format's, or one the MIME database gives a file it can say no more of
// (bytes, XML or text; a zip archive for a USDZ file), as it does the
// formats it has no type for.
func ModelFile(db *mime.Database, path, mimeType string) bool {
	m, ok := modelKindOf(path)
	if !ok {
		return false
	}
	switch {
	case slices.ContainsFunc(m.mimeTypes, func(t string) bool { return db.IsA(mimeType, t) }):
		return true
	case slices.Contains(generic, mimeType):
		return true
	}
	return m.format == USDZ && db.IsA(mimeType, zipType)
}
