package common

import (
	"net/http"
	"os"

	tea "charm.land/bubbletea/v2"
)

// Decoding reads the whole image, so it runs in a command; the source's
// pointer is the identity its result is routed back by.
type ImageSource struct {
	decode func() (InlineImage, error)
}

func NewImageSource(name, mediaType string, data []byte) *ImageSource {
	return &ImageSource{decode: func() (InlineImage, error) {
		return NewInlineImage(name, mediaType, data)
	}}
}

func NewImageSourceBase64(name, mediaType, encoded string) *ImageSource {
	return &ImageSource{decode: func() (InlineImage, error) {
		return NewInlineImageBase64(name, mediaType, encoded)
	}}
}

// NewImageSourceFile is the image in the file at path, which is read as it is
// decoded.
func NewImageSourceFile(name, path string) *ImageSource {
	return &ImageSource{decode: func() (InlineImage, error) {
		data, err := os.ReadFile(path)
		if err != nil {
			return InlineImage{}, err
		}
		return NewInlineImage(name, http.DetectContentType(data), data)
	}}
}

type ImageDecodedMsg struct {
	Source *ImageSource
	Image  InlineImage
	Err    error
}

func DecodeImageCmd(src *ImageSource) tea.Cmd {
	return func() tea.Msg {
		img, err := src.decode()
		return ImageDecodedMsg{Source: src, Image: img, Err: err}
	}
}
