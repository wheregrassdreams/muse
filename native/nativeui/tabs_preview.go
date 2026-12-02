package nativeui

import (
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"

	"muse/markdown"
	markdownui "muse/nativeui/workbench/framework/markdown"
	"muse/nativeui/workbench/framework/previewcard"
	"muse/theme"
)

// A tab's preview follows the house hover-card rules: the pointer rests for the
// same dwell the wiki-link preview uses, a leave keeps the card alive for the
// same grace, and the card itself is paper, not a tooltip.
const (
	tabPreviewDwell = 450 * time.Millisecond
	tabPreviewLeave = 220 * time.Millisecond
	tabPreviewIn    = 120 * time.Millisecond
	tabPreviewOut   = 110 * time.Millisecond
	// tabPreviewSlide is the time constant of the card following its tab. The
	// card keeps its frame while the pointer crosses the strip, so a quick
	// pass reads as the same card moving rather than one closing and another
	// opening.
	tabPreviewSlide = 70 * time.Millisecond
	tabPreviewFrame = 16 * time.Millisecond

	tabPreviewWidth  float32 = 340
	tabPreviewHeight float32 = 240
	tabPreviewPad    float32 = 14
	tabPreviewGap    float32 = 6
	tabPreviewChars          = 220
)

// tabPreviewState is one window's tab preview: where it is, where it is going,
// and which note it is showing.
type tabPreviewState struct {
	shown   bool
	closing time.Time
	opened  time.Time

	// target is the rect the hovered pill reports; at is the card's own rect,
	// which eases toward it so the frame slides between tabs.
	target ui.Rect
	at     ui.Rect
	moved  time.Time

	tabID, title, path string
	dark               bool
	doc                *markdownui.Doc
	options            markdownui.Options
	scroll             ui.ScrollState
}

// updateTabPreview advances the dwell, the slide and the leave grace from the
// hover the strip reported this frame.
func (a *App) updateTabPreview(c *ui.Context) {
	now := c.Now()
	st := &a.tabPreview
	hover := a.tabHover

	if hover.Valid {
		if hover.TabID != st.tabID {
			wasShown := st.shown
			st.tabID, st.title, st.path = hover.TabID, hover.Title, hover.Path
			st.dark = c.Theme().Dark
			st.doc, st.options = a.tabPreviewDoc(hover.Path)
			st.scroll = ui.ScrollState{}
			if !wasShown {
				st.opened = now
			}
			st.closing = time.Time{}
		}
		if !st.shown && now.Sub(st.opened) >= tabPreviewDwell {
			st.shown = true
			st.at = ui.Rect{X: hover.Rect.X, Y: hover.Rect.Y + hover.Rect.H + tabPreviewGap}
		}
		st.target = ui.Rect{
			X: hover.Rect.X,
			Y: hover.Rect.Y + hover.Rect.H + tabPreviewGap,
			W: tabPreviewWidth,
			H: tabPreviewHeight,
		}
		if st.shown {
			c.After(tabPreviewFrame)
		} else {
			c.After(tabPreviewDwell - now.Sub(st.opened))
		}
	} else if st.shown || st.tabID != "" {
		if st.closing.IsZero() {
			st.closing = now.Add(tabPreviewLeave)
		}
		if now.Before(st.closing) {
			c.After(tabPreviewFrame)
		} else if now.Sub(st.closing) < tabPreviewOut {
			st.shown = true // the fade-out is still drawing
			c.After(tabPreviewFrame)
		} else {
			*st = tabPreviewState{}
		}
	}
}

// slideTabPreview moves the card a step toward its tab, so a pointer crossing
// the strip carries one frame with it.
func (st *tabPreviewState) slideTabPreview(now time.Time) {
	if st.at == st.target {
		st.moved = now
		return
	}
	dt := now.Sub(st.moved)
	if st.moved.IsZero() || dt > time.Second {
		st.at, st.moved = st.target, now
		return
	}
	k := float32(dt) / float32(tabPreviewSlide)
	if k > 1 {
		k = 1
	}
	f := ui.EaseOut(k)
	st.at.X += (st.target.X - st.at.X) * f
	st.at.Y += (st.target.Y - st.at.Y) * f
	st.at.W += (st.target.W - st.at.W) * f
	st.at.H += (st.target.H - st.at.H) * f
	st.moved = now
}

// tabPreviewAlpha is the card's opacity: it fades in when it opens and out
// through the leave grace.
func (st *tabPreviewState) tabPreviewAlpha(now time.Time) float32 {
	if st.shown && st.closing.IsZero() {
		if t := now.Sub(st.opened); t < tabPreviewIn {
			return float32(t) / float32(tabPreviewIn)
		}
		return 1
	}
	if !st.closing.IsZero() && now.After(st.closing) {
		if t := now.Sub(st.closing); t < tabPreviewOut {
			return 1 - float32(t)/float32(tabPreviewOut)
		}
	}
	return 1
}

// tabPreviewDoc parses the note behind a tab into the same document the other
// preview surfaces render, with the app's Markdown environment so relative
// images resolve as they do in the page.
func (a *App) tabPreviewDoc(path string) (*markdownui.Doc, markdownui.Options) {
	options := markdownui.Options{
		BodyFontSize: a.editorBodySize(), Padding: 0, ContentWidth: tabPreviewWidth - 32,
		ImageCacheStore: a.imageCacheStore, LocalFiles: a.imageLocalFiles,
		OnAsync: a.invalidate,
	}
	if a.root == "" || path == "" {
		return nil, options
	}
	absolute, ok := a.absoluteVaultPath(path)
	if !ok {
		return nil, options
	}
	data, err := os.ReadFile(filepath.Clean(absolute))
	if err != nil {
		return nil, options
	}
	options.BaseDir = filepath.Dir(absolute)
	options.AssetRoot = a.root
	options.ResolveImage = func(src, base, root string) string {
		return a.linkNavigation().ResolveImageSource(a.vault, src, base, root, a.imageLocalFiles)
	}
	return markdown.Parse(string(data)), options
}

// renderTabPreview draws the card above the page.
func (a *App) renderTabPreview(c *ui.Context) {
	st := &a.tabPreview
	if !st.shown || st.tabID == "" {
		return
	}
	now := c.Now()
	st.slideTabPreview(now)
	alpha := st.tabPreviewAlpha(now)
	if alpha <= 0 {
		return
	}
	windowW, _ := c.Size()
	x := min(max(st.at.X, 8), max(windowW-st.at.W-8, 8))
	card := ui.Box(c).Key("tab-preview").Absolute().Left(x).Top(st.at.Y).
		Width(st.at.W).MaxHeight(min(st.at.H, 260)).Radius(10).Opacity(alpha).ZIndex(40).
		Background(theme.Paper(st.dark)).Border(1, theme.PaperBorder(st.dark)).Clip().
		Shadow(0, 6, 22, 0, ui.RGBA(0, 0, 0, 0.16))
	card.Children(func() {
		width := max(st.at.W-2*tabPreviewPad, 80)
		height := max(min(st.at.H, 260)-2*tabPreviewPad, 60)
		previewcard.Render(c, previewcard.ViewModel{
			Eyebrow: filepath.Dir(st.path), Title: st.title, Body: st.doc,
			Preparing: st.doc == nil,
			Markdown:  st.options, Dark: st.dark,
			Width: width, Height: height, MaxHeight: height,
			Density: previewcard.CardDensity, Images: previewcard.CardImages,
			CardPadding:     previewcard.DefaultCardPadding,
			ContentPaddingX: tabPreviewPad,
			ContentPaddingY: tabPreviewPad - 4,
			Scroll:          previewcard.Scroll{Enabled: true, Scrollbar: true, EdgeFade: 18, State: &st.scroll},
		})
	})
}
