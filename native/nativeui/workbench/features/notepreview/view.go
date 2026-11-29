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

const (
	BodyFontSize = 10
	PreviewPad   = 0.01
)

// chromeHeight is the room the eyebrow and fallback title take above the
// note's blocks, at the preview's metrics. It is the same rule Render draws.
func chromeHeight(model Model, metrics markdownui.PreviewMetrics) float32 {
	h := float32(0)
	if model.Meta != "" {
		h += 9.5*metrics.Scale*1.2 + 5
	}
	if !HasLeadingH1(model.Doc) && model.Title != "" {
		lines := markdownui.EstimateLines(model.Title, 22*metrics.Scale, metrics.ContentWidth)
		h += float32(lines)*22*metrics.Scale*1.3 + 7
	}
	return h
}

// EstimateHeight is the height a card's preview needs for the note: its
// chrome and its blocks at metrics, stopped at limit when limit is positive.
// The card's height is computed from this same function, so the masonry's
// room and the preview's content are measured by one model.
func EstimateHeight(doc *markdownui.Doc, meta, title string, metrics markdownui.PreviewMetrics, limit float32) float32 {
	model := Model{Doc: doc, Meta: meta, Title: title}
	chrome := chromeHeight(model, metrics)
	if limit > 0 && chrome >= limit {
		return limit
	}
	h := chrome
	if room := limit - chrome; limit <= 0 || room > 0 {
		h += markdownui.EstimateBlocks(doc, metrics, room)
	}
	if limit > 0 && h > limit {
		return limit
	}
	return h
}

// Render draws the optional folder eyebrow, a fallback title when the note
// does not open with its own H1, and the note body at the preview scale. The
// H1 is intentionally the card's title when present; there is no separate
// title bar above the content.
func Render(c *ui.Context, model Model) {
	if model.Doc == nil {
		return
	}
	width := model.Width
	if width <= 0 {
		width = model.Options.ContentWidth
	}
	metrics := markdownui.PreviewMetricsFor(width, model.Height, model.Scale)
	chrome := chromeHeight(model, metrics)
	ui.Column(c).FillWidth().MinWidth(0).Children(func() {
		if model.Meta != "" {
			ui.Text(c, model.Meta).FontSize(9.5 * metrics.Scale).FontWeight(600).LineHeight(1.2).
				TextColor(theme.Eyebrow(model.Dark)).SingleLine().Ellipsis("…")
			ui.Box(c).Height(5)
		}
		if !HasLeadingH1(model.Doc) && model.Title != "" {
			ui.Text(c, model.Title).FontSize(22 * metrics.Scale).FontWeight(650).LineHeight(1.3).
				TextColor(theme.SidebarText(model.Dark)).Wrap().MaxLines(2).Ellipsis("…")
			ui.Box(c).Height(7)
		}
		opts := model.Options
		opts.BodyFontSize = BodyFontSize * metrics.Scale
		opts.Padding = PreviewPad
		if width > 0 {
			opts.ContentWidth = width
		} else {
			opts.ContentWidth = 0
		}
		// The note page treats a single source newline as a space; the preview
		// must do the same or short cards look like loose poetry.
		opts.SoftBreaksAsSpaces = true
		// Every block's cap comes from the metrics, not from a per-surface
		// image size: the card's content width is the only width any block
		// can use.
		opts.ImageMaxWidth = 0
		opts.ImageMaxHeight = 0
		opts.CompactTables = true
		opts.Preview = &metrics
		opts.PreviewBudgets = markdownui.PlanPreview(model.Doc, metrics, chrome)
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
