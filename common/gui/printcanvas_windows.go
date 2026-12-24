// The canvas a page is printed on: pdf.Canvas drawn with GDI. Shapes and
// glyphs go to the printer as filled outlines, sharp at its resolution.

package gui

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"
	"syscall"
	"unsafe"

	"officelite/common/colors"
	"officelite/common/pdf"
)

var (
	gdi32   = syscall.NewLazyDLL("gdi32.dll")
	msimg32 = syscall.NewLazyDLL("msimg32.dll")

	getDeviceCaps      = gdi32.NewProc("GetDeviceCaps")
	saveDC             = gdi32.NewProc("SaveDC")
	restoreDC          = gdi32.NewProc("RestoreDC")
	setGraphicsMode    = gdi32.NewProc("SetGraphicsMode")
	setWorldTransform  = gdi32.NewProc("SetWorldTransform")
	setPolyFillMode    = gdi32.NewProc("SetPolyFillMode")
	setStretchBltMode  = gdi32.NewProc("SetStretchBltMode")
	setBrushOrgEx      = gdi32.NewProc("SetBrushOrgEx")
	beginPath          = gdi32.NewProc("BeginPath")
	endPath            = gdi32.NewProc("EndPath")
	fillPath           = gdi32.NewProc("FillPath")
	strokePath         = gdi32.NewProc("StrokePath")
	selectClipPath     = gdi32.NewProc("SelectClipPath")
	moveToEx           = gdi32.NewProc("MoveToEx")
	lineTo             = gdi32.NewProc("LineTo")
	polyBezierTo       = gdi32.NewProc("PolyBezierTo")
	closeFigure        = gdi32.NewProc("CloseFigure")
	createSolidBrush   = gdi32.NewProc("CreateSolidBrush")
	extCreatePen       = gdi32.NewProc("ExtCreatePen")
	selectObject       = gdi32.NewProc("SelectObject")
	deleteObject       = gdi32.NewProc("DeleteObject")
	stretchDIBits      = gdi32.NewProc("StretchDIBits")
	createCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	createDIBSection   = gdi32.NewProc("CreateDIBSection")
	alphaBlend         = msimg32.NewProc("AlphaBlend")
)

// matrix maps (x, y) to (m[0]x + m[2]y + m[4], m[1]x + m[3]y + m[5]).
type matrix [6]float64

// of is the matrix that applies n first, then m.
func (m matrix) of(n matrix) matrix {
	return matrix{
		m[0]*n[0] + m[2]*n[1], m[1]*n[0] + m[3]*n[1],
		m[0]*n[2] + m[2]*n[3], m[1]*n[2] + m[3]*n[3],
		m[0]*n[4] + m[2]*n[5] + m[4], m[1]*n[4] + m[3]*n[5] + m[5],
	}
}

// gdiUnits is how many GDI logical units make a point: GDI takes whole
// numbers only, so the unit is far finer than any printer's dots.
const gdiUnits = 200

// units converts points to logical units.
func units(v float64) int32 { return int32(math.Round(v * gdiUnits)) }

// arg is a signed 32-bit argument of a system call.
func arg(v int32) uintptr { return uintptr(uint32(v)) }

// gdiCanvas is a pdf.Canvas on a device context.
type gdiCanvas struct {
	dc    uintptr
	m     matrix // points to device pixels
	stack []matrix
}

// errDraw is drawPage's error when the device can't be drawn on.
var errDraw = errors.New("the printer can't draw the page")

// drawPage draws p on dc, with m mapping its points to device pixels.
func drawPage(dc uintptr, p *pdf.Page, m matrix) error {
	const advanced, winding, halftone = 2, 2, 4 // GM_ADVANCED, WINDING, HALFTONE
	if r, _, _ := saveDC.Call(dc); r == 0 {
		return errDraw
	}
	defer restoreDC.Call(dc, arg(-1)) //nolint:errcheck // the page is done
	if r, _, _ := setGraphicsMode.Call(dc, advanced); r == 0 {
		return errDraw
	}
	setPolyFillMode.Call(dc, winding)    //nolint:errcheck // can't fail with these arguments
	setStretchBltMode.Call(dc, halftone) //nolint:errcheck // only a matter of quality
	setBrushOrgEx.Call(dc, 0, 0, 0)      //nolint:errcheck // as HALFTONE asks
	c := &gdiCanvas{dc: dc, m: m}
	if !c.apply() {
		return errDraw
	}
	p.Replay(c)
	return nil
}

// apply makes c.m the device context's transform.
func (c *gdiCanvas) apply() bool {
	x := [6]float32{
		float32(c.m[0] / gdiUnits), float32(c.m[1] / gdiUnits),
		float32(c.m[2] / gdiUnits), float32(c.m[3] / gdiUnits),
		float32(c.m[4]), float32(c.m[5]),
	}
	r, _, _ := setWorldTransform.Call(c.dc, uintptr(unsafe.Pointer(&x)))
	return r != 0
}

// Save pushes the transform and the clip.
func (c *gdiCanvas) Save() {
	c.stack = append(c.stack, c.m)
	saveDC.Call(c.dc) //nolint:errcheck // as for the other drawing calls: the page goes on without
}

// Restore pops them.
func (c *gdiCanvas) Restore() {
	if n := len(c.stack); n > 0 {
		c.m, c.stack = c.stack[n-1], c.stack[:n-1]
		restoreDC.Call(c.dc, arg(-1)) //nolint:errcheck // see Save
	}
}

// Transform concatenates a matrix.
func (c *gdiCanvas) Transform(a, b, cc, d, e, f float64) {
	c.m = c.m.of(matrix{a, b, cc, d, e, f})
	c.apply()
}

// path makes path the device context's current path.
func (c *gdiCanvas) path(path []pdf.Segment) {
	beginPath.Call(c.dc) //nolint:errcheck // see Save
	for _, s := range path {
		switch s.Kind {
		case pdf.MoveTo:
			moveToEx.Call(c.dc, arg(units(s.P[0].X)), arg(units(s.P[0].Y)), 0) //nolint:errcheck // see Save
		case pdf.LineTo:
			lineTo.Call(c.dc, arg(units(s.P[0].X)), arg(units(s.P[0].Y))) //nolint:errcheck // see Save
		case pdf.CurveTo:
			var pts [6]int32
			for i, q := range s.P {
				pts[2*i], pts[2*i+1] = units(q.X), units(q.Y)
			}
			polyBezierTo.Call(c.dc, uintptr(unsafe.Pointer(&pts)), 3) //nolint:errcheck // see Save
		case pdf.ClosePath:
			closeFigure.Call(c.dc) //nolint:errcheck // see Save
		}
	}
	endPath.Call(c.dc) //nolint:errcheck // see Save
}

// onPaper is c as a COLORREF, a translucent color as it looks on white
// paper: printers don't blend.
func onPaper(c color.NRGBA) uintptr {
	a := float64(c.A) / 255
	c = colors.Mix(color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255}, colors.White, 1-a)
	return uintptr(c.R) | uintptr(c.G)<<8 | uintptr(c.B)<<16
}

// with runs draw with the GDI object obj selected, then deletes it.
func (c *gdiCanvas) with(obj uintptr, draw func()) {
	if obj == 0 {
		return
	}
	old, _, _ := selectObject.Call(c.dc, obj)
	draw()
	selectObject.Call(c.dc, old) //nolint:errcheck // see Save
	deleteObject.Call(obj)       //nolint:errcheck // see Save
}

// Fill fills path.
func (c *gdiCanvas) Fill(path []pdf.Segment, col color.NRGBA) {
	brush, _, _ := createSolidBrush.Call(onPaper(col))
	c.with(brush, func() {
		c.path(path)
		fillPath.Call(c.dc) //nolint:errcheck // see Save
	})
}

// Stroke strokes path.
func (c *gdiCanvas) Stroke(path []pdf.Segment, lw float64, dash []float64, round bool, col color.NRGBA) {
	const (
		geometric, userStyle = 0x10000, 7 // PS_GEOMETRIC, PS_USERSTYLE
		capFlat, joinMiter   = 0x200, 0x2000
		maxDashes            = 16
	)
	style := uintptr(geometric | capFlat)
	if !round {
		style |= joinMiter
	}
	var lens []uint32
	var lensPtr uintptr
	if len(dash) > 0 {
		for _, d := range dash[:min(len(dash), maxDashes)] {
			lens = append(lens, uint32(max(units(d), 1)))
		}
		if len(lens)%2 == 1 && 2*len(lens) <= maxDashes {
			lens = append(lens, lens...) // as in PDF, an odd pattern repeats swapped
		}
		style |= userStyle
		lensPtr = uintptr(unsafe.Pointer(&lens[0]))
	}
	brush := struct { // LOGBRUSH, solid
		Style uint32
		Color uint32
		Hatch uintptr
	}{Color: uint32(onPaper(col))}
	pen, _, _ := extCreatePen.Call(style, arg(max(units(lw), 1)), uintptr(unsafe.Pointer(&brush)), uintptr(len(lens)), lensPtr)
	c.with(pen, func() {
		c.path(path)
		strokePath.Call(c.dc) //nolint:errcheck // see Save
	})
}

// ClipRect intersects the clip with a rectangle, which may be turned.
func (c *gdiCanvas) ClipRect(x, y, w, h float64) {
	const and = 1 // RGN_AND
	c.path([]pdf.Segment{
		{Kind: pdf.MoveTo, P: [3]pdf.Point{{X: x, Y: y}}}, {Kind: pdf.LineTo, P: [3]pdf.Point{{X: x + w, Y: y}}},
		{Kind: pdf.LineTo, P: [3]pdf.Point{{X: x + w, Y: y + h}}}, {Kind: pdf.LineTo, P: [3]pdf.Point{{X: x, Y: y + h}}},
		{Kind: pdf.ClosePath},
	})
	selectClipPath.Call(c.dc, and) //nolint:errcheck // see Save
}

// bitmapInfo is BITMAPINFOHEADER for uncompressed pixels, bottom row first.
type bitmapInfo struct {
	Size          uint32
	Width, Height int32
	Planes, Bits  uint16
	Rest          [6]uint32
}

// newBitmapInfo describes a w × h bitmap.
func newBitmapInfo(w, h int, bits uint16) bitmapInfo {
	bi := bitmapInfo{Width: int32(w), Height: int32(h), Planes: 1, Bits: bits}
	bi.Size = uint32(unsafe.Sizeof(bi))
	return bi
}

// Image draws im, a translucent one blended with what is under it if the
// printer can, and otherwise as it looks on white paper.
func (c *gdiCanvas) Image(im image.Image, x, y, w, h float64) {
	b := im.Bounds()
	iw, ih := b.Dx(), b.Dy()
	if iw == 0 || ih == 0 {
		return
	}
	x0, y0 := units(x), units(y)
	dw, dh := units(x+w)-x0, units(y+h)-y0
	if o, ok := im.(interface{ Opaque() bool }); ok && !o.Opaque() && c.blend(im, x0, y0, dw, dh) {
		return
	}
	paper := image.NewRGBA(image.Rect(0, 0, iw, ih))
	draw.Draw(paper, paper.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(paper, paper.Bounds(), im, b.Min, draw.Over)
	stride := (3*iw + 3) &^ 3
	pix := make([]byte, stride*ih)
	for r := range ih {
		src, dst := paper.Pix[r*paper.Stride:], pix[(ih-1-r)*stride:]
		for i := range iw {
			dst[3*i], dst[3*i+1], dst[3*i+2] = src[4*i+2], src[4*i+1], src[4*i]
		}
	}
	bi := newBitmapInfo(iw, ih, 24)
	const srcCopy = 0x00CC0020
	stretchDIBits.Call(c.dc, arg(x0), arg(y0), arg(dw), arg(dh), 0, 0, uintptr(iw), uintptr(ih), //nolint:errcheck // see Save
		uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&bi)), 0, srcCopy)
}

// blend draws im with its transparency and reports whether that worked.
// It doesn't ask the device first (SHADEBLENDCAPS): some say they can't
// blend when GDI does it for them.
func (c *gdiCanvas) blend(im image.Image, x, y, w, h int32) bool {
	b := im.Bounds()
	iw, ih := b.Dx(), b.Dy()
	mem, _, _ := createCompatibleDC.Call(c.dc)
	if mem == 0 {
		return false
	}
	defer deleteDC.Call(mem) //nolint:errcheck // see Save
	bi := newBitmapInfo(iw, ih, 32)
	var bits *byte
	bmp, _, _ := createDIBSection.Call(mem, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return false
	}
	defer deleteObject.Call(bmp) //nolint:errcheck // see Save
	src := image.NewRGBA(image.Rect(0, 0, iw, ih))
	draw.Draw(src, src.Bounds(), im, b.Min, draw.Src)
	pix := unsafe.Slice(bits, 4*iw*ih)
	for r := range ih {
		from, to := src.Pix[r*src.Stride:], pix[(ih-1-r)*4*iw:]
		for i := range iw {
			to[4*i], to[4*i+1], to[4*i+2], to[4*i+3] = from[4*i+2], from[4*i+1], from[4*i], from[4*i+3]
		}
	}
	old, _, _ := selectObject.Call(mem, bmp)
	defer selectObject.Call(mem, old) //nolint:errcheck // see Save
	const over = 255<<16 | 1<<24      // AC_SRC_OVER at full strength, with AC_SRC_ALPHA
	r, _, _ := alphaBlend.Call(c.dc, arg(x), arg(y), arg(w), arg(h), mem, 0, 0, uintptr(iw), uintptr(ih), over)
	return r != 0
}
