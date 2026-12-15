package blockcopy

import (
	"html"
	"strings"
)

// CodeBlock is a fenced code block. Plain carries the code alone, so pasting into
// a terminal does not bring the fence; Markdown keeps the fence and language.
type CodeBlock struct {
	Lang string
	Code string
	HTML string
}

func (c CodeBlock) Flavours(ctx CopyContext) []Flavour {
	out := []Flavour{withKind(Plain, Flavour{Text: c.Code})}
	if ctx.Styled {
		out = append(out, withKind(RichText, Flavour{Text: c.html()}))
	}
	out = append(out, withKind(Markdown, Flavour{Text: c.markdown()}))
	return out
}

func (CodeBlock) CopyLabel() string { return "Copied code" }

func (c CodeBlock) html() string {
	if c.HTML != "" {
		return c.HTML
	}
	class := ""
	if lang := strings.TrimSpace(c.Lang); lang != "" {
		class = ` class="language-` + html.EscapeString(lang) + `"`
	}
	return "<pre><code" + class + ">" + html.EscapeString(c.Code) + "</code></pre>"
}

// markdown picks a fence longer than any backtick run in the code, so a block
// that itself contains ``` still round-trips.
func (c CodeBlock) markdown() string {
	fence := "```"
	for strings.Contains(c.Code, fence) {
		fence += "`"
	}
	return fence + strings.TrimSpace(c.Lang) + "\n" + c.Code + "\n" + fence
}
