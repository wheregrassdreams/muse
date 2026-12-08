package images

// displayWidthLadder is the one set of device-pixel widths a picture is
// decoded for. Every surface that draws a picture asks for the box it draws in
// DIPs; imagebitmap.TargetWidth turns that into device pixels and this ladder
// names the exact decode width, so the same picture shown in a tab, a file
// tree row, a card, the page and the preview overlay reaches ONE decode per
// distinct draw size instead of one per surface.
//
// The ladder rounds up, never down: the decoded pixels are always at least as
// wide as the box drawing them, so drawing never upscales. It is monotonic, so
// a wider box never gets a narrower decode. Cache keys (AssetKey.Width, the
// thumbnail store's key.edge) are ladder values, which is what makes two
// surfaces at nearly the same width share an entry.
//
// The step is fine where the pixels are cheap and where the app draws small
// pictures (the 14 DIP icon slot lands on 28 px at 2x, the search row on 80),
// and it loosens with size. Worst-case padding over a bucket:
//
//   - 16-1024: a 1.25 step is at most +25% width, +56% pixels (e.g. 294 px
//     drawn in a home card decodes at 320, +18% pixels);
//   - 1024-4096: a 1.125 step is at most +12.5% width, +27% pixels (e.g. a
//     2864 px overlay decodes at 2880, +1%);
//   - above 4096 the ladder rounds up to the next 512, which keeps growing
//     displays covered without a table entry per screen width.
//
// Do not hand-pick a device width at a call site: pick the DIP box, then ask
// imagebitmap.TargetWidth (or DisplayWidthBucket when only the pixels are
// known). A surface with a genuine reason to bypass the ladder documents it
// there.
var displayWidthLadder = [...]int{
	// Icon and thumbnail sizes. Fine steps keep the 28 px tab/file-tree
	// thumbnail (14 DIP at 2x) exactly its own cheap decode, and keep 24 DIP
	// (48 px) and 40 DIP (80 px) pickers at their drawn edge.
	16, 20, 24, 28, 32, 40, 48, 56, 64,
	// Small content boxes: picker rows, card headers, inline strip pictures.
	80, 96, 112, 128, 160, 192, 224, 256,
	// Content cards and hover cards, where a note's pictures are drawn.
	320, 384, 480, 576,
	// Wide cards, the 1x page, and the first large tiers.
	704, 864, 1024,
	// Page columns and the preview overlay at every display density: 696 DIP
	// at 1x-4x lands on 704/1440/2304/2880, and a fitted overlay follows the
	// same steps, so zooming widens by a step rather than by a pixel.
	1152, 1280, 1440, 1600, 1792, 2048, 2304, 2560, 2880, 3200, 3584, 4096,
}

// displayWidthLadderStep is the step a width above the table rounds up to.
// The table ends at 4096 device pixels, which covers a page column on a 4x
// display; a wider viewport (an 8K window) still gets a width no narrower
// than it draws.
const displayWidthLadderStep = 512

// DisplayWidthBucket rounds a requested display width UP to the canonical
// decode width: the next entry of displayWidthLadder, or the next multiple of
// displayWidthLadderStep above the table. It is idempotent, monotonic and
// never returns a value narrower than width, so a decode keyed by its answer
// is never upscaled when drawn. Zero stays zero: the source size, which only
// "view original" asks for.
//
// Callers with a DIP box should use imagebitmap.TargetWidth, which converts
// DIPs to device pixels at the window's density before asking this; a caller
// that receives device pixels directly (the loader's options) uses this.
func DisplayWidthBucket(width int) int {
	if width <= 0 {
		return 0
	}
	if width > displayWidthLadder[len(displayWidthLadder)-1] {
		return (width + displayWidthLadderStep - 1) / displayWidthLadderStep * displayWidthLadderStep
	}
	lo, hi := 0, len(displayWidthLadder)-1
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if displayWidthLadder[mid] < width {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return displayWidthLadder[lo]
}

// DisplayWidthLadder returns a copy of the canonical ladder, in device pixels.
// It is for documentation, measurements and tests that compare surfaces; the
// app itself only ever asks for a bucket.
func DisplayWidthLadder() []int {
	return append([]int(nil), displayWidthLadder[:]...)
}
