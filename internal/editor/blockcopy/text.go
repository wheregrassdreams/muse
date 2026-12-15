package blockcopy

import (
	"html"
	"strings"
)

// TextBlock is a paragraph or a text selection. Source is the document's own
// Markdown; HTML is the styled rendering when the host has one. PlainText
// overrides the unmarked text when the source's markup should not show.
type TextBlock struct {
	Source    string
	PlainText string
	HTML      string
}

func (t TextBlock) Flavours(ctx CopyContext) []Flavour {
	var out []Flavour
	if ctx.Styled {
		out = append(out, withKind(RichText, Flavour{Text: t.html()}))
	}
	out = append(out, withKind(Plain, Flavour{Text: t.plain()}))
	out = append(out, withKind(Markdown, Flavour{Text: t.Source}))
	return out
}

func (TextBlock) CopyLabel() string { return "Copied text" }

func (t TextBlock) plain() string {
	if t.PlainText != "" {
		return t.PlainText
	}
	return t.Source
}

func (t TextBlock) html() string {
	if t.HTML != "" {
		return t.HTML
	}
	plain := t.plain()
	if plain == "" {
		return ""
	}
	body := html.EscapeString(plain)
	body = strings.ReplaceAll(body, "\r\n", "<br>")
	body = strings.ReplaceAll(body, "\n", "<br>")
	return "<p>" + body + "</p>"
}
