// Tests of pictures on worksheet drawings: written with the charts'
// drawing, read back with their image, crop, alternative text and
// border, and one media part per image however many sheets show it.

package xlsxfile

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"officelite/common/picture"
	"officelite/excel/internal/chartsample"
	"officelite/excel/model"
)

// testPNG is a small PNG image w × h pixels.
func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 0x80
	}
	img.Set(0, 0, color.NRGBA{R: 0xFF, A: 0xFF})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestPictureRoundTrip writes pictures on two sheets (sharing one image)
// and a chart beside one of them and reads them all back.
func TestPictureRoundTrip(t *testing.T) {
	img, _, _, err := picture.New(testPNG(t, 40, 20), "logo.png")
	if err != nil {
		t.Fatal(err)
	}
	wb := chartsample.Workbook()
	sh := wb.Sheets[0]
	first := &model.Picture{
		Name:   "Logo",
		Anchor: model.Anchor{Kind: model.AnchorTwoCell, EditAs: "oneCell", From: model.CellOffset{Row: 1, Col: 5, DX: 9525}, To: model.CellOffset{Row: 4, Col: 7, DY: 19050}},
		Image:  img,
		Look:   picture.Look{Crop: [4]float64{0.1, 0, 0.2, 0.05}, Alt: `Our "logo" & name`},
		Line:   "FF0000", LineWidth: 2,
	}
	sh.Pictures = []*model.Picture{first}
	if len(sh.Charts) == 0 {
		t.Fatal("the sample has no chart to share the drawing with")
	}
	other := model.NewSheet("Pictures")
	other.Pictures = []*model.Picture{{
		Anchor: model.Anchor{Kind: model.AnchorOneCell, From: model.CellOffset{Row: 2, Col: 2}, ExtX: 381000, ExtY: 190500},
		Image:  img,
		Look:   picture.Look{Decorative: true},
	}}
	wb.Sheets = append(wb.Sheets, other)

	back, data := chartRoundTrip(t, wb)
	ps := parts(t, data)
	var media []string
	for name := range ps {
		if strings.HasPrefix(name, "xl/media/") {
			media = append(media, name)
		}
	}
	if len(media) != 1 {
		t.Fatalf("media parts %v, want one shared image", media)
	}
	if ct := ps["[Content_Types].xml"]; !strings.Contains(ct, `Extension="png" ContentType="image/png"`) {
		t.Errorf("no png content type: %s", ct)
	}
	for _, w := range back.Warnings {
		if strings.Contains(w, "picture") {
			t.Errorf("warning: %s", w)
		}
	}

	got := back.Sheets[0]
	if len(got.Pictures) != 1 || len(got.Charts) != len(sh.Charts) {
		t.Fatalf("sheet 1: %d pictures, %d charts", len(got.Pictures), len(got.Charts))
	}
	p := got.Pictures[0]
	if p.Name != "Logo" || p.Anchor != first.Anchor || p.Look != first.Look || p.Line != "FF0000" || p.LineWidth != 2 {
		t.Errorf("picture read back as %+v (look %+v)", p, p.Look)
	}
	if !bytes.Equal(p.Image.Data, img.Data) || p.Image.Ext != "png" {
		t.Errorf("image: %d bytes, ext %q", len(p.Image.Data), p.Image.Ext)
	}
	if _, err := p.Image.Image(); err != nil {
		t.Errorf("decoding the image read back: %v", err)
	}

	q := back.Sheets[len(back.Sheets)-1].Pictures
	if len(q) != 1 {
		t.Fatalf("sheet 2: %d pictures", len(q))
	}
	if q[0].Anchor != other.Pictures[0].Anchor || !q[0].Look.Decorative || q[0].Name != "Picture 1" {
		t.Errorf("sheet 2 picture: %+v", q[0])
	}
}

// TestPictureLinkedDropped keeps the read going when a picture's image
// isn't in the package: it is counted with the objects dropped.
func TestPictureLinkedDropped(t *testing.T) {
	img, _, _, err := picture.New(testPNG(t, 4, 4), "a.png")
	if err != nil {
		t.Fatal(err)
	}
	wb := &model.Workbook{Sheets: []*model.Sheet{model.NewSheet("Sheet1")}}
	wb.Sheets[0].Pictures = []*model.Picture{{Anchor: model.Anchor{Kind: model.AnchorOneCell, ExtX: 9525, ExtY: 9525}, Image: img}}
	_, data := chartRoundTrip(t, wb)
	broken := rewritePart(t, data, "xl/drawings/_rels/drawing1.xml.rels", func(s string) string {
		return strings.Replace(s, `Target="../media/image1.png"`, `Target="../media/missing.png"`, 1)
	})
	back, err := Read(broken)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(back.Sheets[0].Pictures); n != 0 {
		t.Errorf("%d pictures read without their image", n)
	}
	if len(back.Warnings) == 0 {
		t.Error("no warning for the dropped picture")
	}
}
