package images

import (
	"image"
	"math"

	xdraw "golang.org/x/image/draw"
)

// Inline images are shown inside the editor column, where more than two
// megapixels do not add useful display detail on current screens. Keeping a
// bounded pixel plane also caps each retained image asset before it enters
// the editor's byte-limited cache.
const maxInlineImagePixels = int64(2 << 20)

// displayWidthBucket is the step a display width is quantized to: a card's
// content width moves with the window, and caching every intermediate width
// would keep a decode of the same picture alive for each pixel of a resize.
const displayWidthBucket = 64

// DisplayWidthBucket rounds a requested display width up to the bucket a
// decoded asset is cached under. It rounds up so the cached pixels are never
// narrower than the box drawing them; zero stays zero, the source size.
func DisplayWidthBucket(width int) int {
	if width <= 0 {
		return 0
	}
	return (width + displayWidthBucket - 1) / displayWidthBucket * displayWidthBucket
}

// downscaleToWidth returns img at width pixels wide, or img itself when it is
// no wider: a display never upscales a source. ApproxBiLinear is the same
// filter limitInlineImagePixels uses, chosen over CatmullRom because this runs
// on every first decode and the difference is invisible at card size.
func downscaleToWidth(img image.Image, width int) image.Image {
	if img == nil || width <= 0 {
		return img
	}
	b := img.Bounds()
	if b.Dx() <= width || b.Dy() <= 0 {
		return img
	}
	height := max(int(math.Round(float64(b.Dy())*float64(width)/float64(b.Dx()))), 1)
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, xdraw.Src, nil)
	return dst
}

// downscaleForOrientation reduces a JPEG to the display target before its EXIF
// orientation is applied. A quarter-turn orientation (5-8) maps the source's
// height onto the displayed width, so scaling that axis is what keeps the final
// picture no wider than width. It returns the source unchanged for width 0, a
// non-quarter orientation narrower than width, and every source it cannot
// shrink, so it never upscales.
func downscaleForOrientation(img image.Image, width, orientation int) image.Image {
	if img == nil || width <= 0 {
		return img
	}
	b := img.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW <= 0 || srcH <= 0 {
		return img
	}
	axis := srcW
	if orientation >= 5 && orientation <= 8 {
		axis = srcH
	}
	if axis <= width {
		return img
	}
	scale := float64(width) / float64(axis)
	dw := max(int(math.Round(float64(srcW)*scale)), 1)
	dh := max(int(math.Round(float64(srcH)*scale)), 1)
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, xdraw.Src, nil)
	return dst
}

func limitInlineImagePixels(img image.Image) image.Image {
	if img == nil {
		return nil
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 || int64(w)*int64(h) <= maxInlineImagePixels {
		return img
	}

	dw, dh := inlineImageTarget(w, h)

	// The scaler has an optimized Src path for *image.RGBA. Use that type
	// here; the generic NRGBA destination path can leave pixels untouched for
	// image implementations that do not expose a concrete pixel buffer.
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, bounds, xdraw.Src, nil)
	return dst
}

// inlineImageTarget returns dimensions within the inline image pixel budget
// while preserving the source aspect ratio as closely as integer dimensions
// allow. The zero-dimension cases matter for extreme aspect ratios: repairing
// them by decrementing the long edge one pixel at a time can take millions of
// iterations for otherwise valid images.
func inlineImageTarget(width, height int) (int, int) {
	if width <= 0 || height <= 0 || int64(width)*int64(height) <= maxInlineImagePixels {
		return width, height
	}
	scale := math.Sqrt(float64(maxInlineImagePixels) / float64(width) / float64(height))
	dw := int(math.Floor(float64(width) * scale))
	dh := int(math.Floor(float64(height) * scale))
	if dw < 1 {
		return 1, min(height, int(maxInlineImagePixels))
	}
	if dh < 1 {
		return min(width, int(maxInlineImagePixels)), 1
	}
	if int64(dw)*int64(dh) > maxInlineImagePixels {
		if dw >= dh {
			dw--
		} else {
			dh--
		}
	}
	return dw, dh
}
