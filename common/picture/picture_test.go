// Tests of the shared picture model and DrawingML fragments.

package picture

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"strings"
	"testing"
)

// TestNew: a PNG is accepted with its size in points at 96 dpi; text
// isn't a picture.
func TestNew(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 40, 20))); err != nil {
		t.Fatal(err)
	}
	p, w, h, err := New(buf.Bytes(), "dir/Logo.PNG")
	if err != nil || w != 30 || h != 15 || p.Ext != "png" || p.Name != "Logo.PNG" || p.ContentType() != "image/png" {
		t.Fatalf("New: %+v %v × %v %v", p, w, h, err)
	}
	if _, _, _, err := New([]byte("hello"), "a.png"); err == nil {
		t.Error("text taken as a picture")
	}
	if Ext("a.JPG") != "jpeg" || Ext("b.tif") != "tiff" {
		t.Error("Ext doesn't normalize")
	}
}

// TestCrop: a crop read back is the one written, and the uncropped image
// puts the kept part in the box.
func TestCrop(t *testing.T) {
	l := Look{Crop: [4]float64{0.1, 0.2, 0.3, 0}}
	x := BlipFillXML("xdr", "rId1", l)
	if !strings.Contains(x, `<a:srcRect l="10000" t="20000" r="30000"/>`) || !strings.HasPrefix(x, "<xdr:blipFill>") {
		t.Fatalf("blip fill %s", x)
	}
	if c := ParseCrop("10000", "20000", "30000", ""); c != l.Crop {
		t.Errorf("read back %v", c)
	}
	if c := ParseCrop("60000", "", "50000", ""); c != ([4]float64{}) {
		t.Errorf("a crop leaving nothing: %v", c)
	}
	fx, _, fw, _ := l.Uncropped(0, 0, 60, 10)
	if math.Abs(fw-100) > 1e-9 || math.Abs(fx+10) > 1e-9 {
		t.Errorf("uncropped x %v w %v", fx, fw)
	}
}

// TestPicXML: the element both apps write, with alternative text,
// decorative mark and border.
func TestPicXML(t *testing.T) {
	x := PicXML(Pic{Prefix: "xdr", ID: "3", Name: `A "b"`, NvLook: Look{Alt: "x\ny", Decorative: true}, LockAspect: true,
		RID: "rId2", W: 10, H: 5, Line: "FF0000", LineWidth: 1})
	for _, want := range []string{
		`<xdr:cNvPr id="3" name="A &quot;b&quot;" descr="x&#10;y">`,
		`<a:ext uri="` + DecorativeURI + `">`,
		`<a:picLocks noChangeAspect="1"/>`,
		`<a:ext cx="127000" cy="63500"/>`,
		`<a:ln w="12700">`,
	} {
		if !strings.Contains(x, want) {
			t.Errorf("no %s in %s", want, x)
		}
	}
}
