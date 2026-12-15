package shell

import (
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/i18n"
	editorui "github.com/wheregrassdreams/tarn/internal/editor"
	"github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
	explorer "github.com/wheregrassdreams/tarn/internal/shell/features/explorer"
	outlineui "github.com/wheregrassdreams/tarn/internal/shell/features/outline"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/noteeditor"
	"github.com/wheregrassdreams/tarn/internal/shell/window"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
	vaultfiles "github.com/wheregrassdreams/tarn/vault/files"
	"github.com/wheregrassdreams/tarn/workspace"
)

// editorOptions is the presentation of the document the focused pane holds.
// A surface stacked over that pane — an image document — is not this
// document's presentation and cannot change it.
func (a *App) editorOptions() editorui.Options {
	path, source := "", ""
	if commands := a.noteEditor(); commands != nil {
		snapshot := commands.Snapshot()
		path, source = snapshot.Path, snapshot.Source
	}
	return a.editorOptionsFor(path, source)
}

// editorOptionsFor is editorOptions for a named document. Opening a pane uses
// it with the note that pane will hold, so a background tab is not configured
// from the document that happened to be focused.
func (a *App) editorOptionsFor(path, source string) editorui.Options {
	options := editorui.Options{
		MaxWidth: appearance.MainColumn, PadX: appearance.MainGutter,
		MainRadius:              appearance.ConcentricRadius(appearance.CardRadius, appearance.CardBorderWidth),
		PreserveTypedLineBreaks: true,
		Placeholder:             i18n.DocumentStartWriting(),
		Label:                   i18n.DocumentDefaultLabel(),
		Text:                    editorTextProvider(),
		SourceFilter:            surface.SourceFilter{},
		FileKindResolver:        surface.FileKinds{},
		SuggestionRanker:        surface.SuggestionRanker{},
		ImageCacheStore:         a.storage.imageCache, ImageLocalFiles: a.storage.imageFiles,
		Invalidate: a.invalidate, OnLink: a.openLink, LinkNavigates: a.linkNavigates,
		ResolveImage:                a.resolveVaultImage,
		WikiLinkProvider:            surface.NewWikiLinkProvider(a.wikiLinkSuggestionDetails),
		LinkResolver:                surface.LinkResolver{TargetStateFunc: a.resolveWikiLinkStyle, ResolveEmbedFunc: a.resolveWikiEmbed},
		WikiLinkSuggestionThumbnail: a.wikiSuggestionThumbnail,
		WikiLinkCreateNote:          a.createWikiLinkNote,
		OnWikiLinkHover:             a.hoverWikiLinkAt,
		OnImagePreview:              a.openImagePreview,
		OutlineInSidebar:            func() bool { return a.panelOpen() && a.shellSurface() == window.SurfaceOutline },
		OpenOutlineInSidebar:        func() { a.selectPanel(window.SurfaceOutline) },
		OnDiagramPreview:            a.openMermaidPreview,
		OnTablePreview:              a.openTablePreview,
		OnCopied:                    a.notice,
		SaveImage:                   a.saveEditorImage,
		OnDropFiles:                 a.openDroppedDocuments,
		OnVaultItemDragOver: func() {
			if a.features.fileTree != nil {
				a.features.fileTree.SetDragOperationDisplay(explorer.DragOperationDisplay{Kind: explorer.DragOperationInsertIntoEditor})
			}
		},
	}
	// A saved font choice leads the document and code faces; a launch without
	// one leaves them empty so the theme's font keeps driving the editor.
	if a == nil || a.features.settings == nil {
		return options
	}
	runtime := a.features.settings.Runtime()
	if family := runtime.Font.Document.Family; family != "" {
		options.Font = editorFontFamily(runtime.Font)
	}
	if family := runtime.Font.Code.Family; family != "" {
		options.MonoFont = editorMonoFamily(runtime.Font)
	}
	// The heading weights ride in the options so a change is a real option
	// change, and the leaves laid out with the old weights are dropped instead
	// of the frame keeping them. The chosen weight is what H3 to H6 take, and
	// H1 and H2 one step above it, matching the shipped 700 and 600 when the
	// default 600 is selected.
	if weight := runtime.Font.Heading.Weight; weight > 0 {
		options.HeadingWeightH12, options.HeadingWeightH36 = min(weight+100, 900), weight
	}
	options.FontSize = float32(runtime.Appearance.FontSize)
	options.LineHeight = float32(runtime.Appearance.LineHeight)
	options.DisableSmartTypography = !runtime.Appearance.SmartTypography
	options.SmoothPageJumps = runtime.Appearance.SmoothPageJumps
	// The pointer's hidden state is transient, not the preference: the editor
	// element must only ask to hide it while typing is actually in progress.
	options.HideMouseCursor = a.cursor.hidden
	options.CursorFade = runtime.Editor.CursorFade
	options.SmoothCursor = runtime.Editor.SmoothCursor
	options.HeadingMarkerReveal = runtime.Editor.HeadingMarkerReveal
	options.VimBlockWalk = editorui.VimBlockWalkFromString(runtime.Editor.VimBlockWalk)
	options.Wikilinks = runtime.Editor.Wikilinks
	options.VimYankFlash = runtime.Editor.VimYankFlash
	options.SearchMatchPulse = runtime.Editor.SearchMatchPulse
	options.BaseDir, options.AssetRoot = a.docDirFor(path), a.root
	markdown := path != "" && (surface.FileKinds{}).IsMarkdownPath(path)
	if path != "" {
		options.CurrentPath = path
		if !markdown {
			options.Code = strings.TrimPrefix(filepath.Ext(path), ".")
		}
	}
	// Link styles are cached per target and per document context: a refresh
	// of the vault index must invalidate them, and a relative wiki target
	// resolves against the note that renders it.
	options.LinkRevision = a.editorLinkRevision()
	options.LinkContext = a.editorLinkContextFor(path)
	// The edge reads the setting every frame, not only when the pane is
	// made: toggling the header fade changes the open note at once, and
	// not only the notes opened after it.
	options.Edge = a.editorEdge
	if markdown && a.features.properties != nil {
		// The header and the metadata row belong to the shell's main area
		// now, so the editor body takes neither: only the frontmatter's own
		// visibility is the body's to know. It belongs to this document: its
		// own frontmatter and the source-mode preference. Nothing about
		// another surface can clear it.
		options.HideFrontmatter = !a.features.properties.IsSourceMode() && document.ValidFrontmatter(source)
	}
	return options
}

// editorBodySize is the note's own body size, the editor's lk.size: a hover
// preview continues the page's type instead of shrinking to a card's.
func (a *App) editorBodySize() float32 {
	if a == nil || a.features.settings == nil {
		return 15
	}
	if size := float32(a.features.settings.Runtime().Appearance.FontSize); size > 0 {
		return size
	}
	return 15
}

// editorBodyLineHeight is the body's line height, the editor's lk.lh, so a
// surface that continues the page's type keeps its leading.
func (a *App) editorBodyLineHeight() float32 {
	if a == nil || a.features.settings == nil {
		return 1.5
	}
	if line := float32(a.features.settings.Runtime().Appearance.LineHeight); line > 0 {
		return line
	}
	return 1.5
}

// noteEditor resolves the focused pane's feature-owned command port for use
// on the UI owner thread. The generic window manager remains the owner of the
// live handle and does not expose renderer state to App.
func (a *App) noteEditor() noteeditor.Commands {
	if a.windowing.viewing != nil {
		return a.noteEditorFor(a.windowing.viewing)
	}
	return a.noteEditorFor(a.windowing.focused)
}

// noteEditorFor resolves a window's editor: the pane its session shows, or the
// workspace's focused pane for the first window. A second window therefore
// reads, saves and styles its own document while the vault and tabs stay one.
func (a *App) noteEditorFor(session *window.Session) noteeditor.Commands {
	if a == nil || a.workspace.host == nil || a.windowing.windows == nil {
		return nil
	}
	pane := a.workspace.host.FocusedPane(a.workspace.activePane)
	if session != nil && session.Pane != "" {
		pane = session.Pane
	}
	handle := a.workspace.host.PaneHandle(pane)
	var commands noteeditor.Commands
	_ = noteeditor.WithCommands(a.windowing.windows, handle, func(value noteeditor.Commands) error {
		commands = value
		return nil
	})
	return commands
}

func (a *App) documentSnapshotFor(session *window.Session) noteeditor.EditorSnapshot {
	if commands := a.noteEditorFor(session); commands != nil {
		return commands.Snapshot()
	}
	return noteeditor.EditorSnapshot{}
}

func (a *App) documentSnapshot() noteeditor.EditorSnapshot {
	if commands := a.noteEditor(); commands != nil {
		return commands.Snapshot()
	}
	return noteeditor.EditorSnapshot{}
}

func (a *App) documentPath() string { return a.documentSnapshot().Path }

func (a *App) documentSource() string { return a.documentSnapshot().Source }

func (a *App) diskSource() string { return a.documentSnapshot().DiskSource }

func (a *App) docDir() string { return a.docDirFor(a.documentPath()) }

func (a *App) docDirFor(path string) string {
	if path != "" {
		return filepath.Dir(path)
	}
	return a.root
}

func (a *App) focusedPane() workspace.PaneID {
	if a == nil {
		return ""
	}
	if a.workspace.host != nil {
		return a.workspace.host.FocusedPane(a.workspace.activePane)
	}
	return a.workspace.activePane
}

func (a *App) configureActiveNote(_ int) {
	if a == nil || a.features.settings == nil {
		return
	}
	commands := a.noteEditor()
	if commands == nil {
		return
	}
	snapshot := commands.Snapshot()
	settings := a.editorOptionsFor(snapshot.Path, snapshot.Source)
	current := commands.PresentationCommands().Settings()
	if modal := commands.ModalCommands(); modal != nil {
		modal.SetKeymap(a.features.settings.Runtime().Editor.Keymap)
	}
	current.FontSize, current.LineHeight = settings.FontSize, settings.LineHeight
	current.Font, current.MonoFont = settings.Font, settings.MonoFont
	current.DisableSmartTypography = settings.DisableSmartTypography
	current.HeadingMarkerReveal, current.VimBlockWalk = settings.HeadingMarkerReveal, settings.VimBlockWalk.String()
	current.Wikilinks = settings.Wikilinks
	current.CursorFade, current.SmoothCursor, current.HideMouseCursor = settings.CursorFade, settings.SmoothCursor, settings.HideMouseCursor
	current.SmoothPageJumps, current.SearchMatchPulse, current.VimYankFlash = settings.SmoothPageJumps, settings.SearchMatchPulse, settings.VimYankFlash
	current.BaseDir, current.AssetRoot, current.CurrentPath, current.Code = settings.BaseDir, settings.AssetRoot, settings.CurrentPath, settings.Code
	current.HideFrontmatter = settings.HideFrontmatter
	current.LinkRevision, current.LinkContext = settings.LinkRevision, settings.LinkContext
	text := settings.Text
	current.Text = &text
	commands.PresentationCommands().Configure(current)
}

// editorLinkRevision identifies the vault index snapshot link styles were
// resolved against. A stale revision would keep a deleted target looking like
// a working link until something else forced a reconfiguration.
func (a *App) editorLinkRevision() uint64 {
	if a == nil {
		return 0
	}
	return a.workspace.vaultSnapshot.IndexRevision
}

// editorLinkContext identifies the note that relative wiki targets resolve
// from, so switching documents re-resolves them even when the index did not
// move.
func (a *App) editorLinkContext() string { return a.editorLinkContextFor(a.documentPath()) }

func (a *App) editorLinkContextFor(path string) string {
	if a == nil {
		return ""
	}
	root := a.root
	if root == "" {
		root = a.workspace.vaultSnapshot.Root
	}
	return filepath.Clean(root) + "\x00" + filepath.Clean(path)
}

// hideMouseCursorPreference reports whether the user asked for the pointer to
// hide while typing. The transient hidden state lives in cursor.hidden.
func (a *App) hideMouseCursorPreference() bool {
	if a == nil || a.features.settings == nil {
		return false
	}
	return a.features.settings.Runtime().Editor.HideMouseCursor
}

func (a *App) saveEditorImage(data []byte, ext string) (string, error) {
	if a == nil {
		return "", errors.New("editor image owner is unavailable")
	}
	if ext == "" {
		ext = ".png"
	}
	directory := a.docDir()
	if directory == "" {
		if a.storage.temporaryImages == nil {
			return "", errors.New("temporary image store is unavailable")
		}
		path, err := a.storage.temporaryImages.SaveTemporaryImage(data, ext)
		return filepath.ToSlash(path), err
	}
	root := a.root
	useCases := a.vaultFileUseCases()
	if _, ok := a.vaultRelativePath(directory); !ok {
		root = directory
		useCases = vaultfiles.NewFileUseCases(root, a.storage.fileOperations, nil)
	}
	path, err := useCases.CreateAttachment(vaultfiles.CreateAttachmentCommand{
		Directory: filepath.Join(directory, "assets"),
		Name:      "image-" + time.Now().Format("20060102-150405.000000000"),
		Extension: ext,
		Content:   data,
	})
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(directory, path)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(relative), nil
}

// outlineView adapts the editor's heading projection to the Outline feature
// and routes its typed selection action back through editor navigation.
func (a *App) outlineView() {
	if a == nil || a.noteEditor() == nil {
		return
	}
	navigation := a.noteEditor().NavigationCommands()
	parsed := navigation.Headings()
	headings := make([]outlineui.Heading, 0, len(parsed))
	for _, heading := range parsed {
		headings = append(headings, outlineui.Heading{Level: heading.Level, Text: heading.Text, Offset: heading.Offset})
	}
	a.features.outline.RenderSnapshot(outlineui.OutlineSnapshot{Headings: headings, Caret: navigation.Caret()}, func(action outlineui.Action) {
		if action.Kind != outlineui.SelectHeading {
			return
		}
		navigation.NavigateToOffset(action.Offset)
		a.noteEditor().FocusCommands().Focus()
	})
}
