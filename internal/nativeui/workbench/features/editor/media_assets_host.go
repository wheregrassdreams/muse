package editor

import (
	"strings"

	"github.com/wheregrassdreams/muse-editor/markdown/diagrams"
	"github.com/wheregrassdreams/muse-editor/markdown/syntax"
	"github.com/wheregrassdreams/tarn/internal/markdown/images"
	media "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/blocks/media"
	render "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/render"
)

// editorMediaHost supplies only vault resolution and asset acquisition. The
// media package owns image metrics, placeholder sizing, and bitmap refresh.
type editorMediaHost struct{ editor *Editor }

func (h editorMediaHost) ResolveImage(destination string) string {
	e := h.editor
	if e.opts.ResolveImage != nil {
		return e.opts.ResolveImage(destination, e.opts.BaseDir, e.opts.AssetRoot)
	}
	return images.ResolveSource(destination, images.SourceOptions{
		BaseDir: e.opts.BaseDir, Root: e.opts.AssetRoot, LocalFiles: e.opts.ImageLocalFiles,
	})
}

func (h editorMediaHost) LoadImage(path string, dataURL bool, targetWidth int) *images.Asset {
	e := h.editor
	source := images.SourceOptions{BaseDir: e.opts.BaseDir, Root: e.opts.AssetRoot, LocalFiles: e.opts.ImageLocalFiles}
	if dataURL {
		return e.dataImageAssets.Load(path, images.LoadOptions{
			Source: images.SourceOptions{LocalFiles: e.opts.ImageLocalFiles}, Store: e.opts.ImageCacheStore,
			TargetWidth: targetWidth,
		}, e.assetMeasured, e.assetLoaded)
	}
	return images.Load(path, images.LoadOptions{
		Source: source, Store: e.opts.ImageCacheStore, TargetWidth: targetWidth,
	}, e.assetMeasured, e.assetLoaded)
}

// DecodeWidth is the page's widest picture box, not the current column. The
// column shrinks with the pane while the page's maximum stays put, so keying
// the decode to the column threw the picture away every 32 DIP of a resize
// and showed its skeleton until the replacement decoded. One width per page
// also keeps a data URL's registry to one entry instead of one per column.
func (h editorMediaHost) DecodeWidth() int {
	return media.ImageTargetWidth(h.editor.columnMaxWidth())
}

func (e *Editor) imageObject(destination, alt string, width float32, alone bool) *object {
	image := media.NewImageObject(editorMediaHost{editor: e}, destination, alt, width, e.lk.size, alone)
	return objectFromMediaImage(image, media.ImageSize{}, width)
}

func (e *Editor) sizedImage(destination, alt string, size media.ImageSize, width float32, alone bool) *object {
	image := media.NewImageObject(editorMediaHost{editor: e}, destination, alt, width, e.lk.size, alone)
	if image == nil {
		return nil
	}
	image.ApplySize(size, width)
	return objectFromMediaImage(image, size, width)
}

// objectFromMediaImage turns the media projection into a layout object. Its
// box is settled from the source's intrinsic pixels so the same picture keeps
// the same height whether or not this frame still holds its decoded bitmap.
func objectFromMediaImage(image *media.ImageObject, size media.ImageSize, width float32) *object {
	if image == nil {
		return nil
	}
	settleImageGeometry(image, size, width)
	return &object{
		asset: image.Asset, bmp: image.Bitmap, assetFrameVersion: image.FrameVersion,
		imageSettled: image.Settled(),
		imagePath:    image.Path, imageDest: image.Destination,
		alt: image.Alt, w: image.Width, h: image.Height, descent: image.Descent, block: image.Block,
		mediaImage: image,
	}
}

func (e *Editor) htmlImageObject(html string, width float32) *object {
	src, alt, _, imageWidth, imageHeight, ok := syntax.HTMLOnlyImage(html)
	if !ok {
		return nil
	}
	size := media.ImageSize{Width: imageWidth, Height: imageHeight}
	if i := strings.Index(strings.ToLower(html), "<img"); i >= 0 {
		if j := strings.IndexByte(html[i:], '>'); j >= 0 {
			if _, _, parsed, ok := render.HTMLImageTag(html[i : i+j+1]); ok {
				size = media.ImageSize{Width: parsed.Width, Height: parsed.Height, Zoom: parsed.Zoom}
			}
		}
	}
	return e.sizedImage(src, alt, size, width, true)
}

func (o *object) refreshAssetBitmap() {
	if o == nil {
		return
	}
	if o.mediaImage != nil {
		o.mediaImage.Refresh()
		o.bmp, o.assetFrameVersion = o.mediaImage.Bitmap, o.mediaImage.FrameVersion
		return
	}
	o.bmp, o.assetFrameVersion = media.RefreshImageBitmap(o.asset, o.bmp, o.assetFrameVersion)
}

// assetMeasured bumps the layout generation when a source's header arrives:
// the box the picture will take is now known, and the page must measure again.
func (e *Editor) assetMeasured() {
	e.assetGen.Add(1)
	e.assetLoaded()
}

// assetLoaded asks for a frame once pixels land. It does not invalidate the
// layout: the header has already settled the box, and the paint refreshes the
// block's bitmap in place. A picture whose header never named a size is
// re-measured by advanceVisibleImageAssets when its bitmap arrives.
func (e *Editor) assetLoaded() {
	if e.opts.Invalidate != nil {
		e.opts.Invalidate()
	}
}

func (e *Editor) mathObject(tex string, size float32, display bool) *object {
	formula, ok := media.TypesetInline(tex, size, display)
	if !ok {
		return nil
	}
	return objectFromMath(formula)
}

func (e *Editor) mathBlockObject(tex string, width float32) *object {
	formula, ok := media.TypesetBlock(tex, e.lk.size, width)
	if !ok {
		return nil
	}
	return objectFromMath(formula)
}

func objectFromMath(formula media.MathObject) *object {
	return &object{math: formula.Raster, w: formula.Width, h: formula.Height, descent: formula.Descent, block: formula.Block}
}

func (e *Editor) sketchOptions() diagrams.Options {
	return diagrams.Options{Theme: media.DiagramTheme(e.lk.panel, e.lk.text, e.lk.muted, e.lk.border, e.lk.codeBg, e.lk.accent)}
}

var _ media.ImageHost = editorMediaHost{}
