// Pictures on a sheet: the image (common/picture's, shared with
// WordLite), its look and border, and where its drawing anchor places it.
// Pictures move and size with the cells as charts do (the same Anchor).

package model

import "officelite/common/picture"

// Picture is a picture on a sheet's drawing (xdr:pic), placed by its
// Anchor.
type Picture struct {
	Name   string // "Picture 1", the drawing object's name
	Anchor Anchor
	// Image is the encoded image, immutable and shared between copies.
	Image *picture.Picture
	// Look is the crop and alternative text.
	Look picture.Look
	// Line is the border's color (RRGGBB, "" for none) and LineWidth its
	// width in points.
	Line      string
	LineWidth float64
}

// Clone copies p; the image itself is shared, as it never changes.
func (p *Picture) Clone() *Picture {
	if p == nil {
		return nil
	}
	n := *p
	return &n
}

// ClonePictures copies a sheet's pictures.
func ClonePictures(ps []*Picture) []*Picture {
	if ps == nil {
		return nil
	}
	out := make([]*Picture, len(ps))
	for i, p := range ps {
		out[i] = p.Clone()
	}
	return out
}

// shiftPictures moves the pictures' anchors for inserted or deleted rows
// or columns, as Excel moves (and sizes) objects with the cells.
func (s *Sheet) shiftPictures(rows bool, at, n int) {
	for _, p := range s.Pictures {
		p.Anchor.shift(rows, at, n)
	}
}
