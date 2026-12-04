package core

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"

	"golang.org/x/image/draw"
)

const reportImageSide = 1024

func prepareReportImage(raw []byte, format string) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	src = orientPhoto(src, photoOrientation(raw, format))
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	long := max(w, h)
	if long > reportImageSide {
		w, h = max(1, w*reportImageSide/long), max(1, h*reportImageSide/long)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	var result bytes.Buffer
	err = jpeg.Encode(&result, dst, &jpeg.Options{Quality: 87})
	return result.Bytes(), err
}

type orientedPhoto struct {
	image.Image
	orientation uint16
}

func orientPhoto(src image.Image, orientation uint16) image.Image {
	if orientation <= 1 {
		return src
	}
	return orientedPhoto{Image: src, orientation: orientation}
}

func (p orientedPhoto) Bounds() image.Rectangle {
	w, h := p.Image.Bounds().Dx(), p.Image.Bounds().Dy()
	if p.orientation >= 5 {
		w, h = h, w
	}
	return image.Rect(0, 0, w, h)
}

func (p orientedPhoto) At(x, y int) color.Color {
	original := p.Image.Bounds()
	w, h := original.Dx(), original.Dy()
	switch p.orientation {
	case 2:
		x = w - 1 - x
	case 3:
		x, y = w-1-x, h-1-y
	case 4:
		y = h - 1 - y
	case 5:
		x, y = y, x
	case 6:
		x, y = y, h-1-x
	case 7:
		x, y = w-1-y, h-1-x
	case 8:
		x, y = w-1-y, x
	}
	return p.Image.At(original.Min.X+x, original.Min.Y+y)
}

func photoOrientation(raw []byte, format string) uint16 {
	switch format {
	case "jpeg":
		for data := raw[2:]; len(data) >= 4 && data[0] == 0xff; {
			if data[1] == 0xff {
				data = data[1:]
				continue
			}
			if data[1] == 0xda || data[1] == 0xd9 {
				break
			}
			size := int(binary.BigEndian.Uint16(data[2:4]))
			if size < 2 || size > len(data)-2 {
				break
			}
			part := data[4 : 2+size]
			if data[1] == 0xe1 && bytes.HasPrefix(part, []byte("Exif\x00\x00")) {
				return tiffOrientation(part[6:])
			}
			data = data[2+size:]
		}
	case "png":
		for data := raw[8:]; len(data) >= 12; {
			size := int(binary.BigEndian.Uint32(data[:4]))
			if size < 0 || size > len(data)-12 {
				break
			}
			if string(data[4:8]) == "eXIf" {
				return tiffOrientation(data[8 : 8+size])
			}
			data = data[12+size:]
		}
	}
	return 1
}

func tiffOrientation(data []byte) uint16 {
	if len(data) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	offset := int(order.Uint32(data[4:8]))
	if order.Uint16(data[2:4]) != 42 || offset < 8 || offset > len(data)-2 {
		return 1
	}
	count := int(order.Uint16(data[offset:]))
	for item := offset + 2; count > 0 && item <= len(data)-12; item, count = item+12, count-1 {
		entry := data[item : item+12]
		if order.Uint16(entry) == 0x112 && order.Uint16(entry[2:]) == 3 && order.Uint32(entry[4:]) == 1 {
			if value := order.Uint16(entry[8:]); value >= 1 && value <= 8 {
				return value
			}
		}
	}
	return 1
}
