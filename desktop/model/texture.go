package model

import (
	"fmt"
	"image"
	"image/draw"

	"github.com/stubbedev/lys/desktop/imagedecode"
)

// textureFile is the texture in the file name beside the model, -1 when
// it does not read: the model is drawn in its material's colour there,
// and why is kept among what was left out.
func (r *reader) textureFile(name string) int32 { return r.textureFileFrom(r.files, name) }

// textureFileFrom is the texture in the file name read through files,
// as textureFile.
func (r *reader) textureFileFrom(files Files, name string) int32 {
	data, err := r.fileFrom(files, name)
	if err != nil {
		r.leaveOut(fmt.Errorf("model: the texture %s: %w", name, err))
		return -1
	}
	return r.textureBytes(name, data)
}

// textureBytes is the texture data holds, named name, -1 when it does
// not decode, as textureFile.
func (r *reader) textureBytes(name string, data []byte) int32 {
	tex, err := r.decodeTexture(data)
	if err != nil {
		r.leaveOut(fmt.Errorf("model: the texture %s: %w", name, err))
		return -1
	}
	return tex
}

// decodeTexture decodes a texture in any format imagedecode reads, its
// colours as stored, once its pixels are known to fit what is left of
// the texture pixels the mesh may hold.
func (r *reader) decodeTexture(data []byte) (int32, error) {
	_, need, err := imagedecode.MeasureData(data)
	if err != nil {
		return -1, err
	}
	if need/4 > int64(r.m.lim.texels-r.m.texels) {
		return -1, fmt.Errorf("%w: %d more bytes of texture pixels", ErrTooLarge, need)
	}
	img, _, err := imagedecode.DecodeStored(data)
	if err != nil {
		return -1, err
	}
	n, ok := img.(*image.NRGBA)
	if !ok || n.Rect.Min != (image.Point{}) {
		n = image.NewNRGBA(image.Rectangle{Max: img.Bounds().Size()})
		draw.Draw(n, n.Rect, img, img.Bounds().Min, draw.Src)
	}
	return r.m.texture(n)
}

// leaveOut keeps err, a part of the model drawn without what it names.
func (r *reader) leaveOut(err error) { r.m.left = append(r.m.left, err) }
