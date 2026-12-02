// Tracked changes in .doc: revision marks are character properties
// (sprmCFRMarkIns and sprmCFRMarkDel, with the author as an index into
// the SttbfRMark table and the date as a DTTM), and the DOP's fRevMarking
// is Track Changes.

package docfile

import (
	"encoding/binary"
	"time"
	"unicode/utf16"

	"officelite/word/model"
)

// Revision sprms and the FIB entry of the revision authors' table.
const (
	sprmCIbstRMark    = 0x4804
	sprmCDttmRMark    = 0x6805
	sprmCIbstRMarkDel = 0x4863
	sprmCDttmRMarkDel = 0x6864

	fcSttbfRMark = 51

	dopRevMarking = 0x80 // fRevMarking, in the DOP's sixth byte
)

// revOf returns the revision chp marks, nil for none; runs with the same
// mark share one *Revision.
func (r *reader) revOf(c *chpInfo) *model.Revision {
	kind, ibst, dttm := model.RevKind(0), c.ibst, c.dttm
	switch {
	case c.rmDel:
		kind, ibst, dttm = model.RevDelete, c.ibstDel, c.dttmDel
	case c.rmIns:
		kind = model.RevInsert
	default:
		return nil
	}
	if r.rmAuthors == nil {
		r.rmAuthors = sttbStrings(r.fib.blob(r.table, fcSttbfRMark))
		r.revs = map[[3]uint32]*model.Revision{}
	}
	key := [3]uint32{uint32(kind), uint32(ibst), dttm}
	if rev := r.revs[key]; rev != nil {
		return rev
	}
	rev := &model.Revision{Kind: kind, Date: fromDTTM(dttm)}
	if int(ibst) < len(r.rmAuthors) {
		rev.Author = r.rmAuthors[ibst]
	}
	r.revs[key] = rev
	return rev
}

// sttbStrings reads an STTB of Unicode strings without extra data.
func sttbStrings(b []byte) []string {
	out := []string{}
	if len(b) < 6 || u16(b) != 0xFFFF {
		return out
	}
	n, extra := int(u16(b[2:])), int(u16(b[4:]))
	b = b[6:]
	for range n {
		if len(b) < 2 {
			break
		}
		k := int(u16(b))
		if 2+2*k+extra > len(b) {
			break
		}
		out = append(out, utf16String(b[2:2+2*k]))
		b = b[2+2*k+extra:]
	}
	return out
}

// sttb encodes strings as an STTB of Unicode strings.
func sttb(ss []string) []byte {
	b := []byte{0xFF, 0xFF}
	b = binary.LittleEndian.AppendUint16(b, uint16(len(ss)))
	b = binary.LittleEndian.AppendUint16(b, 0)
	for _, s := range ss {
		u := utf16.Encode([]rune(s))
		b = binary.LittleEndian.AppendUint16(b, uint16(len(u)))
		for _, c := range u {
			b = binary.LittleEndian.AppendUint16(b, c)
		}
	}
	return b
}

// fromDTTM decodes a DTTM (minutes, hours, day, month, years since 1900,
// weekday, in bit fields); 0 is no date.
func fromDTTM(d uint32) time.Time {
	if d == 0 {
		return time.Time{}
	}
	mi, h, day, mon, yr := int(d&0x3F), int(d>>6&0x1F), int(d>>11&0x1F), int(d>>16&0xF), int(d>>20&0x1FF)
	if mon < 1 || mon > 12 || day < 1 {
		return time.Time{}
	}
	return time.Date(1900+yr, time.Month(mon), day, h, mi, 0, 0, time.UTC)
}

// toDTTM encodes t as a DTTM (0 for the zero time).
func toDTTM(t time.Time) uint32 {
	if t.IsZero() {
		return 0
	}
	t = t.UTC()
	return uint32(t.Minute()) | uint32(t.Hour())<<6 | uint32(t.Day())<<11 | uint32(t.Month())<<16 |
		uint32(t.Year()-1900)<<20 | uint32(t.Weekday())<<29
}

// encRev adds rev's revision mark to a run's properties, the author added
// to the writer's table (whose first entry is Word's "Unknown").
func (w *writer) encRev(g *grpprl, rev *model.Revision) {
	if rev == nil {
		return
	}
	author := rev.Author
	if author == "" {
		author = "Unknown"
	}
	if len(w.rmAuthors) == 0 {
		w.rmAuthors = []string{"Unknown"}
	}
	ibst := -1
	for i, a := range w.rmAuthors {
		if a == author {
			ibst = i
		}
	}
	if ibst < 0 {
		ibst = len(w.rmAuthors)
		w.rmAuthors = append(w.rmAuthors, author)
	}
	if rev.Kind == model.RevDelete {
		g.b(sprmCFRMarkDel, 1)
		g.w(sprmCIbstRMarkDel, uint16(ibst))
		g.l(sprmCDttmRMarkDel, toDTTM(rev.Date))
		return
	}
	g.b(sprmCFRMarkIns, 1)
	g.w(sprmCIbstRMark, uint16(ibst))
	g.l(sprmCDttmRMark, toDTTM(rev.Date))
}
