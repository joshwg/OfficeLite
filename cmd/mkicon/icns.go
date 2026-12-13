// The Mac icon file: what OfficeLite.app shows in the Finder and the Dock.

package main

import (
	"bytes"
	"encoding/binary"
	"image/png"
)

// icnsSizes are the images of an .icns file, by their four-letter type:
// each is a PNG of that many pixels a side. The sizes are those of 16,
// 32, 128, 256 and 512 points, plain and doubled for sharp displays.
var icnsSizes = []struct {
	kind string
	size int
}{
	{"icp4", 16}, {"ic11", 32}, {"icp5", 32}, {"ic12", 64}, {"ic07", 128}, {"ic13", 256},
	{"ic08", 256}, {"ic14", 512}, {"ic09", 512}, {"ic10", 1024},
}

// icnsFile draws the icon at every size an .icns file holds and returns
// the file: "icns" and its length, then each image as its type, its
// length with those eight bytes, and its PNG. The numbers are big-endian.
func icnsFile() ([]byte, error) {
	var body bytes.Buffer
	drawn := map[int][]byte{}
	for _, s := range icnsSizes {
		data := drawn[s.size]
		if data == nil {
			var b bytes.Buffer
			if err := png.Encode(&b, Draw(s.size)); err != nil {
				return nil, err
			}
			data = b.Bytes()
			drawn[s.size] = data
		}
		body.WriteString(s.kind)
		if err := binary.Write(&body, binary.BigEndian, uint32(8+len(data))); err != nil {
			return nil, err
		}
		body.Write(data)
	}
	var out bytes.Buffer
	out.WriteString("icns")
	if err := binary.Write(&out, binary.BigEndian, uint32(8+body.Len())); err != nil {
		return nil, err
	}
	out.Write(body.Bytes())
	return out.Bytes(), nil
}
