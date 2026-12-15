package editor

import (
	"fmt"
	inlineblock "github.com/wheregrassdreams/tarn/editor/core/markdown/inline"
	"github.com/wheregrassdreams/tarn/editor/core/markdown/syntax"
	editormodel "github.com/wheregrassdreams/tarn/editor/core/text/session"
	media "github.com/wheregrassdreams/tarn/internal/editor/blocks/media"
	"path"
	"path/filepath"
	"strings"
)

type wikiEmbedCache struct {
	path, source string
	editor       *Editor
	width        float32
}

// wikiNoteObject builds a read-only Markdown projection for an embedded note.
// Its editor owns a separate parser/layout; it never shares source offsets with
// the host and is never attached to an input handler.
func (e *Editor) wikiNoteObject(target string, width float32) *object {
	if !e.hasWikiEmbedResolver() {
		return nil
	}
	path, source, ok := e.resolveWikiEmbed(e.opts.CurrentPath, target)
	if !ok || strings.TrimSpace(path) == "" {
		return nil
	}
	path = strings.TrimSpace(path)
	if !filepath.IsAbs(path) && e.opts.AssetRoot != "" {
		path = filepath.Join(e.opts.AssetRoot, filepath.FromSlash(path))
	}
	path = canonicalEmbedPath(path)
	stack := append([]string(nil), e.wikiEmbedStack...)
	if e.opts.CurrentPath != "" && !containsEmbedPath(stack, e.opts.CurrentPath) {
		stack = append(stack, canonicalEmbedPath(e.opts.CurrentPath))
	}
	if containsEmbedPath(stack, path) {
		return &object{
			embedBlocked: e.opts.Text.EditorCircularEmbedBlocked(filepath.Base(path)),
			w:            max(width, 80),
			h:            e.lk.size * 2.4,
			block:        true,
		}
	}
	stack = append(stack, path)
	baseDir := filepath.Dir(path)
	cacheKey := fmt.Sprintf("%s|%s", path, strings.Join(stack, "\x00"))
	if e.wikiEmbeds == nil {
		e.wikiEmbeds = make(map[string]*wikiEmbedCache)
	}
	cache := e.wikiEmbeds[cacheKey]
	if cache == nil {
		opts := Options{
			FontSize:               e.lk.size,
			LineHeight:             e.lk.lh,
			Font:                   e.lk.font,
			MonoFont:               e.lk.mono,
			DisableSmartTypography: e.opts.DisableSmartTypography,
			SoftBreaksAsSpaces:     e.opts.SoftBreaksAsSpaces,
			HideFrontmatter:        e.opts.HideFrontmatter,
			Theme:                  e.opts.Theme,
			Text:                   e.opts.Text,
			MaxWidth:               width,
			BaseDir:                baseDir,
			AssetRoot:              e.opts.AssetRoot,
			ImageCacheStore:        e.opts.ImageCacheStore,
			ImageLocalFiles:        e.opts.ImageLocalFiles,
			ResolveImage:           e.opts.ResolveImage,
			Invalidate:             e.invalidateEmbeddedLayout,
			ResolveWikiEmbed:       e.opts.ResolveWikiEmbed,
			ResolveWikiLink:        e.opts.ResolveWikiLink,
			SourceFilter:           e.opts.SourceFilter,
			FileKindResolver:       e.opts.FileKindResolver,
			WikiLinkProvider:       e.opts.WikiLinkProvider,
			LinkResolver:           e.opts.LinkResolver,
			SuggestionRanker:       e.opts.SuggestionRanker,
			CurrentPath:            path,
			LinkRevision:           e.opts.LinkRevision,
			LinkContext:            path,
		}
		editor := New(source, opts)
		editor.wikiEmbedStack = stack
		editor.focused = false
		editor.pointerX, editor.pointerY = -1e6, -1e6
		cache = &wikiEmbedCache{path: path, source: source, editor: editor, width: width}
		e.wikiEmbeds[cacheKey] = cache
	} else if cache.path != path || cache.source != source {
		cache.path, cache.source = path, source
		cache.editor.SetSource(source)
	}
	child := cache.editor
	// Embedded content is laid out on every request at the host's current
	// width and look. Its body source is read-only and has no caret selection.
	child.lk = e.lk
	child.opts.CurrentPath = path
	child.opts.BaseDir = baseDir
	child.opts.AssetRoot = e.opts.AssetRoot
	child.opts.ImageCacheStore = e.opts.ImageCacheStore
	child.opts.ImageLocalFiles = e.opts.ImageLocalFiles
	child.opts.ResolveImage = e.opts.ResolveImage
	child.opts.Theme = e.opts.Theme
	child.opts.Text = e.opts.Text
	child.opts.LinkRevision = e.opts.LinkRevision
	child.opts.LinkContext = path
	pad := e.lk.size * 0.55
	contentWidth := max(width-2*pad, 60)
	child.colX, child.colW, child.elemW = 0, contentWidth, contentWidth
	child.padTop, child.padBottom = 0, 0
	child.viewH = max(child.docH, e.lk.size*4)
	child.scroll.ScrollTo(0, 0)
	cache.width = width
	// The virtual document has no active caret. Keeping it beyond the source
	// prevents its opening heading or inline syntax from being revealed.
	child.Session.SetSelection(editormodel.Selection{Anchor: len(child.Source()), Head: len(child.Source())})
	child.block, child.blockInput, child.tableSelection = nil, nil, nil
	child.focused = false
	child.leavesLaid = false
	child.layoutDoc(0, contentWidth, false)
	// Embedded notes are measured and painted as one atomic object. Their
	// viewport must cover that complete measured body as well: leaving the
	// previous placeholder height here lets child.paint's layoutIfNeeded
	// virtualize the lower image leaves out of a host object that already
	// reserves the full child height.
	child.viewH = max(child.docH, e.lk.size*4)
	h := max(child.docH, e.lk.size*1.7) + 2*pad
	return &object{embed: child, w: width, h: h, block: true}
}

// invalidateEmbeddedLayout makes changes in a read-only embedded editor part
// of its host's layout key. Images inside an embed load asynchronously and
// change the embed's measured height; repainting only the child can otherwise
// leave the host's cached object at its placeholder height and clip the image.
func (e *Editor) invalidateEmbeddedLayout() {
	e.assetGen.Add(1)
	e.invalidate()
}

func canonicalEmbedPath(path string) string {
	path = filepath.Clean(strings.TrimSpace(path))
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return filepath.Clean(path)
}

func containsEmbedPath(paths []string, path string) bool {
	path = canonicalEmbedPath(path)
	for _, existing := range paths {
		if canonicalEmbedPath(existing) == path {
			return true
		}
	}
	return false
}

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
