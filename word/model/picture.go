// Pictures: the encoded image an opaque run shows and the run that
// inserts one. The picture itself and its look are common/picture's,
// shared with ExcelLite; the names here keep WordLite's code reading as
// it did.

package model

import "officelite/common/picture"

// Picture is the image shown by an opaque run (Opaque.Picture): the
// encoded image file as stored in the document (common/picture).
type Picture = picture.Picture

// PictureLook is how a picture is shown besides its size and border: its
// crop and alternative text (common/picture).
type PictureLook = picture.Look

// PictureExt normalizes a file name's extension for Picture.Ext.
func PictureExt(name string) string { return picture.Ext(name) }

// NewPicture checks that data is an image Go can decode and returns it
// with its natural size in points (at 96 dpi, as Word inserts pictures
// without resolution information).
func NewPicture(data []byte, name string) (*Picture, float64, float64, error) {
	return picture.New(data, name)
}

// PictureRun returns an opaque run showing pic at w × h points.
func PictureRun(pic *Picture, w, h float64) Run {
	return Run{Kind: RunOpaque, Text: "[picture]", Opaque: &Opaque{Width: w, Height: h, Picture: pic}}
}
