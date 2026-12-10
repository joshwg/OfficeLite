// Package picture holds what WordLite and ExcelLite share about pictures:
// the encoded image a document stores (decoded once on demand), how it is
// shown besides its size (crop, alternative text), and the DrawingML
// fragments both .docx and .xlsx write and read for one (xml.go).
package picture

import (
	"bytes"
	"image"
	"path/filepath"
	"strings"
	"sync"

	// Decoders for the picture formats documents hold.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

// PtPerPx is the points in a 96-dpi pixel: Word and Excel insert a
// picture without resolution information at one pixel per 1/96 inch.
const PtPerPx = 0.75

// Picture is an encoded image file as stored in a document. Pictures are
// immutable and shared between copies of whatever shows them.
type Picture struct {
	Data []byte // the image file's bytes (PNG, JPEG, GIF, BMP...)
	Ext  string // file extension without the dot, lower case: "png", "jpeg", "gif", "bmp"...
	Name string // original file name or description, "" if unknown
	// Vector is a drawing of the same image in vectors, when the file
	// has one beside it: a QuickDraw picture (PICT) that Word for Mac
	// stores with a bitmap of an equation. It is shown in the bitmap's
	// place while the picture is not cropped, sharp at any zoom, but it
	// is never saved: Data is what the file keeps and other programs read.
	Vector []byte

	once sync.Once
	img  image.Image
	err  error
}

// Image decodes the picture once and returns it; formats Go can't decode
// (EMF, WMF...) return an error and are shown as placeholders.
func (p *Picture) Image() (image.Image, error) {
	p.once.Do(func() {
		p.img, _, p.err = image.Decode(bytes.NewReader(p.Data))
	})
	return p.img, p.err
}

// ContentType is the picture's MIME type.
func (p *Picture) ContentType() string {
	switch p.Ext {
	case "jpg", "jpeg", "jpe":
		return "image/jpeg"
	case "tif", "tiff":
		return "image/tiff"
	case "emf":
		return "image/x-emf"
	case "wmf":
		return "image/x-wmf"
	case "svg":
		return "image/svg+xml"
	}
	return "image/" + p.Ext
}

// Ext normalizes a file name's extension for Picture.Ext.
func Ext(name string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	if ext == "jpg" || ext == "jpe" {
		ext = "jpeg"
	}
	if ext == "tif" {
		ext = "tiff"
	}
	return ext
}

// New checks that data is an image Go can decode and returns it with
// its natural size in points (at 96 dpi, as Word and Excel insert
// pictures without resolution information).
func New(data []byte, name string) (*Picture, float64, float64, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, err
	}
	ext := format
	if ext == "" {
		ext = Ext(name)
	}
	p := &Picture{Data: data, Ext: ext, Name: filepath.Base(name)}
	return p, float64(cfg.Width) * PtPerPx, float64(cfg.Height) * PtPerPx, nil
}

// NaturalSize is the picture's size in points at 96 dpi, or false when
// there is none (a shape) or its data isn't an image Go can read.
func (p *Picture) NaturalSize() (float64, float64, bool) {
	if p == nil { // a shape: no image
		return 0, 0, false
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(p.Data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, 0, false
	}
	return float64(cfg.Width) * PtPerPx, float64(cfg.Height) * PtPerPx, true
}

// Decodable reports whether the picture is in a format that can be drawn.
func (p *Picture) Decodable() bool {
	_, _, err := image.DecodeConfig(bytes.NewReader(p.Data))
	return err == nil
}

// Look is how a picture is shown besides its size and border: the parts
// cut off its edges and the text that describes it.
type Look struct {
	// Crop is the fraction of the image cut off at the left, top, right
	// and bottom (each 0 to below 1), as DrawingML's a:srcRect; the rest
	// fills the picture's box.
	Crop [4]float64
	// Alt is the alternative text read out in place of the picture;
	// Decorative marks a picture that needs none.
	Alt        string
	Decorative bool
}

// Cropped reports whether any edge is cut off.
func (l Look) Cropped() bool { return l.Crop != [4]float64{} }

// Uncropped returns where the whole image goes (x, y, w, h) when the
// picture's box is x, y, w × h: the cropped part fills the box and the
// rest lies outside it, to be clipped.
func (l Look) Uncropped(x, y, w, h float64) (float64, float64, float64, float64) {
	c := l.Crop
	fx, fy := 1-c[0]-c[2], 1-c[1]-c[3]
	if fx <= 0 || fy <= 0 {
		return x, y, w, h
	}
	fw, fh := w/fx, h/fy
	return x - c[0]*fw, y - c[1]*fh, fw, fh
}
