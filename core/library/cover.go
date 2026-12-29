package library

import (
	"bytes"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"os"

	xdraw "golang.org/x/image/draw"
)

const (
	thumbWidth  = 200
	thumbHeight = 300
	coverWidth  = 600
	coverHeight = 900

	// maxCoverPixels bounds cover decoding so a tiny compressed image with
	// huge dimensions cannot exhaust memory during a library scan.
	maxCoverPixels = 40_000_000
)

// saveThumbnail decodes an embedded cover, fits it into a 200x300 JPEG and
// writes it to out. Reports false when the image cannot be decoded/written.
func saveThumbnail(data []byte, out string) bool {
	return fitJPEG(data, out, thumbWidth, thumbHeight, 82)
}

// saveBookCover writes the portable cover.jpg stored inside a book folder.
func saveBookCover(data []byte, out string) bool {
	return fitJPEG(data, out, coverWidth, coverHeight, 86)
}

func fitJPEG(data []byte, out string, width, height, quality int) bool {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxCoverPixels {
		return false
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return false
	}
	bounds := img.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return false
	}
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	white := image.NewUniform(color.White)
	xdraw.Draw(dst, dst.Bounds(), white, image.Point{}, xdraw.Src)

	scale := min(float64(width)/float64(bounds.Dx()), float64(height)/float64(bounds.Dy()))
	if scale > 1 {
		scale = 1
	}
	w := max(1, int(float64(bounds.Dx())*scale))
	h := max(1, int(float64(bounds.Dy())*scale))
	x := (width - w) / 2
	y := (height - h) / 2
	xdraw.CatmullRom.Scale(dst, image.Rect(x, y, x+w, y+h), img, bounds, xdraw.Over, nil)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: quality}); err != nil {
		return false
	}
	return os.WriteFile(out, buf.Bytes(), 0o644) == nil
}
