// Package notepreview renders the shared paper-style note preview used by the
// collection overview cards and the wiki-link hover preview. It owns one
// typographic scale and one title policy so the two surfaces cannot drift.
package notepreview

import (
	"github.com/egoist/mygo/ui"
	markdownui "muse/nativeui/workbench/framework/markdown"
	"muse/theme"
)

// Model is one note rendered as a miniature page.
type Model struct {
	Doc     *markdownui.Doc
	Title   string
	Meta    string
	Options markdownui.Options
	Dark    bool
	// Scale grows or shrinks the typography with the card: 1 at a card of
	// the reference width, less in a narrower one.
	Scale float32
	// Height is the room the preview has, in DIPs, when its host clips it:
	// blocks that cannot reach above its foot are not built. Zero draws
	// the whole note, as a preview that sizes itself does.
	Height float32
}

const (
	BodyFontSize = 10
	PreviewPad   = 0.01
)

// Render draws the optional folder eyebrow, a fallback title when the note
// does not open with its own H1, and the note body at the preview scale. The
// H1 is intentionally the card's title when present; there is no separate
// title bar above the content.
func Render(c *ui.Context, model Model) {
	if model.Doc == nil {
		return
	}
	scale := model.Scale
	if scale <= 0 {
		scale = 1
	}
	ui.Column(c).FillWidth().MinWidth(0).Children(func() {
		if model.Meta != "" {
			ui.Text(c, model.Meta).FontSize(9.5 * scale).FontWeight(600).LineHeight(1.2).
				TextColor(theme.Eyebrow(model.Dark)).SingleLine().Ellipsis("…")
			ui.Box(c).Height(5)
		}
		if !HasLeadingH1(model.Doc) && model.Title != "" {
			ui.Text(c, model.Title).FontSize(22 * scale).FontWeight(650).LineHeight(1.3).
				TextColor(theme.SidebarText(model.Dark)).Wrap().MaxLines(2).Ellipsis("…")
			ui.Box(c).Height(7)
		}
		opts := model.Options
		opts.BodyFontSize = BodyFontSize * scale
		opts.Padding = PreviewPad
		opts.ContentWidth = 0
		// The note page treats a single source newline as a space; the preview
		// must do the same or short cards look like loose poetry.
		opts.SoftBreaksAsSpaces = true
		opts.ImageMaxWidth = 240 * scale
		opts.ImageMaxHeight = 140 * scale
		opts.CompactTables = true
		opts.RenderBlock = nil
		opts.OnBlockClick = nil
		opts.OnTask = nil
		opts.OnCell = nil
		opts.OnCellCommit = nil
		opts.CellEdit = nil
		opts.OnImagePreview = nil
		body := markdownui.View(c, model.Doc, opts)
		if model.Height > 0 {
			body = body.MaxHeight(model.Height)
		}
	})
}

// HasLeadingH1 reports whether the note opens with its own top-level heading.
// Such a heading becomes the visual title of the preview.
func HasLeadingH1(doc *markdownui.Doc) bool {
	if doc == nil || len(doc.Blocks) == 0 {
		return false
	}
	first := doc.Blocks[0]
	return first.Kind == markdownui.Heading && first.Level == 1
}
