package layout

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"testing"

	"officelite/word/model"
)

// testPICT is a QuickDraw picture with a 40 × 20 point frame and the
// text "x" at (5, 15).
func testPICT() []byte {
	var b bytes.Buffer
	w := func(v ...any) {
		for _, x := range v {
			binary.Write(&b, binary.BigEndian, x)
		}
	}
	w(uint16(0), int16(0), int16(0), int16(20), int16(40), uint16(0x0011), uint16(0x02FF))
	w(uint16(0x0C00), int16(-2), uint16(0), uint32(72<<16), uint32(72<<16), int16(0), int16(0), int16(20), int16(40), uint32(0))
	w(uint16(0x0028), int16(15), int16(5), uint8(1), uint8('x'), uint16(0x00FF))
	return b.Bytes()
}

// A bitmap with a Vector drawing beside it is drawn from the Vector,
// unless it is cropped: the crop is of the bitmap, and the Vector is not
// cut to match. A PICT that is the picture itself is drawn as one.
func TestPictureVector(t *testing.T) {
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 8, 4))); err != nil {
		t.Fatal(err)
	}
	withVector := &model.Picture{Data: pic.Bytes(), Ext: "png", Vector: testPICT()}
	onlyPICT := &model.Picture{Data: testPICT(), Ext: "pict"}
	shown := &model.Opaque{Width: 40, Height: 20, Picture: withVector, Preview: true}
	cropped := &model.Opaque{Width: 40, Height: 20, Picture: withVector, Look: model.PictureLook{Crop: [4]float64{0.1, 0, 0, 0}}}
	plain := &model.Opaque{Width: 40, Height: 20, Picture: onlyPICT}
	run := func(o *model.Opaque) model.Run { return model.Run{Kind: model.RunOpaque, Text: "[picture]", Opaque: o} }
	e := layoutDoc(docOf(&model.Paragraph{Runs: []model.Run{run(shown), run(cropped), run(plain)}}))
	m := e.shownMeta(shown)
	if m == nil || len(m.Ops) != 1 || m.Ops[0].Text != "x" {
		t.Fatalf("not drawn from its Vector: %+v", m)
	}
	if e.shownMeta(shown) != m {
		t.Error("the Vector is read again for each drawing")
	}
	if m := e.shownMeta(cropped); m != nil {
		t.Errorf("a cropped picture is drawn from its Vector: %+v", m)
	}
	if m := e.shownMeta(plain); m == nil || len(m.Ops) != 1 {
		t.Errorf("a PICT picture is not drawn as one: %+v", m)
	}
}
