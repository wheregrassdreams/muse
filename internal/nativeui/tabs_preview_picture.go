package nativeui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/markdown/images"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/imagebitmap"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// tabPreviewPicture is one image tab's card: the picture decoded for the
// card's own box, not the tab's 14 DIP thumbnail upscaled and not the file
// read as a document. The asset publishes its source dimensions before the
// pixels arrive, so the caption can say what the picture is while it loads.
type tabPreviewPicture struct {
	path  string
	asset *images.Asset
}

// refreshTabPreviewPicture starts one decode per hovered picture and reuses it
// while the pointer stays. TargetWidth is the card's content box at the
// display's density, the same policy the page's pictures use, so a large
// photograph is decoded once at the size it can show rather than at its
// source plane.
func (a *App) refreshTabPreviewPicture(picture tabPreviewPicture, path string, width float32) tabPreviewPicture {
	if picture.path == path && picture.asset != nil {
		return picture
	}
	if a == nil || a.imageLocalFiles == nil || path == "" {
		return tabPreviewPicture{path: path}
	}
	absolute, ok := a.absoluteVaultPath(path)
	if !ok {
		return tabPreviewPicture{path: path}
	}
	asset := images.Load(absolute, images.LoadOptions{
		Source:      images.SourceOptions{LocalFiles: a.imageLocalFiles},
		Store:       a.imageCacheStore,
		TargetWidth: imagebitmap.TargetWidth(width),
		// The card draws one still frame, so it must not retain an animation.
		StillOnly: true,
	}, nil, a.invalidate)
	if asset == nil {
		return tabPreviewPicture{path: path}
	}
	return tabPreviewPicture{path: path, asset: asset}
}

// bitmap is the picture the card can draw now, nil until the asset publishes
// its first frame. Still is the card's policy — it publishes a still picture's
// one frame without starting an animation's clock, as a hover card should.
// It must be asked on the UI thread, as drawing is.
func (p tabPreviewPicture) bitmap() *ui.Bitmap {
	if p.asset == nil {
		return nil
	}
	bitmap, _ := imagebitmap.Still(p.asset, nil, 0)
	return bitmap
}

// caption is the line under the picture: the source dimensions and the
// format, which are the two facts a picture's own tab cannot otherwise say.
// Both survive a still-loading asset, because the loader publishes the size
// before the pixels.
func (p tabPreviewPicture) caption() string {
	parts := make([]string, 0, 2)
	if p.asset != nil {
		if size, ok := p.asset.IntrinsicSize(); ok && size.X > 0 && size.Y > 0 {
			parts = append(parts, fmt.Sprintf("%d × %d", size.X, size.Y))
		}
	}
	if format := strings.TrimPrefix(filepath.Ext(p.path), "."); format != "" {
		parts = append(parts, strings.ToUpper(format))
	}
	return strings.Join(parts, " · ")
}

const (
	// tabPreviewCaptionBand is the line the dimensions and format sit on. It
	// is part of the mount, not of the picture: the picture keeps the rest of
	// the inside.
	tabPreviewCaptionBand float32 = 24
	// tabPreviewPicturePad is the mount's own reveal around the picture, so a
	// photograph never bleeds into the mat's hairline.
	tabPreviewPicturePad float32 = 6
)

// renderTabPreviewPictureCard draws an image tab's card as the page card's
// sibling: the same dark mat and outer hairline, but the sheet inside is the
// picture itself, centred and fitted, with its dimensions and format on the
// band below. It swallows the pointer and the wheel without acting on them,
// exactly as the page card does.
func renderTabPreviewPictureCard(c *ui.Context, picture tabPreviewPicture, dark bool, alpha float32, at ui.Rect) {
	card := ui.Box(c).Key("tab-preview").Absolute().Left(at.X).Top(at.Y).
		Width(at.W).Height(at.H).Radius(tabPreviewMatRadius).Opacity(alpha).ZIndex(40).
		Background(tabPreviewMat).Border(tabPreviewMatHairline, tabPreviewMatBorder(dark)).
		Shadow(0, 6, 22, 0, ui.RGBA(0, 0, 0, 0.16)).Clip().
		HandleInput(func(ui.InputEvent) bool { return true })
	card.Padding(tabPreviewMatInset).Children(func() {
		innerW := max(at.W-2*(tabPreviewMatHairline+tabPreviewMatInset), 0)
		innerH := max(at.H-2*(tabPreviewMatHairline+tabPreviewMatInset), 0)
		inner := ui.Box(c).Fill().Radius(tabPreviewPageRadius).
			Background(theme.Paper(dark)).Clip()
		inner.Children(func() {
			if innerW <= 0 || innerH <= 0 {
				return
			}
			caption := picture.caption()
			band := float32(0)
			if caption != "" {
				band = tabPreviewCaptionBand
			}
			viewH := max(innerH-band, 0)
			if bitmap := picture.bitmap(); bitmap != nil {
				bw, bh := ui.ImageSize(bitmap)
				if bw > 0 && bh > 0 {
					fit := min((innerW-2*tabPreviewPicturePad)/bw, (viewH-2*tabPreviewPicturePad)/bh)
					fit = max(fit, 0)
					ui.Box(c).Key("tab-preview-picture").Absolute().Width(innerW).Height(viewH).
						Children(func() {
							ui.Row(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
								ui.Image(c, bitmap).Key("tab-preview-image").Size(bw*fit, bh*fit)
							})
						})
				}
			}
			if caption != "" {
				ui.Box(c).Key("tab-preview-caption").Absolute().Top(viewH).
					Width(innerW).Height(band).Padding(0, 8).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Text(c, caption).FontSize(10.5).FontWeight(500).
						TextColor(theme.TextMuted(dark)).SingleLine().Ellipsis("…")
				})
			}
		})
	})
}
