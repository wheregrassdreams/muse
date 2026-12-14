package shell

import (
	"errors"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	applicationagent "github.com/wheregrassdreams/tarn/agent"
	"github.com/wheregrassdreams/tarn/config"
	"github.com/wheregrassdreams/tarn/i18n"
	agentui "github.com/wheregrassdreams/tarn/internal/shell/features/agent"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	mdoc "github.com/wheregrassdreams/tarn/markdown/render"

	"github.com/wheregrassdreams/tarn/internal/shell/features/settings"
)

// newAssistantHost is the NativeUI composition root for the agent feature.
// The Host receives feature ports; all App and workspace adaptation remains
// here at the root boundary.
func newAssistantHost(app *App) *agentui.Panel {
	if app == nil {
		return nil
	}
	assistantSettings := config.DefaultAssistantSettings()
	session := applicationagent.NewSession(assistantSettings, nil, applicationagent.Capabilities{
		Tools: applicationagent.Executor{Operations: applicationagent.DynamicWorkspaceOperations{
			Provider: assistantWorkspaceAdapter(app),
		}},
		Policy: applicationagent.DefaultToolPolicy{},
	})
	return agentui.NewPanel(agentui.PanelOptions{
		Session: session, Settings: assistantSettings,
		Ports: agentui.Ports{
			Icon: func() *ui.SVG { return componenticons.AI() },
			RenderMarkdown: func(source string, width float32) {
				doc := mdoc.Parse(source)
				markdownui.BlocksView(doc.Blocks, assistantMarkdownOptions(app, width))
			},
			OpenSettings: func() {
				app.features.settings.OpenAt(settings.AssistantSection)
				// The dialog is a host entry now: its opener must ask the
				// overlay scope for the pass that mounts it.
				app.refreshOverlays()
				app.invalidate()
			},
			OpenImageDocument: func(path string) { app.openImageDocument(path, true) },
			OpenDocument:      app.requestOpen,
			InsertAtStart:     app.insertAIContentAtStart,
			InsertAtEnd:       app.insertAIContent,
			SaveSettings: func(settings config.AssistantSettings) error {
				if app.storage.config == nil {
					return applicationagent.ErrUnavailable
				}
				return app.storage.config.SaveAssistantSettings(settings)
			},
			RunOnMain: mygo.RunOnMain,
			SetDefaultModel: func(model string) {
				app.onMain(func() {
					settings := app.agentState.host.Settings()
					if strings.TrimSpace(settings.Model) == "" {
						settings.Model = model
						app.agentState.host.SetSettings(settings)
						app.invalidate()
					}
				})
			},
			Notify: app.notice, Invalidate: app.invalidate,
		},
	})
}

func (a *App) saveAssistantSettings() error {
	if a == nil || a.agentState.host == nil {
		return applicationagent.ErrUnavailable
	}
	return a.agentState.host.SaveSettings()
}

func (a *App) insertAIContent(text string) {
	if a == nil || a.noteEditor() == nil {
		return
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	a.noteEditor().FormattingCommands().AppendBlock(text)
	a.notice(i18n.DocumentInserted())
	a.invalidate()
}

func (a *App) insertAIContentAtStart(text string) {
	if a == nil || a.noteEditor() == nil {
		return
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	a.noteEditor().FormattingCommands().PrependBlock(text)
	a.notice(i18n.DocumentInserted())
	a.invalidate()
}

func assistantMarkdownOptions(app *App, width float32) markdownui.Options {
	if app == nil {
		return markdownui.Options{}
	}
	return markdownui.Options{
		BodyFontSize: 12.5, SoftBreaksAsSpaces: true, ContentWidth: width,
		ImageTargetWidth: imagebitmap.TargetWidth(width),
		BaseDir:          app.docDir(), AssetRoot: app.root, LocalFiles: app.storage.imageFiles,
		ImageCacheStore: app.storage.imageCache, OnImagePreview: app.openImagePreview,
		Padding: 0, IndentStep: 14,
	}
}

// assistantWorkspaceAdapter binds the application-owned mutation workflow to
// the feature-owned typed workspace capability. UI work is limited to editor
// snapshot/edit access and the marshalled mutation event consumer.
func assistantWorkspaceAdapter(a *App) *agentui.WorkspaceAdapter {
	return agentui.NewWorkspaceAdapter(agentui.WorkspaceAdapterPorts{
		Current: func() (root, path, source string) {
			if a != nil {
				a.onMain(func() { root, path, source = a.root, a.documentPath(), a.documentSource() })
			}
			return
		},
		NewWorkspace: func(root string, current applicationagent.CurrentDocument) (applicationagent.WorkspacePort, error) {
			if a == nil || a.agentState.newWorkspace == nil {
				return nil, applicationagent.ErrUnavailable
			}
			return a.agentState.newWorkspace(root, current)
		},
		CurrentDocumentDirty: func() bool {
			dirty := false
			if a != nil {
				a.onMain(func() {
					if editor := a.noteEditor(); editor != nil {
						dirty = editor.Snapshot().Dirty
					}
				})
			}
			return dirty
		},
		DestinationRevision: a.agentState.mutations.DestinationRevision,
		SaveDocument:        a.agentState.mutations.SaveDocument,
		MoveDocument:        a.agentState.mutations.MoveDocument,
		TrashDocuments:      a.agentState.mutations.TrashDocuments,
		CreateFolder: func(root, path string) error {
			return a.agentState.mutations.CreateFolder(root, path)
		},
		ApplyCurrentDocument: func(source string) error {
			if a == nil {
				return applicationagent.ErrUnavailable
			}
			var err error
			a.onMain(func() {
				if editor := a.noteEditor(); editor == nil || editor.Snapshot().Path == "" && editor.Snapshot().Source == "" {
					err = errors.New("current document is empty")
					return
				} else {
					err = editor.ReplaceUser(source)
				}
			})
			return err
		},
	})
}

func (a *App) handleAgentWorkspaceMutation(mutation applicationagent.WorkspaceMutation) {
	if a == nil {
		return
	}
	a.onMain(func() {
		if a.storage.directoryCatalog != nil {
			// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
			a.storage.directoryCatalog.Invalidate()
		}
		if a.features.fileTree != nil {
			a.features.fileTree.InvalidateRows()
		}
		switch mutation.Kind {
		case applicationagent.WorkspaceDocumentMoved:
			// One remap serves both producers of a move: the agent and the
			// tree. It carries every tab whose document moved, picture or note.
			a.applyTreeMoves(mutation.Moves)
		case applicationagent.WorkspaceDocumentsTrashed:
			// A deleted document has nothing to show, so its tab closes rather
			// than keeping a path that no longer exists — the same outcome the
			// tree's own trash already produces before it moves the file.
			for _, path := range mutation.Trashed {
				a.closeTabsUnder(path)
				if pathAtOrInside(path, a.sidebar.selectedPath) {
					a.sidebar.selectedPath = ""
				}
			}
			if a.workspace.vault != nil {
				_ = a.workspace.vault.Refresh(mutation.Trashed...)
			}
		case applicationagent.WorkspaceFolderCreated:
			if a.workspace.vault != nil {
				_ = a.workspace.vault.Refresh(mutation.Path)
			}
		}
		a.invalidate()
	})
}
