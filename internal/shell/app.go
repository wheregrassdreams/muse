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
	"errors"
	"sync"
	"time"

	"github.com/egoist/mygo"
	mygoi18n "github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	applicationagent "github.com/wheregrassdreams/tarn/agent"
	"github.com/wheregrassdreams/tarn/config"
	"github.com/wheregrassdreams/tarn/document"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/events"
	"github.com/wheregrassdreams/tarn/i18n"
	applicationdocuments "github.com/wheregrassdreams/tarn/internal/application/documents"
	library "github.com/wheregrassdreams/tarn/internal/application/library"
	applicationwindow "github.com/wheregrassdreams/tarn/internal/application/window"
	"github.com/wheregrassdreams/tarn/internal/exporter"
	agentui "github.com/wheregrassdreams/tarn/internal/shell/features/agent"
	"github.com/wheregrassdreams/tarn/internal/shell/features/dialogs"
	explorer "github.com/wheregrassdreams/tarn/internal/shell/features/explorer"
	"github.com/wheregrassdreams/tarn/internal/shell/features/linkpeek"
	naviconpicker "github.com/wheregrassdreams/tarn/internal/shell/features/naviconpicker"
	outlineui "github.com/wheregrassdreams/tarn/internal/shell/features/outline"
	"github.com/wheregrassdreams/tarn/internal/shell/features/palette"
	propertypanel "github.com/wheregrassdreams/tarn/internal/shell/features/properties"
	"github.com/wheregrassdreams/tarn/internal/shell/features/search"
	"github.com/wheregrassdreams/tarn/internal/shell/features/tabs"
	"github.com/wheregrassdreams/tarn/internal/shell/features/vaulthome"
	"github.com/wheregrassdreams/tarn/internal/shell/features/viewer"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/noteeditor"
	"github.com/wheregrassdreams/tarn/internal/shell/overlay"
	"github.com/wheregrassdreams/tarn/internal/shell/sidebar"
	"github.com/wheregrassdreams/tarn/internal/shell/window"
	commands "github.com/wheregrassdreams/tarn/internal/ui/commands"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	"github.com/wheregrassdreams/tarn/internal/ui/image/thumbnail"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"github.com/wheregrassdreams/tarn/markdown/images"
	mdoc "github.com/wheregrassdreams/tarn/markdown/render"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	vaulticonapp "github.com/wheregrassdreams/tarn/vault/iconpreferences"

	"github.com/wheregrassdreams/tarn/internal/shell/features/settings"
	hostingui "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	vaultfiles "github.com/wheregrassdreams/tarn/vault/files"
	"github.com/wheregrassdreams/tarn/workspace"
)

// App is the window's state: everything the view reads and the actions write.
type App struct {
	// sidebarRev rebuilds only the sidebar when its model changes; workspaceRev
	// does the same for the page/editor area.
	sidebarRev    *ui.Signal[uint64]
	workspaceRev  *ui.Signal[uint64]
	editorVisible *ui.Signal[bool]
	override      *window.Mode
	// strips are the tab bars of the live windows: one retained strip per
	// window context, with its own scroll, hover, press and drag.
	strips     map[*ui.Context]*stripEntry
	tabsView   *tabs.Projection
	overlayRev *ui.Signal[uint64]
	// overlays is the first window's OverlayHost: one retained layer that
	// owns the stack, backdrop, Escape, focus and placement of its dialogs
	// and pickers. It is bound from the window's handler context after the
	// frame's layers are in place, so the overlay scope's own rebuilds
	// cannot take it down.
	overlays *overlay.Host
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
	// linkHover bridges editor hover reports to the link preview host;
	// linkAnchor resolves its document anchors against the live editor.
	linkHover  *noteeditor.HoverBridge
	linkAnchor noteeditor.AnchorResolver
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
		overlays:      overlay.New(),
		navPickerRev:  ui.NewSignal(uint64(0)),
		agentState:    agentState{events: events.New[applicationagent.WorkspaceMutation]()},
		sidebar:       sidebarState{scroll: ui.NewScrollState()},
		panelState: panelState{
			flat:         false,
			tabsInside:   true,
			themeApplied: -1,
		},
		home:            homeState{visible: true, cards: make(map[homeCardKey]vaulthome.Card), scroll: ui.NewScrollState()},
		library:         libraryState{activeCollection: library.IDRecent},
		previewDocs:     make(map[string]*mdoc.Doc),
		pendingRestores: make(map[workspace.PaneID]historyRestore),
		features:        featureHosts{focusedPanel: commands.PanelIDEditor, fileTree: explorer.NewController(), outline: outlineui.NewHandle(), workspaceSearch: search.NewWorkspaceController(nil), activeLinks: &applicationvault.ActiveLinkIndex{}},
		storage:         storageState{directoryCatalog: vaultfiles.NewDirectoryCatalog()},
		workspace:       workspaceState{paneDocuments: make(map[workspace.PaneID]*paneDocument)},
		windowing:       windowState{primary: &window.Session{WindowSession: applicationwindow.NewWindowSession("primary", "", "", true)}},
		documents:       documentPorts{},
		dialogs:         dialogState{documentDialogs: dialogs.NewDocumentDialogHandle(), commandPalette: palette.NewCommandPaletteController()},
		surfaces:        surfaceState{imagePanes: make(map[workspace.PaneID]*paneImage)},
		tabs:            tabsState{},
	}
	a.applyDependencies(deps, true)
	// The document facade owns the read-side use cases; App localizes the
	// errors a feature surface presents.
	a.documents.service = applicationdocuments.New(applicationdocuments.Ports{
		Repository: a.documents.repository, Recovery: a.documents.recovery, History: a.documents.history,
	})
	a.features.findReplace = search.NewFindReplaceController(search.Options{
		Handle: search.NewFindReplaceHandle(),
		Ports: search.Ports{
			Editor: search.NewEditorAdapter(
				func() noteeditor.Commands { return a.noteEditor() },
				func(err error) { a.notice(err.Error()) },
			),
			Invalidate: a.invalidate,
		},
	})
	a.dialogs.fileDialogs = dialogs.NewFileDialogController(dialogs.Ports{
		Busy: func() bool { return a.statusLine.busy },
		Choose: func(_ context.Context, request dialogs.Request) ([]string, error) {
			options := mygo.OpenDialogOptions{Parent: a.windowing.win, Title: request.Title, Directory: request.Kind == dialogs.SelectFolder}
			if request.Kind == dialogs.SelectFile && request.FilterName != "" {
				options.Filters = []mygo.FileFilter{{Name: request.FilterName, Extensions: append([]string(nil), request.Extensions...)}}
			}
			return openDialog(options)
		},
		ChooseSave: func(_ context.Context, request dialogs.Request) (string, error) {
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
	a.dialogs.exportHost = dialogs.NewExportHost(dialogs.ExportPorts{
		Busy:              func() bool { return a.statusLine.busy },
		ImageDocumentOpen: a.imageDocumentOpen,
		Document: func() dialogs.ExportDocument {
			path, source := a.documentPath(), a.documentSource()
			return dialogs.ExportDocument{Title: document.DocumentTitle(source, path), SourcePath: path, Source: source}
		},
		Spec: func(format dialogs.ExportFormat, doc dialogs.ExportDocument) dialogs.ExportSpec {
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
			return dialogs.ExportSpec{Label: label, Extension: extension, DefaultName: baseName + "." + extension}
		},
		ChoosePath: func(_ context.Context, spec dialogs.ExportSpec) (string, error) {
			return saveDialog(mygo.SaveDialogOptions{
				Parent: a.windowing.win, Title: spec.Label, DefaultPath: spec.DefaultName,
				Filters: []mygo.FileFilter{{Name: spec.Label, Extensions: []string{spec.Extension}}},
			})
		},
		Prepare: func(ctx context.Context, request dialogs.ExportRequest) ([]byte, error) {
			appFormat := applicationExportFormat(request.Format)
			return (exporter.Service{PDF: dialogs.MyGoPDFRenderer{}}).PrepareExport(ctx, exporter.Request{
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
	a.dialogs.exportMenu = dialogs.NewExportController(func(action dialogs.ExportAction) {
		a.dialogs.exportHost.Select(action.Format)
	})
	a.dialogs.migrationHost = dialogs.NewMigrationHost(a.dialogs.documentDialogs, dialogs.MigrationPorts{
		Source: a.coreMigrationSource,
		IsCurrent: func(source dialogs.MigrationSource) bool {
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
		Refresh: func(source dialogs.MigrationSource, paths []string) {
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
		Placement:  hostingui.Placement{Host: window.MainHost, Layer: hostingui.Overlay},
		Invalidate: a.invalidate,
		OnError:    func(err error) { a.notice(err.Error()) },
	})
	a.features.settings = settings.NewNativeHost(settings.NativePorts{
		Configuration: deps.Configuration,
		Assistant:     a.agentState.host,
		SettingsPath:  deps.AssistantSettingsLocation,
		ApplyEditor: func(editor settings.Editor) {
			if commands := a.noteEditor(); commands != nil && commands.ModalCommands() != nil {
				commands.ModalCommands().SetKeymap(editor.Keymap)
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
		ApplyTheme: func(settings.ThemeMode) {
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
	a.surfaces.quickOpen = palette.NewNativeHost(palette.NativePorts{
		Vault: a.workspace.vault, Windows: a.windowing.windows,
		OnOpen: func(path string) {
			a.sidebar.selectedPath = path
			a.openNoteInTab(path)
		},
		OnClose: a.invalidate,
	})
	a.linkHover = &noteeditor.HoverBridge{
		Commands: a.noteEditor,
		Pane:     a.focusedPane,
		Host: func() noteeditor.HoverHost {
			if a.surfaces.linkPreview == nil {
				return nil
			}
			return a.surfaces.linkPreview
		},
		Invalidate: a.invalidate,
	}
	a.linkAnchor = noteeditor.AnchorResolver{
		Commands: a.noteEditor,
		Pane:     a.focusedPane,
		Enabled:  func() bool { return !a.home.visible },
	}
	a.surfaces.linkPreview = linkpeek.NewController(linkpeek.ControllerOptions{Ports: a.linkPreviewPorts()})
	a.initializeWorkspace(deps.Workspace)
	a.documents.save = noteeditor.NewSaveActions(noteeditor.SaveActionPorts{
		Workflows:    a.documentWorkflows,
		CurrentPath:  a.documentPath,
		UntitledName: i18n.DocumentUntitled,
		RequestSaveAs: func(defaultPath string) {
			if a.dialogs.fileDialogs == nil {
				return
			}
			a.dialogs.fileDialogs.SaveFile(dialogs.Request{
				Title: i18n.CommonSaveFile(), DefaultPath: defaultPath,
				FilterName: i18n.CommonTextFiles(), Extensions: doctypes.EditableExtensions(),
			})
		},
		RecordSavedPath: func(path string) {
			if a.workspace.session == nil {
				return
			}
			if plan, err := a.workspace.session.RecordActiveDocument(workspace.ActiveDocumentSnapshot{Path: path, PaneID: a.focusedPane()}); err == nil {
				a.workspace.activePane = plan.PaneID
				a.refreshTabs()
				a.persistWorkspace(a.tabsSnapshot())
			}
		},
		SelectPath:  func(path string) { a.sidebar.selectedPath = path },
		NotifyError: func(err error) { a.notice(i18n.CommonSaveError(err.Error())) },
		NotifySaved: func() { a.notice(i18n.DocumentSaved()) },
		Invalidate:  a.invalidate,
	})
	a.initializeWindow()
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
	a.tabsView = tabs.New(session)
	a.workspace.windowService = applicationwindow.New(session, applicationwindow.Policy{MaxPanes: 1})
	a.refreshTabs()
	if restoredRoot := plan.State.VaultPath; restoredRoot != "" {
		a.root = restoredRoot
	}
	a.workspace.host = window.NewController(window.Ports{
		Windows: a.windowing.windows, Host: window.MainHost, OpenPane: a.openWorkspacePane,
	})
	a.workspace.lifecycle = window.NewWorkspaceLifecycle(window.WorkspaceLifecyclePorts{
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
			if h := a.sidebarHost(nil); h != nil {
				h.SelectPanel(window.SurfaceFiles)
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
	a.refreshTabs()
	// A restored image tab is a document the window shows too: staying on the
	// landing grid would hide the picture the session asked to restore.
	if a.documentPath() != "" || a.documentSource() != "" || a.imageDocumentOpen() {
		a.home.visible = false
	}
	a.configureActiveNote(0)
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
// value from the root's frame snapshot, and the main area's header reads it
// from the current surface's status signal.
func (a *App) notice(message string) {
	if a == nil || message == "" {
		return
	}
	a.statusLine.text = message
	a.statusLine.at = time.Now()
	a.setHeaderStatus(message)
	a.invalidate()
}

// setHeaderStatus publishes the shell's notice to the current surface's
// header. A signal write updates the header's state cluster alone, so the
// status text changes without the body or the header's controls being rebuilt.
func (a *App) setHeaderStatus(text string) {
	commands := a.noteEditor()
	if commands == nil {
		return
	}
	if reads, ok := commands.(noteeditor.HeaderReadCommands); ok {
		reads.SetHeaderStatus(text)
	}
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
	quickOpen       *palette.QuickOpenController
	mermaidPreview  viewer.MermaidHost
	backlinksHandle hostingui.Handle
	linkPreview     linkpeek.Host
	navIconPicker   *naviconpicker.Controller
	navIconAnchor   ui.Element
}

type dialogState struct {
	documentDialogs *dialogs.DocumentDialogHandle
	migrationHost   *dialogs.MigrationHost
	exportMenu      *dialogs.ExportController
	exportHost      *dialogs.ExportHost
	commandPalette  *palette.CommandPaletteController
	fileDialogs     *dialogs.FileDialogController
}

type windowState struct {
	win            *mygo.Window
	primary        *window.Session
	sessions       []*window.Session
	viewing        *window.Session
	focused        *window.Session
	openWindow     func(*window.Session) *mygo.Window
	openToolWindow func(func(), string, int, int, func()) *mygo.Window
	windows        *hostingui.Manager
}

type workspaceState struct {
	vault         *applicationvault.VaultSession
	vaultSnapshot applicationvault.SessionSnapshot
	session       *workspace.WorkspaceSession
	windowService *applicationwindow.Service
	host          *window.Controller
	windowHost    *window.FrameHost
	lifecycle     *window.WorkspaceLifecycle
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
	workspaceSearch *search.WorkspaceController
	fileTree        *explorer.Controller
	outline         *outlineui.Handle
	findReplace     *search.FindReplaceController
	focusedPanel    commands.PanelID
	lastPanelAction commands.ActionID
	properties      *propertypanel.Controller
	activeLinks     *applicationvault.ActiveLinkIndex
	settings        *settings.Controller
}
