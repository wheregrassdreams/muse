package noteeditor

import (
	layoutindex "github.com/wheregrassdreams/tarn/editor/core/text/layout"
	editorui "github.com/wheregrassdreams/tarn/internal/editor"
	hosting "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
)

// editorSurfaceAdapter binds the reusable editor widget to the note editor's
// feature-owned command ports. The widget stays independent of noteeditor and
// the surface does not expose MyGo-specific value types.
type editorSurfaceAdapter struct {
	*editorui.Editor
}

var (
	_ hosting.Content      = (*editorSurfaceAdapter)(nil)
	_ DocumentOpenCommands = (*editorSurfaceAdapter)(nil)
	_ InitialCaretCommands = (*editorSurfaceAdapter)(nil)
	_ FocusCommands        = (*editorSurfaceAdapter)(nil)
	_ ModalCommands        = (*editorSurfaceAdapter)(nil)
	_ NavigationCommands   = (*editorSurfaceAdapter)(nil)
	_ PlaceCommands        = (*editorSurfaceAdapter)(nil)
	_ SearchCommands       = (*editorSurfaceAdapter)(nil)
	_ ClipboardCommands    = (*editorSurfaceAdapter)(nil)
	_ FormattingCommands   = (*editorSurfaceAdapter)(nil)
	_ PresentationCommands = (*editorSurfaceAdapter)(nil)
)

// NewEditorSurface adapts the reusable editor widget to noteeditor's feature
// command ports without exposing renderer-specific types through App.
func NewEditorSurface(editor *editorui.Editor) hosting.Content {
	return &editorSurfaceAdapter{Editor: editor}
}

// Render paints one pane frame: the editor's document view followed by the
// editor-owned page chrome. Render is the shell's hosting.Content adapter
// method; the editor core no longer implements the hosting contract.
func (e *editorSurfaceAdapter) Render() {
	if e == nil || e.Editor == nil {
		return
	}
	e.Editor.View()
	e.Editor.DrawPageChrome()
}

// Close releases the pane surface through the editor core's Dispose.
func (e *editorSurfaceAdapter) Close() {
	if e == nil || e.Editor == nil {
		return
	}
	e.Editor.Dispose()
}

func (e *editorSurfaceAdapter) ResetForDocumentOpen() {
	e.Editor.ResetForDocumentOpen()
}

func (e *editorSurfaceAdapter) InitialCaretOffsetAt(sourceOffset int) int {
	return e.Editor.InitialCaretOffsetAt(sourceOffset)
}

func (e *editorSurfaceAdapter) SelectionRange() TextRange {
	r := e.Editor.SelectionRange()
	return TextRange{Start: r.Start, End: r.End}
}

func (e *editorSurfaceAdapter) NavigateToOffset(offset int) {
	e.Editor.NavigateToOffset(offset, layoutindex.PageJumpNearest)
}

func (e *editorSurfaceAdapter) RestorePosition(caret int, scroll float32) bool {
	return e.Editor.RestorePosition(caret, scroll)
}

func (e *editorSurfaceAdapter) Place() Place {
	place := e.Editor.Place()
	return Place{
		Caret:      place.Caret,
		Selection:  TextRange{Start: place.Selection.Start, End: place.Selection.End},
		Scroll:     place.Scroll,
		Horizontal: blockScrollsFromEditor(place.Horizontal),
		Folds:      textRangesFromEditor(place.Folds),
		Mode:       place.Mode,
	}
}

func (e *editorSurfaceAdapter) RestorePlace(place Place) bool {
	return e.Editor.RestorePlace(editorui.Place{
		Caret:      place.Caret,
		Selection:  editorui.TextRange{Start: place.Selection.Start, End: place.Selection.End},
		Scroll:     place.Scroll,
		Horizontal: blockScrollsToEditor(place.Horizontal),
		Folds:      textRangesToEditor(place.Folds),
		Mode:       place.Mode,
	})
}

func blockScrollsFromEditor(items []editorui.BlockScroll) []BlockScroll {
	result := make([]BlockScroll, len(items))
	for i, item := range items {
		result[i] = BlockScroll{Offset: item.Offset, X: item.X}
	}
	return result
}

func blockScrollsToEditor(items []BlockScroll) []editorui.BlockScroll {
	result := make([]editorui.BlockScroll, len(items))
	for i, item := range items {
		result[i] = editorui.BlockScroll{Offset: item.Offset, X: item.X}
	}
	return result
}

func textRangesFromEditor(items []editorui.TextRange) []TextRange {
	result := make([]TextRange, len(items))
	for i, item := range items {
		result[i] = TextRange{Start: item.Start, End: item.End}
	}
	return result
}

func textRangesToEditor(items []TextRange) []editorui.TextRange {
	result := make([]editorui.TextRange, len(items))
	for i, item := range items {
		result[i] = editorui.TextRange{Start: item.Start, End: item.End}
	}
	return result
}

func (e *editorSurfaceAdapter) Headings() []Heading {
	items := e.Editor.Headings()
	result := make([]Heading, len(items))
	for i, item := range items {
		result[i] = Heading{Level: item.Level, Text: item.Text, Offset: item.Offset}
	}
	return result
}

func (e *editorSurfaceAdapter) SetHighlights(ranges []TextRange, current int) {
	converted := make([]editorui.Range, len(ranges))
	for i, item := range ranges {
		converted[i] = editorui.Range{Start: item.Start, End: item.End}
	}
	e.Editor.SetHighlights(converted, current)
}

func (e *editorSurfaceAdapter) Configure(settings PresentationSettings) {
	options := e.Editor.Options()
	options.Header = settings.Header
	options.FontSize = settings.FontSize
	options.LineHeight = settings.LineHeight
	options.Font = settings.Font
	options.MonoFont = settings.MonoFont
	options.DisableSmartTypography = settings.DisableSmartTypography
	options.HeadingMarkerReveal = settings.HeadingMarkerReveal
	options.VimBlockWalk = editorui.VimBlockWalkFromString(settings.VimBlockWalk)
	options.Wikilinks = settings.Wikilinks
	options.CursorFade = settings.CursorFade
	options.SmoothCursor = settings.SmoothCursor
	options.HideMouseCursor = settings.HideMouseCursor
	options.SmoothPageJumps = settings.SmoothPageJumps
	options.SearchMatchPulse = settings.SearchMatchPulse
	options.VimYankFlash = settings.VimYankFlash
	options.TopInset = settings.TopInset
	options.HeaderHeight = settings.HeaderHeight
	options.HideFrontmatter = settings.HideFrontmatter
	options.BaseDir = settings.BaseDir
	options.AssetRoot = settings.AssetRoot
	options.CurrentPath = settings.CurrentPath
	options.Code = settings.Code
	options.LinkRevision = settings.LinkRevision
	options.LinkContext = settings.LinkContext
	if settings.Text != nil {
		options.Text = *settings.Text
	}
	e.Editor.SetOptions(options)
}

func (e *editorSurfaceAdapter) Settings() PresentationSettings {
	options := e.Editor.Options()
	text := options.Text
	return PresentationSettings{
		Header:   options.Header,
		FontSize: options.FontSize, LineHeight: options.LineHeight,
		Font: options.Font, MonoFont: options.MonoFont,
		DisableSmartTypography: options.DisableSmartTypography,
		HeadingMarkerReveal:    options.HeadingMarkerReveal,
		VimBlockWalk:           options.VimBlockWalk.String(),
		Wikilinks:              options.Wikilinks,
		CursorFade:             options.CursorFade, SmoothCursor: options.SmoothCursor,
		HideMouseCursor: options.HideMouseCursor, SmoothPageJumps: options.SmoothPageJumps,
		SearchMatchPulse: options.SearchMatchPulse, VimYankFlash: options.VimYankFlash,
		TopInset: options.TopInset, HeaderHeight: options.HeaderHeight,
		HideFrontmatter: options.HideFrontmatter,
		BaseDir:         options.BaseDir, AssetRoot: options.AssetRoot,
		CurrentPath: options.CurrentPath, Code: options.Code,
		LinkRevision: options.LinkRevision, LinkContext: options.LinkContext,
		Text: &text,
	}
}

func (e *editorSurfaceAdapter) MemorySnapshot() MemorySnapshot {
	snapshot := e.Editor.MemorySnapshot()
	return MemorySnapshot{
		SourceBytes: snapshot.SourceBytes, Leaves: snapshot.Leaves,
		VirtualLayout: snapshot.VirtualLayout, ImageCandidateLeaves: snapshot.ImageCandidateLeaves,
		ImageAssetViews: snapshot.ImageAssetViews, ImageAssets: snapshot.ImageAssets,
		LoadedImageAssets: snapshot.LoadedImageAssets, ImagePixelBytes: snapshot.ImagePixelBytes,
	}
}
