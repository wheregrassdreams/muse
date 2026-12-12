package media

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	"github.com/wheregrassdreams/tarn/markdown/images"
	"strconv"
	"strings"
	"unsafe"
)

// RefreshImageBitmap returns the renderer bitmap for an image asset's current
// frame, creating one only when the asset has never had one. The bitmap is
// shared by every view of the same asset (and by the preview surfaces), so a
// layout rebuild or a second placement reuses the uploaded texture instead of
// making another.
func RefreshImageBitmap(asset *images.Asset, bitmap *ui.Bitmap, frameVersion uint64) (*ui.Bitmap, uint64) {
	if asset == nil {
		return bitmap, frameVersion
	}
	return imagebitmap.Bitmap(asset, bitmap, frameVersion)
}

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

// AltWidth extracts an optional terminal |width suffix from an image alt.
func AltWidth(alt string) (string, float32) {
	pipe := strings.LastIndexByte(alt, '|')
	if pipe < 0 {
		return alt, 0
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(alt[pipe+1:]), 32)
	if err != nil || n <= 0 {
		return alt, 0
	}
	return strings.TrimSpace(alt[:pipe]), float32(n)
}

// AltWidthRange returns the terminal width suffix bounds for a Markdown image
// source range. When there is no suffix, it returns the insertion point before
// the closing alt bracket.
func AltWidthRange(src string, from, to int) (int, int) {
	if from < 0 || to > len(src) || from >= to {
		return 0, 0
	}
	open := strings.Index(src[from:to], "![")
	if open < 0 {
		return 0, 0
	}
	start := from + open + 2
	depth, close := 1, -1
	for i := start; i < to; i++ {
		if src[i] == '\\' {
			i++
			continue
		}
		switch src[i] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				close = i
				i = to
			}
		}
	}
	if close < 0 {
		return 0, 0
	}
	if pipe := strings.LastIndexByte(src[start:close], '|'); pipe >= 0 {
		at := start + pipe
		if _, err := strconv.ParseFloat(strings.TrimSpace(src[at+1:close]), 32); err == nil {
			return at + 1, close
		}
	}
	return close, close
}

// WikiImageWidth reads the optional width from a wiki image's label range.
func WikiImageWidth(src string, labelFrom, labelTo int) ImageSize {
	if labelFrom < 0 || labelTo > len(src) || labelFrom >= labelTo {
		return ImageSize{}
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(src[labelFrom:labelTo]), 32)
	if err != nil || n <= 0 {
		return ImageSize{}
	}
	return ImageSize{Width: float32(n)}
}

// ResizeImageSource writes a source-level width edit through the editor host.
// Parsing and syntax preservation belong to media; transaction policy remains
// with the host.
func ResizeImageSource(host ImageResizeHost, image ImageSource, width, intrinsicWidth, intrinsicHeight float32) bool {
	if host == nil || width < 1 {
		return false
	}
	src := host.Source()
	if image.From < 0 || image.To > len(src) || image.From >= image.To {
		return false
	}
	whole := src[image.From:image.To]
	value := strconv.Itoa(int(width))
	var replacement string
	switch image.Syntax {
	case ImageSyntaxWiki:
		open := strings.Index(whole, "[[")
		close := strings.LastIndex(whole, "]]")
		if open < 0 || close <= open {
			return false
		}
		bodyStart := open + 2
		body := whole[bodyStart:close]
		if pipe := strings.LastIndexByte(body, '|'); pipe >= 0 {
			body = body[:pipe+1] + value
		} else {
			body += "|" + value
		}
		replacement = whole[:bodyStart] + body + whole[close:]
	case ImageSyntaxHTML:
		i := strings.Index(strings.ToLower(whole), "<img")
		if i < 0 {
			return false
		}
		end := htmlTagEnd(whole, i+4)
		if end < 0 {
			return false
		}
		tag := whole[i : end+1]
		attrs := []htmlAttribute{{name: "width", value: value}}
		if strings.Contains(strings.ToLower(tag), "height") && intrinsicWidth > 0 && intrinsicHeight > 0 {
			attrs = append(attrs, htmlAttribute{name: "height", value: strconv.Itoa(int(width * intrinsicHeight / intrinsicWidth))})
		}
		replacement = whole[:i] + setHTMLAttrs(tag, attrs...) + whole[i+len(tag):]
	case ImageSyntaxMarkdown:
		if image.WidthFrom < 0 || image.WidthTo < image.WidthFrom || image.WidthTo > len(src) {
			return false
		}
		lo, hi := image.WidthFrom-image.From, image.WidthTo-image.From
		if lo < 2 || hi >= len(whole) || whole[hi] != ']' {
			return false
		}
		suffix := whole[hi:]
		// Expand collapsed/shortcut references before inserting the width so
		// the alt remains the lookup key used by CommonMark.
		key := whole[2:hi]
		if suffix == "]" {
			suffix += "[" + key + "]"
		} else if strings.HasPrefix(suffix, "][]") {
			suffix = "][" + key + "]" + suffix[3:]
		}
		if lo == hi {
			value = "|" + value
		}
		replacement = whole[:lo] + value + suffix
	default:
		return false
	}
	if replacement == "" || replacement == whole {
		return false
	}
	host.CommitImageResize(image.From, image.To, replacement)
	return true
}

// ImageAlignmentState tracks host-local presentation overrides by source
// offset. Standalone images default to centered; false means explicitly left.
// A block image is always centred: no UI path stores false, and the left
// branch is kept for a future block-level layout.
type ImageAlignmentState struct {
	centered map[int]bool
}

// ImageResizeGesture keeps the media resize interaction's width calculation
// independent of the editor's input event and hit-test representation.
type ImageResizeGesture struct {
	startX, startY, startWidth float32
	previewWidth               float32
}

func NewImageResizeGesture(x, y, width float32) ImageResizeGesture {
	return ImageResizeGesture{startX: x, startY: y, startWidth: width, previewWidth: width}
}

func (g *ImageResizeGesture) Drag(x, y float32) float32 {
	if g == nil {
		return 0
	}
	g.previewWidth = max(40, g.startWidth+(x-g.startX+y-g.startY)*.5)
	return g.previewWidth
}

func (g ImageResizeGesture) PreviewWidth() float32 { return g.previewWidth }

func (s *ImageAlignmentState) Centered(sourceOffset int) bool {
	if s == nil || s.centered == nil {
		return true
	}
	centered, exists := s.centered[sourceOffset]
	return !exists || centered
}

// Toggle flips an image between centred and left. It is kept for a future
// block-level layout: a block image is centred and no UI path calls it.
func (s *ImageAlignmentState) Toggle(sourceOffset int) bool {
	if s == nil || sourceOffset < 0 {
		return true
	}
	if s.centered == nil {
		s.centered = make(map[int]bool)
	}
	next := !s.Centered(sourceOffset)
	s.centered[sourceOffset] = next
	return next
}

func (s *ImageAlignmentState) Shift(from, to, inserted int) {
	if s == nil || len(s.centered) == 0 {
		return
	}
	shift := inserted - (to - from)
	next := make(map[int]bool, len(s.centered))
	for at, centered := range s.centered {
		switch {
		case at >= to:
			next[at+shift] = centered
		case at < from:
			next[at] = centered
		}
	}
	s.centered = next
}

func (s *ImageAlignmentState) Clear() {
	if s != nil {
		s.centered = nil
	}
}

type htmlAttribute struct{ name, value string }

func setHTMLAttrs(tag string, attrs ...htmlAttribute) string {
	insert := len(tag) - 1
	for insert > 0 && strings.ContainsRune("/ \t\r\n", rune(tag[insert-1])) {
		insert--
	}
	for _, a := range attrs {
		p := strings.IndexByte(tag, ' ')
		if p < 0 {
			p = 4
		}
		found := false
		for p < insert {
			for p < insert && strings.ContainsRune("/ \t\r\n", rune(tag[p])) {
				p++
			}
			start := p
			for p < insert && !strings.ContainsRune(" =\t\r\n/>", rune(tag[p])) {
				p++
			}
			if start == p {
				p++
				continue
			}
			name := strings.ToLower(tag[start:p])
			for p < insert && strings.ContainsRune(" \t\r\n", rune(tag[p])) {
				p++
			}
			if p >= insert || tag[p] != '=' {
				continue
			}
			p++
			for p < insert && strings.ContainsRune(" \t\r\n", rune(tag[p])) {
				p++
			}
			v0, v1 := p, p
			if p < insert && (tag[p] == '\'' || tag[p] == '"') {
				q := tag[p]
				v0 = p + 1
				v1 = v0
				for v1 < insert && tag[v1] != q {
					v1++
				}
				p = min(v1+1, insert)
			} else {
				for p < insert && !strings.ContainsRune(" \t\r\n/>", rune(tag[p])) {
					p++
				}
				v1 = p
			}
			if name == a.name {
				tag = tag[:v0] + a.value + tag[v1:]
				insert += len(a.value) - (v1 - v0)
				found = true
				break
			}
		}
		if !found {
			tag = tag[:insert] + ` ` + a.name + `="` + a.value + `"` + tag[insert:]
			insert += len(a.name) + len(a.value) + 4
		}
	}
	return tag
}

func htmlTagEnd(s string, i int) int {
	var quote byte
	for ; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '>':
			return i
		}
	}
	return -1
}

// DataImageAssets retains non-cacheable data URL assets for one document
// revision. It prevents a view rebuild after asynchronous decode from starting
// another decode of the same large source. The owning editor controls the
// revision boundary and invokes it on the UI thread.
type DataImageAssets struct {
	revision uint64
	items    map[dataImageAssetKey]*images.Asset
}

type dataImageAssetKey struct {
	data *byte
	len  int
	// width is the display-width bucket, the same step the loader caches a
	// decode under: two raw target widths that round to one decode must share
	// one retained asset instead of memorizing the other width's pixels.
	width int
}

// ResetForRevision releases assets retained for the previous source revision.
func (c *DataImageAssets) ResetForRevision(revision uint64) {
	if c == nil || c.revision == revision {
		return
	}
	clear(c.items)
	c.items = nil
	c.revision = revision
}

// Load reuses an asset by source identity, retaining only the string header's
// backing pointer and length rather than another copy of a potentially large
// base64 URL. The source owner must keep src alive for the duration of the
// document revision.
func (c *DataImageAssets) Load(src string, options images.LoadOptions, onSize, onLoad func()) *images.Asset {
	if c == nil {
		return images.Load(src, options, onSize, onLoad)
	}
	key := dataImageAssetKey{
		data:  unsafe.StringData(src),
		len:   len(src),
		width: images.DisplayWidthBucket(options.TargetWidth),
	}
	if asset := c.items[key]; asset != nil {
		return asset
	}
	asset := images.Load(src, options, onSize, onLoad)
	// A width change inside the loader's settle window is served the previous
	// width's pixels until the settled decode publishes. Those pixels are not
	// this width's decode, so memorizing them under key would make every later
	// relayout paint them as if the new width had settled. Leave the width
	// unretained: the next load re-enters the loader, which by then returns the
	// settled asset for this width (in flight or decoded).
	if c.retains(asset) {
		if c.items == nil {
			c.items = make(map[dataImageAssetKey]*images.Asset)
		}
		c.items[key] = asset
	}
	return asset
}

// retains reports whether asset may be memorized for the width being loaded.
// An asset already retained for a different display width can only come from
// the loader's lazy-width reuse, never from a decode of this width.
func (c *DataImageAssets) retains(asset *images.Asset) bool {
	for _, retained := range c.items {
		if retained == asset {
			return false
		}
	}
	return true
}

// Range visits currently retained assets without copying the registry.
func (c *DataImageAssets) Range(visit func(*images.Asset)) {
	if c == nil || visit == nil {
		return
	}
	for _, asset := range c.items {
		visit(asset)
	}
}

// Len reports the number of retained document-local data image assets.
func (c *DataImageAssets) Len() int {
	if c == nil {
		return 0
	}
	return len(c.items)
}

// VirtualImageRow is the source-backed Vim caret position inside a tall,
// standalone image. The source offset remains the image's Markdown line.
type VirtualImageRow struct {
	LineStart int
	Row       int
}

// VirtualImageRows owns the transient row position used to navigate the
// visual height of a standalone image without changing document source.
type VirtualImageRows struct {
	state *VirtualImageRow
}

func (v *VirtualImageRows) Clear() { v.state = nil }

func (v *VirtualImageRows) State() (VirtualImageRow, bool) {
	if v == nil || v.state == nil {
		return VirtualImageRow{}, false
	}
	return *v.state, true
}

func (v *VirtualImageRows) At(lineStart int) bool {
	state, ok := v.State()
	return ok && state.LineStart == lineStart
}

// Enter selects the first or last virtual row according to movement
// direction. Images shorter than two text rows do not need virtual movement.
func (v *VirtualImageRows) Enter(lineStart, rows, direction int) bool {
	if rows < 2 {
		v.Clear()
		return false
	}
	row := 0
	if direction < 0 {
		row = rows - 1
	}
	v.state = &VirtualImageRow{LineStart: lineStart, Row: row}
	return true
}

// Move updates the virtual row. It clears the position and returns false
// when movement crosses an image edge so ordinary document navigation can
// take over.
func (v *VirtualImageRows) Move(direction, rows int) bool {
	if v == nil || v.state == nil || direction == 0 || rows < 2 {
		return false
	}
	next := v.state.Row + direction
	if next < 0 || next >= rows {
		v.Clear()
		return false
	}
	v.state.Row = next
	return true
}

// CaretY returns the y offset of a virtual row, clamped to the rendered
// image bounds.
func (v *VirtualImageRows) CaretY(rows int, lineHeight float32) (row int, yOffset, height float32, ok bool) {
	state, exists := v.State()
	if !exists || rows < 2 || lineHeight <= 0 {
		return 0, 0, 0, false
	}
	row = min(max(state.Row, 0), rows-1)
	yOffset = float32(row) * lineHeight
	height = lineHeight
	return row, yOffset, height, true
}
