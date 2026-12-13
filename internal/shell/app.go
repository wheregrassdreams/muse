// Package shell is Muse's fully native shell: MyGo draws the window, the
// icon rail, the context panel and the Markdown editor, with no webview and
// no frontend build.
//
// The layout is a 56px icon rail, one shared context panel (files / outline
// / search / AI) and the editor card, which shows the document as Typora
// does: one surface the user writes on, rendered as it reads.
package shell

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	mygoi18n "github.com/egoist/mygo/i18n"
	mygotransfer "github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/muse-editor/markdown/diagrams"
	editorsource "github.com/wheregrassdreams/muse-editor/markdown/source"
	markdownsyntax "github.com/wheregrassdreams/muse-editor/markdown/syntax"
	applicationagent "github.com/wheregrassdreams/tarn/agent"
	"github.com/wheregrassdreams/tarn/config"
	"github.com/wheregrassdreams/tarn/document"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/events"
	"github.com/wheregrassdreams/tarn/i18n"
	applicationdocuments "github.com/wheregrassdreams/tarn/internal/application/documents"
	library "github.com/wheregrassdreams/tarn/internal/application/library"
	applicationwindow "github.com/wheregrassdreams/tarn/internal/application/window"
	editorui "github.com/wheregrassdreams/tarn/internal/editor"
	inlineui "github.com/wheregrassdreams/tarn/internal/editor/blocks/inline"
	"github.com/wheregrassdreams/tarn/internal/exporter"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
	agentui "github.com/wheregrassdreams/tarn/internal/shell/features/agent"
	backlinksui "github.com/wheregrassdreams/tarn/internal/shell/features/backlinks"
	"github.com/wheregrassdreams/tarn/internal/shell/features/commandpalette"
	documentdialogs "github.com/wheregrassdreams/tarn/internal/shell/features/dialogs/document"
	dialogsui "github.com/wheregrassdreams/tarn/internal/shell/features/dialogs/export"
	filedialogs "github.com/wheregrassdreams/tarn/internal/shell/features/dialogs/files"
	explorer "github.com/wheregrassdreams/tarn/internal/shell/features/explorer"
	linkpreview "github.com/wheregrassdreams/tarn/internal/shell/features/linkpreview"
	naviconpicker "github.com/wheregrassdreams/tarn/internal/shell/features/naviconpicker"
	outlineui "github.com/wheregrassdreams/tarn/internal/shell/features/outline"
	propertypanel "github.com/wheregrassdreams/tarn/internal/shell/features/properties"
	quickopenui "github.com/wheregrassdreams/tarn/internal/shell/features/quickopen"
	findreplaceui "github.com/wheregrassdreams/tarn/internal/shell/features/search/findreplace"
	searchui "github.com/wheregrassdreams/tarn/internal/shell/features/search/workspace"
	"github.com/wheregrassdreams/tarn/internal/shell/features/sidebar"
	"github.com/wheregrassdreams/tarn/internal/shell/features/vaulthome"
	"github.com/wheregrassdreams/tarn/internal/shell/features/viewer"
	overlayhost "github.com/wheregrassdreams/tarn/internal/shell/overlay/host"
	"github.com/wheregrassdreams/tarn/internal/shell/sidebarhost"
	"github.com/wheregrassdreams/tarn/internal/shell/tabsstate"
	shellui "github.com/wheregrassdreams/tarn/internal/shell/workbench"
	commands "github.com/wheregrassdreams/tarn/internal/ui/commands"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/transfer"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	"github.com/wheregrassdreams/tarn/internal/ui/image/thumbnail"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"github.com/wheregrassdreams/tarn/internal/ui/popup"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/markdown/images"
	mdoc "github.com/wheregrassdreams/tarn/markdown/render"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	vaulticonapp "github.com/wheregrassdreams/tarn/vault/iconpreferences"

	workspaceui "github.com/wheregrassdreams/tarn/internal/shell/panes/workspace"
	hostingui "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	vaultfiles "github.com/wheregrassdreams/tarn/vault/files"
	vaultlinks "github.com/wheregrassdreams/tarn/vault/links"
	"github.com/wheregrassdreams/tarn/workspace"
)

// saveDialog is the NativeUI platform seam used by export integration tests.
// Production delegates to MyGo's system save panel.
var saveDialog = mygo.Dialog.Save
var openDialog = mygo.Dialog.Open

// App is the window's state: everything the view reads and the actions write.
type App struct {
	// sidebarRev rebuilds only the sidebar when its model changes; workspaceRev
	// does the same for the page/editor area.
	sidebarRev    *ui.Signal[uint64]
	workspaceRev  *ui.Signal[uint64]
	editorVisible *ui.Signal[bool]
	pageOverride  *shellui.PageKind
	// strips are the tab bars of the live windows: one retained strip per
	// window context, with its own scroll, hover, press and drag.
	strips     map[*ui.Context]*stripEntry
	tabsView   *tabsstate.Projection
	overlayRev *ui.Signal[uint64]
	// overlays is the first window's OverlayHost: one retained layer that
	// owns the stack, backdrop, Escape, focus and placement of its dialogs
	// and pickers. It is bound from the window's handler context after the
	// frame's layers are in place, so the overlay scope's own rebuilds
	// cannot take it down.
	overlays *overlayhost.Host
	// overlaySyncQueued says a handler pass is already queued to bind the
	// host and reconcile its entries with the feature state.
	overlaySyncQueued bool
	// navPickerRev is the picker's content revision: its virtualized rows
	// follow the scroll and the asynchronous results without remaking the
	// whole overlay layer.
	navPickerRev *ui.Signal[uint64]
	// navPickerPost is the picker window's Post, captured while its card is
	// built: its search completes on another goroutine, and the revision
	// write must reach the UI thread through the engine rather than rebuild
	// elements from that goroutine.
	navPickerPost             func(func())
	navPickerMu               sync.Mutex
	building                  bool
	assistantSettingsLocation string
	newWatcher                func(root string) (applicationvault.WatcherPort, error)
	// documents owns the document ports, application service and dispatcher.
	documents             documentPorts
	agentState            agentState
	vaultSearchReconciler applicationvault.SearchReconciler
	newVaultIndex         applicationvault.IndexFactory
	newVaultCatalog       applicationvault.CatalogFactory
	// noteProps caches the reconcile backend; it depends only on the
	// fileOperations port and the session registry, both app-lifetime.
	openExternal      func(string) error
	workspaceEvents   *events.Dispatcher[workspace.WorkspaceRestored]
	workspaceRestorer *workspace.Restorer
	dialogs           dialogState
	pendingLinks      bool
	pendingWiki       string
	indexedPath       string
	indexedOffset     int
	windowing         windowState
	workspace         workspaceState
	storage           storageState
	features          featureHosts
	// primary is the first window's session. It owns the state only the first
	// window has (its history today), so a window's state never lives in two
	// places. viewing stays nil for the first window: it follows the shared
	// workspace's active tab rather than a stored tab.
	// sessions are the extra windows, each a view of the shared workspace.
	// viewing is the session whose frame is being built; nil for the first
	// window, which follows the workspace's active tab.
	// noteOnlyMenuItems are the native File menu's commands a picture tab must
	// not offer: Save and Save As. They are kept as state holders so the menu
	// can hide and restore them as the shown document changes.
	noteOnlyMenuItems []*mygo.MenuItem
	noteMenuSynced    bool
	noteMenuAvailable bool
	// focusedSession is the session whose window has the keyboard; app-wide
	// commands (menus, shortcuts) act on its document. nil is the first window,
	// which the workspace's own focus already names.
	// openWindow is the toolkit seam that gives a session a window. Run
	// installs the shell's factory; the headless toolkit has no application
	// to open windows in, so the seam stays nil until then.
	// openToolWindow is the seam for a window that draws its own header and
	// close, as the font lab does. nil until Run installs the shell's factory.
	// windowService applies a window's focus, tab activation, split and pane
	// close to the shared workspace and keeps that window's session in step.
	// The app passes the session it wants updated; the service owns the
	// transitions and the single-pane policy.
	// paneDocuments is the persistence workflow of every live pane surface.
	// A pane's content creates it and that content's close releases it, so a
	// workflow never outlives the pane it saves.
	// surfaceState owns the hosted preview/overlay controllers and their handles.
	surfaces surfaceState
	// typeDisplay is the per-vault icon and label registry of the sidebar's
	// type rows; rename is the one row being renamed in place, nil when none
	// is.
	// renameState owns the entry point and the vault-wide type rename workflow.
	renameState renameState

	// commandpalette owns its transient query, selection, and open state.

	// placeRepository persists each vault's note places; placeRoot is the
	// vault whose cache is loaded, and places is that cache. Pending restores
	// are per pane so a startup restore can wait for several panes without one
	// overwriting another.
	placeRepository workspace.PlaceRepository
	placeRoot       string
	places          *workspace.PlaceCache
	placesDirty     bool
	placesDirtyAt   time.Time
	pendingRestores map[workspace.PaneID]historyRestore
	// home owns the collection overview's state.
	home homeState
	// library owns the collection-first sidebar projection.
	library libraryState
	// tabs owns the strip's scroll, reorder, press, hover, join, and the
	// preview card it shows.
	tabs tabsState
	// sidebar owns the panel's scroll, folded sections, tree drag and drop,
	// and the selected path.
	sidebar     sidebarState
	previewDocs map[string]*mdoc.Doc
	// panelState owns the context panel and page-layout state.
	panelState panelState

	// workspace
	// mainMu 在 headless 下把 onMain 和渲染帧串起来：没有窗口事件循环
	// 时 onMain 就地执行，后台 Agent 会与测试的帧同时改编辑器和 AI
	// 状态；有窗口时 onMain 本来就在帧的线程上，锁空转。
	mainMu sync.Mutex
	root   string

	// The active note pane is the sole owner of document identity, source,
	// line-ending policy, selection, and persistence state.

	// settings
	cursor cursorState

	// AI

	// outline rows

	// status line and blocking-dialog guard
	statusLine statusLine

	// inline rename dialog
}

// Dependencies are concrete persistence ports selected by the composition
// root. The presentation shell does not construct filesystem adapters.
type Dependencies struct {
	Configuration             config.Repository
	AssistantSettingsLocation string
	Workspace                 workspace.Repository
	WorkspaceEvents           *events.Dispatcher[workspace.WorkspaceRestored]
	Documents                 document.Repository
	DocumentExportWriter      exporter.Writer
	DocumentMetadata          document.MetadataReader
	Recovery                  document.RecoveryRepository
	History                   document.HistoryRepository
	DocumentEvents            *events.Dispatcher[document.DocumentSaved]
	VaultSearchReconciler     applicationvault.SearchReconciler
	NewVaultIndex             applicationvault.IndexFactory
	NewVaultCatalog           applicationvault.CatalogFactory
	FileOperations            vaultfiles.FileOperationPort
	RecentItems               *workspace.RecentItems
	NavIcons                  vaulticonapp.NavigationIconRepository
	Places                    workspace.PlaceRepository
	ImageCacheStore           images.CacheStore
	ImageLocalFiles           images.LocalFiles
	ThumbnailCache            thumbnail.CacheStore
	TemporaryImages           document.TemporaryImageStore
	NewWatcher                func(root string) (applicationvault.WatcherPort, error)
	NewAgentWorkspace         func(string, applicationagent.CurrentDocument) (applicationagent.WorkspacePort, error)
	OpenExternal              func(string) error
}

// New returns the app on an empty untitled document, with the panel on files.
func New() *App { return NewWithDependencies(Dependencies{}) }

// applyDependencies installs the injected capability ports shared by both
// assembly paths. The constructor starts from zero values, so replace=true
// assigns every field, including nil, and no stale capability can survive a
// rebuild. setDependencies keeps what it does not receive, so replace=false
// only assigns non-nil values.
func (a *App) applyDependencies(deps Dependencies, replace bool) {
	if a == nil {
		return
	}
	if replace || deps.Configuration != nil {
		a.storage.config = deps.Configuration
	}
	if replace || deps.AssistantSettingsLocation != "" {
		a.assistantSettingsLocation = deps.AssistantSettingsLocation
	}
	if replace || deps.NewWatcher != nil {
		a.newWatcher = deps.NewWatcher
	}
	if replace || deps.Documents != nil {
		a.documents.repository = deps.Documents
	}
	if replace || deps.Recovery != nil {
		a.documents.recovery = deps.Recovery
	}
	if replace || deps.History != nil {
		a.documents.history = deps.History
	}
	if replace || deps.DocumentExportWriter != nil {
		a.documents.exportWriter = deps.DocumentExportWriter
	}
	if replace || deps.DocumentMetadata != nil {
		a.documents.metadata = deps.DocumentMetadata
	}
	if replace || deps.DocumentEvents != nil {
		a.documents.events = deps.DocumentEvents
	}
	if replace || deps.VaultSearchReconciler != nil {
		a.vaultSearchReconciler = deps.VaultSearchReconciler
	}
	if replace || deps.NewVaultIndex != nil {
		a.newVaultIndex = deps.NewVaultIndex
	}
	if replace || deps.NewVaultCatalog != nil {
		a.newVaultCatalog = deps.NewVaultCatalog
	}
	if replace || deps.FileOperations != nil {
		a.storage.fileOperations = deps.FileOperations
	}
	if replace || deps.RecentItems != nil {
		a.storage.recents = deps.RecentItems
	}
	if replace || deps.ImageCacheStore != nil {
		a.storage.imageCache = deps.ImageCacheStore
	}
	if replace || deps.ImageLocalFiles != nil {
		a.storage.imageFiles = deps.ImageLocalFiles
	}
	if replace || deps.ThumbnailCache != nil {
		a.storage.thumbnailCache = deps.ThumbnailCache
	}
	if replace || deps.TemporaryImages != nil {
		a.storage.temporaryImages = deps.TemporaryImages
	}
	if replace || deps.NewAgentWorkspace != nil {
		a.agentState.newWorkspace = deps.NewAgentWorkspace
	}
	if replace || deps.OpenExternal != nil {
		a.openExternal = deps.OpenExternal
	}
	if replace || deps.WorkspaceEvents != nil {
		a.workspaceEvents = deps.WorkspaceEvents
	}
	// The restorer is the workspace port's only consumer. Construction always
	// builds one (even with a nil repository); replacement only happens when a
	// workspace repository is supplied.
	if replace || deps.Workspace != nil {
		a.workspaceRestorer = workspace.NewRestorer(deps.Workspace, deps.WorkspaceEvents)
	}
	// Places differs by path: construction assigns the repository directly,
	// while replacement must drop the old vault's loaded place cache. The
	// side effect therefore lives here, keyed on replace, rather than in a
	// plain field assignment.
	if replace {
		a.placeRepository = deps.Places
	} else if deps.Places != nil {
		a.setPlaceRepository(deps.Places)
	}
}

// NewWithDependencies is the NativeUI composition constructor. Persistence,
// repository, and platform capabilities are injected before any feature host
// or workspace restoration lifecycle is created.
func NewWithDependencies(deps Dependencies) *App {
	a := &App{
		sidebarRev:    ui.NewSignal(uint64(0)),
		workspaceRev:  ui.NewSignal(uint64(0)),
		editorVisible: ui.NewSignal(true),
		overlayRev:    ui.NewSignal(uint64(0)),
		overlays:      overlayhost.New(),
		navPickerRev:  ui.NewSignal(uint64(0)),
		agentState:    agentState{events: events.New[applicationagent.WorkspaceMutation]()},
		sidebar:       sidebarState{scroll: ui.NewScrollState()},
		panelState: panelState{
			panel:        shellui.SurfaceFiles,
			flat:         false,
			tabsInside:   true,
			themeApplied: -1,
		},
		home:            homeState{visible: true, cards: make(map[homeCardKey]vaulthome.Card), scroll: ui.NewScrollState()},
		library:         libraryState{activeCollection: library.IDRecent},
		previewDocs:     make(map[string]*mdoc.Doc),
		pendingRestores: make(map[workspace.PaneID]historyRestore),
		features:        featureHosts{focusedPanel: commands.PanelIDEditor, fileTree: explorer.NewController(), outline: outlineui.NewHandle(), workspaceSearch: searchui.NewController(nil), activeLinks: &applicationvault.ActiveLinkIndex{}},
		storage:         storageState{directoryCatalog: vaultfiles.NewDirectoryCatalog()},
		workspace:       workspaceState{paneDocuments: make(map[workspace.PaneID]*paneDocument)},
		windowing:       windowState{primary: &windowSession{WindowSession: applicationwindow.NewWindowSession("primary", "", "", true)}},
		documents:       documentPorts{},
		dialogs:         dialogState{documentDialogs: documentdialogs.NewHandle(), commandPalette: commandpalette.NewController()},
		surfaces:        surfaceState{imagePanes: make(map[workspace.PaneID]*paneImage)},
		tabs:            tabsState{},
	}
	a.applyDependencies(deps, true)
	// The document facade owns the read-side use cases; App localizes the
	// errors a feature surface presents.
	a.documents.service = applicationdocuments.New(applicationdocuments.Ports{
		Repository: a.documents.repository, Recovery: a.documents.recovery, History: a.documents.history,
	})
	a.features.findReplace = findreplaceui.NewController(findreplaceui.Options{
		Handle: findreplaceui.NewHandle(),
		Ports: findreplaceui.Ports{
			Editor: findreplaceui.NewEditorAdapter(
				func() noteeditor.Commands { return a.noteEditor() },
				func(err error) { a.notice(err.Error()) },
			),
			Invalidate: a.invalidate,
		},
	})
	a.dialogs.fileDialogs = filedialogs.NewController(filedialogs.Ports{
		Busy: func() bool { return a.statusLine.busy },
		Choose: func(_ context.Context, request filedialogs.Request) ([]string, error) {
			options := mygo.OpenDialogOptions{Parent: a.windowing.win, Title: request.Title, Directory: request.Kind == filedialogs.SelectFolder}
			if request.Kind == filedialogs.SelectFile && request.FilterName != "" {
				options.Filters = []mygo.FileFilter{{Name: request.FilterName, Extensions: append([]string(nil), request.Extensions...)}}
			}
			return openDialog(options)
		},
		ChooseSave: func(_ context.Context, request filedialogs.Request) (string, error) {
			options := mygo.SaveDialogOptions{Parent: a.windowing.win, Title: request.Title, DefaultPath: request.DefaultPath}
			if request.FilterName != "" {
				options.Filters = []mygo.FileFilter{{Name: request.FilterName, Extensions: append([]string(nil), request.Extensions...)}}
			}
			return saveDialog(options)
		},
		Start: func() {
			// Dialog actions already run on the UI callback path; re-entering
			// onMain here deadlocks headless serialization during App.View.
			a.statusLine.busy = true
			a.invalidate()
		},
		Finish: func(callback func()) {
			a.onMain(func() {
				a.statusLine.busy = false
				if callback != nil {
					callback()
				}
				a.invalidate()
			})
		},
		OnFile:   func(path string) { a.openNoteInTab(path) },
		OnFolder: func(path string) { a.setWorkspace(path) },
		OnSave: func(path string) {
			if a.documents.save != nil {
				a.documents.save.CommitSaveAs(path)
			}
		},
	})
	a.agentState.mutations = applicationagent.NewWorkspaceMutationService(
		a.documents.repository, a.documents.recovery, a.documents.events,
		func(root string) *vaultfiles.FileUseCases {
			return vaultfiles.NewFileUseCases(root, a.storage.fileOperations, a.catalogIsDirectory)
		}, a.agentState.events,
	)
	a.agentState.subscription = a.agentState.events.Subscribe(a.handleAgentWorkspaceMutation)
	a.agentState.host = newAssistantHost(a)
	a.dialogs.exportHost = dialogsui.NewExportHost(dialogsui.ExportPorts{
		Busy:              func() bool { return a.statusLine.busy },
		ImageDocumentOpen: a.imageDocumentOpen,
		Document: func() dialogsui.ExportDocument {
			path, source := a.documentPath(), a.documentSource()
			return dialogsui.ExportDocument{Title: document.DocumentTitle(source, path), SourcePath: path, Source: source}
		},
		Spec: func(format dialogsui.ExportFormat, doc dialogsui.ExportDocument) dialogsui.ExportSpec {
			appFormat := applicationExportFormat(format)
			baseName := exporter.ExportBaseName(doc.Title, doc.SourcePath)
			if baseName == i18n.DocumentUntitled() {
				baseName = "Untitled"
			}
			label := exportFormatLabel(format)
			extension, ok := appFormat.Extension()
			if !ok {
				extension = "md"
			}
			return dialogsui.ExportSpec{Label: label, Extension: extension, DefaultName: baseName + "." + extension}
		},
		ChoosePath: func(_ context.Context, spec dialogsui.ExportSpec) (string, error) {
			return saveDialog(mygo.SaveDialogOptions{
				Parent: a.windowing.win, Title: spec.Label, DefaultPath: spec.DefaultName,
				Filters: []mygo.FileFilter{{Name: spec.Label, Extensions: []string{spec.Extension}}},
			})
		},
		Prepare: func(ctx context.Context, request dialogsui.ExportRequest) ([]byte, error) {
			appFormat := applicationExportFormat(request.Format)
			return (exporter.Service{PDF: dialogsui.MyGoPDFRenderer{}}).PrepareExport(ctx, exporter.Request{
				Source: request.Source, Path: request.SourcePath,
				Format: appFormat, Title: request.Title,
				BaseURL: exporter.FileBaseURL(request.SourcePath), Language: mygoi18n.Locale(),
			})
		},
		Write: func(ctx context.Context, path string, data []byte) error {
			if a.documents.exportWriter == nil {
				return errors.New("document export writer is unavailable")
			}
			return a.documents.exportWriter.WriteExport(ctx, path, data)
		},
		StartBusy: func() {
			a.statusLine.busy = true
			a.invalidate()
		},
		Finish: func(callback func()) {
			a.onMain(func() {
				a.statusLine.busy = false
				if callback != nil {
					callback()
				}
				a.invalidate()
			})
		},
		Go:               func(work func()) { go work() },
		Notify:           a.notice,
		SavedMessage:     i18n.DocumentExported,
		SaveErrorMessage: func(err error) string { return i18n.CommonSaveError(err.Error()) },
	})
	a.dialogs.exportMenu = dialogsui.NewExportController(func(action dialogsui.ExportAction) {
		a.dialogs.exportHost.Select(action.Format)
	})
	a.dialogs.migrationHost = documentdialogs.NewMigrationHost(a.dialogs.documentDialogs, documentdialogs.MigrationPorts{
		Source: a.coreMigrationSource,
		IsCurrent: func(source documentdialogs.MigrationSource) bool {
			return a.workspace.vault != nil && coreMigrationToken(a.workspace.vault) == source.Token
		},
		Preview: func(root, openPath string, candidates []document.CoreMetadataCandidate) (document.CoreMetadataPlan, error) {
			migration := document.NewCoreMetadataMigration(a.documents.metadata, a.documents.repository, a.documents.recovery, a.documents.events)
			return migration.Preview(root, openPath, candidates)
		},
		Apply: func(plan document.CoreMetadataPlan, openPath string) (document.CoreMetadataApplyResult, error) {
			migration := document.NewCoreMetadataMigration(a.documents.metadata, a.documents.repository, a.documents.recovery, a.documents.events)
			return migration.Apply(plan, openPath)
		},
		Refresh: func(source documentdialogs.MigrationSource, paths []string) {
			if a.workspace.vault == nil || coreMigrationToken(a.workspace.vault) != source.Token {
				return
			}
			for _, path := range paths {
				_ = a.workspace.vault.Refresh(path)
			}
		},
		Go:         func(work func()) { go work() },
		OnMain:     a.onMain,
		Notify:     a.notice,
		Invalidate: a.invalidate,
		Applied: func() {
			if a.noteEditor() != nil {
				a.configureActiveNote(0)
			}
		},
	})
	a.windowing.windows = hostingui.NewManager(func() {
		if commands := a.noteEditor(); commands != nil {
			if focus := commands.FocusCommands(); focus != nil {
				focus.Focus()
			}
		}
	})
	a.surfaces.imagePreview = viewer.NewImageHost(viewer.ImageOptions{
		Windows: a.windowing.windows, ImageCache: a.storage.imageCache, LocalFiles: a.storage.imageFiles,
		DocumentDir: a.docDir,
		CopyImage: func(source string) {
			if editor := a.noteEditor(); editor != nil {
				editor.ClipboardCommands().CopyImageObject(source)
			}
		},
		OnMain: a.onMain, Invalidate: a.invalidate,
		OnError: func(err error) { a.notice(err.Error()) },
	})
	a.surfaces.tablePreview = viewer.NewTableHost(viewer.TableOptions{
		Windows:    a.windowing.windows,
		Font:       a.tablePreviewFont,
		Invalidate: a.invalidate,
		OnError:    func(err error) { a.notice(err.Error()) },
	})
	a.surfaces.mermaidPreview = viewer.NewMermaidHost(viewer.MermaidOptions{
		Windows:    a.windowing.windows,
		Placement:  hostingui.Placement{Host: workspaceui.MainHost, Layer: hostingui.Overlay},
		Invalidate: a.invalidate,
		OnError:    func(err error) { a.notice(err.Error()) },
	})
	a.features.settings = NewNativeHost(NativePorts{
		Configuration: deps.Configuration,
		Assistant:     a.agentState.host,
		SettingsPath:  deps.AssistantSettingsLocation,
		ApplyEditor: func(settings Editor) {
			if commands := a.noteEditor(); commands != nil && commands.ModalCommands() != nil {
				commands.ModalCommands().SetKeymap(settings.Keymap)
			}
			a.configureActiveNote(0)
			a.invalidate()
		},
		ApplyLayout: func(flat, tabsInside bool) {
			if !a.panelState.flatForced {
				a.panelState.flat = flat
			}
			if !a.panelState.tabsForced {
				a.panelState.tabsInside = tabsInside
			}
			a.configureActiveNote(0)
			a.invalidate()
		},
		ApplyTheme: func(ThemeMode) {
			a.panelState.themeApplied = -1
			a.invalidate()
		},
		Notify: a.notice, Invalidate: a.invalidate,
	})
	if err := a.features.settings.Load(); err != nil {
		a.notice(i18n.CommonSettingSaveError(err.Error()))
	}
	a.features.properties = propertypanel.NewNativeHost(propertypanel.NativePorts{
		Configuration: deps.Configuration,
		CurrentPath:   a.activeDocumentPath,
		Document: func() (string, string) {
			// The projection describes the document the window shows, note or
			// media. A media document has no source to parse; its facts come
			// from the filesystem.
			if a.imageDocumentOpen() {
				return a.imageDocumentPath(), ""
			}
			return a.documentPath(), a.documentSource()
		},
		Metadata:        a.documents.metadata,
		MediaDimensions: a.mediaDimensions,
		Backlinks: func(string) []propertypanel.BacklinkSource {
			sources := a.currentBacklinkSources()
			result := make([]propertypanel.BacklinkSource, len(sources))
			for i, source := range sources {
				result[i] = propertypanel.BacklinkSource{Path: source.Source, Offset: source.Start, Count: source.Count}
			}
			return result
		},
		Route: a.routePropertyWorkflow, Invalidate: a.invalidate,
	})
	a.wireNavIcons(deps.NavIcons)
	a.surfaces.quickOpen = quickopenui.NewNativeHost(quickopenui.NativePorts{
		Vault: a.workspace.vault, Windows: a.windowing.windows,
		OnOpen: func(path string) {
			a.sidebar.selectedPath = path
			a.openNoteInTab(path)
		},
		OnClose: a.invalidate,
	})
	a.surfaces.linkPreview = linkpreview.NewController(linkpreview.ControllerOptions{Ports: a.linkPreviewPorts()})
	a.initializeWorkspace(deps.Workspace)
	a.documents.save = noteeditor.NewSaveActions(noteeditor.SaveActionPorts{
		Workflows:    a.documentWorkflows,
		CurrentPath:  a.documentPath,
		UntitledName: i18n.DocumentUntitled,
		RequestSaveAs: func(defaultPath string) {
			if a.dialogs.fileDialogs == nil {
				return
			}
			a.dialogs.fileDialogs.SaveFile(filedialogs.Request{
				Title: i18n.CommonSaveFile(), DefaultPath: defaultPath,
				FilterName: i18n.CommonTextFiles(), Extensions: doctypes.EditableExtensions(),
			})
		},
		RecordSavedPath: func(path string) {
			if a.workspace.session == nil {
				return
			}
			if plan, err := a.workspace.session.RecordActiveDocument(workspace.ActiveDocumentSnapshot{Path: path, PaneID: a.focusedPane()}); err == nil {
				a.workspace.state, a.workspace.activePane = plan.State, plan.PaneID
				a.persistWorkspace(plan.State)
			}
		},
		SelectPath:  func(path string) { a.sidebar.selectedPath = path },
		NotifyError: func(err error) { a.notice(i18n.CommonSaveError(err.Error())) },
		NotifySaved: func() { a.notice(i18n.DocumentSaved()) },
		Invalidate:  a.invalidate,
	})
	a.initializeWorkbench()
	return a
}

// initializeWorkspace composes the durable workspace session with the generic
// pane host. The application service decides whether to restore documents or
// create the canonical blank tab; the feature host only opens the returned
// pane descriptors.
func (a *App) initializeWorkspace(repository workspace.Repository) {
	if a == nil {
		return
	}
	initial := workspace.State{Version: 1}
	session, err := workspace.NewWorkspaceSession(repository, initial)
	if err != nil {
		panic(err)
	}
	plan, restoreErr := a.workspaceRestorer.Restore()
	if restoreErr != nil {
		plan, err = session.Restore(initial)
	} else {
		plan.State = dedupeRestoredTabs(plan.State)
		plan, err = session.Restore(plan.State)
	}
	if err != nil {
		panic(err)
	}
	a.workspace.session = session
	a.tabsView = tabsstate.New(session)
	a.workspace.windowService = applicationwindow.New(session, applicationwindow.Policy{MaxPanes: 1})
	a.workspace.state = session.Snapshot()
	if restoredRoot := plan.State.VaultPath; restoredRoot != "" {
		a.root = restoredRoot
	}
	a.workspace.host = workspaceui.NewController(workspaceui.Ports{
		Windows: a.windowing.windows, Host: workspaceui.MainHost, OpenPane: a.openWorkspacePane,
	})
	a.workspace.lifecycle = shellui.NewWorkspaceLifecycle(shellui.WorkspaceLifecyclePorts{
		Session: session, Restore: a.workspace.host, CurrentDocument: a.documentPath,
		CloseVault: func() {
			if a.workspace.vault == nil {
				return
			}
			old := a.workspace.vault
			a.workspace.vault = nil
			a.workspace.vaultSnapshot = applicationvault.SessionSnapshot{}
			a.storage.directoryCatalog.CloseSession(old)
			go old.Close()
		},
		SetRoot: func(root string) {
			// The old vault's cache is written before the new vault's is
			// loaded; two vaults share the cache root but never a place.
			a.flushPlaces()
			a.root, a.sidebar.selectedPath = root, ""
			a.places, a.placeRoot, a.placesDirty = nil, "", false
			// A workspace switch drops the previous document, so the new vault
			// opens on its collection landing instead of a blank editor.
			a.home.visible = true
			// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
			a.storage.directoryCatalog.Invalidate()
			a.panelState.panel = shellui.SurfaceFiles
			if h := a.sidebarHost(nil); h != nil {
				h.SetSurface(sidebarhost.Leading, shellui.SurfaceFiles)
				h.SetOpen(sidebarhost.Leading, true)
			}
		},
		Persist: a.workspaceRestorer.Persist,
	})
	if err := a.workspace.host.OpenRestorePlan(plan); err != nil {
		panic(err)
	}
	a.workspace.activePane = a.workspace.host.FocusedPane(workspace.PaneID(workspace.DefaultPaneID))
	if a.workspace.activePane == "" {
		a.workspace.activePane = workspace.PaneID(workspace.DefaultPaneID)
	}
	a.workspace.state = session.Snapshot()
	// A restored image tab is a document the window shows too: staying on the
	// landing grid would hide the picture the session asked to restore.
	if a.documentPath() != "" || a.documentSource() != "" || a.imageDocumentOpen() {
		a.home.visible = false
	}
	a.configureActiveNote(0)
}

// dedupeRestoredTabs collapses single-document tabs that point at the same
// file. Older builds could persist duplicates when a note was opened once by
// path and once from the recent list; split tabs are left alone.
func dedupeRestoredTabs(state workspace.State) workspace.State {
	seen := make(map[string]workspace.TabID, len(state.Tabs))
	kept := make([]workspace.Tab, 0, len(state.Tabs))
	for _, tab := range state.Tabs {
		panes := tab.Panes()
		if len(panes) == 1 && panes[0].Document.Path != "" {
			key := filepath.Clean(panes[0].Document.Path)
			if first, ok := seen[key]; ok {
				if state.ActiveTab == tab.ID {
					state.ActiveTab = first
				}
				continue
			}
			seen[key] = tab.ID
		}
		kept = append(kept, tab)
	}
	state.Tabs = kept
	if len(kept) > 0 {
		found := false
		for _, tab := range kept {
			if tab.ID == state.ActiveTab {
				found = true
				break
			}
		}
		if !found {
			state.ActiveTab = kept[len(kept)-1].ID
		}
	}
	return state
}

// openWorkspacePane translates one application restore descriptor into a
// feature-owned note surface and a generic window slot.
func (a *App) openWorkspacePane(request workspaceui.PaneRequest) (hostingui.Handle, error) {
	if a == nil || a.windowing.windows == nil {
		return hostingui.Handle{}, errors.New("nativeui: workspace window host is unavailable")
	}
	// A media document is a document of its own: the composition root asks the
	// registry which surface the type opens in, and the media surface renders
	// the tab body. The note editor never sees the file's bytes.
	if request.Path != "" {
		if tp := doctypes.TypeOfPath(request.Path); tp.IsMedia() {
			return a.openImagePane(request)
		}
	}
	note := document.NewRecord("", "", document.RevisionOf(""))
	if request.Path != "" {
		if a.documents.service == nil {
			return hostingui.Handle{}, errors.New("nativeui: document repository is unavailable")
		}
		loaded, err := a.documents.service.Open(request.Path)
		if err != nil {
			return hostingui.Handle{}, err
		}
		note = loaded
	}
	var owner *noteeditor.Content
	content, err := noteeditor.NewNativeContent(request.PaneID, note, request.CursorOffset,
		noteeditor.Dependencies{
			Documents: a.documents.repository, Recovery: a.documents.recovery,
			History: a.documents.history, Events: a.documents.events,
		}, noteeditor.NativeEditorOptions{Editor: a.editorOptionsFor(note.Path, note.Source)}, func(action noteeditor.Action) {
			switch action.Kind {
			case noteeditor.DocumentChanged:
				if a.features.activeLinks != nil {
					a.features.activeLinks.ScheduleDocument(action.Snapshot.Path, action.Snapshot.DiskSource, time.Now())
				}
			case noteeditor.ContentClosed:
				// Disposal stops this pane's workflow. The identity check keeps
				// a replaced surface from releasing its successor.
				a.releasePaneDocument(action.PaneID, owner)
			}
			a.invalidate()
		})
	if err != nil {
		return hostingui.Handle{}, err
	}
	owner = content
	if modal := content.ModalCommands(); modal != nil && a.features.settings != nil {
		modal.SetKeymap(a.features.settings.Runtime().Editor.Keymap)
	}
	handle, err := a.windowing.windows.Open(content, hostingui.Placement{
		Host: workspaceui.MainHost, Pane: hostingui.PaneID(request.PaneID), Layer: hostingui.PaneContent,
	})
	if err != nil {
		content.Close()
		return hostingui.Handle{}, err
	}
	// The pane owns its own save workflow from the moment its content exists.
	a.registerPaneDocument(request.PaneID, content)
	// A note with a stored place opens at it. An explicit cursor offset (a
	// restored workspace's own position, or a caller naming a heading) wins:
	// the caller asked for that spot deliberately.
	if request.Path != "" && request.CursorOffset == 0 {
		a.requestOpenPlace(request.PaneID, request.Path)
	}
	if request.Focused {
		a.workspace.activePane = request.PaneID
		a.configureActiveNote(0)
		if focus := content.FocusCommands(); focus != nil {
			focus.Focus()
		}
	}
	return handle, nil
}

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
		MaxWidth: appearance.PageColumn, PadX: appearance.PageGutter,
		PageRadius:              appearance.ConcentricRadius(appearance.CardRadius, appearance.CardBorderWidth),
		PreserveTypedLineBreaks: true,
		Placeholder:             i18n.DocumentStartWriting(),
		Label:                   i18n.DocumentDefaultLabel(),
		ImageCacheStore:         a.storage.imageCache, ImageLocalFiles: a.storage.imageFiles,
		Invalidate: a.invalidate, OnLink: a.openLink, LinkNavigates: a.linkNavigates,
		ResolveImage:                a.resolveVaultImage,
		WikiLinkSuggestions:         a.wikiLinkSuggestions,
		WikiLinkSuggestionDetails:   a.wikiLinkSuggestionDetails,
		WikiLinkSuggestionThumbnail: a.wikiSuggestionThumbnail,
		WikiLinkCreateNote:          a.createWikiLinkNote,
		OnWikiLinkHover:             a.hoverWikiLinkAt,
		ResolveWikiEmbed:            a.resolveWikiEmbed,
		ResolveWikiLink:             a.resolveWikiLinkStyle,
		OnImagePreview:              a.openImagePreview,
		OutlineInSidebar:            func() bool { return a.panelOpen() && a.panelState.panel == shellui.SurfaceOutline },
		OpenOutlineInSidebar:        func() { a.selectPanel(shellui.SurfaceOutline) },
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
	markdown := path != "" && doctypes.IsMarkdownPath(path)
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
		options.Header = func() { a.features.properties.RenderSummary() }
		// The editor reserves the metadata row's height before the row has
		// drawn once, so it is only claimed when there is a row to claim it:
		// an empty row that gives its height back lifts the page a frame late.
		// The panel's projection is about the focused document, so it answers
		// only for that one; another pane's summary row arrives when it is
		// configured on activation.
		if a.documentPath() == path {
			if facts := a.features.properties.PageFacts(); facts.Markdown && facts.SummaryRow {
				options.HeaderHeight = propertypanel.MetadataRowHeight
			}
		}
		// Visibility belongs to this document: its own frontmatter and the
		// source-mode preference. Nothing about another surface can clear it.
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
func (a *App) noteEditorFor(session *windowSession) noteeditor.Commands {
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

func (a *App) documentSnapshotFor(session *windowSession) noteeditor.EditorSnapshot {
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

func (a *App) documentPath() string   { return a.documentSnapshot().Path }
func (a *App) documentSource() string { return a.documentSnapshot().Source }
func (a *App) diskSource() string     { return a.documentSnapshot().DiskSource }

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

func (a *App) openFileDialog() {
	if a == nil || a.dialogs.fileDialogs == nil {
		return
	}
	// Opening one file does not need a vault: the picked file's folder becomes
	// the workspace once the note is open, which is how a first document is
	// opened from the landing screen.
	a.dialogs.fileDialogs.OpenFile(filedialogs.Request{
		Title: i18n.CommonDialogFileTitle(), FilterName: i18n.CommonDialogOpenFileFilter(),
		Extensions: append(doctypes.EditableExtensions(), doctypes.ImageExtensions()...),
	})
}

func (a *App) openFolderDialog() {
	if a == nil || a.dialogs.fileDialogs == nil {
		return
	}
	a.dialogs.fileDialogs.OpenFolder(filedialogs.Request{Title: i18n.CommonDialogFolderTitle()})
}

func (a *App) setWorkspace(root string) {
	if a == nil || a.workspace.lifecycle == nil {
		return
	}
	if a.editorVisible != nil {
		a.editorVisible.Set(false)
	}
	if a.workspace.vault != nil && a.workspace.vaultSnapshot.Ready &&
		filepath.Clean(a.workspace.vaultSnapshot.Root) == filepath.Clean(root) {
		a.root = root
		a.refreshSidebar()
		a.invalidate()
		return
	}
	if err := a.workspace.lifecycle.SwitchVault(root); err != nil {
		a.notice(err.Error())
		return
	}
	a.workspace.state = a.workspace.session.Snapshot()
	a.workspace.activePane = a.workspace.host.FocusedPane(a.workspace.activePane)
	a.ensureVaultSession()
	a.invalidate()
}

func (a *App) openWorkspaceSearch() {
	if a == nil || a.features.workspaceSearch == nil {
		return
	}
	a.closeQuickOpen()
	if a.dialogs.commandPalette != nil {
		a.dialogs.commandPalette.Close()
	}
	if a.root == "" && a.activeDocumentPath() != "" {
		a.root = filepath.Dir(a.activeDocumentPath())
	}
	a.features.workspaceSearch.Reset()
	a.features.workspaceSearch.Open()
	a.refreshOverlays()
	// The pane is drawn in this app's first window, but a shortcut can arrive
	// while another Muse window is key (the style lab is one). The field's
	// focus requests would then land in a background window: it would take
	// element focus, but no caret would blink and keys would go to the key
	// window. Make the pane's own window key before it asks for the field.
	if a.windowing.win != nil && !a.windowing.win.IsDestroyed() {
		a.windowing.win.Focus()
	}
	a.invalidate()
}

// selectPanel brings one module forward. Selecting the module already on
// screen is a view switch, not a collapse: the rail icons and the sidebar's
// module rows never hide the panel they just selected. The window's host owns
// open/width; the app only names the surface and asks for it.
func (a *App) selectPanel(surface shellui.Surface) {
	if a == nil {
		return
	}
	if a.panelState.panel == surface && a.panelOpen() {
		return
	}
	a.panelState.panel = surface
	if host := a.sidebarHost(nil); host != nil {
		host.SelectPanel(surface)
	}
	a.invalidate()
}

// togglePanel folds the panel away when its module is already showing. It is
// the one sidebar toggle's behaviour, not the module selectors'.
func (a *App) togglePanel(surface shellui.Surface) {
	if a == nil {
		return
	}
	host := a.sidebarHost(nil)
	if a.panelOpen() && a.panelState.panel == surface {
		if host != nil {
			host.TogglePanel()
		}
	} else {
		a.panelState.panel = surface
		if host != nil {
			host.SelectPanel(surface)
		}
	}
	a.invalidate()
}

// setPanelOpen folds or opens the primary window's sidebar, for the startup
// environment and tests. The window's host is the one state.
func (a *App) setPanelOpen(open bool) {
	if a == nil {
		return
	}
	if host := a.sidebarHost(nil); host != nil {
		host.SetOpen(sidebarhost.Leading, open)
	}
	a.invalidate()
}

func (a *App) navigateIndexed(path string, offset int) {
	if a == nil || path == "" || a.root == "" {
		return
	}
	full := filepath.Join(a.root, filepath.FromSlash(path))
	if filepath.Clean(full) == filepath.Clean(a.documentPath()) {
		if editor := a.noteEditor(); editor != nil {
			editor.NavigationCommands().ScrollToOffset(editorsource.OffsetInNormalizedSource(a.diskSource(), offset))
		}
		return
	}
	a.indexedPath, a.indexedOffset = full, offset
	a.requestOpen(full)
	if editor := a.noteEditor(); editor != nil && filepath.Clean(editor.Snapshot().Path) == filepath.Clean(full) {
		editor.NavigationCommands().ScrollToOffset(editorsource.OffsetInNormalizedSource(editor.Snapshot().DiskSource, offset))
	}
}

// documentWorkflows binds the application workflow to the focused pane. Work
// that is inherently about "the current document" (explicit save, save as,
// recovery and history dialogs) goes through this; the frame tick uses each
// pane's own workflow from paneDocuments instead.
func (a *App) documentWorkflows() document.SessionWorkflows {
	return a.paneWorkflow(a.noteEditor())
}

func (a *App) save() {
	if a == nil || a.documents.save == nil {
		return
	}
	// Save belongs to a note the editor holds. A picture tab has no editor, so
	// the command is absent from the document menus; a keyboard route that
	// still reaches it does nothing instead of reporting a workflow failure.
	if a.noteEditor() == nil {
		return
	}
	a.documents.save.Save()
}

func (a *App) newDoc() {
	if a == nil {
		return
	}
	commands := a.noteEditor()
	if commands == nil {
		// A picture tab has no editor to reuse, but New is a document command,
		// not a note-tab command: a note opens in a tab of its own. A vault
		// gives it a file, which is where the strip's plus would put one.
		if a.root != "" {
			a.newFileIn(a.activeDirectory())
		}
		return
	}
	if commands.Snapshot().Dirty {
		if _, err := commands.PreserveDraft(); err != nil {
			a.notice(err.Error())
			return
		}
	}
	if err := commands.Open(document.NewRecord("", "", document.RevisionOf("")), 0); err != nil {
		a.notice(err.Error())
		return
	}
	if a.workspace.session != nil {
		if plan, err := a.workspace.session.RecordActiveDocument(workspace.ActiveDocumentSnapshot{PaneID: a.focusedPane()}); err == nil {
			a.workspace.state, a.workspace.activePane = plan.State, plan.PaneID
			a.persistWorkspace(plan.State)
		}
	}
	a.sidebar.selectedPath = ""
	a.home.visible = false
	a.invalidate()
}

func (a *App) catalogIsDirectory(path string) bool {
	return a != nil && a.workspace.vault != nil && path != "" &&
		a.vaultFileUseCases().IsCatalogDirectory(a.workspace.vault, path)
}

func (a *App) newFileIn(directory string) {
	if a == nil {
		return
	}
	explorer.HandleAction(explorer.Action{Kind: explorer.CreateFile, Directory: directory}, explorer.ActionPorts{
		CreateNote: func(directory string) (string, error) {
			source, err := document.NewNoteSource(time.Now())
			if err != nil {
				return "", err
			}
			return a.vaultFileUseCases().CreateFile(vaultfiles.CreateFileCommand{
				Directory: directory, Name: i18n.DocumentUntitled(), Extension: ".md", Content: []byte(source),
			})
		},
		Open:       a.openNoteInTab,
		OnError:    func(err error) { a.notice(i18n.CommonCreateFailed(err.Error())) },
		Invalidate: a.invalidate,
	})
}

func (a *App) newFolderIn(directory string) {
	if a == nil {
		return
	}
	explorer.HandleAction(explorer.Action{Kind: explorer.CreateFolder, Directory: directory}, explorer.ActionPorts{
		CreateFolder: func(directory string) error {
			_, err := a.vaultFileUseCases().CreateFolder(vaultfiles.CreateFolderCommand{
				Directory: directory, Name: i18n.FilesNewFolderDefault(),
			})
			return err
		},
		OnError:    func(err error) { a.notice(i18n.CommonCreateFailed(err.Error())) },
		Invalidate: a.invalidate,
	})
}

func (a *App) vaultRelativePath(path string) (string, bool) {
	if a == nil || a.root == "" || path == "" {
		return "", false
	}
	root, err := filepath.Abs(a.root)
	if err != nil {
		return "", false
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	relative, err := filepath.Rel(root, absolute)
	if err != nil || relative == "." || relative == ".." || filepath.IsAbs(relative) || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(relative), true
}

// validateTextSource refuses a path Muse cannot show in the text editor before
// it can replace the active document: an extension that has no text
// presentation, or a text extension holding binary bytes (a renamed or
// corrupt file that would otherwise be loaded as if it were text).
func (a *App) validateTextSource(path string) error {
	if a.documents.service == nil {
		return nil
	}
	if _, err := a.documents.service.Open(path); err != nil {
		switch {
		case errors.Is(err, applicationdocuments.ErrUnsupported):
			return errors.New(i18n.FilesUnsupportedType(filepath.Base(path)))
		case errors.Is(err, document.ErrNotText):
			return errors.New(i18n.DocumentNotTextWithName(filepath.Base(path)))
		default:
			return err
		}
	}
	return nil
}

// requestOpen routes a selected document through application/workspace state
// and asks the workspace host to replace the focused pane surface. It is a
// navigation: the window that shows the document records it in its history.
func (a *App) requestOpen(path string) {
	if a != nil && a.editorVisible != nil {
		a.editorVisible.Set(true)
	}
	if a == nil || strings.TrimSpace(path) == "" {
		return
	}
	// A picture reached from history or a link follows the same tab rules as
	// one reached from the tree: its own tab, never the note editor.
	if doctypes.IsImagePath(path) {
		a.openImageInTab(path)
		return
	}
	if err := a.validateTextSource(path); err != nil {
		a.notice(err.Error())
		a.invalidate()
		return
	}
	// Record the outgoing document's place before its pane is replaced.
	a.captureNavigationPosition()
	a.home.visible = false
	a.markRecent(path)
	a.openInFocusedPane(path)
}

// openInFocusedPane installs a document in the focused pane through the
// durable workspace session. The caller has already announced the selection:
// this only performs the workspace transition and its bookkeeping.
func (a *App) openInFocusedPane(path string) {
	a.openInFocusedPaneRecording(path, true)
}

// openInFocusedPaneRecording is openInFocusedPane with the history push made
// optional: a caller that is restoring a place rather than navigating (the
// assistant's explicit image effect with record=false) still needs the pane
// transition but not a second history entry.
func (a *App) openInFocusedPaneRecording(path string, record bool) {
	if a == nil || a.workspace.session == nil || a.workspace.host == nil {
		return
	}
	pane := a.focusedPane()
	if pane == "" {
		pane = workspace.PaneID(workspace.DefaultPaneID)
	}
	previous := a.workspace.session.Snapshot()
	plan, err := a.workspace.session.RecordActiveDocument(workspace.ActiveDocumentSnapshot{Path: path, PaneID: pane})
	if err != nil {
		a.notice(err.Error())
		return
	}
	request := workspaceui.PaneRequest{TabID: plan.TabID, PaneID: plan.PaneID, Path: path, Focused: true}
	if _, err := a.workspace.host.OpenPane(request); err != nil {
		_, _ = a.workspace.session.Restore(previous)
		a.notice(err.Error())
		return
	}
	a.workspace.state, a.workspace.activePane = plan.State, plan.PaneID
	a.sidebar.selectedPath = path
	if record {
		a.recordNavigation(path)
	}
	a.configureActiveNote(0)
	a.queueLinkIndexSnapshot()
	a.persistWorkspace(plan.State)
	a.invalidate()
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
	current.Header, current.HeaderHeight, current.HideFrontmatter = settings.Header, settings.HeaderHeight, settings.HideFrontmatter
	current.LinkRevision, current.LinkContext = settings.LinkRevision, settings.LinkContext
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

// editorTopTrim is how much of the reserved strip is given back to the page.
const editorTopTrim float32 = 4

// configureEditorTopInset reserves the strip the document header floats over.
// The header is an overlay in both layouts, so the note starts below the
// window's title bar instead of scrolling under it.
func (a *App) configureEditorTopInset() {
	c := ui.Current()
	commands := a.noteEditor()
	if commands == nil || commands.PresentationCommands() == nil || c == nil {
		return
	}
	inset := a.pageTopInset()
	settings := commands.PresentationCommands().Settings()
	if settings.TopInset == inset {
		return
	}
	settings.TopInset = inset
	commands.PresentationCommands().Configure(settings)
}

// pageTopInset is where a page's first line starts under the chrome: the
// header band, or a taller native title bar, one grid step trimmed so the
// first line can sit a step under a header that floats over a transparent bar.
// The note editor and the image page both read it here, so their first lines
// stand on one line.
func (a *App) pageTopInset() float32 {
	c := ui.Current()
	inset := float32(editorHeaderH)
	if c != nil {
		if height := c.TitleBar().Get().Height; height > inset {
			inset = height
		}
	}
	return max(inset-editorTopTrim, 0)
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

func (a *App) openDroppedDocuments(paths []string) {
	if a == nil {
		return
	}
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			a.setWorkspace(path)
			return
		}
		if doctypes.IsEditablePath(path) {
			a.openNoteInTab(path)
			return
		}
	}
}

// setDependencies exists for in-process NativeUI fixtures that need to replace
// a single injected capability after constructing an otherwise headless App.
// Production startup uses NewWithDependencies so construction observes one
// complete dependency set.
func (a *App) setDependencies(deps Dependencies) {
	if a == nil {
		return
	}
	a.applyDependencies(deps, false)
	// The service captured the ports it was built with, so a replaced
	// repository must never stay behind in the old one.
	a.documents.service = applicationdocuments.New(applicationdocuments.Ports{
		Repository: a.documents.repository, Recovery: a.documents.recovery, History: a.documents.history,
	})
	// NavIcons rebuilds the picker host rather than storing a port, so its
	// side effect stays at this call site. Places is inside the shared helper
	// because replacement must drop the old vault's place cache.
	if deps.NavIcons != nil {
		a.wireNavIcons(deps.NavIcons)
	}
	// Thumbnails read through the filesystem and store capabilities they were
	// made with, so replacing either starts a new derived cache. Construction
	// starts from nil and needs no reset.
	if deps.ImageLocalFiles != nil || deps.ThumbnailCache != nil {
		a.storage.thumbnails = nil
	}
	a.invalidate()
}

// attachWindow is the shell's OnWindow: it keeps the window so state that
// changes outside a frame (a watcher, a theme change, a finished load) can
// ask for the frame that shows it.
func (a *App) attachWindow(w *mygo.Window) {
	if a == nil || w == nil {
		return
	}
	a.windowing.win = w
	// The first window taking the keyboard takes the app-wide commands back
	// from whichever torn-out window held them.
	w.OnFocus(func() { a.windowing.focused = nil })
}

// windowInvalidate asks a live window for a frame; a test replaces it to see
// that a state change schedules one.
var windowInvalidate = func(w *mygo.Window) {
	// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
	w.Invalidate()
}

// invalidate schedules a redraw of every live window. Before the shell creates
// a window there is no presentation tree to invalidate.
func (a *App) invalidate() {
	if a == nil {
		return
	}
	if a.windowing.win != nil && !a.windowing.win.IsDestroyed() {
		windowInvalidate(a.windowing.win)
	}
	for _, session := range a.windowing.sessions {
		if session.win != nil && !session.win.IsDestroyed() {
			windowInvalidate(session.win)
		}
	}
}

// refreshOverlays rebuilds the modal/overlay layer after it opens or closes.
// A refresh asked for while the window builds is a no-op: writing the
// revision would re-run the overlay scope from inside the build that is
// reading it, which is the self-waking effect MyGo reports.
func (a *App) refreshOverlays() {
	if a == nil || a.overlayRev == nil || a.building {
		return
	}
	a.overlayRev.Update(func(v uint64) uint64 { return v + 1 })
}

// beginBuild marks the window's view as building and returns the function
// that clears it. refresh* must not write their revisions until the build
// ends: a write re-runs the very scope that is being made. The shell's root
// view installs the whole-window guard; the overlay pass uses it locally so
// the rule is exercised even before that hook lands.
func (a *App) beginBuild() func() {
	if a == nil {
		return func() {}
	}
	previous := a.building
	a.building = true
	return func() { a.building = previous }
}

// syncTabStrips pushes a tab transition into every live strip. The strips are
// retained: their signals carry the change, and no host revision rebuilds
// them.
func (a *App) syncTabStrips() {
	if a == nil {
		return
	}
	if a.tabsView != nil {
		a.tabsView.Refresh()
	}
	for _, entry := range a.strips {
		if entry.strip == nil {
			continue
		}
		entry.strip.SetTabs(a.projectStripTabs(entry.session, entry.dark))
	}
}

// refreshWorkspace rebuilds the page/editor subtree after a structural
// transition such as opening or activating a document.
func (a *App) refreshWorkspace() {
	if a == nil || a.workspaceRev == nil || a.building {
		return
	}
	a.workspaceRev.Update(func(v uint64) uint64 { return v + 1 })
}

// refreshSidebar rebuilds only the sidebar's retained subtree after a model
// change. Call it from callbacks or handlers, never from the sidebar's own
// build.
//
// The library is part of that model: the collection rows count from it, and
// the overview projects it. Rebuilding it here keeps one trigger for both, so
// a model change that reaches the sidebar also reaches the page it opens; it
// is a no-op unless a revision or the recent list moved.
func (a *App) refreshSidebar() {
	if a == nil || a.sidebarRev == nil || a.building {
		return
	}
	a.refreshLibrary()
	a.sidebarRev.Update(func(v uint64) uint64 { return v + 1 })
}

// onMain executes root-owned UI state changes on MyGo's owner thread. Headless
// tests have no native event loop, so they serialize callbacks with mainMu.
func (a *App) onMain(fn func()) {
	if a == nil || fn == nil {
		return
	}
	if a.windowing.win != nil {
		mygo.RunOnMain(fn)
		return
	}
	a.mainMu.Lock()
	defer a.mainMu.Unlock()
	fn()
}

// notice records short-lived shell feedback. The shell overlay reads this
// value from the root's frame snapshot.
func (a *App) notice(message string) {
	if a == nil || message == "" {
		return
	}
	a.statusLine.text = message
	a.statusLine.at = time.Now()
	a.invalidate()
}

func (a *App) openSettings() {
	if a != nil && a.features.settings != nil {
		a.features.settings.OpenAt(AppearancePage)
		// The overlay scope reads this revision; without it the dialog would
		// only appear when something else happened to rebuild the pass.
		a.refreshOverlays()
		a.invalidate()
	}
}

func (a *App) routePropertyWorkflow(request propertypanel.WorkflowRequest) error {
	if a == nil {
		return propertypanel.ErrUnavailable
	}
	switch request.Kind {
	case propertypanel.SetValue, propertypanel.AddValue, propertypanel.DeleteValue, propertypanel.ReplaceSource:
		// The reconcile route: the panel edits the document it sits beside,
		// so the mutation pins to that document's own editing session and
		// rides its undo stack. Untitled documents have no path to resolve;
		// they keep the focused-editor route below, which reaches the same
		// session's editor directly.
		if session, ok := a.activeSessionMetadataSource(); ok {
			properties := a.noteProperties()
			switch request.Kind {
			case propertypanel.SetValue:
				return properties.SetPropertyIn(session, request.FieldKey, request.Value)
			case propertypanel.AddValue:
				return properties.AddPropertyIn(session, request.Add.Key, request.Add.Value, appPropertyValueKind(request.Add.Kind))
			case propertypanel.DeleteValue:
				return properties.DeletePropertyIn(session, request.FieldKey)
			}
		}
		if a.noteEditor() == nil {
			return propertypanel.ErrUnavailable
		}
		metadata := document.NewMetadataEditor(a.noteEditor())
		switch request.Kind {
		case propertypanel.SetValue:
			return metadata.SetProperty(request.FieldKey, request.Value)
		case propertypanel.AddValue:
			return metadata.AddProperty(request.Add.Key, request.Add.Value, appPropertyValueKind(request.Add.Kind))
		case propertypanel.DeleteValue:
			return metadata.DeleteProperty(request.FieldKey)
		default:
			// ReplaceYAML stays on the focused editor: a whole-source
			// replacement has no meaning for a note nobody has open.
			return metadata.ReplaceYAML(request.Value)
		}
	case propertypanel.NavigateBacklink:
		a.navigateIndexed(request.Backlink.Path, request.Backlink.Offset)
	case propertypanel.NavigateBacklinks:
		a.openLinks()
	case propertypanel.OpenInspector:
		a.features.properties.Open()
	case propertypanel.OpenMigration:
		if a.dialogs.migrationHost != nil {
			a.dialogs.migrationHost.OpenPreview()
		}
	}
	return nil
}

func (a *App) currentBacklinkSources() []vaultlinks.BacklinkSource {
	path := a.documentPath()
	if a.imageDocumentOpen() && a.imageDocumentPath() != "" {
		path = a.imageDocumentPath()
	}
	return a.backlinkSourcesFor(path)
}

// backlinkSourcesFor answers for one path, not for whichever document happens
// to be focused: a background picture pane draws its own metadata line while
// a note is active, and it must not borrow the note's links.
func (a *App) backlinkSourcesFor(path string) []vaultlinks.BacklinkSource {
	if a == nil || a.workspace.vault == nil || !a.workspace.vaultSnapshot.Ready || path == "" {
		return nil
	}
	return a.workspace.vault.BacklinkSourcesForDocument(path)
}

func (a *App) openCommandPalette() {
	if a == nil || a.dialogs.commandPalette == nil {
		return
	}
	a.dialogs.commandPalette.Open(a.paletteCatalog())
	a.invalidate()
}

// paletteCatalog is the static catalog plus the commands whose availability
// depends on app state. Save and Save As write a note the editor holds, so an
// image tab removes them from the list rather than showing a command that
// cannot run.
func (a *App) paletteCatalog() []commandpalette.Command {
	commands := commandpalette.Catalog(a.features.settings != nil && a.features.settings.Runtime().AIEnabled)
	if a.imageDocumentOpen() {
		commands = slices.DeleteFunc(commands, func(command commandpalette.Command) bool {
			return command.ID == commandpalette.DocumentSave || command.ID == commandpalette.DocumentSaveAs
		})
	}
	if a.renameState.undo != nil {
		commands = append(commands, commandpalette.Command{ID: commandpalette.UndoTypeRename, Name: i18n.TypeRenameUndo()})
	}
	return commands
}

func (a *App) dispatchCommandPaletteAction(action commandpalette.Action) {
	if a == nil || a.dialogs.commandPalette == nil {
		return
	}
	routed := a.dialogs.commandPalette.Apply(action)
	switch routed.Kind {
	case commandpalette.Execute:
		a.runPaletteCommand(routed.ID)
	case commandpalette.Dismiss:
		a.invalidate()
	case 0:
		if action.Kind == commandpalette.QueryChanged || action.Kind == commandpalette.MoveSelection {
			a.invalidate()
		}
	}
}

func (a *App) runPaletteCommand(id commandpalette.CommandID) {
	if a.imageDocumentOpen() && (id == commandpalette.DocumentSave || id == commandpalette.DocumentSaveAs) {
		return
	}
	switch id {
	case commandpalette.DocumentNew:
		a.newDoc()
	case commandpalette.DocumentSave:
		a.save()
	case commandpalette.DocumentSaveAs:
		if a.documents.save != nil {
			a.documents.save.RequestSaveAs()
		}
	case commandpalette.WorkspaceSearch, commandpalette.WorkspaceSearchAll:
		a.openWorkspaceSearch()
	case commandpalette.WorkspaceQuickOpen:
		a.openQuickOpen()
	case commandpalette.DocumentOpenFile:
		a.openFileDialog()
	case commandpalette.WorkspaceOpenFolder:
		a.openFolderDialog()
	case commandpalette.WorkspaceNewFile:
		a.newFileIn(a.features.fileTree.CreateTarget(a.root, a.sidebar.selectedPath, a.catalogIsDirectory(a.sidebar.selectedPath)))
	case commandpalette.WorkspaceNewFolder:
		a.newFolderIn(a.features.fileTree.CreateTarget(a.root, a.sidebar.selectedPath, a.catalogIsDirectory(a.sidebar.selectedPath)))
	case commandpalette.PanelFiles:
		a.togglePanel(shellui.SurfaceFiles)
	case commandpalette.PanelOutline:
		a.togglePanel(shellui.SurfaceOutline)
	case commandpalette.AppSettings:
		a.openSettings()
	case commandpalette.PanelAssistant:
		a.togglePanel(shellui.SurfaceAgent)
	case commandpalette.UndoTypeRename:
		a.undoTypeRename()
	default:
		// The host emits Execute only for an ID in its visible candidate list.
		a.invalidate()
	}
}

func appPropertyValueKind(kind doctypes.PropertyKind) document.PropertyValueKind {
	switch kind {
	case doctypes.KindList:
		return document.PropertyList
	case doctypes.KindCheckbox:
		return document.PropertyBoolean
	case doctypes.KindNumber:
		return document.PropertyNumber
	case doctypes.KindDate:
		return document.PropertyDate
	case doctypes.KindUnknown:
		return document.PropertyStructure
	case doctypes.KindSelect:
		// A select still writes through the existing text path this round; the
		// frontmatter layer has no select representation yet.
		return document.PropertyText
	default:
		return document.PropertyText
	}
}

func applicationExportFormat(format dialogsui.ExportFormat) exporter.Format {
	switch format {
	case dialogsui.ExportHTML:
		return exporter.ExportHTML
	case dialogsui.ExportPDF:
		return exporter.ExportPDF
	default:
		return exporter.ExportMarkdown
	}
}

func exportFormatLabel(format dialogsui.ExportFormat) string {
	switch format {
	case dialogsui.ExportHTML:
		return i18n.DocumentExportHTML()
	case dialogsui.ExportPDF:
		return i18n.DocumentExportPDF()
	default:
		return i18n.DocumentExportMarkdown()
	}
}

func (a *App) coreMigrationSource() documentdialogs.MigrationSource {
	if a == nil || a.workspace.vault == nil {
		return documentdialogs.MigrationSource{}
	}
	session := a.workspace.vault
	root := a.workspace.vaultSnapshot.Root
	if root == "" {
		root = session.Snapshot().Root
	}
	candidates := document.CollectCoreMetadataCandidates(appCoreMetadataSource{session: session, root: root})
	return documentdialogs.MigrationSource{
		Ready: a.workspace.vaultSnapshot.Ready, Token: coreMigrationToken(session),
		Root: root, OpenPath: a.documentPath(), Candidates: candidates,
	}
}

// coreMetadataSession is the narrow index port appCoreMetadataSource needs.
// *applicationvault.Session satisfies it; the interface exists so the
// absolute-path adapter can be exercised without a live vault.
type coreMetadataSession interface {
	Paths() []string
	Document(path string) (applicationvault.Document, bool)
}

// appCoreMetadataSource adapts the vault session to document.CoreMetadataSource.
// Paths translates the session's vault-relative catalog into absolute paths, as
// the document port contract requires; ReadDocument keeps accepting the
// vault-relative paths that CollectCoreMetadataCandidates derives from them.
type appCoreMetadataSource struct {
	session coreMetadataSession
	root    string
}

func (s appCoreMetadataSource) RootPath() string { return s.root }

// Paths returns absolute paths, joining vault-relative session entries onto the
// absolute vault root. Entries that are already absolute are kept as-is and
// duplicates are dropped. An empty or relative root yields no paths: the
// absolute-path contract cannot be honoured without a root that is independent
// of the process working directory.
func (s appCoreMetadataSource) Paths() []string {
	if s.session == nil || s.root == "" || !filepath.IsAbs(s.root) {
		return nil
	}
	relative := s.session.Paths()
	if len(relative) == 0 {
		return nil
	}
	paths := make([]string, 0, len(relative))
	seen := make(map[string]struct{}, len(relative))
	for _, path := range relative {
		if path == "" {
			continue
		}
		absolute := path
		if !filepath.IsAbs(absolute) {
			absolute = filepath.Join(s.root, path)
		}
		if _, ok := seen[absolute]; ok {
			continue
		}
		seen[absolute] = struct{}{}
		paths = append(paths, absolute)
	}
	if len(paths) == 0 {
		return nil
	}
	return paths
}

func (s appCoreMetadataSource) ReadDocument(relativePath string) (document.CoreMetadataDocument, bool) {
	if s.session == nil {
		return document.CoreMetadataDocument{}, false
	}
	doc, ok := s.session.Document(relativePath)
	if !ok {
		return document.CoreMetadataDocument{}, false
	}
	return document.CoreMetadataDocument{Source: doc.Source, Revision: doc.Revision}, true
}

func coreMigrationToken(session *applicationvault.VaultSession) string {
	if session == nil {
		return ""
	}
	return fmt.Sprintf("%p", session)
}

// renderCoreMetadataMigration is called by the shell's overlay composition.
func (a *App) renderCoreMetadataMigration() {
	if a != nil && a.dialogs.migrationHost != nil {
		a.dialogs.migrationHost.Render()
	}
}

// newAssistantHost is the NativeUI composition root for the agent feature.
// The Host receives feature ports; all App and workspace adaptation remains
// here at the root boundary.
func newAssistantHost(app *App) *agentui.Panel {
	if app == nil {
		return nil
	}
	settings := config.DefaultAssistantSettings()
	session := applicationagent.NewSession(settings, nil, applicationagent.Capabilities{
		Tools: applicationagent.Executor{Operations: applicationagent.DynamicWorkspaceOperations{
			Provider: assistantWorkspaceAdapter(app),
		}},
		Policy: applicationagent.DefaultToolPolicy{},
	})
	return agentui.NewPanel(agentui.PanelOptions{
		Session: session, Settings: settings,
		Ports: agentui.Ports{
			Icon: func() *ui.SVG { return componenticons.AI() },
			RenderMarkdown: func(source string, width float32) {
				doc := mdoc.Parse(source)
				markdownui.BlocksView(doc.Blocks, assistantMarkdownOptions(app, width))
			},
			OpenSettings: func() {
				app.features.settings.OpenAt(AssistantPage)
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

func (a *App) openQuickOpen() {
	if a == nil {
		return
	}
	if a.root == "" {
		a.openFileDialog()
		return
	}
	if a.surfaces.quickOpen == nil {
		a.notice(quickopenui.ErrWindowHostUnavailable.Error())
		return
	}
	if err := a.surfaces.quickOpen.Open(); err != nil {
		a.notice(err.Error())
	}
}

func (a *App) closeQuickOpen() {
	if a != nil && a.surfaces.quickOpen != nil {
		_ = a.surfaces.quickOpen.Close()
	}
}

func (a *App) quickOpenOpen() bool {
	return a != nil && a.surfaces.quickOpen != nil && a.surfaces.quickOpen.IsOpen()
}

// openImageDocument opens a picture for a caller that is not the tab strip —
// today the assistant's explicit image effect. It takes the same transition
// every other picture open takes: one tab whose pane body is the media page.
// The note the reader was on keeps its own tab and its place, exactly as the
// deleted focused-pane viewer restored it when its overlay closed.
func (a *App) openImageDocument(path string, record bool) {
	if a == nil {
		return
	}
	a.openImageInTabRecording(path, record)
}

// imageDocumentOpen reports whether the window being drawn shows a picture.
// A picture is a pane document like a note, so the pane's own path answers.
func (a *App) imageDocumentOpen() bool {
	return a != nil && a.imagePanePath(a.activeViewPane()) != ""
}

func (a *App) imageDocumentPath() string {
	if a == nil {
		return ""
	}
	return a.imagePanePath(a.activeViewPane())
}

// routeExplorerAction is deliberately small: the feature owns presentation
// state and typed intent construction; application/vault owns path safety and
// file mutations.
func (a *App) routeExplorerAction(action explorer.Action) {
	if a == nil {
		return
	}
	switch action.Kind {
	case explorer.OpenEntry:
		a.sidebar.selectedPath = action.ID
		a.openNoteInTab(action.ID)
		return
	case explorer.OpenRecent:
		if action.Recent.Path == "" {
			return
		}
		if action.Recent.IsDir {
			a.setWorkspace(action.Recent.Path)
		} else {
			a.sidebar.selectedPath = action.Recent.Path
			a.openNoteInTab(action.Recent.Path)
		}
		return
	case explorer.StartDrag:
		a.sidebar.dragItem = action.Payload
		return
	case explorer.EndDrag:
		a.sidebar.dragItem = transfer.VaultItem{}
		return
	case explorer.DropEntries:
		paths := action.ItemIDs
		if len(paths) == 0 && action.Payload.Path != "" {
			paths = []string{action.Payload.Path}
		}
		a.moveTreeEntries(paths, a.vaultFileUseCases().DestinationForPath(action.ID))
		return
	case explorer.DropNative:
		a.dropExplorerTransfer(action.Drop, a.vaultFileUseCases().DestinationForPath(action.ID))
		return
	case explorer.ImportFiles:
		a.importExplorerFiles(action.Paths, a.vaultFileUseCases().DestinationForPath(action.ID))
		return
	case explorer.InvokeCommand, explorer.InvokeContextCommand:
		switch action.CommandID {
		case explorer.CommandOpenFile:
			a.openFileDialog()
			return
		case explorer.CommandOpenFolder:
			a.openFolderDialog()
			return
		case explorer.CommandChangeIcon:
			a.openNavIconPicker(action.ID)
			return
		}
	}
	explorer.HandleAction(action, explorer.ActionPorts{
		CreateNote: func(directory string) (string, error) {
			return a.vaultFileUseCases().CreateUntitledNote(directory, i18n.DocumentUntitled())
		},
		CreateFolder: func(directory string) error {
			_, err := a.vaultFileUseCases().CreateDefaultFolder(directory, i18n.FilesNewFolderDefault())
			return err
		},
		Open: a.requestOpen,
		OnError: func(err error) {
			a.notice(i18n.CommonCreateFailed(err.Error()))
			a.invalidate()
		},
		Invalidate: func() {
			if a.storage.directoryCatalog != nil {
				// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
				a.storage.directoryCatalog.Invalidate()
			}
			if a.features.fileTree != nil {
				a.features.fileTree.InvalidateRows()
			}
			a.invalidate()
		},
	})
}

// openNavIconPicker opens the navigation-icon picker for one tree row.
func (a *App) openNavIconPicker(path string) {
	if a == nil || a.surfaces.navIconPicker == nil || path == "" {
		return
	}
	if a.surfaces.navIconPicker.Open(path) {
		// The row the picker anchors to reports itself as the sidebar builds,
		// and the sidebar is retained: rebuild it so the anchor exists before
		// the host is asked to place the panel.
		a.refreshSidebar()
		a.refreshOverlays()
		a.invalidate()
	}
}

func (a *App) moveTreeEntries(paths []string, destination string) {
	if a == nil || destination == "" || len(paths) == 0 {
		return
	}
	mutation, err := a.vaultFileUseCases().MoveFiles(paths, destination)
	if err != nil {
		a.notice(i18n.CommonMoveFailed(err.Error()))
		return
	}
	a.applyTreeMoves(mutation.Moves)
	a.invalidate()
}

func (a *App) importExplorerFiles(paths []string, destination string) {
	if a == nil || destination == "" || len(paths) == 0 {
		return
	}
	if _, err := a.vaultFileUseCases().ImportFiles(paths, destination); err != nil {
		a.notice(i18n.CommonImportFailed(err.Error()))
		return
	}
	if a.storage.directoryCatalog != nil {
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		a.storage.directoryCatalog.Invalidate()
	}
	if a.features.fileTree != nil {
		a.features.fileTree.InvalidateRows()
	}
	a.invalidate()
}

func (a *App) dropExplorerTransfer(drop mygotransfer.Drop, destination string) {
	b, err := drop.Data.Read(mygotransfer.Format("application/x-tarn-vault-item+json"))
	if err != nil {
		return
	}
	var payload struct {
		Path  string `json:"path"`
		Items []struct {
			Path string `json:"path"`
		} `json:"items"`
	}
	if err := json.Unmarshal(b, &payload); err != nil {
		a.notice(i18n.FilesReadDropFailed())
		return
	}
	paths := make([]string, 0, len(payload.Items)+1)
	for _, item := range payload.Items {
		if item.Path != "" {
			paths = append(paths, item.Path)
		}
	}
	if len(paths) == 0 && payload.Path != "" {
		paths = append(paths, payload.Path)
	}
	if len(paths) == 0 {
		a.notice(i18n.FilesReadDropFailed())
		return
	}
	if drop.Operation == mygotransfer.Move {
		a.moveTreeEntries(paths, destination)
		return
	}
	a.importExplorerFiles(paths, destination)
}

func (a *App) applyTreeMoves(moves []vaultfiles.FileMove) {
	if a == nil {
		return
	}
	// A moved directory needs a full rescan, not the two changed paths a
	// file move needs: the catalog's incremental update enumerates the
	// directory but not the children that moved with it, so the tree would
	// show the folder and hide everything inside until a reset. The watcher
	// is no help — it reports the moved name, not the subtree beneath it.
	movedTree := false
	for _, move := range moves {
		remap := func(path string) string { return remapMovedPath(path, move) }
		if a.features.fileTree != nil {
			a.features.fileTree.RemapIDs(remap)
		}
		selected := remap(a.sidebar.selectedPath)
		// A document that left the vault's own tree — outside it, or in its
		// trash — cannot be a selection or a tab any more. Everything else
		// follows its file, whatever kind of document the pane shows.
		if a.tabTargetLeavesDocuments(move.Target) {
			if pathAtOrInside(move.Target, selected) {
				selected = ""
			}
			a.closeTabsUnder(move.Source)
		} else {
			if a.storage.recents != nil {
				_ = a.storage.recents.Add(move.Target, false)
			}
			a.relocateTabDocuments(move)
		}
		a.sidebar.selectedPath = selected
		if info, err := os.Stat(move.Target); err == nil && info.IsDir() {
			movedTree = true
		}
		if a.workspace.vault != nil {
			_ = a.workspace.vault.Refresh(move.Source, move.Target)
		}
	}
	if movedTree && a.workspace.vault != nil {
		_ = a.workspace.vault.Refresh()
	}
	if a.storage.directoryCatalog != nil {
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		a.storage.directoryCatalog.Invalidate()
	}
	if a.features.fileTree != nil {
		a.features.fileTree.InvalidateRows()
	}
	// A move is a model change the retained sidebar and overview must build
	// again; a repaint alone would keep the rows the old catalog projected.
	a.refreshSidebar()
	a.invalidate()
}

func remapMovedPath(path string, move vaultfiles.FileMove) string {
	rel, err := filepath.Rel(move.Source, path)
	if err != nil || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.Join(move.Target, rel)
}

func (a *App) queueLinkIndexSnapshot() {
	if a == nil || a.features.activeLinks == nil {
		return
	}
	if a.workspace.vault == nil {
		a.features.activeLinks.Clear()
		return
	}
	a.features.activeLinks.ScheduleDocument(a.documentPath(), a.diskSource(), time.Now())
}

func (a *App) linkIndexTick() {
	c := ui.Current()
	if a == nil || a.features.activeLinks == nil || a.workspace.vault == nil {
		return
	}
	// While a write is in flight the durable revision, not the newer buffer,
	// is what the vault represents. Overlaying the buffer here would replace
	// the revision the save is about to acknowledge; the pending ticket is
	// applied once the write completes.
	if commands := a.noteEditor(); commands != nil && commands.PersistenceState().IsSaving() {
		return
	}
	ticket, remaining, ready := a.features.activeLinks.Take(time.Now())
	if remaining > 0 {
		if c != nil {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(remaining, a.invalidate)
		}
		return
	}
	if !ready {
		return
	}
	session := a.workspace.vault
	go func() {
		result := a.features.activeLinks.Apply(ticket, session)
		a.onMain(func() {
			if a.workspace.vault != session {
				return
			}
			snapshot, accepted := a.features.activeLinks.Accept(result, a.documentPath(), a.diskSource())
			if !accepted {
				return
			}
			a.workspace.vaultSnapshot = snapshot
			if a.noteEditor() != nil {
				a.configureActiveNote(0)
			}
			a.invalidate()
		})
	}()
}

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

func (a *App) vaultFileUseCases() *vaultfiles.FileUseCases {
	if a == nil {
		return vaultfiles.NewFileUseCases("", nil, nil)
	}
	return vaultfiles.NewFileUseCases(a.root, a.storage.fileOperations, func(path string) bool {
		if a.storage.fileOperations == nil {
			return false
		}
		kind, err := a.storage.fileOperations.Kind(path)
		return err == nil && kind == vaultfiles.EntryDirectory
	})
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

// memoryDiagnosticsSnapshot composes measurements from the active editor and
// shared Markdown renderer for the opt-in diagnostics service. It is part of
// application assembly because only App knows which hosted feature is active.
func (a *App) memoryDiagnosticsSnapshot() MemorySnapshot {
	if a == nil {
		return MemorySnapshot{}
	}
	a.mainMu.Lock()
	var editor EditorSnapshot
	if note := a.noteEditor(); note != nil {
		state := note.MemorySnapshot()
		editor = EditorSnapshot{
			SourceBytes: state.SourceBytes, Leaves: state.Leaves, VirtualLayout: state.VirtualLayout,
			ImageCandidateLeaves: state.ImageCandidateLeaves, ImageAssetViews: state.ImageAssetViews,
			ImageAssets: state.ImageAssets, LoadedImageAssets: state.LoadedImageAssets,
			ImagePixelBytes: state.ImagePixelBytes,
		}
	}
	vaultReady := a.workspace.vault != nil && a.workspace.vaultSnapshot.Ready
	a.mainMu.Unlock()
	pending, active := markdownui.ImageDecodeQueueStats()
	cacheEntries, cacheBytes := markdownui.ImageAssetCacheStats()
	bitmapEntries, bitmapBytes := imagebitmap.Stats()
	io := images.LocalIOStats()
	encodedEntries, encodedBytes := images.EncodedCacheStats()
	return MemorySnapshot{
		VaultReady: vaultReady, Editor: editor,
		ImageCacheEntries: cacheEntries, ImageCacheEstimatedBytes: cacheBytes,
		ImageBitmapEntries: bitmapEntries, ImageBitmapBytes: bitmapBytes,
		ImageIOCalls: io.Stats + io.Evals + io.Reads, ImageIOHits: io.StatHits + io.EvalHits,
		ImageIOTime:         int64(io.StatTime + io.EvalTime + io.ReadTime),
		ImageEncodedEntries: encodedEntries, ImageEncodedBytes: encodedBytes,
		ImageDecodePending: pending, ImageDecodeActive: active,
	}
}

// linkNavigation composes the application use case with the active vault's
// file-kind capability. It owns target policy; App only enacts its result.
func (a *App) linkNavigation() *applicationvault.LinkNavigation {
	return applicationvault.NewLinkNavigation(a.storage.fileOperations, a.storage.imageFiles)
}

func (a *App) linkPreviewPorts() linkpreview.Ports {
	return linkpreview.Ports{
		Suppressed: func() bool {
			return a.imagePreviewOpen() || a.tablePreviewOpen() || a.features.workspaceSearch.IsOpen()
		},
		ResolveImage: func(target string) (string, bool) {
			return a.linkNavigation().ResolveWikiImage(a.workspace.vault, a.documentPath(), target)
		},
		ResolveNote: func(target string) (linkpreview.NoteTarget, bool) {
			note, ok := a.linkNavigation().ResolveWikiPreview(a.workspace.vault, a.documentPath(), target)
			if !ok {
				return linkpreview.NoteTarget{}, false
			}
			return linkpreview.NoteTarget{Title: note.Title, Path: note.Path, Source: note.Source, Offset: note.Offset, Root: note.Root}, true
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
		MarkdownOptions: func(note linkpreview.NoteTarget) markdownui.Options {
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

func (a *App) openImagePreview(source string) {
	if a != nil && a.surfaces.imagePreview != nil {
		if a.surfaces.linkPreview != nil {
			a.surfaces.linkPreview.Clear()
		}
		_ = a.surfaces.imagePreview.Open(source)
	}
}

func (a *App) openMermaidPreview(source string, result diagrams.Result) {
	if a == nil || a.windowing.windows == nil || a.surfaces.mermaidPreview == nil {
		return
	}
	if err := a.surfaces.mermaidPreview.Open(viewer.MermaidRequest{Source: source, Model: result}); err != nil {
		a.notice(err.Error())
	}
}

func (a *App) closeImagePreview() {
	if a != nil && a.surfaces.imagePreview != nil {
		a.surfaces.imagePreview.Close()
	}
}

func (a *App) imagePreviewOpen() bool {
	return a != nil && a.surfaces.imagePreview != nil && a.surfaces.imagePreview.IsOpen()
}

// openTablePreview opens the whole-table preview from the editor's detached
// snapshot. Table alignment types cross the seam unchanged; the preview copies
// the cells again, so later edits cannot reach it.
func (a *App) openTablePreview(snapshot editorui.TableSnapshot) {
	if a == nil || a.surfaces.tablePreview == nil {
		return
	}
	if a.surfaces.linkPreview != nil {
		a.surfaces.linkPreview.Clear()
	}
	err := a.surfaces.tablePreview.Open(viewer.TableSnapshot{
		Cells: snapshot.Cells, Alignments: snapshot.Alignments, HeaderRows: snapshot.HeaderRows,
	})
	if err != nil {
		a.notice(err.Error())
	}
}

// tablePreviewFont is the document's body type when the preview opens. The
// preview continues the page's type instead of shrinking to a card's.
func (a *App) tablePreviewFont() viewer.Font {
	family := ""
	if a != nil && a.features.settings != nil {
		font := a.features.settings.Runtime().Font
		if font.Document.Family != "" {
			family = editorFontFamily(font)
		}
	}
	return viewer.Font{Family: family, Size: a.editorBodySize(), LineHeight: a.editorBodyLineHeight()}
}

func (a *App) tablePreviewOpen() bool {
	return a != nil && a.surfaces.tablePreview != nil && a.surfaces.tablePreview.IsOpen()
}

// persistWorkspace records state, ignoring the expected ErrUnavailable and showing other errors once.
func (a *App) persistWorkspace(state workspace.State) {
	if err := a.workspaceRestorer.Persist(state); err != nil && !errors.Is(err, workspace.ErrUnavailable) && err.Error() != a.statusLine.text {
		a.notice(err.Error())
	}
}

type statusLine struct {
	text string
	at   time.Time
	busy bool
}

type cursorState struct {
	hidden bool
	until  time.Time
}

type renameState struct {
	display     *typeDisplay
	inline      *sidebar.RenameEdit
	everywhere  *typeRenameEverywhere
	undo        *lastTypeRename
	write       func(path string, data []byte) error
	recover     *typeRenameRecovery
	recoverSeam func()
}

type agentState struct {
	mutations    *applicationagent.WorkspaceMutationService
	events       *events.Dispatcher[applicationagent.WorkspaceMutation]
	subscription *events.Subscription
	host         *agentui.Panel
	newWorkspace func(string, applicationagent.CurrentDocument) (applicationagent.WorkspacePort, error)
}

type surfaceState struct {
	imagePreview    viewer.ImageHost
	tablePreview    viewer.TableHost
	imagePanes      map[workspace.PaneID]*paneImage
	mediaSizes      sync.Map
	quickOpen       *quickopenui.Controller
	mermaidPreview  viewer.MermaidHost
	backlinksHandle hostingui.Handle
	linkPreview     linkpreview.Host
	navIconPicker   *naviconpicker.Controller
	navIconAnchor   ui.Element
}

type dialogState struct {
	documentDialogs *documentdialogs.Handle
	migrationHost   *documentdialogs.MigrationHost
	exportMenu      *dialogsui.ExportController
	exportHost      *dialogsui.ExportHost
	commandPalette  *commandpalette.Controller
	fileDialogs     *filedialogs.Controller
}

type windowState struct {
	win            *mygo.Window
	primary        *windowSession
	sessions       []*windowSession
	viewing        *windowSession
	focused        *windowSession
	openWindow     func(*windowSession) *mygo.Window
	openToolWindow func(func(), string, int, int, func()) *mygo.Window
	windows        *hostingui.Manager
}

type workspaceState struct {
	vault         *applicationvault.VaultSession
	vaultSnapshot applicationvault.SessionSnapshot
	session       *workspace.WorkspaceSession
	windowService *applicationwindow.Service
	host          *workspaceui.Controller
	workbench     *shellui.WorkbenchHost
	lifecycle     *shellui.WorkspaceLifecycle
	state         workspace.State
	activePane    workspace.PaneID
	paneDocuments map[workspace.PaneID]*paneDocument
}

type storageState struct {
	config           config.Repository
	fileOperations   vaultfiles.FileOperationPort
	noteProps        *vaultfiles.NoteProperties
	imageCache       images.CacheStore
	imageFiles       images.LocalFiles
	thumbnailCache   thumbnail.CacheStore
	thumbnails       *thumbnail.Store
	temporaryImages  document.TemporaryImageStore
	recents          *workspace.RecentItems
	directoryCatalog *vaultfiles.DirectoryCatalog
}

type featureHosts struct {
	workspaceSearch *searchui.Controller
	fileTree        *explorer.Controller
	outline         *outlineui.Handle
	findReplace     *findreplaceui.Controller
	focusedPanel    commands.PanelID
	lastPanelAction commands.ActionID
	properties      *propertypanel.Controller
	activeLinks     *applicationvault.ActiveLinkIndex
	settings        *Controller
}
