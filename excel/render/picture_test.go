// Tests of pictures on sheets: printed where they are (alone they make
// the print area).

package render

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"

	"officelite/common/picture"
	"officelite/excel/model"
)

// TestExportPDFPicture: a sheet holding only a picture prints a page
// with its image, drawn once however many pages show it.
func TestExportPDFPicture(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 30, 20))); err != nil {
		t.Fatal(err)
	}
	img, _, _, err := picture.New(buf.Bytes(), "a.png")
	if err != nil {
		t.Fatal(err)
	}
	wb := testBook(0, 0)
	sh := wb.Sheets[0]
	sh.Pictures = []*model.Picture{{
		Anchor: model.Anchor{Kind: model.AnchorTwoCell, From: model.CellOffset{Row: 2, Col: 1}, To: model.CellOffset{Row: 6, Col: 3}},
		Image:  img, Look: picture.Look{Crop: [4]float64{0.25, 0, 0, 0}}, Line: "0000FF", LineWidth: 1,
	}}
	n, out := exportPages(t, wb, PDFOptions{Sheets: []int{0}})
	if n != 1 {
		t.Fatalf("%d pages", n)
	}
	s := string(out)
	if !strings.Contains(s, "/Im1 Do") || strings.Contains(s, "/Im2") {
		t.Error("the picture isn't drawn once")
	}
}
