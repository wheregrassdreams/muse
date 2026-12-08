package editor

import (
	"path"
	"strings"

	inlineblock "github.com/wheregrassdreams/muse-editor/markdown/inline"
	"github.com/wheregrassdreams/muse-editor/markdown/syntax"
	media "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/blocks/media"
)

// A wiki embed of an image is only another way to write an image: `![[a.png]]`
// is `![a.png](a.png)` with the vault's own link syntax. The display translates
// it into the image inline the picture path already handles, over the embed's
// own source range, so the slot, the centring, selection, the entered line, the
// resize and the missing-file placeholder all come from that one path and the
// document keeps the bytes the user wrote.

// wikiImageInlines replaces every wiki embed of an image among the paragraph's
// inlines with an image inline covering the embed. Ins is unchanged when there
// is no such embed, and nothing but an embed's own text run is rewritten.
func wikiImageInlines(src string, ins []syntax.IncrementalInline) []syntax.IncrementalInline {
	found := false
	for i := range ins {
		if ins[i].Kind == syntax.IncrementalText && hasWikiImage(src, ins[i].Start, ins[i].End) {
			found = true
			break
		}
	}
	if !found {
		return ins
	}
	out := make([]syntax.IncrementalInline, 0, len(ins)+2)
	return spliceWikiImageInlines(out, src, ins, 0, len(ins))
}

// hasWikiImage reports whether a text run can hold an embed of an image, which
// is the cheap check that keeps the ordinary paragraph off this path.
func hasWikiImage(src string, from, to int) bool {
	if from < 0 || to > len(src) || from >= to {
		return false
	}
	return strings.Contains(src[from:to], "![[")
}

// spliceWikiImageInlines copies the inline tree, splitting each text run at the
// image embeds it holds and fixing every Next so the walk keeps its nesting.
func spliceWikiImageInlines(out []syntax.IncrementalInline, src string, ins []syntax.IncrementalInline, i, end int) []syntax.IncrementalInline {
	for i < end && i < len(ins) {
		in := ins[i]
		next := min(max(in.Next, i+1), len(ins))
		switch {
		case in.Kind == syntax.IncrementalText && hasWikiImage(src, in.Start, in.End):
			out = spliceWikiImageText(out, src, in)
		case next > i+1:
			// A container: copy it, rewrite its children, and end after them.
			at := len(out)
			out = append(out, in)
			out = spliceWikiImageInlines(out, src, ins, i+1, next)
			out[at].Next = len(out)
		default:
			out = append(out, in)
			out[len(out)-1].Next = len(out)
		}
		i = next
	}
	return out
}

// spliceWikiImageText rewrites one text run: the bytes before and after an
// embed stay text, and the embed becomes the image inline its picture needs.
func spliceWikiImageText(out []syntax.IncrementalInline, src string, in syntax.IncrementalInline) []syntax.IncrementalInline {
	run := in.Start
	for _, w := range inlineblock.ParseWikiLinks(src, in.Start, in.End) {
		if !w.Embed || !inlineblock.IsImageName(w.Target) || w.From < run {
			continue
		}
		if w.From > run {
			out = append(out, textInline(src, run, w.From))
			out[len(out)-1].Next = len(out)
		}
		out = append(out, syntax.IncrementalInline{
			Kind: syntax.IncrementalImage, Dest: w.Target, Start: w.From, End: w.To,
		})
		out[len(out)-1].Next = len(out)
		run = w.To
	}
	if run < in.End {
		out = append(out, textInline(src, run, in.End))
		out[len(out)-1].Next = len(out)
	}
	return out
}

func textInline(src string, from, to int) syntax.IncrementalInline {
	return syntax.IncrementalInline{Kind: syntax.IncrementalText, Text: src[from:to], Start: from, End: to}
}

// wikiImageAt returns the wiki embed an image inline stands for: the embed
// whose own source covers the inline whole. An image inline the Markdown parser
// made covers `![...](...)` instead, which is not a wiki embed.
func wikiImageAt(src string, in syntax.IncrementalInline) (inlineblock.WikiLink, bool) {
	if in.Start < 0 || in.End > len(src) || in.Start >= in.End {
		return inlineblock.WikiLink{}, false
	}
	for _, w := range inlineblock.ParseWikiLinks(src, in.Start, in.End) {
		if w.From == in.Start && w.To == in.End && w.Embed && inlineblock.IsImageName(w.Target) {
			return w, true
		}
	}
	return inlineblock.WikiLink{}, false
}

// wikiImageLabel is the alt a wiki image embed shows: the alias its label
// carries, or the target's own file name, as `![alt](path)` uses its alt. A
// label that is just a number is the width, not an alias.
func wikiImageLabel(src string, w inlineblock.WikiLink) (string, media.ImageSize) {
	if size := media.WikiImageWidth(src, w.LabelFrom, w.LabelTo); size != (media.ImageSize{}) {
		return path.Base(w.Target), size
	}
	if w.LabelFrom-w.From > 3 {
		if alias := strings.TrimSpace(src[w.LabelFrom:w.LabelTo]); alias != "" {
			return alias, media.ImageSize{}
		}
	}
	return path.Base(w.Target), media.ImageSize{}
}
