// Command mkicon draws the OfficeLite icon and writes it out as a PNG, a
// Windows .ico and the .syso resource object that go build links into
// officelite.exe (Gio loads icon resource 1 for the window and taskbar;
// Explorer shows the same icon for the file), and as the .icns file of
// the Mac application (officelite.sh --app).
//
//	go generate ./cmd/officelite    (runs: go run ../mkicon)
//
// The icon: two sheets of paper overlapping on the diagonal, a violet one
// with a single-line W and an amber one ruled in cells with an X, and a
// white feather across them for "lite". Below 32 pixels the feather and
// the cell lines are left out; they would only blur the letters.
//
// With -apps it also writes each app's own icon, its page alone
// (wordlite.png and excellite.png), for the start window (gui.Chooser).
//
// With -hicolor DIR it writes only the icon theme's copies,
// DIR/NxN/apps/officelite.png at each size the Linux desktops look for,
// and nothing else (officelite.sh --install, into
// ~/.local/share/icons/hicolor).
package main

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"os"
	"path/filepath"
)

// sizes are the images in the .ico and the resource, smallest first.
var sizes = []int{16, 20, 24, 32, 40, 48, 64, 256}

// appIconSize is the size of the apps' own icons: enough for the start
// window at 200% display scaling.
const appIconSize = 256

// main draws the icon at every size and writes the PNG, .ico, .icns and
// .syso to the -o directory, and the apps' icons and the preview if asked
// for.
func main() {
	dir := flag.String("o", ".", "output directory")
	preview := flag.String("preview", "", "also write a PNG of every size on light and dark backgrounds")
	apps := flag.String("apps", "", "also write the apps' own icons to this directory")
	hicolor := flag.String("hicolor", "", "write only the Linux icon theme's copies, under this directory")
	flag.Parse()
	if *hicolor != "" {
		writeHicolor(*hicolor)
		return
	}

	var images []*image.RGBA
	for _, s := range sizes {
		images = append(images, Draw(s))
	}
	if *preview != "" {
		writePreview(*preview, images)
	}
	if *apps != "" {
		writeAppIcons(*apps)
	}
	var big bytes.Buffer
	if err := png.Encode(&big, images[len(images)-1]); err != nil {
		log.Fatal(err)
	}
	entries := make([]iconImage, len(images))
	for i, img := range images {
		entries[i] = encodeIconImage(img)
	}
	syso, err := resourceObject(entries)
	if err != nil {
		log.Fatal(err)
	}
	icns, err := icnsFile()
	if err != nil {
		log.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"officelite.png":          big.Bytes(),
		"officelite.ico":          icoFile(entries),
		"officelite.icns":         icns,
		"rsrc_windows_amd64.syso": syso,
	} {
		if err := os.WriteFile(filepath.Join(*dir, name), data, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

// hicolorSizes are the sizes of the freedesktop icon theme's PNG folders
// that panels, menus and file managers ask for.
var hicolorSizes = []int{16, 22, 24, 32, 48, 64, 128, 256}

// writeHicolor writes dir/NxN/apps/officelite.png for each hicolor size.
func writeHicolor(dir string) {
	for _, n := range hicolorSizes {
		var b bytes.Buffer
		if err := png.Encode(&b, Draw(n)); err != nil {
			log.Fatal(err)
		}
		sub := filepath.Join(dir, fmt.Sprintf("%dx%d", n, n), "apps")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sub, "officelite.png"), b.Bytes(), 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

// writeAppIcons writes wordlite.png and excellite.png to dir.
func writeAppIcons(dir string) {
	for name, excel := range map[string]bool{"wordlite.png": false, "excellite.png": true} {
		var b bytes.Buffer
		if err := png.Encode(&b, DrawApp(appIconSize, excel)); err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), b.Bytes(), 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

// writePreview lays the images out side by side, each at its own size and
// magnified 4×, on white and on a dark gray, as Explorer and the taskbar
// show them.
func writePreview(path string, images []*image.RGBA) {
	const gap = 16
	w, h := gap, 0
	for _, img := range images {
		n := img.Bounds().Dx()
		zoom := 4
		if n >= 64 {
			zoom = 1
		}
		w += n*zoom + gap
		h = max(h, n*zoom)
	}
	h = 2*h + 4*gap // two bands, each its tallest image with a gap above and below
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, image.Rect(0, 0, w, h/2), image.White, image.Point{}, draw.Src)
	draw.Draw(out, image.Rect(0, h/2, w, h), image.NewUniform(color.Gray{0x20}), image.Point{}, draw.Src)
	x := gap
	for _, img := range images {
		n := img.Bounds().Dx()
		zoom := 4
		if n >= 64 {
			zoom = 1
		}
		for _, y0 := range []int{gap, h/2 + gap} {
			for y := 0; y < n*zoom; y++ {
				for xx := 0; xx < n*zoom; xx++ {
					c := img.RGBAAt(xx/zoom, y/zoom)
					draw.Draw(out, image.Rect(x+xx, y0+y, x+xx+1, y0+y+1), image.NewUniform(c), image.Point{}, draw.Over)
				}
			}
		}
		x += n*zoom + gap
	}
	var b bytes.Buffer
	if err := png.Encode(&b, out); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
}
