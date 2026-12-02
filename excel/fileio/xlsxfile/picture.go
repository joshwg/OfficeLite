// Pictures on a worksheet's drawing (xdr:pic in an anchor, its image in a
// media part such as xl/media/image1.png). Reading keeps the image, crop,
// alternative text and border; writing adds them to the drawing the
// charts are written to (chartwrite.go), each picture's element built by
// common/picture, which WordLite's .docx pictures use too.

package xlsxfile

import (
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"officelite/common/picture"
	"officelite/excel/model"
)

// relImage is the relationship type of an image part.
const relImage = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image"

// xPic is a drawing's xdr:pic, as far as ExcelLite keeps it.
type xPic struct {
	NvPicPr struct {
		CNvPr struct {
			Name  string `xml:"name,attr"`
			Descr string `xml:"descr,attr"`
			Ext   []struct {
				URI string `xml:"uri,attr"`
				Dec *struct {
					Val string `xml:"val,attr"`
				} `xml:"decorative"`
			} `xml:"extLst>ext"`
		} `xml:"cNvPr"`
	} `xml:"nvPicPr"`
	BlipFill struct {
		Blip *struct {
			Attrs []xml.Attr `xml:",any,attr"`
		} `xml:"blip"`
		SrcRect *struct {
			L string `xml:"l,attr"`
			T string `xml:"t,attr"`
			R string `xml:"r,attr"`
			B string `xml:"b,attr"`
		} `xml:"srcRect"`
	} `xml:"blipFill"`
	SpPr struct {
		Ln *struct {
			W    string `xml:"w,attr"`
			Fill *struct {
				Clr *struct {
					Val string `xml:"val,attr"`
				} `xml:"srgbClr"`
			} `xml:"solidFill"`
		} `xml:"ln"`
	} `xml:"spPr"`
}

// readPicture reads a drawing's picture, its image from the part its
// blip embeds (byID are the drawing's relationships); nil when there is
// no image to keep (a linked one, a missing part, one over the size cap).
func (r *reader) readPicture(x *xPic, byID map[string]xRel) *model.Picture {
	if x.BlipFill.Blip == nil {
		return nil
	}
	rid := ""
	for _, a := range x.BlipFill.Blip.Attrs {
		if a.Name.Local == "embed" {
			rid = a.Value
		}
	}
	rel, ok := byID[rid]
	if !ok || rel.Mode == "External" || !strings.HasSuffix(rel.Type, "/image") {
		return nil
	}
	rc, err := r.open(rel.Target)
	if err != nil {
		return nil
	}
	data, err := io.ReadAll(rc)
	if closeErr := rc.Close(); err == nil {
		err = closeErr
	}
	if err != nil || len(data) == 0 {
		return nil
	}
	nv := &x.NvPicPr.CNvPr
	p := &model.Picture{
		Name:  nv.Name,
		Image: &picture.Picture{Data: data, Ext: picture.Ext(rel.Target), Name: nv.Name},
		Look:  picture.Look{Alt: nv.Descr},
	}
	for _, e := range nv.Ext {
		if e.URI == picture.DecorativeURI && e.Dec != nil && e.Dec.Val != "0" && e.Dec.Val != "false" {
			p.Look.Decorative = true
		}
	}
	if sr := x.BlipFill.SrcRect; sr != nil {
		p.Look.Crop = picture.ParseCrop(sr.L, sr.T, sr.R, sr.B)
	}
	if ln := x.SpPr.Ln; ln != nil && ln.Fill != nil && ln.Fill.Clr != nil {
		p.Line = strings.ToUpper(ln.Fill.Clr.Val)
		p.LineWidth = 0.75 // DrawingML's default line width
		if w, err := strconv.ParseInt(ln.W, 10, 64); err == nil && w > 0 {
			p.LineWidth = float64(w) / picture.EMUPerPt
		}
	}
	return p
}

// picXML is the xdr:pic of picture p, its image the drawing's
// relationship rid and id its cNvPr id.
func picXML(p *model.Picture, id int, rid string, w, h float64) string {
	name := p.Name
	if name == "" {
		name = "Picture " + strconv.Itoa(id-1)
	}
	return picture.PicXML(picture.Pic{Prefix: "xdr", ID: strconv.Itoa(id), Name: name, NvLook: p.Look, LockAspect: true,
		RID: rid, Look: p.Look, W: w, H: h, Line: p.Line, LineWidth: p.LineWidth})
}

// mediaExt is the extension a picture's media part gets.
func mediaExt(p *picture.Picture) string {
	if p.Ext == "" {
		return "png"
	}
	return p.Ext
}

// addImageDefaults adds a Default content type to [Content_Types].xml
// for each extension in exts it doesn't have one for.
func addImageDefaults(b []byte, exts map[string]string) ([]byte, error) {
	var add strings.Builder
	for ext, ct := range exts {
		re := regexp.MustCompile(`(?i)<Default\s[^>]*Extension="` + regexp.QuoteMeta(ext) + `"`)
		if !re.Match(b) {
			fmt.Fprintf(&add, `<Default Extension="%s" ContentType="%s"/>`, xmlEscape(ext), xmlEscape(ct))
		}
	}
	if add.Len() == 0 {
		return b, nil
	}
	return insertBefore(b, "</Types>", add.String())
}
