// Pictures inserted in WordLite (or whose original XML can't be kept) are
// written as inline DrawingML pictures with their image in a new media
// part.

package docxfile

import (
	"regexp"
	"strconv"
	"strings"

	"officelite/common/picture"
	"officelite/word/model"
)

// relImage is the relationship type suffix of an image part.
const relImage = "/image"

// media is an image part added to the package.
type media struct {
	part  string // e.g. "word/media/image3.png"
	data  []byte
	ext   string
	ctype string
}

// reDocPrID matches the id of a wp:docPr, to find the ids in use.
var reDocPrID = regexp.MustCompile(`<wp:docPr\b[^>]*\bid="(\d+)"`)

// pictureRel returns the relationship id of the media part holding pic,
// adding the part on first use.
func (w *writer) pictureRel(pic *model.Picture) string {
	if id, ok := w.picRels[pic]; ok {
		return id
	}
	if w.picRels == nil {
		w.picRels = map[*model.Picture]string{}
	}
	ext := pic.Ext
	if ext == "" {
		ext = "png"
	}
	dir := "word"
	if w.src != nil {
		dir = dirOf(w.main)
	}
	var name, part string
	for n := len(w.media) + 1; ; n++ {
		name = "media/image" + strconv.Itoa(n) + "." + ext
		part = name
		if dir != "" {
			part = dir + "/" + name
		}
		if (w.src == nil || w.src.find(part) == nil) && !w.hasMedia(part) {
			break
		}
	}
	w.media = append(w.media, media{part: part, data: pic.Data, ext: ext, ctype: pic.ContentType()})
	id := w.newRelID()
	w.rels = append(w.rels, rel{ID: id, Type: relTypePrefix + relImage, Target: name})
	w.relsDirty = true
	w.picRels[pic] = id
	return id
}

// hasMedia reports whether a media part of that name was already added.
func (w *writer) hasMedia(part string) bool {
	for _, m := range w.media {
		if m.part == part {
			return true
		}
	}
	return false
}

// dirOf is the folder of a part name without a trailing slash ("word"),
// or "" for a part at the root.
func dirOf(part string) string {
	if i := strings.LastIndexByte(part, '/'); i >= 0 {
		return part[:i]
	}
	return ""
}

// nextDocPrID returns a drawing id not used elsewhere in the document.
func (w *writer) nextDocPrID() int {
	if w.docPrID == 0 {
		w.docPrID = 1000
		if w.src != nil {
			if data, err := w.src.read(w.main); err == nil {
				for _, m := range reDocPrID.FindAllSubmatch(data, -1) {
					if v, err := strconv.Atoi(string(m[1])); err == nil && v >= w.docPrID {
						w.docPrID = v + 1
					}
				}
			}
		}
	}
	w.docPrID++
	return w.docPrID
}

// pictureRun writes a picture run as <w:drawing><wp:inline>; the pic:pic
// inside is common/picture's, which ExcelLite's drawings share.
func (w *writer) pictureRun(b *strings.Builder, r *model.Run) {
	o := r.Opaque
	rid := w.pictureRel(o.Picture)
	id := strconv.Itoa(w.nextDocPrID())
	cx := strconv.FormatInt(picture.EMU(o.Width), 10)
	cy := strconv.FormatInt(picture.EMU(o.Height), 10)
	name := o.Picture.Name
	if name == "" {
		name = "Picture " + id
	}
	b.WriteString("<w:r>")
	if rpr := rPrXML(r.Style, r.Props, w.th); rpr != "" {
		b.WriteString("<w:rPr>" + rpr + "</w:rPr>")
	}
	b.WriteString(`<w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0">` +
		`<wp:extent cx="` + cx + `" cy="` + cy + `"/><wp:effectExtent l="0" t="0" r="0" b="0"/>` +
		docPrXML(id, "Picture "+id, o.Look) +
		`<wp:cNvGraphicFramePr><a:graphicFrameLocks xmlns:a="` + picture.NSMain + `" noChangeAspect="1"/></wp:cNvGraphicFramePr>` +
		`<a:graphic xmlns:a="` + picture.NSMain + `">` +
		`<a:graphicData uri="` + picture.NSPicture + `">` +
		picture.PicXML(picture.Pic{Prefix: "pic", NS: picture.NSPicture, ID: "0", Name: name, RID: rid, Look: o.Look,
			W: o.Width, H: o.Height, Line: o.Line, LineWidth: o.LineWidth}) +
		`</a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`)
}

// decorativeNS is the namespace of the adec:decorative element, which the
// XML tree names by URL (it isn't one of the namespaces it knows).
const decorativeNS = picture.DecorativeNS

// docPrXML is a drawing's wp:docPr: its id, name and alternative text
// (descr), and the decorative mark.
func docPrXML(id, name string, l model.PictureLook) string {
	return picture.NvPrXML("wp:docPr", id, name, l)
}

// blipFillXML is a picture's pic:blipFill: the image part rid, cropped
// as l says.
func blipFillXML(rid string, l model.PictureLook) string { return picture.BlipFillXML("pic", rid, l) }

// pictureLookOf reads a drawing's alternative text, decorative mark and
// crop (common/picture's ParseCrop).
func pictureLookOf(k *node) model.PictureLook {
	var l model.PictureLook
	if d := k.find("wp:docPr"); d != nil {
		l.Alt = d.attr("descr")
		if dec := d.find("{" + decorativeNS + "}decorative"); dec != nil && onOffAttr(dec.attr("val")) {
			l.Decorative = true
		}
	}
	if sr := k.find("a:srcRect"); sr != nil {
		l.Crop = picture.ParseCrop(sr.attr("l"), sr.attr("t"), sr.attr("r"), sr.attr("b"))
	}
	return l
}

// addMedia adds the new media parts to a package being written: their
// data to parts and a default content type for each new extension.
func (w *writer) addMedia(ct *contentTypes, parts map[string][]byte) bool {
	changed := false
	for _, m := range w.media {
		parts[m.part] = m.data
		found := false
		for _, d := range ct.defaults {
			if strings.EqualFold(d[0], m.ext) {
				found = true
			}
		}
		if !found {
			ct.defaults = append(ct.defaults, [2]string{m.ext, m.ctype})
			changed = true
		}
	}
	return changed
}
