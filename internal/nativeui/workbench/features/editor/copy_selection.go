package editor

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/transfer"
	syntax "github.com/wheregrassdreams/muse-editor/markdown/syntax"

	blockcopy "github.com/wheregrassdreams/tarn/internal/copy"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	tableui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/blocks/table"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/blockcaps"
)

// The clipboard path: a selection is asked for its block's copyable flavours,
// and one adapter turns those into the toolkit's representations. Keeping the
// flavours free of toolkit types lets each block's copy be tested without a
// window.

// Copy puts the selection on the clipboard with every flavour its block
// offers: a picture carries its pixels and file, a table its TSV, a text its
// Markdown and HTML.
func (e *Editor) Copy() bool { return e.copySelection(0, false) }

// CopyAs puts only kind from the selection, as "Copy as Markdown" does. A kind
// the block does not offer leaves the clipboard alone.
func (e *Editor) CopyAs(kind blockcopy.Kind) bool { return e.copySelection(kind, true) }

func (e *Editor) copySelection(kind blockcopy.Kind, narrow bool) bool {
	c, ctx, ok := e.selectionCopyable()
	if !ok {
		return false
	}
	label := c.CopyLabel()
	if narrow {
		flavours := blockcopy.Narrow(c.Flavours(ctx), kind)
		if len(flavours) == 0 {
			return false
		}
		c = blockcopy.Fixed(flavours, label)
	}
	if err := blockcopy.Copy(editorClipboard{e: e}, c, ctx); err != nil {
		return false
	}
	if e.opts.OnCopied != nil {
		e.opts.OnCopied(label)
	}
	return true
}

// selectionCopyable chooses the block the selection is about, most specific
// first: a selected picture, a table region, a whole code block, then text.
// A selection exactly one block wide is the capability's decision — the block
// says which flavours it offers — while the copy package still owns what each
// flavour holds.
func (e *Editor) selectionCopyable() (blockcopy.Copyable, blockcopy.CopyContext, bool) {
	ctx := e.copyContext()
	if l, source, ok := e.wholeBlockCopySource(); ok {
		if c, ok := e.wholeBlockCopyable(l, source); ok {
			return c, ctx, true
		}
	}
	if hit, ok := e.selectedImageBlock(); ok {
		return e.imageCopyable(hit), ctx, true
	}
	if table, ok := e.tableCopyable(); ok {
		return table, ctx, true
	}
	if code, ok := e.codeCopyable(); ok {
		return blockcopy.Labeled(code, i18n.CommonCopiedCode()), ctx, true
	}
	text := e.textCopyable()
	if text.Source == "" {
		return nil, ctx, false
	}
	return blockcopy.Labeled(text, i18n.CommonCopiedText()), ctx, true
}

// wholeBlockCopyable builds the copy of a block the capability named. A
// picture, a table and a code fence have flavours the generic CopySource
// cannot spell — pixels and a file, TSV, the code without its fence — so the
// block kind picks the copy package's implementation. Every other block copies
// the capability's flavours through the adapter below.
func (e *Editor) wholeBlockCopyable(l *leaf, source blockcaps.CopySource) (blockcopy.Copyable, bool) {
	switch e.blockCapKind(l) {
	case blockKindImage:
		if hit, ok := e.selectedImageBlock(); ok {
			return e.imageCopyable(hit), true
		}
	case blockKindTable:
		if table, ok := e.tableCopyable(); ok {
			return table, true
		}
	case blockKindCode:
		if code, ok := e.codeCopyable(); ok {
			return blockcopy.Labeled(code, i18n.CommonCopiedCode()), true
		}
	}
	flavours := blockCopyFlavours(source.Flavours())
	if len(flavours) == 0 {
		return nil, false
	}
	return blockcopy.Labeled(blockcopy.Fixed(flavours, ""), e.blockCopyLabel(l)), true
}

// blockCopyLabel names the block a whole-block copy is about, so the toast
// matches what the selection looks like.
func (e *Editor) blockCopyLabel(l *leaf) string {
	switch e.blockCapKind(l) {
	case blockKindImage:
		return i18n.CommonCopiedImage()
	case blockKindTable:
		return i18n.CommonCopiedTable()
	case blockKindCode:
		return i18n.CommonCopiedCode()
	}
	return i18n.CommonCopiedText()
}

// blockCopyFlavours is the one adapter between the framework's clipboard
// vocabulary and the copy package's. The MIME is the identity both layers
// spell the same way; a CopySource offers text, so its bytes become the
// flavour's text unchanged.
func blockCopyFlavours(in []blockcaps.Flavour) []blockcopy.Flavour {
	out := make([]blockcopy.Flavour, 0, len(in))
	for _, f := range in {
		kind, ok := blockCopyKind(f.MIME)
		if !ok {
			continue
		}
		out = append(out, blockcopy.Flavour{Kind: kind, MIME: f.MIME, Text: string(f.Data)})
	}
	return out
}

// blockCopyKind is the app layer's name for a MIME the framework produces. A
// MIME with no kind is dropped rather than guessed at.
func blockCopyKind(mime string) (blockcopy.Kind, bool) {
	switch mime {
	case blockcaps.MIMEText:
		return blockcopy.Plain, true
	case blockcaps.MIMEMarkdown:
		return blockcopy.Markdown, true
	case blockcaps.MIMEHTML:
		return blockcopy.RichText, true
	}
	return 0, false
}

func (e *Editor) copyContext() blockcopy.CopyContext {
	ctx := blockcopy.DefaultContext()
	ctx.AbsolutePath = func(rel string) string {
		if rel == "" {
			return ""
		}
		if filepath.IsAbs(rel) {
			return rel
		}
		base := e.opts.BaseDir
		if base == "" {
			base = e.opts.AssetRoot
		}
		if base == "" {
			return ""
		}
		return filepath.Join(base, filepath.FromSlash(rel))
	}
	return ctx
}

// selectedImageBlock is the picture a press on the picture itself selected:
// blockSelected marks it without opening its Markdown source, so Copy must ask
// the painted hit rather than the source text.
func (e *Editor) selectedImageBlock() (imageHit, bool) {
	if e == nil || !e.selectedBlockSet {
		return imageHit{}, false
	}
	for i := len(e.imageHits) - 1; i >= 0; i-- {
		hit := e.imageHits[i]
		if hit.obj == nil || hit.leaf == nil || !hit.obj.block {
			continue
		}
		if hit.leaf.lineStart != e.selectedBlockLine || hit.obj.imageSource.From < 0 {
			continue
		}
		return hit, true
	}
	return imageHit{}, false
}

func (e *Editor) imageCopyable(hit imageHit) blockcopy.Copyable {
	obj := hit.obj
	path := e.absoluteImagePath(obj.imagePath)
	markdown := ""
	if src := e.Source(); obj.imageSource.From >= 0 && obj.imageSource.To > obj.imageSource.From && obj.imageSource.To <= len(src) {
		// The block's own source is the exact Markdown the note reads back:
		// ![alt](path), ![[embed]], or an HTML image.
		markdown = src[obj.imageSource.From:obj.imageSource.To]
	}
	block := blockcopy.ImageBlock{
		Path:     path,
		Rel:      e.imageCopyTarget(path),
		Alt:      obj.alt,
		Bytes:    e.readImageBytes(path),
		Markdown: markdown,
	}
	return blockcopy.Labeled(block, i18n.CommonCopiedImage())
}

// imageCopyObject is the path-only copy the image preview and the image
// document use, where there is no block source to read. Its Markdown stays the
// Obsidian-compatible internal embed the app writes elsewhere.
func (e *Editor) imageCopyObject(path string) blockcopy.Copyable {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	target := e.imageCopyTarget(path)
	target = strings.ReplaceAll(target, "|", "\\|")
	target = strings.ReplaceAll(target, "]", "\\]")
	md := "![[" + target + "]]"
	// Rel stays empty: a preview may name a remote image, and a FileURL must
	// not point at a local file that does not exist.
	return blockcopy.Labeled(blockcopy.ImageBlock{
		Path:      e.absoluteImagePath(path),
		Alt:       "",
		Bytes:     e.readImageBytes(path),
		Wiki:      true,
		Markdown:  md,
		PlainText: md,
	}, i18n.CommonCopiedImage())
}

// imageCopyTarget names the picture the way the document links it: the path
// under the asset root, or the bare filename outside it.
func (e *Editor) imageCopyTarget(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	target := filepath.Base(path)
	if root := strings.TrimSpace(e.opts.AssetRoot); root != "" {
		if rel, err := filepath.Rel(root, path); err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			target = filepath.ToSlash(rel)
		}
	}
	return target
}

func (e *Editor) absoluteImagePath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" || strings.Contains(path, "://") || strings.HasPrefix(path, "data:") {
		return ""
	}
	if filepath.IsAbs(path) {
		return path
	}
	base := e.opts.BaseDir
	if base == "" {
		base = e.opts.AssetRoot
	}
	if base == "" {
		return ""
	}
	return filepath.Join(base, filepath.FromSlash(path))
}

// readImageBytes reads the stored source, not the resized display bitmap, so a
// copied picture keeps its resolution. A missing file only costs the image
// flavour; the Markdown and path still copy.
func (e *Editor) readImageBytes(path string) []byte {
	if path == "" || !filepath.IsAbs(path) {
		return nil
	}
	var (
		data []byte
		err  error
	)
	if e.opts.ImageLocalFiles != nil {
		data, err = e.opts.ImageLocalFiles.ReadFile(path)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return nil
	}
	return data
}

func (e *Editor) tableCopyable() (blockcopy.Copyable, bool) {
	parts := e.selectionParts()
	if len(parts) != 1 || parts[0].structure == nil {
		return nil, false
	}
	structure := parts[0].structure
	table := e.tableByLineStart(structure.lineStart)
	reg := e.tableRegisterForSelection(table, structure)
	if reg == nil || !reg.Region() {
		return nil, false
	}
	rows, header := reg.Rows(), false
	if structure.axis == tableWhole {
		rows, header = reg.RowsWithHeader(), true
	}
	return blockcopy.Labeled(blockcopy.TableBlock{
		Rows: rows, Header: header,
		HTML:         tableui.ClipboardHTML(*reg),
		MarkdownText: reg.Markdown(),
	}, i18n.CommonCopiedTable()), true
}

func (e *Editor) codeCopyable() (blockcopy.CodeBlock, bool) {
	leaf := e.selectedWholeCode()
	if leaf == nil {
		return blockcopy.CodeBlock{}, false
	}
	return blockcopy.CodeBlock{Lang: leaf.language(), Code: e.codeText(leaf)}, true
}

// selectedWholeCode reports a fence the selection covers whole: picked by its
// block handle, or all of its source selected by hand.
func (e *Editor) selectedWholeCode() *leaf {
	if e.selectedBlockSet {
		if leaf := e.leafAtLineStart(e.selectedBlockLine); leaf != nil && leaf.kind == kCode {
			return leaf
		}
	}
	ranges := e.SelectionRanges()
	if len(ranges) != 1 {
		return nil
	}
	r := ranges[0]
	leaf := e.leafAtLineStart(r.Start)
	if leaf == nil || leaf.kind != kCode {
		return nil
	}
	end := blockEnd(e.Source(), leaf)
	if r.Start <= leaf.lineStart && r.End >= end && r.End <= end+2 {
		return leaf
	}
	return nil
}

// textCopyable is the ordinary passage: the selection's Markdown, and the HTML
// the parser renders from it. A mixed selection that includes a table region
// takes the richer HTML of that region.
func (e *Editor) textCopyable() blockcopy.TextBlock {
	md := e.SelectedText()
	if md == "" {
		return blockcopy.TextBlock{}
	}
	html := syntax.ParseIncrementalSource(md).HTML()
	parts := e.selectionParts()
	var htmlParts []string
	hasStructure := false
	for _, part := range parts {
		if part.structure == nil {
			htmlParts = append(htmlParts, syntax.ParseIncrementalSource(e.Source()[part.source.Start:part.source.End]).HTML())
			continue
		}
		t := e.tableByLineStart(part.structure.lineStart)
		reg := e.tableRegisterForSelection(t, part.structure)
		if reg == nil || !reg.Region() || part.structure.axis == tableWhole {
			htmlParts = append(htmlParts, syntax.ParseIncrementalSource(e.Source()[part.source.Start:part.source.End]).HTML())
			continue
		}
		// Markdown uses the rectangle's first row as its header. HTML keeps
		// source table header semantics through the register's sourceHeader.
		htmlParts = append(htmlParts, tableui.ClipboardHTML(*reg))
		hasStructure = true
	}
	if hasStructure {
		html = strings.Join(htmlParts, "\n")
	}
	return blockcopy.TextBlock{Source: md, HTML: html}
}

type editorClipboard struct{ e *Editor }

func (c editorClipboard) Write(flavours []blockcopy.Flavour) error {
	c.e.writeClipboardData(c.e.clipboardData(flavours))
	return nil
}

// clipboardData maps portable flavours to the toolkit's formats. The
// rectangle payload is the editor's own paste shape, added here because it is
// not one of the representations the copy abstraction promises.
func (e *Editor) clipboardData(flavours []blockcopy.Flavour) transfer.Data {
	seen := map[transfer.Format]bool{}
	reps := make([]transfer.Representation, 0, len(flavours)+1)
	add := func(format transfer.Format, b []byte) {
		if format == "" || seen[format] {
			return
		}
		seen[format] = true
		reps = append(reps, transfer.Bytes(format, b))
	}
	for _, f := range flavours {
		switch f.Kind {
		case blockcopy.Plain:
			add(transfer.Text, []byte(f.Text))
		case blockcopy.Markdown:
			add(transfer.Markdown, []byte(f.Text))
		case blockcopy.RichText:
			add(transfer.HTML, []byte(f.Text))
		case blockcopy.TSV:
			add(transfer.Format(f.MIME), []byte(f.Text))
		case blockcopy.Image:
			add(transfer.PNG, f.Bytes)
		case blockcopy.FileURL:
			data, err := transfer.FileData(f.Path)
			if err != nil {
				continue
			}
			items := data.Items()
			if len(items) == 0 {
				continue
			}
			for _, format := range items[0].Formats() {
				if b, err := items[0].Read(format); err == nil {
					add(format, b)
				}
			}
		}
	}
	if e.block != nil {
		add(rectangleClipboardFormat, encodeRectangleClipboard(e.copyBlockRows()))
	}
	return transfer.New(transfer.NewItem(reps...))
}

func (e *Editor) writeClipboardData(data transfer.Data) {
	if e.opts.WriteClipboard != nil {
		e.opts.WriteClipboard(data)
		return
	}
	e.services.WriteClipboardData(data)
}

// copyImageObjectAs narrows the path-only image copy to one flavour, as the
// image context menu's "Copy as Markdown" does.
func (e *Editor) copyImageObjectAs(path string, kind blockcopy.Kind) bool {
	c := e.imageCopyObject(path)
	if c == nil {
		return false
	}
	flavours := blockcopy.Narrow(c.Flavours(e.copyContext()), kind)
	if len(flavours) == 0 {
		return false
	}
	return e.writeCopyable(blockcopy.Fixed(flavours, c.CopyLabel()))
}
