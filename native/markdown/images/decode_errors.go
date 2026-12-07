package images

import (
	"errors"
	"fmt"
)

// ErrImageTooLarge classifies a decode that was refused because the source
// needs more pixels, or more transient pixel memory, than this package allows
// for the surface that asked. It is distinct from a missing file or invalid
// data: a caller can use errors.Is(asset.Failure(), ErrImageTooLarge) to show
// "image too large" instead of the missing-image placeholder. Glyphs that
// surface this error should come from the locale catalog; see the report for
// the string this package expects.
var ErrImageTooLarge = errors.New("markdown/images: image too large to decode")

// errEmptyImageDimensions reports a header whose width or height is not
// positive; it is a malformed image, not a too-large one.
var errEmptyImageDimensions = errors.New("markdown/images: image has empty dimensions")

// ImageTooLargeError carries the dimensions and the budget that refused a
// decode, so a diagnostic can explain which bound was hit. It unwraps to
// ErrImageTooLarge and errors.As reaches it through an Asset's Failure.
type ImageTooLargeError struct {
	Width, Height int
	Pixels        int64
	// PixelLimit is the full-plane pixel limit that was exceeded, or zero when
	// the refusal came from the display-width transient-byte budget.
	PixelLimit int64
	// ByteBudget is the estimated transient-byte budget that was exceeded, or
	// zero when the refusal came from the pixel limit.
	ByteBudget int64
	// Estimate is the estimated transient bytes for a display-width decode.
	Estimate int64
}

func (e *ImageTooLargeError) Error() string {
	if e == nil {
		return ErrImageTooLarge.Error()
	}
	if e.PixelLimit > 0 {
		return fmt.Sprintf("image too large: %dx%d (%d pixels) exceeds the %d-pixel full-plane limit",
			e.Width, e.Height, e.Pixels, e.PixelLimit)
	}
	return fmt.Sprintf("image too large: %dx%d (%d pixels) needs an estimated %d bytes, over the %d-byte display-decode budget",
		e.Width, e.Height, e.Pixels, e.Estimate, e.ByteBudget)
}

// Unwrap classifies the error for errors.Is.
func (e *ImageTooLargeError) Unwrap() error { return ErrImageTooLarge }

func tooManyPixelsError(width, height int, pixels, limit int64) error {
	return &ImageTooLargeError{Width: width, Height: height, Pixels: pixels, PixelLimit: limit}
}

func tooManyBytesError(width, height int, pixels, estimate, budget int64) error {
	return &ImageTooLargeError{Width: width, Height: height, Pixels: pixels, Estimate: estimate, ByteBudget: budget}
}
