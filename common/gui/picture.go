// Drawing pictures (common/picture) on screen, shared by WordLite's pages
// and ExcelLite's sheets: each picture is kept scaled to about the size it
// is drawn at, then painted into its box, cropped as its look says.

package gui

import (
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	xdraw "golang.org/x/image/draw"

	"officelite/common/limits"
	"officelite/common/picture"
)

// scaledPicture is a picture scaled to a size near the one it is drawn
// at.
type scaledPicture struct {
	bucket int // width the image was scaled to (pixels)
	op     paint.ImageOp
}

// PictureCache holds the scaled copies pictures are drawn from. The zero
// value is ready to use; it belongs to one window's goroutine.
type PictureCache struct {
	m map[*picture.Picture]scaledPicture
}

// Op returns the picture as an image op for drawing w pixels wide: large
// images are scaled down first (to the next power of two above w), so
// they look smooth and don't fill the GPU's memory. It reports false for
// a picture that can't be decoded.
func (c *PictureCache) Op(p *picture.Picture, w int) (paint.ImageOp, bool) {
	img, err := p.Image()
	if err != nil || img.Bounds().Empty() {
		return paint.ImageOp{}, false
	}
	iw := img.Bounds().Dx()
	bucket := limits.PictureMinBucket
	for bucket < w && bucket < limits.PictureMaxBucket {
		bucket *= 2
	}
	bucket = min(bucket, iw)
	if c.m == nil {
		c.m = map[*picture.Picture]scaledPicture{}
	}
	if s, ok := c.m[p]; ok && s.bucket == bucket {
		return s.op, true
	}
	src := img
	if bucket < iw {
		ih := img.Bounds().Dy()
		h := max(1, int(math.Round(float64(ih)*float64(bucket)/float64(iw))))
		dst := image.NewRGBA(image.Rect(0, 0, bucket, h))
		xdraw.BiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), xdraw.Src, nil)
		src = dst
	}
	io := paint.NewImageOp(src)
	io.Filter = paint.FilterLinear
	c.m[p] = scaledPicture{bucket: bucket, op: io}
	return io, true
}

// Draw paints picture p into the box x0, y0 – x1, y1 (pixels), cropped as
// look says: the whole image is drawn larger and clipped to the box. It
// reports false when the picture can't be decoded, for the caller to draw
// a placeholder.
func (c *PictureCache) Draw(ops *op.Ops, p *picture.Picture, look picture.Look, x0, y0, x1, y1 float64) bool {
	r := image.Rect(int(math.Round(x0)), int(math.Round(y0)), int(math.Round(x1)), int(math.Round(y1)))
	if r.Dx() <= 0 || r.Dy() <= 0 {
		return true
	}
	fx, fy, fw, fh := look.Uncropped(x0, y0, x1-x0, y1-y0)
	io, ok := c.Op(p, max(int(math.Round(fw)), 1))
	if !ok {
		return false
	}
	sz := io.Size()
	cl := clip.Rect(r).Push(ops)
	t := op.Affine(f32.AffineId().
		Scale(f32.Point{}, f32.Pt(float32(fw)/float32(sz.X), float32(fh)/float32(sz.Y))).
		Offset(f32.Pt(float32(fx), float32(fy)))).Push(ops)
	io.Add(ops)
	paint.PaintOp{}.Add(ops)
	t.Pop()
	cl.Pop()
	return true
}

// Scaled reports the width (pixels) of the copy picture p was last drawn
// from, or false when it hasn't been drawn.
func (c *PictureCache) Scaled(p *picture.Picture) (int, bool) {
	s, ok := c.m[p]
	return s.bucket, ok
}
