// The DrawingML of a picture, shared by the .docx and .xlsx writers and
// readers: both put a picture in a pic:pic (WordprocessingML, prefix
// "pic") or xdr:pic (SpreadsheetML drawings, prefix "xdr") element of the
// same shape: non-visual properties (id, name, alternative text, the
// decorative mark), a blip fill pointing at the image part (with its
// crop) and shape properties (size, rectangle, border). Only the prefix
// and what wraps the element (wp:inline or wp:anchor, an xdr anchor)
// differ.

package picture

import (
	"math"
	"strconv"
	"strings"
)

// Namespaces and extension ids of picture DrawingML.
const (
	// NSMain is DrawingML's main namespace (prefix a).
	NSMain = "http://schemas.openxmlformats.org/drawingml/2006/main"
	// NSPicture is the picture namespace (prefix pic) and the uri of an
	// a:graphicData holding a picture.
	NSPicture = "http://schemas.openxmlformats.org/drawingml/2006/picture"
	// DecorativeURI is the a:ext Office marks a decorative picture (one
	// that needs no alternative text) with, and DecorativeNS the
	// namespace of its adec:decorative element.
	DecorativeURI = "{C183D7F6-B498-43B3-948B-1728B52AA6E4}"
	DecorativeNS  = "http://schemas.microsoft.com/office/drawing/2017/decorative"
)

// EMUPerPt is the English Metric Units in a point.
const EMUPerPt = 12700

// EMU is v points in EMU, rounded half away from zero.
func EMU(v float64) int64 { return int64(math.Round(v * EMUPerPt)) }

// emuStr is v points in EMU as an attribute value.
func emuStr(v float64) string { return strconv.FormatInt(EMU(v), 10) }

// attrEsc escapes an attribute value; line breaks and tabs become
// character references so they survive attribute normalization.
var attrEsc = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "\n", "&#10;", "\r", "&#13;", "\t", "&#9;")

// Esc escapes s for an attribute value, dropping characters XML 1.0
// can't hold.
func Esc(s string) string {
	if strings.IndexFunc(s, func(r rune) bool { return !isXMLChar(r) }) >= 0 {
		var b strings.Builder
		for _, r := range s {
			if isXMLChar(r) {
				b.WriteRune(r)
			}
		}
		s = b.String()
	}
	return attrEsc.Replace(s)
}

// isXMLChar reports whether r is a character XML 1.0 allows.
func isXMLChar(r rune) bool {
	return r == 0x9 || r == 0xA || r == 0xD || (r >= 0x20 && r <= 0xD7FF) ||
		(r >= 0xE000 && r <= 0xFFFD) || (r >= 0x10000 && r <= 0x10FFFF)
}

// NvPrXML is a drawing object's non-visual properties element tag
// (wp:docPr, pic:cNvPr, xdr:cNvPr): its id, name, alternative text
// (descr) and decorative mark from l.
func NvPrXML(tag, id, name string, l Look) string {
	s := `<` + tag + ` id="` + Esc(id) + `" name="` + Esc(name) + `"`
	if l.Alt != "" {
		s += ` descr="` + Esc(l.Alt) + `"`
	}
	if !l.Decorative {
		return s + `/>`
	}
	return s + `><a:extLst xmlns:a="` + NSMain + `"><a:ext uri="` + DecorativeURI + `">` +
		`<adec:decorative xmlns:adec="` + DecorativeNS + `" val="1"/></a:ext></a:extLst></` + tag + `>`
}

// BlipFillXML is a picture's prefix:blipFill: the image part rid (an r:
// relationship id, so r must be declared around it), cropped as l says
// (a:srcRect, in thousandths of a percent).
func BlipFillXML(prefix, rid string, l Look) string {
	s := `<` + prefix + `:blipFill><a:blip r:embed="` + Esc(rid) + `"/>`
	if l.Cropped() {
		s += `<a:srcRect`
		for i, n := range []string{"l", "t", "r", "b"} {
			if v := int(math.Round(l.Crop[i] * 100000)); v != 0 {
				s += ` ` + n + `="` + strconv.Itoa(v) + `"`
			}
		}
		s += `/>`
	}
	return s + `<a:stretch><a:fillRect/></a:stretch></` + prefix + `:blipFill>`
}

// LineXML is a picture's border (a:ln): solid in color (RRGGBB, "" for
// none, which writes nothing) and width points wide.
func LineXML(color string, width float64) string {
	if color == "" {
		return ""
	}
	return `<a:ln w="` + emuStr(max(width, 0.25)) + `"><a:solidFill><a:srgbClr val="` + Esc(color) + `"/></a:solidFill></a:ln>`
}

// Pic is a picture element to write with PicXML.
type Pic struct {
	// Prefix is the element's namespace prefix: "pic" in a .docx, "xdr"
	// in a spreadsheet drawing. NS, when set, is declared on the element
	// for that prefix.
	Prefix, NS string
	// ID and Name go on the cNvPr; NvLook is the alternative text and
	// decorative mark it carries (Word puts them on wp:docPr instead and
	// leaves this empty).
	ID, Name string
	NvLook   Look
	// LockAspect writes a:picLocks noChangeAspect, as Excel does for a
	// picture it inserts.
	LockAspect bool
	// RID is the image part's relationship id, Look the crop.
	RID  string
	Look Look
	// W and H are the size, points.
	W, H float64
	// Line and LineWidth are the border (LineXML).
	Line      string
	LineWidth float64
}

// PicXML is the prefix:pic element of p: non-visual properties, blip
// fill and shape properties (size at offset 0, a rectangle, the border).
func PicXML(p Pic) string {
	pre := p.Prefix + ":"
	var b strings.Builder
	b.WriteString(`<` + pre + `pic`)
	if p.NS != "" {
		b.WriteString(` xmlns:` + p.Prefix + `="` + p.NS + `"`)
	}
	b.WriteString(`><` + pre + `nvPicPr>` + NvPrXML(pre+"cNvPr", p.ID, p.Name, p.NvLook))
	if p.LockAspect {
		b.WriteString(`<` + pre + `cNvPicPr><a:picLocks noChangeAspect="1"/></` + pre + `cNvPicPr>`)
	} else {
		b.WriteString(`<` + pre + `cNvPicPr/>`)
	}
	b.WriteString(`</` + pre + `nvPicPr>` + BlipFillXML(p.Prefix, p.RID, p.Look))
	b.WriteString(`<` + pre + `spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="` + emuStr(p.W) + `" cy="` + emuStr(p.H) + `"/></a:xfrm>` +
		`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom>` + LineXML(p.Line, p.LineWidth) + `</` + pre + `spPr></` + pre + `pic>`)
	return b.String()
}

// ParseCrop reads an a:srcRect's l, t, r and b attributes (thousandths
// of a percent) as Look.Crop. Negative crops, which pad a picture, are
// taken as none, and a crop that leaves nothing to show isn't one Office
// makes: it reads as no crop.
func ParseCrop(l, t, r, b string) [4]float64 {
	var c [4]float64
	for i, s := range []string{l, t, r, b} {
		v, _ := strconv.ParseFloat(s, 64)
		c[i] = min(max(v/100000, 0), 0.99)
	}
	if c[0]+c[2] >= 0.99 || c[1]+c[3] >= 0.99 {
		return [4]float64{}
	}
	return c
}
