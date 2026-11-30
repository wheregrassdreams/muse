// Package notepreview adapts the shared preview card to the note previews
// that have no paper of their own: a backlink's source excerpt, a fragment
// beside a list. The card, its typography and its image policy live in
// framework/previewcard; this package only maps the old model onto it.
package notepreview

import (
	"github.com/egoist/mygo/ui"
	markdownui "muse/nativeui/workbench/framework/markdown"
	"muse/nativeui/workbench/framework/previewcard"
)

// Model is one note rendered as a miniature page.
type Model struct {
	Doc     *markdownui.Doc
	Title   string
	Meta    string
	Options markdownui.Options
	Dark    bool
	// Width is the content box the preview may use, in DIPs. The preview
	// derives its type scale and every block's size from it; zero uses the
	// Markdown options' ContentWidth, and then a conservative card width
	// while the host has not measured one.
	Width float32
	// Scale multiplies the metrics' type scale. It is for a host that wants
	// the same proportions at a size below the card's (a backlink excerpt);
	// zero means 1.
	Scale float32
	// Height is the room the preview has, in DIPs, when its host clips it:
	// blocks that cannot reach above its foot are not built, and media at
	// the foot is scaled or skipped rather than cropped. Zero draws the
	// whole note, as a preview that sizes itself does.
	Height float32
}

// EstimateHeight is the height a card's preview needs for the note: its
// chrome and its blocks at metrics, stopped at limit when limit is positive.
// The card's height is computed from this same function, so the masonry's
// room and the preview's content are measured by one model.
func EstimateHeight(doc *markdownui.Doc, meta, title string, metrics markdownui.PreviewMetrics, limit float32) float32 {
	return previewcard.EstimateHeight(previewcard.ViewModel{
		Body: doc, Eyebrow: meta, Title: title,
		// The width already carries the type scale the metrics resolved;
		// passing metrics.Scale again would square it.
		Width: metrics.ContentWidth, MaxHeight: limit,
	})
}

// Render draws the optional folder eyebrow, a fallback title when the note
// does not open with its own H1, and the note body at the preview scale. It
// draws no paper: the host's chrome already is the card.
func Render(c *ui.Context, model Model) {
	if model.Doc == nil {
		return
	}
	previewcard.Render(c, previewcard.ViewModel{
		Eyebrow: model.Meta, Title: model.Title, Body: model.Doc,
		Markdown: model.Options, Dark: model.Dark,
		Width: model.Width, MaxHeight: model.Height, Scale: model.Scale,
		// Natural images and the renderer's leading keep every host that
		// did not ask for the card's policy where it was.
		Images: previewcard.ImagePolicy{},
	})
}

// HasLeadingH1 reports whether the note opens with its own top-level heading.
// Such a heading becomes the visual title of the preview.
func HasLeadingH1(doc *markdownui.Doc) bool {
	return previewcard.HasLeadingH1(doc)
}
