// The pictures sample: the chart sample's workbook with pictures under
// its data, beside the charts (plain, cropped, bordered, with alternative text, a JPEG, one
// on a second sheet sharing an image), for checking ExcelLite's pictures
// against Excel.

package chartsample

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"

	"officelite/common/picture"
	"officelite/excel/model"
)

// gradient is a w × h image shading from one corner color to another,
// with a dark cross so crops and flips show.
func gradient(w, h int, from, to color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	mix := func(a, b uint8, t float64) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t) }
	for y := range h {
		for x := range w {
			t := float64(x+y) / float64(w+h-2)
			c := color.NRGBA{mix(from.R, to.R, t), mix(from.G, to.G, t), mix(from.B, to.B, t), 0xFF}
			if x == w/3 || y == h/3 {
				c = color.NRGBA{0x20, 0x20, 0x20, 0xFF}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// mustPicture makes a picture of encoded image data.
func mustPicture(data []byte, name string) *picture.Picture {
	p, _, _, err := picture.New(data, name)
	if err != nil {
		panic(err)
	}
	return p
}

// Pictures is the pictures sample workbook.
func Pictures() *model.Workbook {
	wb := Workbook()
	var pngBuf, jpgBuf bytes.Buffer
	if err := png.Encode(&pngBuf, gradient(240, 160, color.NRGBA{0x4F, 0x81, 0xBD, 0xFF}, color.NRGBA{0xF7, 0x96, 0x46, 0xFF})); err != nil {
		panic(err)
	}
	if err := jpeg.Encode(&jpgBuf, gradient(200, 200, color.NRGBA{0x9B, 0xBB, 0x59, 0xFF}, color.NRGBA{0x80, 0x64, 0xA2, 0xFF}), nil); err != nil {
		panic(err)
	}
	logo := mustPicture(pngBuf.Bytes(), "gradient.png")
	photo := mustPicture(jpgBuf.Bytes(), "photo.jpeg")
	cell := func(row, col int) model.CellOffset { return model.CellOffset{Row: row, Col: col} }
	sh := wb.Sheets[0]
	sh.Pictures = []*model.Picture{
		{Name: "Plain", Image: logo, Anchor: model.Anchor{Kind: model.AnchorTwoCell, EditAs: "oneCell", From: cell(26, 0), To: cell(34, 2)},
			Look: picture.Look{Alt: "A blue to orange gradient"}},
		{Name: "Cropped", Image: logo, Anchor: model.Anchor{Kind: model.AnchorTwoCell, EditAs: "oneCell", From: cell(26, 3), To: cell(33, 5)},
			Look: picture.Look{Crop: [4]float64{0.25, 0.1, 0.25, 0.1}}},
		{Name: "Bordered", Image: photo, Anchor: model.Anchor{Kind: model.AnchorOneCell, From: cell(35, 1), ExtX: 1524000, ExtY: 1524000},
			Line: "C00000", LineWidth: 3, Look: picture.Look{Decorative: true}},
	}
	more := model.NewSheet("Pictures")
	more.Pictures = []*model.Picture{
		{Name: "Shared", Image: logo, Anchor: model.Anchor{Kind: model.AnchorTwoCell, From: cell(2, 2), To: cell(12, 7)}},
	}
	wb.Sheets = append(wb.Sheets, more)
	return wb
}
