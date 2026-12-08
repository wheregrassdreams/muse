package editor

import (
	"sync"

	media "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/blocks/media"
)

// A picture's box on the page is layout, not paint: its height has to follow
// from the source's own pixels, the width the column gives it and the
// typography around it. It must never follow from transient state such as
// "this frame has the decoded bitmap" or "the view was pruned while the block
// was offscreen". A released bitmap otherwise collapses the block to its
// loading placeholder, the document shortens by hundreds of DIPs, and the
// scroll position moves under the reader although nothing was edited.
//
// The decoded asset only reports its intrinsic size while it is alive, and the
// bounded decode cache is free to release it as soon as the page scrolls on.
// So the editor remembers the size each source has reported. A later box for
// the same source reserves the same height before the new asset has read its
// header, and the bitmap paints inside a box that was already the right size.

// imageSourceSizesLimit bounds the memo. Once it is full it stops learning
// new sources rather than evicting old ones: forgetting a size would bring
// back exactly the placeholder the memo exists to prevent.
const imageSourceSizesLimit = 4096

type imagePixelSize struct {
	w, h float32
}

// imageSourceSizes is keyed by the resolved source, hashed so that a long data
// URL is not kept reachable by a layout memo. It is process-wide on purpose:
// reopening a note, or a second view of it, must reserve the same box.
var imageSourceSizes = struct {
	sync.Mutex
	sizes map[uint64]imagePixelSize
}{sizes: make(map[uint64]imagePixelSize)}

// imageSourceKey hashes a resolved image source (FNV-1a, 64 bit).
func imageSourceKey(source string) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	key := uint64(offset64)
	for i := 0; i < len(source); i++ {
		key ^= uint64(source[i])
		key *= prime64
	}
	return key
}

// rememberedImageSize returns the intrinsic pixel size last seen for a source.
func rememberedImageSize(source string) (w, h float32, ok bool) {
	if source == "" {
		return 0, 0, false
	}
	sizes := &imageSourceSizes
	sizes.Lock()
	defer sizes.Unlock()
	size, ok := sizes.sizes[imageSourceKey(source)]
	return size.w, size.h, ok
}

// rememberImageSize records the intrinsic pixel size a decoded asset reported.
// Once the memo is full it keeps the sizes it has: dropping old ones would
// reintroduce exactly the placeholder the memo exists to prevent.
func rememberImageSize(source string, w, h float32) {
	if source == "" || w <= 0 || h <= 0 {
		return
	}
	key := imageSourceKey(source)
	sizes := &imageSourceSizes
	sizes.Lock()
	defer sizes.Unlock()
	if _, ok := sizes.sizes[key]; !ok && len(sizes.sizes) >= imageSourceSizesLimit {
		return
	}
	sizes.sizes[key] = imagePixelSize{w: w, h: h}
}

// imageSourcePixels returns the source's pixel dimensions: from the asset when
// it is decoded far enough to report them, from the memo when the asset is
// loading again after a release, and not at all for a source never seen.
func imageSourcePixels(image *media.ImageObject) (w, h float32, ok bool) {
	if image == nil {
		return 0, 0, false
	}
	if image.Asset != nil {
		if intrinsic, has := image.Asset.IntrinsicSize(); has && intrinsic.X > 0 && intrinsic.Y > 0 {
			w, h = float32(intrinsic.X), float32(intrinsic.Y)
			rememberImageSize(image.Path, w, h)
			return w, h, true
		}
	}
	return rememberedImageSize(image.Path)
}

// settleImageGeometry gives a picture the box its intrinsic pixels deserve.
// The media object already does this when the asset can still report its size;
// this repeats it from the memo when it cannot, and applies a source-declared
// size hint against the intrinsic pixels rather than against a placeholder's
// made-up ratio. A box sized from intrinsic pixels has no descender: the
// raised baseline belongs to the fallback, not to the picture.
//
// A source no frame has ever measured keeps the media package's placeholder
// (2.4 em of the body size). That is a function of the typography and the
// column alone, so it is the same on every frame; only the source's header
// arriving can settle it, once, and after that the memo holds the answer.
func settleImageGeometry(image *media.ImageObject, size media.ImageSize, width float32) {
	sourceW, sourceH, ok := imageSourcePixels(image)
	if !ok {
		return
	}
	if size == (media.ImageSize{}) {
		image.Width, image.Height = media.ImageSizeAtWidth(sourceW, sourceH, width)
	} else {
		image.Width, image.Height = media.SizedImageDimensions(sourceW, sourceH, size, width)
	}
	image.Descent = 0
}
