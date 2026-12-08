package media

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/markdown/images"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/imagebitmap"
)

// ImageHost is the narrow capability used by the media subsystem to resolve
// and acquire a vault image. Source paths, cache ownership, and invalidation
// remain with the editor host.
type ImageHost interface {
	ResolveImage(destination string) string
	// DecodeWidth is the page's display width in device pixels, not this
	// frame's column: a column that narrows with the window must reuse the
	// same decoded pixels instead of asking for a new bucket on every step.
	// Zero lets a host with no page-wide width fall back to the picture's box.
	DecodeWidth() int
	LoadImage(resolved string, dataURL bool, targetWidth int) *images.Asset
}

// ImageTargetWidth is the device-pixel decode width for a picture drawn in a
// width-DIP box: the box's own device pixels rounded UP to the canonical
// ladder bucket (imagebitmap.TargetWidth), never the source's plane and never
// narrower than the box. A page that knows its own maximum column asks for
// that instead (see ImageHost's DecodeWidth), which is the policy that keeps a
// resize from throwing the decoded pixels away. Zero leaves the source
// resolution for a caller with no measured box.
//
// It used to cap the box at 720 DIP, which was narrower than the 820-DIP
// column some pages use, so an 820-DIP picture drew stretched pixels. The cap
// was a page policy in the wrong place; the page's maximum width is now the
// only cap, and it lives with the page. Rounding up to the ladder is not a
// cap: an 820-DIP box at 2x asks for 1728, which is 1640 drawn pixels and one
// cache entry instead of two.
func ImageTargetWidth(width float32) int {
	if width <= 0 {
		return 0
	}
	return imagebitmap.TargetWidth(width)
}

// ImageSyntax identifies the source representation used by an image control.
type ImageSyntax uint8

const (
	ImageSyntaxMarkdown ImageSyntax = iota + 1
	ImageSyntaxWiki
	ImageSyntaxHTML
)

// ImageSource identifies the source range owned by a rendered image and any
// width suffix range parsed from Markdown syntax.
type ImageSource struct {
	From, To           int
	WidthFrom, WidthTo int
	Syntax             ImageSyntax
}

// ImageResizeHost is the editor capability needed to commit a media resize.
// The media package computes the source edit; the host applies it through its
// transaction/session boundary.
type ImageResizeHost interface {
	Source() string
	CommitImageResize(from, to int, replacement string)
}

// ImageObject is a detached layout/resource projection for one displayed
// image. It owns image sizing and placeholder metrics, while the host owns the
// asset lifetime and document source ranges.
type ImageObject struct {
	Asset        *images.Asset
	Bitmap       *ui.Bitmap
	FrameVersion uint64
	Path         string
	Destination  string
	Alt          string
	Width        float32
	Height       float32
	Descent      float32
	Block        bool
	// settled records that Width and Height came from the source's own size,
	// so a bitmap arriving later cannot move the block.
	settled bool
}

// NewImageObject creates the layout projection using intrinsic geometry when
// available and stable placeholder geometry while an asset is loading.
func NewImageObject(host ImageHost, destination, alt string, width, fontSize float32, alone bool) *ImageObject {
	if host == nil {
		return nil
	}
	path := host.ResolveImage(destination)
	targetWidth := host.DecodeWidth()
	if targetWidth <= 0 {
		targetWidth = ImageTargetWidth(width)
	}
	asset := host.LoadImage(path, strings.HasPrefix(path, "data:"), targetWidth)
	obj := &ImageObject{Path: path, Destination: destination, Alt: alt, Block: alone}
	if asset == nil {
		obj.Width = max(width, 80)
		if width > 0 {
			obj.Width = width
		}
		obj.Height = fontSize * 2.4
		obj.Descent = obj.Height * .25
		return obj
	}
	obj.Asset = asset
	obj.Refresh()
	intrinsic, hasIntrinsic := asset.IntrinsicSize()
	if obj.Bitmap == nil {
		obj.Destination = destination
		obj.Width = max(width, 80)
		if width > 0 {
			obj.Width = width
		}
		obj.Height = fontSize * 2.4
		obj.Descent = obj.Height * .25
		if hasIntrinsic {
			obj.Width, obj.Height = ImageSizeAtWidth(float32(intrinsic.X), float32(intrinsic.Y), width)
			obj.Descent = 0
			obj.settled = true
		}
		return obj
	}
	if hasIntrinsic {
		obj.Width, obj.Height = ImageSizeAtWidth(float32(intrinsic.X), float32(intrinsic.Y), width)
		obj.settled = true
		return obj
	}
	w, h := obj.Bitmap.Size()
	obj.Width, obj.Height = ImageSizeAtWidth(float32(w), float32(h), width)
	obj.settled = true
	return obj
}

// Settled reports whether the object's box came from the source's own size, so
// a bitmap arriving cannot change it.
func (obj *ImageObject) Settled() bool { return obj != nil && obj.settled }

// MarkSettled records that a caller measured the box from the source's memory
// of its size, as the editor does when the asset itself no longer reports it.
func (obj *ImageObject) MarkSettled() {
	if obj != nil {
		obj.settled = true
	}
}

// ApplySize applies source-declared HTML/wiki dimensions and clamps them to
// the available width.
func (obj *ImageObject) ApplySize(size ImageSize, width float32) {
	if obj == nil || size == (ImageSize{}) {
		return
	}
	baseW, baseH := obj.Width, obj.Height
	if obj.Asset != nil {
		if intrinsic, ok := obj.Asset.IntrinsicSize(); ok {
			baseW, baseH = float32(intrinsic.X), float32(intrinsic.Y)
		}
	} else if obj.Bitmap != nil {
		w, h := obj.Bitmap.Size()
		baseW, baseH = float32(w), float32(h)
	}
	obj.Width, obj.Height = SizedImageDimensions(baseW, baseH, size, width)
	if obj.Bitmap == nil {
		obj.Descent = 0
	}
}

// Refresh updates a toolkit bitmap only when the decoded asset advances its
// frame version.
func (obj *ImageObject) Refresh() {
	if obj == nil {
		return
	}
	if obj.Asset == nil {
		obj.Bitmap = nil
		return
	}
	obj.Bitmap, obj.FrameVersion = RefreshImageBitmap(obj.Asset, obj.Bitmap, obj.FrameVersion)
}

// ApplyPreviewWidth updates the in-memory layout projection while an image is
// being resized. It does not write source or touch the asset cache.
func (obj *ImageObject) ApplyPreviewWidth(width float32) {
	if obj == nil || width <= 0 {
		return
	}
	obj.Refresh()
	if obj.Bitmap != nil {
		bw, bh := obj.Bitmap.Size()
		if bw > 0 && bh > 0 {
			obj.Height = width * float32(bh) / float32(bw)
		}
	} else if obj.Width > 0 {
		obj.Height = width * obj.Height / obj.Width
	}
	obj.Width = width
}
