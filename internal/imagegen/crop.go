package imagegen

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"path/filepath"
	"strings"
)

const jpegQuality = 92

// CropOptions positions a crop window: Center holds fractions of the source
// width and height, and Width is the crop width in pixels (0 means the largest).
type CropOptions struct {
	Aspect  Aspect
	CenterX float64
	CenterY float64
	Width   int
}

// ParseRatio accepts any positive W:H ratio.
func ParseRatio(raw string) (Aspect, error) {
	aspect, err := parseRatio(strings.TrimSpace(raw))
	if err != nil {
		return Aspect{}, fmt.Errorf("aspect ratio must look like 16:9: %w", err)
	}
	return aspect, nil
}

// CropRect returns the crop window inside bounds. The window keeps the aspect
// ratio and is shifted, never shrunk, to stay inside the image.
func CropRect(bounds image.Rectangle, opts CropOptions) (image.Rectangle, error) {
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW < 1 || srcH < 1 || opts.Aspect.IsZero() {
		return image.Rectangle{}, fmt.Errorf("an image and an aspect ratio are required")
	}
	if opts.CenterX < 0 || opts.CenterX > 1 || opts.CenterY < 0 || opts.CenterY > 1 {
		return image.Rectangle{}, fmt.Errorf("center must be fractions between 0 and 1")
	}
	ratio := opts.Aspect.ratio()
	maxW := srcW
	if float64(srcW)/float64(srcH) > ratio {
		maxW = int(math.Round(float64(srcH) * ratio))
	}
	width := opts.Width
	if width == 0 {
		width = maxW
	}
	if width < 1 || width > maxW {
		return image.Rectangle{}, fmt.Errorf("width must be between 1 and %d pixels for %s on a %dx%d image", maxW, opts.Aspect, srcW, srcH)
	}
	height := min(srcH, max(1, int(math.Round(float64(width)/ratio))))
	x := clampInt(int(math.Round(opts.CenterX*float64(srcW)-float64(width)/2)), 0, srcW-width)
	y := clampInt(int(math.Round(opts.CenterY*float64(srcH)-float64(height)/2)), 0, srcH-height)
	return image.Rect(x, y, x+width, y+height).Add(bounds.Min), nil
}

// Crop copies rect out of src.
func Crop(src image.Image, rect image.Rectangle) image.Image {
	out := image.NewNRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	draw.Draw(out, out.Bounds(), src, rect.Min, draw.Src)
	return out
}

// Encode writes img in the format implied by path: JPEG for .jpg/.jpeg, PNG for .png.
func Encode(img image.Image, path string) ([]byte, error) {
	var buf bytes.Buffer
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
			return nil, err
		}
	case ".png":
		if err := png.Encode(&buf, img); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("output must be .png, .jpg or .jpeg")
	}
	return buf.Bytes(), nil
}

func clampInt(v, lo, hi int) int {
	return max(lo, min(v, hi))
}
