package nativeui

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"muse/markdown"
	"muse/nativeui/workbench/framework/imagebitmap"
	markdownui "muse/nativeui/workbench/framework/markdown"
	"muse/theme"
	"muse/workspace"
)

// The tab preview is the note's page drawn as a miniature, not a card that
// reflows the text: the note is laid out at the size the editor gives it and
// scaled down, so every line breaks where the page's own line breaks.
const (
	// The page the miniature copies: the editor's 700 DIP reading column
	// (app.editorOptions' MaxWidth), so the note wraps at exactly the page's
	// content width. The 10 DIP side margin is the miniature's own paper
	// margin — the editor's 40 DIP PadX is the room the pane gives a page,
	// which a mat-sized frame does not have.
	tabPreviewPageColumn float32 = 700
	tabPreviewPagePadX   float32 = 10
	tabPreviewPageWidth  float32 = tabPreviewPageColumn + 2*tabPreviewPagePadX

	// The mat is a photo mount: 8 DIP of dark board on every side, with a
	// 1 DIP hairline on the outer edge. The page keeps its own corner radius
	// inside it.
	tabPreviewMatInset    float32 = 8
	tabPreviewMatHairline float32 = 1
	tabPreviewMatRadius   float32 = 12
	tabPreviewPageRadius  float32 = 4

	// Below this scale the note stops being recognisable, so the mat crops
	// the page rather than shrinking the type further.
	tabPreviewScaleFloor float32 = 0.35
)

// tabPreviewMat is the mount's fill: near black in both appearances. Unlike
// the paper cards, a mat is deliberately dark — it is the frame around a
// sheet, and the sheet's own paper stays light or dark with the theme.
var tabPreviewMat = ui.Hex("#0B0B0C")

// tabPreviewMatBorder is the hairline where the mount meets what is behind
// it: white 10% on dark, and a quiet black 12% in the light appearance.
func tabPreviewMatBorder(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.10)
	}
	return ui.RGBA(0, 0, 0, 0.12)
}

// tabPreviewPage is the hovered tab's page: its live text parsed at page size,
// with the environment it was parsed in. The cache key is the text itself, so
// a keystroke invalidates it and a mere hover does not re-parse.
type tabPreviewPage struct {
	ready   bool
	doc     *markdownui.Doc
	options markdownui.Options
	source  string
	path    string
	font    string
	// fromDisk marks the one read of a tab whose pane was never built.
	fromDisk bool
}

// refreshTabPreviewPage reads the tab's live pane and re-parses only when its
// text changed. The scroll is returned separately because it costs nothing and
// changes far more often than the text.
func (a *App) refreshTabPreviewPage(page tabPreviewPage, tabID workspace.TabID, path, font string) (tabPreviewPage, float32) {
	source, scroll, live := a.tabPreviewLivePane(tabID)
	if !live {
		// A tab whose pane has never been built has no live buffer: read the
		// file once per hover, and show it from the top.
		if page.fromDisk && page.path == path {
			return page, 0
		}
		source, scroll = a.tabPreviewFileSource(path), 0
	}
	if page.path == path && page.source == source && page.font == font {
		return page, scroll
	}
	return a.tabPreviewPageOf(path, font, source, !live), scroll
}

// tabPreviewPageBuilds counts the notes the hover card parsed. An image tab
// must never add to it: its bytes are not Markdown, and reading a large
// picture as a page is the cost the picture card exists to remove. It is empty
// in production; a test reads it as the one observable of the parse path.
var tabPreviewPageBuilds int

// tabPreviewPageOf parses the text at the page's own size and with its own
// Markdown environment, so the miniature's line breaks are the page's.
func (a *App) tabPreviewPageOf(path, font, source string, fromDisk bool) tabPreviewPage {
	tabPreviewPageBuilds++
	options := markdownui.Options{
		BodyFontSize: a.editorBodySize(), Font: font,
		// The page's 10 DIP side margin is drawn by the miniature's own
		// wrapper, so the renderer's box is the 700 DIP text column itself.
		// A hair of padding keeps its "0 means 30" default out of the way.
		Padding: 0.01, ContentWidth: tabPreviewPageColumn,
		ImageCacheStore: a.imageCacheStore, LocalFiles: a.imageLocalFiles,
		OnAsync: a.invalidate,
	}
	// The page's leading, not a card's tighter one: the miniature is the
	// page, so its vertical rhythm has to match too.
	if a != nil && a.settingsPanel != nil {
		options.BodyLineHeight = float32(a.settingsPanel.Runtime().Appearance.LineHeight)
	}
	page := tabPreviewPage{options: options, path: path, font: font, source: source, fromDisk: fromDisk}
	if a != nil && a.root != "" && path != "" {
		if absolute, ok := a.absoluteVaultPath(path); ok {
			options.BaseDir = filepath.Dir(absolute)
			options.AssetRoot = a.root
			options.ResolveImage = func(src, base, root string) string {
				return a.linkNavigation().ResolveImageSource(a.vault, src, base, root, a.imageLocalFiles)
			}
			page.options = options
		}
	}
	page.doc = markdown.Parse(stripFrontMatter(source))
	page.ready = source != ""
	return page
}

// tabPreviewFileSource reads a note from disk for a tab with no live pane.
func (a *App) tabPreviewFileSource(path string) string {
	if a == nil || a.root == "" || path == "" {
		return ""
	}
	absolute, ok := a.absoluteVaultPath(path)
	if !ok {
		return ""
	}
	data, err := os.ReadFile(filepath.Clean(absolute))
	if err != nil {
		return ""
	}
	return string(data)
}

// renderTabPreviewCard draws the card: the dark mat, its hairline, and the
// note's page clipped inside. It swallows the pointer and the wheel without
// acting on them, so a move or a click over the card cannot reach the page
// underneath; the miniature itself ignores input, so nothing in it activates.
func renderTabPreviewCard(c *ui.Context, page tabPreviewPage, scroll float32, dark bool, alpha float32, at ui.Rect) {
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
			if !page.ready || innerW <= 0 || innerH <= 0 {
				return
			}
			renderTabPreviewMiniature(c, page, max(scroll, 0), innerW, innerH)
		})
	})
}

// renderTabPreviewMiniature lays the page out at its natural width and scales
// the painting down. Layout stays at page size, so the breaks are the page's;
// only the paint is transformed, and kept layers rasterise at the shown scale.
func renderTabPreviewMiniature(c *ui.Context, page tabPreviewPage, scroll, innerW, innerH float32) {
	k := tabPreviewScale(innerW)
	// No page inset above the first line: the mat starts on the note's own
	// title, with no chrome band. Where the scale floor makes the page wider
	// than the mat, the crop comes off both sides evenly rather than pushing
	// the text column off to the right.
	left := (innerW - tabPreviewPageWidth*k) / 2
	// The crop starts where the tab's pane is scrolled, so the card shows the
	// page the tab would switch to; the box lays out the rows above the crop
	// too, which is what its list viewport asks for.
	ui.Box(c).Key("tab-preview-page").Absolute().Left(left).Top(-scroll*k).
		Width(tabPreviewPageWidth).Height(scroll+innerH/k).
		TransformOrigin(0, 0).Scale(k, k).IgnoreInput(true).
		Children(func() {
			ui.Column(c).Fill().Padding(0, tabPreviewPagePadX).Children(func() {
				// The miniature draws the page at k, so a picture needs the
				// page column at k of its width, not the page's full density.
				options := page.options
				options.ImageTargetWidth = tabPreviewImageTargetWidth(k)
				markdownui.View(c, page.doc, options).Scrollbars(false)
			})
		})
}

// tabPreviewImageTargetWidth is the device pixels a picture on the miniature
// page can show: the page column at the card's scale. The loader never
// upscales, so a smaller picture keeps its own pixels.
func tabPreviewImageTargetWidth(scale float32) int {
	if scale <= 0 {
		return 0
	}
	return imagebitmap.TargetWidth(tabPreviewPageColumn * scale)
}

// tabPreviewScale is the page's uniform scale inside an inner rect: it fits
// the whole page, and never goes below the floor where the note would stop
// reading as itself.
func tabPreviewScale(innerW float32) float32 {
	if innerW <= 0 {
		return 0
	}
	return max(innerW/tabPreviewPageWidth, tabPreviewScaleFloor)
}
