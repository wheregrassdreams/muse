package media

import "github.com/egoist/mygo/ui"

// ImageSize describes explicit HTML/CSS image geometry in logical pixels.
type ImageSize struct {
	Width  float32
	Height float32
	Zoom   float32
}

// ImageSizeAtWidth reserves intrinsic geometry after applying the available
// width. It is shared by image layout and the placeholder shown while loading.
func ImageSizeAtWidth(w, h, width float32) (float32, float32) {
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	if width > 0 && w > width {
		h = h * width / w
		w = width
	}
	return w, h
}

// SizedImageDimensions applies an explicit HTML size hint and then clamps the
// result to the available content width.
func SizedImageDimensions(baseW, baseH float32, size ImageSize, width float32) (float32, float32) {
	if baseW <= 0 || baseH <= 0 {
		return 0, 0
	}
	fw, fh := baseW, baseH
	switch {
	case size.Width > 0 && size.Height > 0:
		fw, fh = size.Width, size.Height
	case size.Width > 0:
		fh = fh * size.Width / fw
		fw = size.Width
	case size.Height > 0:
		fw = fw * size.Height / fh
		fh = size.Height
	}
	if size.Zoom > 0 {
		fw, fh = fw*size.Zoom, fh*size.Zoom
	}
	if width > 0 && fw > width {
		fh = fh * width / fw
		fw = width
	}
	return fw, fh
}

// GripRect returns an image's resize handle: a square at its lower-right
// corner, big enough to press and small enough to stay out of the picture. The
// image's actions are not here: they are the shared block action row, drawn
// from the editor's build pass.
func GripRect(box ui.Rect, size float32) ui.Rect {
	button := max(size*1.4, 22)
	return ui.Rect{X: box.X + box.W - button, Y: box.Y + box.H - button, W: button, H: button}
}
