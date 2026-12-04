package core

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func TestPrepareReportImageOrientationAndBounds(t *testing.T) {
	for _, size := range []image.Point{{X: 1800, Y: 400}, {X: 80, Y: 20}} {
		source := image.NewRGBA(image.Rectangle{Max: size})
		for y := range size.Y {
			for x := range size.X {
				shade := color.RGBA{R: 220, A: 255}
				if x >= size.X/2 {
					shade = color.RGBA{B: 220, A: 255}
				}
				source.SetRGBA(x, y, shade)
			}
		}
		var jpegBytes bytes.Buffer
		if err := jpeg.Encode(&jpegBytes, source, nil); err != nil {
			t.Fatal(err)
		}
		raw := jpegBytes.Bytes()
		exif := []byte{0xff, 0xe1, 0, 30, 'E', 'x', 'i', 'f', 0, 0, 'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 0x12, 1, 3, 0, 1, 0, 0, 0, 6, 0, 0, 0}
		oriented := append(append(bytes.Clone(raw[:2]), exif...), raw[2:]...)
		_, format, err := image.DecodeConfig(bytes.NewReader(oriented))
		if err != nil {
			t.Fatal(err)
		}
		clean, _, err := cleanImage(bytes.NewReader(oriented), MaxPhotoBytes)
		if err != nil {
			t.Fatal(err)
		}
		cleanConfig, _, err := image.DecodeConfig(bytes.NewReader(clean))
		if err != nil || cleanConfig.Width != size.Y || cleanConfig.Height != size.X || photoOrientation(clean, format) != 1 {
			t.Fatalf("upload lost the intended orientation: %+v, %v", cleanConfig, err)
		}
		data, err := prepareReportImage(oriented, format)
		if err != nil {
			t.Fatal(err)
		}
		dest, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		h := min(size.X, reportImageSide)
		if b := dest.Bounds(); b.Dy() != h || b.Dx() != size.Y*h/size.X {
			t.Fatalf("bad dimensions %v", b)
		}
		r, _, b, _ := dest.At(2, h-2).RGBA()
		if b <= r {
			t.Fatalf("EXIF rotation ignored: red=%v blue=%v", r, b)
		}
		if _, err := prepareReportImage(oriented[:len(oriented)/2], format); err == nil {
			t.Fatal("partial image accepted")
		}
	}
}
