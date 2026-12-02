// Pictures in PDF export: each picture that reaches into a page's band of
// cells is drawn where it is on the sheet, cropped (common/pdf's
// DrawPicture, as WordLite prints its pictures), with its border, under
// the charts. A picture whose image can't be decoded is left out, as
// Excel prints nothing for one it can't show.

package render

import (
	"strconv"

	"officelite/common/colors"
	"officelite/common/pdf"
	"officelite/common/picture"
)

// pagePictures draws the sheet's pictures that reach into the page's band.
func (x *sheetExport) pagePictures() {
	b := x.band
	for _, pic := range x.sh.Pictures {
		cells := x.anchorCells(pic.Anchor)
		if pic.Image == nil || cells.R2 < b.R1 || cells.R1 > b.R2 || cells.C2 < b.C1 || cells.C1 > b.C2 {
			continue
		}
		x0, y0, x1, y1 := AnchorBox(pic.Anchor, x.geo)
		if x1 <= x0 || y1 <= y0 {
			continue
		}
		ox := (x0 - x.geo.Cols.Start(b.C1)) * pxToPt
		oy := (y0 - x.geo.Rows.Start(b.R1)) * pxToPt
		w, h := (x1-x0)*pxToPt, (y1-y0)*pxToPt
		im, ok := x.pics[pic.Image]
		if !ok {
			im, _ = x.d.AddImageData(pic.Image.Data)
			if x.pics == nil {
				x.pics = map[*picture.Picture]*pdf.Image{}
			}
			x.pics[pic.Image] = im
		}
		if im == nil {
			continue
		}
		x.p.DrawPicture(im, pic.Look, ox, oy, w, h)
		if c, err := strconv.ParseUint(pic.Line, 16, 32); err == nil && len(pic.Line) == 6 {
			x.p.StrokeRect(ox, oy, w, h, max(pic.LineWidth, 0.25), colors.RGB(uint32(c)))
		}
	}
}
