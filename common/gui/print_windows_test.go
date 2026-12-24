// Windows-only tests of printing: a page drawn with GDI on a bitmap, and a
// job printed to a file through Microsoft Print to PDF. Neither uses paper.

package gui

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"officelite/common/colors"
	"officelite/common/pdf"
)

// printSample is a document that draws a bit of everything: a portrait
// page and a landscape one.
func printSample() *pdf.Document {
	d := pdf.New()
	d.Record = true
	red, blue := colors.RGB(0xFF0000), colors.RGB(0x0000FF)
	p := d.AddPage(pdf.Letter)
	f := d.Font(pdf.FontSpec{Family: "Go"})
	p.FillRect(72, 72, 144, 72, red)
	p.FillRect(72, 160, 144, 40, color.NRGBA{B: 255, A: 128})
	p.StrokeRect(300, 72, 100, 72, 4, blue)
	p.Line(72, 220, 400, 220, 2, colors.Black, 8, 4)
	p.DrawText(pdf.Run{Font: f, Size: 24, X: 72, Y: 260, Text: "Printed by OfficeLite", Color: colors.Black})
	p.DrawText(pdf.Run{Font: f, Size: 9, X: 72, Y: 280, Text: "small text, 9 points", Color: colors.Black})
	p.Save()
	p.ClipRect(72, 300, 50, 50)
	p.FillRect(72, 300, 200, 200, blue) // only the clip shows
	p.Restore()
	p.Save()
	p.Transform(0, 1, -1, 0, 500, 300) // a quarter turn about (500, 300)
	p.DrawText(pdf.Run{Font: f, Size: 18, X: 0, Y: 0, Text: "turned", Color: red})
	p.Restore()
	// The same picture twice, over a gray box: its bottom right quarter is
	// clear, or white.
	for i, last := range []color.NRGBA{{}, colors.White} {
		im := image.NewNRGBA(image.Rect(0, 0, 200, 200))
		for y := range 200 {
			for x := range 200 {
				im.SetNRGBA(x, y, []color.NRGBA{red, blue, colors.RGB(0x00FF00), last}[y/100*2+x/100])
			}
		}
		y := 300 + 150*float64(i)
		p.FillRect(190, y-10, 120, 120, colors.RGB(0xC0C0C0))
		p.DrawImage(d.AddImage(im), 200, y, 100, 100)
	}
	l := d.AddPage(pdf.Size{W: 792, H: 612})
	l.DrawText(pdf.Run{Font: f, Size: 24, X: 72, Y: 100, Text: "A landscape page", Color: colors.Black})
	return d
}

// drawBitmap draws p on a white w × h bitmap with GDI.
func drawBitmap(t *testing.T, p *pdf.Page, w, h int) *image.RGBA {
	t.Helper()
	dc, _, _ := createCompatibleDC.Call(0)
	defer deleteDC.Call(dc) //nolint:errcheck // a test's
	bi := newBitmapInfo(w, h, 32)
	var bits *byte
	bmp, _, err := createDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		t.Fatal(err)
	}
	defer deleteObject.Call(bmp) //nolint:errcheck // a test's
	pix := unsafe.Slice(bits, 4*w*h)
	for i := range pix {
		pix[i] = 0xFF
	}
	old, _, _ := selectObject.Call(dc, bmp)
	defer selectObject.Call(dc, old) //nolint:errcheck // a test's
	if err := drawPage(dc, p, matrix{float64(w) / p.W, 0, 0, float64(h) / p.H, 0, 0}); err != nil {
		t.Fatal(err)
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			s := pix[4*((h-1-y)*w+x):]
			out.SetRGBA(x, y, color.RGBA{R: s[2], G: s[1], B: s[0], A: 255})
		}
	}
	return out
}

// TestPrintCanvas checks shapes, blending, clips, pictures and text drawn
// with GDI. OFFICELITE_PRINTSHOT names a PNG to write, to eyeball it.
func TestPrintCanvas(t *testing.T) {
	img := drawBitmap(t, printSample().Page(0), 1224, 1584) // 2 pixels a point
	if out := os.Getenv("OFFICELITE_PRINTSHOT"); out != "" {
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out, b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	white := color.RGBA{255, 255, 255, 255}
	for _, c := range []struct {
		name string
		x, y float64 // points
		want color.RGBA
	}{
		{"filled", 100, 100, color.RGBA{255, 0, 0, 255}},
		{"beside it", 60, 100, white},
		{"translucent", 100, 180, color.RGBA{127, 127, 255, 255}},
		{"outline", 300, 100, color.RGBA{0, 0, 255, 255}},
		{"inside the outline", 350, 100, white},
		{"clipped in", 80, 310, color.RGBA{0, 0, 255, 255}},
		{"clipped out", 150, 310, white},
		{"picture's top left", 210, 310, color.RGBA{255, 0, 0, 255}},
		{"picture's bottom left", 210, 390, color.RGBA{0, 255, 0, 255}},
		{"through its clear part", 290, 390, color.RGBA{192, 192, 192, 255}},
		{"opaque picture's white", 290, 540, white},
	} {
		if got := img.RGBAAt(int(2*c.x), int(2*c.y)); !near(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	dark := func(r image.Rectangle) (n int) {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if img.RGBAAt(x, y).G < 100 {
					n++
				}
			}
		}
		return n
	}
	if n := dark(image.Rect(144, 480, 660, 530)); n < 1000 {
		t.Errorf("only %d dark pixels of text", n)
	}
	if n := dark(image.Rect(990, 600, 1040, 730)); n < 200 {
		t.Errorf("only %d dark pixels of turned text", n)
	}
}

// near reports whether a and b differ by rounding only.
func near(a, b color.RGBA) bool {
	d := func(x, y uint8) bool { return max(x, y)-min(x, y) <= 2 }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B)
}

// TestPrintJob prints the sample to a file with Microsoft Print to PDF,
// where Windows has it, and checks that each page has its orientation.
func TestPrintJob(t *testing.T) {
	const printer = "Microsoft Print to PDF"
	name, err := syscall.UTF16PtrFromString(printer)
	if err != nil {
		t.Fatal(err)
	}
	dc, _, _ := gdi32.NewProc("CreateDCW").Call(0, uintptr(unsafe.Pointer(name)), 0, 0)
	if dc == 0 {
		t.Skip("no " + printer)
	}
	defer deleteDC.Call(dc) //nolint:errcheck // a test's
	// Its default settings, which the Print dialog gives otherwise.
	var h uintptr
	if r, _, err := openPrinter.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&h)), 0); r == 0 {
		t.Fatal(err)
	}
	defer closePrinter.Call(h) //nolint:errcheck // a test's
	size, _, _ := documentProperties.Call(0, h, uintptr(unsafe.Pointer(name)), 0, 0, 0)
	dm := make([]byte, int32(size))
	documentProperties.Call(0, h, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&dm[0])), 0, 2) //nolint:errcheck // checked by the printing

	out := os.Getenv("OFFICELITE_PRINTPDF")
	if out == "" {
		out = filepath.Join(t.TempDir(), "print.pdf")
	}
	job := printerJob{dc: dc, printer: printer, devMode: dm}
	if err := job.print("OfficeLite test", out, printSample(), []int{0, 1}); err != nil {
		t.Fatal(err)
	}
	if w, h := job.caps(physicalWidth), job.caps(physicalHeight); w <= h {
		t.Errorf("the landscape page's paper is %d × %d", w, h)
	}
	// The spooler writes the file after the job is handed over.
	var b []byte
	for range 100 {
		if b, err = os.ReadFile(out); err == nil && bytes.Contains(b, []byte("%%EOF")) {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("no complete PDF: %d bytes, %v", len(b), err)
}

// TestPrintDialog opens the Print dialog and cancels it: only when
// OFFICELITE_PRINTDIALOG is set, as it appears on the screen.
func TestPrintDialog(t *testing.T) {
	if os.Getenv("OFFICELITE_PRINTDIALOG") == "" {
		t.Skip("OFFICELITE_PRINTDIALOG not set")
	}
	desktop, _, _ := user32.NewProc("GetDesktopWindow").Call()
	var files FileDialog
	files.owner.Store(desktop)
	seen := make(chan bool, 1)
	go func() {
		enum := user32.NewProc("FindWindowExW")
		pid := user32.NewProc("GetWindowThreadProcessId")
		class, _ := syscall.UTF16PtrFromString("#32770") // a dialog
		for range 100 {
			for h := uintptr(0); ; {
				if h, _, _ = enum.Call(0, h, uintptr(unsafe.Pointer(class)), 0); h == 0 {
					break
				}
				var p uint32
				pid.Call(h, uintptr(unsafe.Pointer(&p))) //nolint:errcheck // p stays 0
				if visible, _, _ := user32.NewProc("IsWindowVisible").Call(h); int(p) != os.Getpid() || visible == 0 {
					continue
				}
				time.Sleep(500 * time.Millisecond)
				const wmCommand, idCancel = 0x111, 2
				user32.NewProc("PostMessageW").Call(h, wmCommand, idCancel, 0) //nolint:errcheck // the test times out
				seen <- true
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		seen <- false
	}()
	_, _, err := printDocument(&files, "OfficeLite test", printSample(), 1)
	if !errors.Is(err, ErrCancelled) {
		t.Errorf("canceled dialog: %v", err)
	}
	if !<-seen {
		t.Error("no dialog appeared")
	}
}
