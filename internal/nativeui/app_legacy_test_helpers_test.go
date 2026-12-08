package nativeui

// The integration tests in this package were written against the App-level
// document helpers that existed before the note pane became the owner of
// document identity and persistence. Production code now reaches that state
// through noteEditor() and the settings host. These helpers keep the tests'
// original vocabulary (load a source, ask whether it is dirty, name the open
// document) while routing every call through the current owners, so the
// assertions still exercise the shipped seams.

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/wheregrassdreams/tarn/document"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/internal/config"
	explorer "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/explorer"
	settingsui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/settings"
	commands "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/interactions/commands"
	"github.com/wheregrassdreams/tarn/platform"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
)

// loadDoc replaces the active document's source, keeping the path the test
// selected, and marks the result clean.
func (a *App) loadDoc(src string) {
	commands := a.noteEditor()
	if a == nil || commands == nil {
		return
	}
	_ = commands.Open(document.NewRecord(a.documentPath(), src, document.RevisionOf(src)), 0)
	a.homeVisible = false
	a.invalidate()
}

// openPathNow is the synchronous open the tests use: it routes through the
// same pane opener as workspace navigation.
func (a *App) openPathNow(path string) { a.requestOpen(path) }

// applyOpen puts a path and source into the active pane without reading disk,
// as the old test seam did before a workspace switch.
func (a *App) applyOpen(path, src string) {
	commands := a.noteEditor()
	if a == nil || commands == nil {
		return
	}
	_ = commands.Open(document.NewRecord(path, src, document.RevisionOf(src)), 0)
	a.homeVisible = false
	a.selectedPath = path
	a.invalidate()
}

// setDocumentPathForTest selects the document identity without touching the
// filesystem, matching the old test-only setter.
func setDocumentPathForTest(a *App, path string) {
	commands := a.noteEditor()
	if a == nil || commands == nil {
		return
	}
	_ = commands.Relocate(document.NewRecord(path, commands.Source(), document.RevisionOf(commands.Source())))
}

func (a *App) documentDirty() bool { return a.documentSnapshot().Dirty }

// docPath is the vault-relative display path of the open document; an image
// document owns the title while it is open.
func (a *App) docPath() string {
	if a == nil {
		return ""
	}
	path := a.documentPath()
	if a.imageDocumentOpen() {
		path = a.imageDocumentPath()
	}
	if path == "" {
		return ""
	}
	if a.root != "" {
		if rel, err := filepath.Rel(a.root, path); err == nil && rel != ".." && !filepath.IsAbs(rel) && !hasParentPrefix(rel) {
			return filepath.ToSlash(rel)
		}
	}
	return path
}

// displayName is the open document's title: the image's file name while an
// image document is open, otherwise the text document's file name.
func (a *App) displayName() string {
	if a == nil {
		return ""
	}
	if a.imageDocumentOpen() {
		return filepath.Base(a.imageDocumentPath())
	}
	if path := a.documentPath(); path != "" {
		return filepath.Base(path)
	}
	return ""
}

// children projects one vault directory the way the file tree does: hidden
// entries and non-image binaries are omitted, directories come first.
func (a *App) children(dir string) []string {
	if a == nil || a.vault == nil {
		return nil
	}
	return explorer.ProjectChildren(dir, a.catalogChildren(dir), doctypes.IsVisibleWorkspacePath)
}

// newAppWithDocumentPorts builds the headless app with the document store an
// untitled note needs in order to save through the dialog. The store is
// injected at construction so the initial pane owns it.
func newAppWithDocumentPorts(t *testing.T) *App {
	t.Helper()
	store := platform.NewDocumentStore(filepath.Join(t.TempDir(), "recovery"))
	a := NewWithDependencies(Dependencies{Documents: store, Recovery: store, History: store})
	a.homeVisible = false
	return a
}

// reconcileExternalNote applies a snapshot the filesystem watcher observed.
// The application document workflow owns the revision policy and the
// defer/merge/conflict outcome.
func (a *App) reconcileExternalNote(note document.Record) {
	if a == nil || a.noteEditor() == nil || note.Path == "" {
		return
	}
	_, _ = a.documentWorkflows().ReconcileExternal(note)
}

func hasParentPrefix(rel string) bool {
	return rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// closeVaultSessionNow detaches the active vault session the way a workspace
// switch does.
func (a *App) closeVaultSessionNow() {
	if a == nil || a.vault == nil {
		return
	}
	old := a.vault
	a.vault = nil
	a.vaultSnapshot = applicationvault.Snapshot{}
	a.directoryCatalog.CloseSession(old)
	_ = old.Close()
}

// focusPanel routes keyboard ownership to one workbench panel.
func (a *App) focusPanel(panel commands.PanelID) {
	if a == nil {
		return
	}
	a.focusedPanel = panel
}

func (a *App) loadEditorSettings() config.EditorSettings {
	if a.configRepository == nil {
		return config.DefaultEditorSettings()
	}
	settings, err := a.configRepository.LoadEditorSettings()
	if err != nil {
		return config.DefaultEditorSettings()
	}
	return config.NormalizeEditorSettings(settings)
}

func (a *App) loadNativePreferences() config.Preferences {
	if a.configRepository == nil {
		return config.DefaultPreferences()
	}
	preferences, err := a.configRepository.LoadPreferences()
	if err != nil {
		return config.DefaultPreferences()
	}
	return config.NormalizePreferences(preferences)
}

// applyNativePreferences re-reads persisted preferences into the settings
// host, which projects them to the shell and the active note.
func (a *App) applyNativePreferences(config.Preferences) {
	if a == nil || a.settingsPanel == nil {
		return
	}
	_ = a.settingsPanel.Load()
}

func (a *App) setEditorKeymap(keymap string) {
	a.settingsPanel.Dispatch(settingsui.Action{Kind: settingsui.KeymapChanged, Text: keymap})
	// The settings host persists the choice and asks the editor to adopt it;
	// tests that continue on the same frame set it on the live modal port too.
	if commands := a.noteEditor(); commands != nil && commands.ModalCommands() != nil {
		commands.ModalCommands().SetKeymap(keymap)
	}
}

func (a *App) setSmartTypography(enabled bool) {
	a.settingsPanel.Dispatch(settingsui.Action{Kind: settingsui.SmartTypographyChanged, Enabled: enabled})
}

func (a *App) setVimBlockWalk(walk string) {
	a.settingsPanel.Dispatch(settingsui.Action{Kind: settingsui.VimBlockWalkChanged, Text: walk})
}

func (a *App) setHeadingMarkerReveal(enabled bool) {
	a.settingsPanel.Dispatch(settingsui.Action{Kind: settingsui.HeadingMarkerRevealChanged, Enabled: enabled})
}

func (a *App) setCursorFade(enabled bool) {
	a.settingsPanel.Dispatch(settingsui.Action{Kind: settingsui.CursorFadeChanged, Enabled: enabled})
}

func (a *App) setSmoothCursor(enabled bool) {
	a.settingsPanel.Dispatch(settingsui.Action{Kind: settingsui.SmoothCursorChanged, Enabled: enabled})
}

func (a *App) setHideMouseCursor(enabled bool) {
	a.settingsPanel.Dispatch(settingsui.Action{Kind: settingsui.HideMouseCursorChanged, Enabled: enabled})
}

func (a *App) setSearchMatchPulse(enabled bool) {
	a.settingsPanel.Dispatch(settingsui.Action{Kind: settingsui.SearchMatchPulseChanged, Enabled: enabled})
}

func (a *App) setVimYankFlash(enabled bool) {
	a.settingsPanel.Dispatch(settingsui.Action{Kind: settingsui.VimYankFlashChanged, Enabled: enabled})
}

func (a *App) setThemeMode(theme settingsui.ThemeMode) {
	a.settingsPanel.Dispatch(settingsui.Action{Kind: settingsui.ThemeChanged, Theme: theme})
}

func (a *App) setAIEnabled(enabled bool) {
	a.settingsPanel.Dispatch(settingsui.Action{Kind: settingsui.AssistantEnabledChanged, Enabled: enabled})
}

func (a *App) themeMode() settingsui.ThemeMode {
	return a.settingsPanel.Runtime().Appearance.Theme
}

func (a *App) accentID() string {
	return a.settingsPanel.Runtime().Appearance.AccentID
}

func (a *App) dark() bool {
	return a.settingsPanel.Runtime().Appearance.Theme == settingsui.ThemeDark
}

func (a *App) aiEnabled() bool { return a.settingsPanel.Runtime().AIEnabled }

func (a *App) setHeaderFade(enabled bool) {
	a.settingsPanel.Dispatch(settingsui.Action{Kind: settingsui.HeaderFadeChanged, Enabled: enabled})
}

func (a *App) headerFade() bool { return a.settingsPanel.Runtime().Appearance.HeaderFade }

func (a *App) smoothPageJumps() bool { return a.settingsPanel.Runtime().Appearance.SmoothPageJumps }

// smartTypography reports the editor's effective preference: an unset value
// means enabled, which the settings host projects as DisableSmartTypography.
func (a *App) smartTypography() bool { return !a.editorOptions().DisableSmartTypography }

func (a *App) cursorFade() bool { return a.settingsPanel.Runtime().Editor.CursorFade }

func (a *App) smoothCursor() bool { return a.settingsPanel.Runtime().Editor.SmoothCursor }

func (a *App) hideMouseCursor() bool {
	return a.settingsPanel.Runtime().Editor.HideMouseCursor
}

func (a *App) vimBlockWalk() string {
	return a.settingsPanel.Runtime().Editor.VimBlockWalk
}

func (a *App) headingMarkerReveal() bool {
	return a.settingsPanel.Runtime().Editor.HeadingMarkerReveal
}

func (a *App) searchMatchPulse() bool {
	return a.settingsPanel.Runtime().Editor.SearchMatchPulse
}

func (a *App) vimYankFlash() bool {
	return a.settingsPanel.Runtime().Editor.VimYankFlash
}

const (
	themeSystem = settingsui.ThemeSystem
	themeLight  = settingsui.ThemeLight
	themeDark   = settingsui.ThemeDark
)
