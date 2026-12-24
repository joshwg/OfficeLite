// Tests for replaying recorded pages on a Canvas.

package pdf

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"testing"
)

// logCanvas notes what is drawn on it.
type logCanvas struct {
	log   []string
	paths [][]Segment
}

func (l *logCanvas) add(format string, a ...any) { l.log = append(l.log, fmt.Sprintf(format, a...)) }

func (l *logCanvas) Fill(p []Segment, _ color.NRGBA) { l.add("fill"); l.paths = append(l.paths, p) }

func (l *logCanvas) Stroke(_ []Segment, lw float64, dash []float64, round bool, _ color.NRGBA) {
	l.add("stroke %v %v %v", lw, dash, round)
}

func (l *logCanvas) Image(im image.Image, x, y, w, h float64) {
	l.add("image %v at %v %v %v %v", im.Bounds().Size(), x, y, w, h)
}
func (l *logCanvas) Save()                       { l.add("save") }
func (l *logCanvas) Restore()                    { l.add("restore") }
func (l *logCanvas) ClipRect(x, y, w, h float64) { l.add("clip %v %v %v %v", x, y, w, h) }
func (l *logCanvas) Transform(a, b, c, d, e, f float64) {
	l.add("transform %v", []float64{a, b, c, d, e, f})
}

// drawAll draws one of everything on a page of d.
func drawAll(d *Document) *Page {
	p := d.AddPage(Letter)
	black := color.NRGBA{A: 255}
	p.Save()
	p.ClipRect(1, 2, 3, 4)
	p.Transform(1, 0, 0, 1, 5, 6)
	p.FillRect(0, 0, 10, 10, black)
	p.Line(0, 0, 9, 9, 2, black, 3, 1)
	p.StrokePolyline([]Point{{0, 0}, {1, 1}}, false, 1, black)
	p.Restore()
	p.DrawImage(d.AddImage(image.NewNRGBA(image.Rect(0, 0, 2, 3))), 10, 20, 30, 40)
	p.DrawText(Run{Font: d.Font(FontSpec{Family: "Go"}), Size: 100, X: 50, Y: 200, Text: "HI", Color: black})
	return p
}

// TestReplay checks that a recorded page replays every step in order, text
// as glyph outlines sitting on the baseline.
func TestReplay(t *testing.T) {
	d := New()
	d.Record = true
	var c logCanvas
	drawAll(d).Replay(&c)
	want := []string{"save", "clip 1 2 3 4", "transform [1 0 0 1 5 6]", "fill", "stroke 2 [3 1] false",
		"stroke 1 [] true", "restore", "image (2,3) at 10 20 30 40", "fill"}
	if !slices.Equal(c.log, want) {
		t.Fatalf("replayed %q\nwant %q", c.log, want)
	}
	lo, hi := Point{1e9, 1e9}, Point{-1e9, -1e9}
	for _, s := range c.paths[1] {
		if s.Kind == MoveTo || s.Kind == LineTo {
			lo = Point{min(lo.X, s.P[0].X), min(lo.Y, s.P[0].Y)}
			hi = Point{max(hi.X, s.P[0].X), max(hi.Y, s.P[0].Y)}
		}
	}
	if lo.X < 50 || hi.X > 170 || hi.Y != 200 || lo.Y < 120 || lo.Y > 135 {
		t.Errorf("glyphs span %v to %v", lo, hi)
	}
}

// TestNoRecord checks that a document for a file records nothing.
func TestNoRecord(t *testing.T) {
	if p := drawAll(New()); p.recorded != nil {
		t.Errorf("%d steps recorded", len(p.recorded))
	}
}
