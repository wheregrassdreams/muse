package shell

import (
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/document"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	markdownsyntax "github.com/wheregrassdreams/tarn/editor/core/markdown/syntax"
	"github.com/wheregrassdreams/tarn/i18n"
	inlineui "github.com/wheregrassdreams/tarn/internal/editor/blocks/inline"
	backlinksui "github.com/wheregrassdreams/tarn/internal/shell/features/backlinks"
	"github.com/wheregrassdreams/tarn/internal/shell/features/linkpeek"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"github.com/wheregrassdreams/tarn/internal/ui/popup"
	applicationvault "github.com/wheregrassdreams/tarn/vault"

	hostingui "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	vaultfiles "github.com/wheregrassdreams/tarn/vault/files"
	vaultlinks "github.com/wheregrassdreams/tarn/vault/links"
)

func (a *App) indexedLink(target string) bool {
	if a == nil || a.workspace.vault == nil {
		return false
	}
	root := a.workspace.vaultSnapshot.Root
	current, err := filepath.Rel(root, a.documentPath())
	if err != nil {
		return false
	}
	if location, ok := a.workspace.vault.ResolveLink(filepath.ToSlash(current), target); ok {
		a.navigateIndexed(location.Path, location.Offset)
		return true
	}
	return false
}

func (a *App) openLinks() {
	if a == nil {
		return
	}
	session := a.workspace.vault
	if session == nil || !a.workspace.vaultSnapshot.Ready {
		a.pendingLinks = true
		return
	}
	if a.windowing.windows == nil {
		return
	}
	if a.windowing.windows.Contains(a.surfaces.backlinksHandle) {
		_ = a.windowing.windows.Focus(a.surfaces.backlinksHandle)
		return
	}
	a.surfaces.backlinksHandle = hostingui.Handle{}
	path := a.documentPath()
	if a.imageDocumentOpen() && a.imageDocumentPath() != "" {
		path = a.imageDocumentPath()
	}
	rel, err := filepath.Rel(a.workspace.vaultSnapshot.Root, path)
	if err != nil {
		return
	}
	if err := session.OpenLinks(filepath.ToSlash(rel)); err != nil {
		a.notice(i18n.VaultIndexBuildingShort())
		return
	}
	rel = filepath.ToSlash(rel)
	content := backlinksui.NewView(backlinksui.Ports{
		Data: func() backlinksui.Model {
			if a.workspace.vault != session {
				return backlinksui.Model{}
			}
			snapshot := session.Snapshot()
			return backlinksui.Model{
				Ready: snapshot.Ready, Busy: snapshot.LinksBusy,
				Incoming: session.BacklinkSources(rel), Outgoing: snapshot.Outgoing,
			}
		},
		// The preview reads the note the link is in, around the link itself:
		// the dialog shows why a note is listed, not only its name.
		Context: func(path string, offset int) backlinksui.Quote {
			if a.workspace.vault != session {
				return backlinksui.Quote{}
			}
			if doc, ok := session.Document(path); ok {
				return backlinksui.SnippetQuote(doc.Source, offset)
			}
			return backlinksui.Quote{}
		},
		OpenSource: func(path string, offset int) {
			if a.workspace.vault == session {
				a.navigateIndexed(path, offset)
			}
		},
		OpenTarget: func(target string) {
			if a.workspace.vault == session {
				a.indexedLink(target)
			}
		},
		OnClose: func() {
			_ = session.CloseLinks()
			if a.workspace.vault == session {
				a.workspace.vaultSnapshot = session.Snapshot()
			}
			a.surfaces.backlinksHandle = hostingui.Handle{}
			a.invalidate()
		},
	})
	handle, err := a.windowing.windows.Open(content, hostingui.Placement{Host: "main", Layer: hostingui.ModalOverlay})
	if err != nil {
		_ = session.CloseLinks()
		return
	}
	a.workspace.vaultSnapshot = session.Snapshot()
	a.surfaces.backlinksHandle = handle
	a.invalidate()
}

func (a *App) closeLinks() {
	if a == nil {
		return
	}
	if a.windowing.windows != nil && a.windowing.windows.Contains(a.surfaces.backlinksHandle) {
		_ = a.windowing.windows.Close(a.surfaces.backlinksHandle)
		return
	}
	if a.workspace.vault != nil {
		_ = a.workspace.vault.CloseLinks()
		a.workspace.vaultSnapshot = a.workspace.vault.Snapshot()
	}
}

// linkNavigation composes the application use case with the active vault's
// file-kind capability. It owns target policy; App only enacts its result.
func (a *App) linkNavigation() *applicationvault.LinkNavigation {
	return applicationvault.NewLinkNavigation(a.storage.fileOperations, a.storage.imageFiles)
}

func (a *App) linkPreviewPorts() linkpeek.Ports {
	return linkpeek.Ports{
		Suppressed: func() bool {
			return a.imagePreviewOpen() || a.tablePreviewOpen() || a.features.workspaceSearch.IsOpen()
		},
		ResolveImage: func(target string) (string, bool) {
			return a.linkNavigation().ResolveWikiImage(a.workspace.vault, a.documentPath(), target)
		},
		ResolveNote: func(target string) (linkpeek.NoteTarget, bool) {
			note, ok := a.linkNavigation().ResolveWikiPreview(a.workspace.vault, a.documentPath(), target)
			if !ok {
				return linkpeek.NoteTarget{}, false
			}
			return linkpeek.NoteTarget{Title: note.Title, Path: note.Path, Source: note.Source, Offset: note.Offset, Root: note.Root}, true
		},
		LoadImage: func(path string) *markdownui.ImageAsset {
			// The hover card draws a 280-DIP thumbnail; the shared display
			// density is all it can show, so the source's full plane never
			// reaches the GPU for a picture the card shrinks anyway.
			return markdownui.LoadImageAssetForDisplay(path, "", imagebitmap.TargetWidth(280), a.storage.imageFiles, a.storage.imageCache, nil, a.invalidate)
		},
		ResolveAnchor: a.resolvePreviewAnchor,
		// A preview is bounded by the editor's pane, not the window: it must not
		// sit over the sidebar, and the pane is also the room the above/below
		// choice counts.
		ContentPane: func() ui.Rect { return a.panelState.overlayPane },
		OpenNote: func(path string) {
			// The preview names the note vault-relative; a tab opens the
			// absolute file the vault resolves.
			if absolute, ok := a.absoluteVaultPath(path); ok {
				a.openNoteInTab(absolute)
			}
		},
		MarkdownOptions: func(note linkpeek.NoteTarget) markdownui.Options {
			const contentWidth float32 = 346
			return markdownui.Options{
				BodyFontSize: a.editorBodySize(), Padding: 0, ContentWidth: contentWidth,
				// The card draws its body in contentWidth DIPs; decode for that
				// box instead of the source's full plane.
				ImageTargetWidth: imagebitmap.TargetWidth(contentWidth),
				ImageCacheStore:  a.storage.imageCache, LocalFiles: a.storage.imageFiles,
				ResolveImage: func(src, base, root string) string {
					return a.linkNavigation().ResolveImageSource(a.workspace.vault, src, base, root, a.storage.imageFiles)
				},
				OnAsync: a.invalidate,
				OnImagePreview: func(src string) {
					base := filepath.Join(note.Root, filepath.Dir(note.Path))
					resolved := a.linkNavigation().ResolveImageSource(a.workspace.vault, src, base, note.Root, a.storage.imageFiles)
					if resolved != "" {
						a.openImagePreview(resolved)
					}
				},
			}
		},
	}
}

// hoverWikiLink opens a preview from a pointer position, for a host that has
// no link range at hand: the point becomes a document offset now, so the
// preview still follows the page afterwards.
func (a *App) hoverWikiLink(target string, x, y float32) {
	from := 0
	if e := a.noteEditor(); e != nil {
		if off := e.NavigationCommands().OffsetAt(x, y); off >= 0 {
			from = off
		}
	}
	a.hoverWikiLinkAt(target, from, from)
}

// hoverWikiLinkAt opens a preview on a link's document range. The range is
// the anchor; the screen rect is derived from it on every frame.
func (a *App) hoverWikiLinkAt(target string, from, to int) {
	if a == nil || a.surfaces.linkPreview == nil {
		return
	}
	target = strings.TrimSpace(target)
	anchor := popup.Anchor{}
	if target != "" {
		anchor = popup.Anchor{Note: a.previewAnchorNote(), From: from, To: to}
	}
	a.surfaces.linkPreview.Hover(target, anchor)
	a.invalidate()
}

// previewAnchorNote names the document a hover preview belongs to. A saved
// note is its path; a new one has none until its first save, and the pane that
// holds it is the only identity it has.
func (a *App) previewAnchorNote() string {
	if path := a.documentPath(); path != "" {
		return path
	}
	return "pane:" + string(a.focusedPane())
}

func (a *App) wikiLinkSuggestions(_ string) []string {
	suggestions := a.wikiLinkSuggestionDetails("")
	items := make([]string, len(suggestions))
	for i, suggestion := range suggestions {
		items[i] = suggestion.Target
	}
	return items
}

func (a *App) wikiLinkSuggestionDetails(_ string) []vaultlinks.Suggestion {
	if a == nil || a.workspace.vault == nil || !a.workspace.vaultSnapshot.Ready {
		return nil
	}
	return a.workspace.vault.WikiSuggestions()
}

// wikiSuggestionThumbnail is the picker's row-picture gate: only an image
// target asks the store, and it asks at the picker's own indicator edge. The
// target is vault-relative, so it is joined to the vault root before the
// store sees it.
func (a *App) wikiSuggestionThumbnail(target string, size float32) *ui.Bitmap {
	if a == nil || a.workspace.vaultSnapshot.Root == "" || !doctypes.IsImagePath(target) {
		return nil
	}
	path := target
	if !filepath.IsAbs(path) {
		path = filepath.Join(a.workspace.vaultSnapshot.Root, filepath.FromSlash(path))
	}
	return a.thumbnailForSize(path, size)
}

// createWikiLinkNote makes the note an empty link picker offers to create. A
// query with folders creates them under the vault root; the returned target is
// the file's actual vault-relative stem, so a collision suffix still links.
func (a *App) createWikiLinkNote(target string) (string, error) {
	if a == nil || a.workspace.vault == nil || !a.workspace.vaultSnapshot.Ready || a.workspace.vaultSnapshot.Root == "" {
		return "", errors.New("vault is not ready")
	}
	target = strings.TrimSpace(target)
	name := strings.TrimSuffix(target, ".md")
	directory := ""
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		directory, name = name[:i], name[i+1:]
	}
	if name == "" || name == "." || name == ".." {
		return "", errors.New("note name is empty")
	}
	source, err := document.NewNoteSource(time.Now())
	if err != nil {
		return "", err
	}
	dir := a.workspace.vaultSnapshot.Root
	if directory != "" {
		dir = filepath.Join(dir, filepath.FromSlash(directory))
	}
	path, err := a.vaultFileUseCases().CreateAttachment(vaultfiles.CreateAttachmentCommand{
		Directory: dir, Name: name, Extension: ".md", Content: []byte(source),
	})
	if err != nil {
		a.notice(i18n.CommonCreateFailed(err.Error()))
		return "", err
	}
	rel, err := filepath.Rel(a.workspace.vaultSnapshot.Root, path)
	if err != nil {
		return "", err
	}
	a.invalidate()
	return strings.TrimSuffix(filepath.ToSlash(rel), ".md"), nil
}

func (a *App) resolveWikiImageTarget(target string) string {
	return a.resolveWikiImageTargetFrom(a.documentPath(), target)
}

func (a *App) resolveWikiImageTargetFrom(currentPath, target string) string {
	path, _ := a.linkNavigation().ResolveWikiImage(a.workspace.vault, currentPath, target)
	return path
}

func (a *App) resolveVaultImage(src, base, root string) string {
	return a.linkNavigation().ResolveImageSource(a.workspace.vault, src, base, root, a.storage.imageFiles)
}

func (a *App) resolveWikiEmbed(currentPath, target string) (path, source string, ok bool) {
	embed, ok := a.linkNavigation().ResolveWikiEmbed(a.workspace.vault, currentPath, target)
	return embed.Path, embed.Source, ok
}

// resolvePreviewAnchor turns a preview's document anchor into the rect it
// covers this frame, through the editor's current layout. A note that is no
// longer the one on screen has no rect: the preview dismisses rather than
// keeping the place it opened at.
func (a *App) resolvePreviewAnchor(anchor popup.Anchor) (ui.Rect, bool) {
	if a == nil || a.home.visible || anchor.Note == "" || anchor.Note != a.previewAnchorNote() {
		return ui.Rect{}, false
	}
	e := a.noteEditor()
	if e == nil {
		return ui.Rect{}, false
	}
	return e.NavigationCommands().RangeRect(anchor.From, anchor.To)
}

func (a *App) resolveWikiLinkStyle(currentPath, target string) inlineui.LinkTargetState {
	if currentPath == "" {
		currentPath = a.documentPath()
	}
	switch a.linkNavigation().WikiLinkValidity(a.workspace.vault, currentPath, target) {
	case applicationvault.LinkValid:
		return inlineui.LinkTargetValid
	case applicationvault.LinkInvalid:
		return inlineui.LinkTargetInvalid
	default:
		return inlineui.LinkTargetUnknown
	}
}

// linkNavigates decides whether an ordinary press on a link follows it. It
// returns false when following would be a no-op that only steals the press:
// a link that resolves to the note being edited without a heading or block
// anchor (the bare self-reference), and a link that does not resolve at all.
// Such a press falls through to the editor's caret/selection path, so the
// reference can be selected and deleted like any other text. Anchored links
// keep navigating ([[Self#Heading]], [[Self^block]]), and every other target
// keeps the established ordinary-click-opens behavior.
func (a *App) linkNavigates(href string) bool {
	if a == nil || a.workspace.vault == nil {
		return true
	}
	destination := a.linkNavigation().ResolveClick(a.workspace.vault, a.documentPath(), href)
	switch destination.Kind {
	case applicationvault.LinkDestinationIgnored:
		return false
	case applicationvault.LinkDestinationNote:
		if destination.SelfReference() {
			// No document path means the destination cannot name another
			// document, so routing leaves the current note in place.
			return true
		}
		raw := strings.TrimSpace(strings.TrimPrefix(href, "wiki:"))
		if strings.ContainsAny(raw, "#^") {
			return true
		}
		root := a.root
		if root == "" {
			root = a.workspace.vaultSnapshot.Root
		}
		return !destination.FollowsCurrent(root, a.documentPath())
	default:
		return true
	}
}

// openLink opens a link Cmd-clicked in the document: a heading of the
// document by its anchor, a document of the workspace by its path, or a
// page in the browser.
func (a *App) openLink(href string) {
	if a == nil {
		return
	}
	a.routeLinkDestination(a.linkNavigation().ResolveClick(a.workspace.vault, a.documentPath(), href))
}

func (a *App) routeLinkDestination(destination applicationvault.LinkDestination) {
	// A pending target is the only destination that keeps the slot: routing
	// anything else means the index answered or the click moved elsewhere.
	if destination.ClearsPendingWiki() {
		a.pendingWiki = ""
	}
	switch destination.Kind {
	case applicationvault.LinkDestinationHeading:
		if a.noteEditor() == nil {
			return
		}
		slug := destination.Value
		for _, h := range a.noteEditor().NavigationCommands().Headings() {
			if markdownsyntax.HeadingSlug(h.Text) == strings.ToLower(slug) {
				a.noteEditor().NavigationCommands().NavigateToOffset(h.Offset)
				return
			}
		}
	case applicationvault.LinkDestinationPending:
		a.pendingWiki = destination.Value
	case applicationvault.LinkDestinationNote:
		a.navigateIndexed(destination.Path, destination.Offset)
	case applicationvault.LinkDestinationFile:
		a.requestOpen(destination.Path)
	case applicationvault.LinkDestinationImage:
		a.openImagePreview(destination.Path)
	case applicationvault.LinkDestinationExternal:
		a.launchExternal(destination.Value)
	}
}

func (a *App) launchExternal(target string) {
	if a.openExternal == nil {
		return
	}
	go func() {
		if err := a.openExternal(target); err != nil {
			mygo.RunOnMain(func() { a.notice(err.Error()) })
		}
	}()
}

// openWiki opens a `[[wiki link]]` by its target (see resolveWiki).
func (a *App) openWiki(target string) {
	a.surfaces.linkPreview.Clear()
	a.routeLinkDestination(a.linkNavigation().ResolveClick(a.workspace.vault, a.documentPath(), "wiki:"+target))
}
