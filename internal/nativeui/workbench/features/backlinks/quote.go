package backlinks

import (
	"path"
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	componenticons "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/icons"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/picker"
	"github.com/wheregrassdreams/tarn/internal/theme"
)

var (
	wikiEmbed = regexp.MustCompile(`!\[\[([^\]|]+)(?:\|([^\]]+))?\]\]`)
	wikiLink  = regexp.MustCompile(`\[\[([^\]|]+)(?:\|([^\]]+))?\]\]`)
)

// readable turns wiki links into the words they read as: "[[Atlas|the atlas]]"
// is "the atlas", and "[[Atlas]]" is "Atlas". The preview is a glance at a
// note, so it shows what the sentence says instead of its source.
func readable(text string) string {
	text = wikiEmbed.ReplaceAllStringFunc(text, func(m string) string {
		parts := wikiEmbed.FindStringSubmatch(m)
		if parts[2] != "" {
			return parts[2]
		}
		return parts[1]
	})
	return wikiLink.ReplaceAllStringFunc(text, func(m string) string {
		parts := wikiLink.FindStringSubmatch(m)
		if parts[2] != "" {
			return parts[2]
		}
		return parts[1]
	})
}

// splitVaultPath cuts a link into the name a row shows first and the folder
// it lives in, which follows it quietly: "Projects/Atlas/Overview" reads as
// "Overview" in "Projects/Atlas".
func splitVaultPath(label string) (name, dir string) {
	if label == "" {
		return "", ""
	}
	name = path.Base(label)
	dir = path.Dir(label)
	switch dir {
	case ".", "/", "", label:
		dir = ""
	}
	return name, dir
}

// glyphFor is the target's own glyph, as the tree draws it: a note for
// Markdown, an image for pictures, a folder for folders, and a plain file for
// everything else.
func glyphFor(target string) *ui.SVG {
	lower := strings.ToLower(target)
	switch {
	case strings.HasSuffix(lower, ".md"), strings.HasSuffix(lower, ".markdown"):
		return componenticons.Note()
	case strings.HasSuffix(lower, ".png"), strings.HasSuffix(lower, ".jpg"),
		strings.HasSuffix(lower, ".jpeg"), strings.HasSuffix(lower, ".webp"),
		strings.HasSuffix(lower, ".gif"), strings.HasSuffix(lower, ".svg"):
		return componenticons.Image()
	case strings.HasSuffix(target, "/"):
		return componenticons.Folder()
	default:
		return componenticons.File()
	}
}

// typeLabel names the selected note's kind above its path. Markdown is the
// literal the search pane already uses for the corpus it indexes.
func typeLabel(target string) string {
	lower := strings.ToLower(target)
	switch {
	case strings.HasSuffix(lower, ".md"), strings.HasSuffix(lower, ".markdown"):
		return "Markdown"
	case strings.HasSuffix(lower, ".png"), strings.HasSuffix(lower, ".jpg"),
		strings.HasSuffix(lower, ".jpeg"), strings.HasSuffix(lower, ".webp"),
		strings.HasSuffix(lower, ".gif"), strings.HasSuffix(lower, ".svg"):
		return i18n.SearchTypeImage()
	default:
		return i18n.SearchTypeFile()
	}
}

// renderQuote draws the note's lines with the matched words washed in the
// neutral row token, never the accent: §picker family reserves accent for
// focus rings, and the old preview's accent band made the match a second
// selection colour.
func renderQuote(c *ui.Context, quote Quote) {
	t := c.Theme()
	for i, line := range quote.Lines {
		if strings.TrimSpace(line) == "" {
			// A blank line in the note is the paragraph break the reader
			// expects, not a missing row.
			ui.Box(c).Height(picker.QuoteSize * picker.QuoteLineHeight * 0.6).Shrink(0)
			continue
		}
		if i == quote.Focus {
			if spans := quoteSpans(quote, t.Dark, t.Text); spans != nil {
				ui.RichText(c, spans...).LineHeight(picker.QuoteLineHeight).Wrap()
				continue
			}
		}
		ui.Text(c, line).FontSize(picker.QuoteSize).
			LineHeight(picker.QuoteLineHeight).TextColor(t.Text).Wrap()
	}
}

// quoteSpans is the matched line's runs: what is before the match, the match
// itself in the neutral row token, and what follows. The wash is
// theme.RowSelected and never the accent; the shell's test asserts both.
func quoteSpans(quote Quote, dark bool, ink ui.Color) []ui.Span {
	if quote.Focus < 0 || quote.Focus >= len(quote.Lines) {
		return nil
	}
	line := quote.Lines[quote.Focus]
	if quote.Start < 0 || quote.End <= quote.Start || quote.End > len(line) {
		return nil
	}
	spans := make([]ui.Span, 0, 3)
	if quote.Start > 0 {
		spans = append(spans, ui.Span{Text: line[:quote.Start], Size: picker.QuoteSize, Color: ink})
	}
	spans = append(spans, ui.Span{
		Text: line[quote.Start:quote.End], Size: picker.QuoteSize, Color: ink,
		Background: theme.RowSelected(dark), Radius: picker.QuoteRadius,
		PaddingX: picker.QuotePadX,
	})
	if quote.End < len(line) {
		spans = append(spans, ui.Span{Text: line[quote.End:], Size: picker.QuoteSize, Color: ink})
	}
	return spans
}

// emptyNotice is a group's quiet empty state: the 16 DIP mark and one line of
// muted text, the rank the rest of the app's empty lists use.
func emptyNotice(c *ui.Context, glyph *ui.SVG, text string) {
	t := c.Theme()
	ui.Row(c).FillWidth().Shrink(0).Padding(10, 8).Gap(8).
		AlignItems(ui.Center).Children(func() {
		if glyph != nil {
			ui.Icon(c, glyph).Size(16, 16).TextColor(theme.Eyebrow(t.Dark))
		}
		ui.Text(c, text).FontSize(12.5).TextColor(t.TextMuted).Wrap()
	})
}
