// Package nativeui is Muse's fully native shell: MyGo draws the window, the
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
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/muse-editor/markdown/diagrams"
	editorsource "github.com/wheregrassdreams/muse-editor/markdown/source"
	markdownsyntax "github.com/wheregrassdreams/muse-editor/markdown/syntax"
	"github.com/wheregrassdreams/tarn/document"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	applicationagent "github.com/wheregrassdreams/tarn/internal/agent"
	applicationdocuments "github.com/wheregrassdreams/tarn/internal/application/documents"
	library "github.com/wheregrassdreams/tarn/internal/application/library"
	applicationwindow "github.com/wheregrassdreams/tarn/internal/application/window"
	"github.com/wheregrassdreams/tarn/internal/config"
	editorui "github.com/wheregrassdreams/tarn/internal/editor"
	inlineui "github.com/wheregrassdreams/tarn/internal/editor/blocks/inline"
	noteeditor "github.com/wheregrassdreams/tarn/internal/editor/surface"
	"github.com/wheregrassdreams/tarn/internal/events"
	"github.com/wheregrassdreams/tarn/internal/exporter"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	mdoc "github.com/wheregrassdreams/tarn/internal/markdown"
	"github.com/wheregrassdreams/tarn/internal/markdown/images"
	agentui "github.com/wheregrassdreams/tarn/internal/shell/features/agent"
	backlinksui "github.com/wheregrassdreams/tarn/internal/shell/features/backlinks"
	"github.com/wheregrassdreams/tarn/internal/shell/features/commandpalette"
	documentdialogs "github.com/wheregrassdreams/tarn/internal/shell/features/dialogs/document"
	dialogsui "github.com/wheregrassdreams/tarn/internal/shell/features/dialogs/export"
	filedialogs "github.com/wheregrassdreams/tarn/internal/shell/features/dialogs/files"
	explorer "github.com/wheregrassdreams/tarn/internal/shell/features/explorer"
	imagepageui "github.com/wheregrassdreams/tarn/internal/shell/features/imagepage"
	imagepreviewui "github.com/wheregrassdreams/tarn/internal/shell/features/imagepreview"
	linkpreview "github.com/wheregrassdreams/tarn/internal/shell/features/linkpreview"
	"github.com/wheregrassdreams/tarn/internal/shell/features/mermaidpreview"
	naviconpicker "github.com/wheregrassdreams/tarn/internal/shell/features/naviconpicker"
	outlineui "github.com/wheregrassdreams/tarn/internal/shell/features/outline"
	propertypanel "github.com/wheregrassdreams/tarn/internal/shell/features/properties"
	quickopenui "github.com/wheregrassdreams/tarn/internal/shell/features/quickopen"
	findreplaceui "github.com/wheregrassdreams/tarn/internal/shell/features/search/findreplace"
	searchui "github.com/wheregrassdreams/tarn/internal/shell/features/search/workspace"
	"github.com/wheregrassdreams/tarn/internal/shell/features/sidebar"
	tablepreviewui "github.com/wheregrassdreams/tarn/internal/shell/features/tablepreview"
	tabsui "github.com/wheregrassdreams/tarn/internal/shell/features/tabs"
	"github.com/wheregrassdreams/tarn/internal/shell/features/vaulthome"
	shellui "github.com/wheregrassdreams/tarn/internal/shell/workbench"
	commands "github.com/wheregrassdreams/tarn/internal/ui/commands"
	keybindings "github.com/wheregrassdreams/tarn/internal/ui/commands/keybindings"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dragdrop"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	"github.com/wheregrassdreams/tarn/internal/ui/image/thumbnail"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"github.com/wheregrassdreams/tarn/internal/ui/popup"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	vaulticonapp "github.com/wheregrassdreams/tarn/vault/iconpreferences"

	"github.com/wheregrassdreams/tarn/internal/core/workspace"
	workspaceui "github.com/wheregrassdreams/tarn/internal/shell/panes/workspace"
	hostingui "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	vaultfiles "github.com/wheregrassdreams/tarn/vault/files"
	vaultlinks "github.com/wheregrassdreams/tarn/vault/links"
)

// saveDialog is the NativeUI platform seam used by export integration tests.
// Production delegates to MyGo's system save panel.
var saveDialog = mygo.Dialog.Save
var openDialog = mygo.Dialog.Open

// App is the window's state: everything the view reads and the actions write.
type App struct {
	configRepository           config.Repository
	assistantSettingsLocation  string
	newWatcher                 func(root string) (applicationvault.WatcherPort, error)
	documentRepository         document.Repository
	documentRecovery           document.RecoveryRepository
	documentHistory            document.HistoryRepository
	documentsService           *applicationdocuments.Service
	documentExportWriter       exporter.Writer
	metadataReader             document.MetadataReader
	documentEvents             *events.Dispatcher[document.DocumentSaved]
	documentSubscription       *events.Subscription
	agentWorkspaceMutations    *applicationagent.WorkspaceMutationService
	agentWorkspaceEvents       *events.Dispatcher[applicationagent.WorkspaceMutation]
	agentWorkspaceSubscription *events.Subscription
	vaultSearchReconciler      applicationvault.SearchReconciler
	newVaultIndex              applicationvault.IndexFactory
	newVaultCatalog            applicationvault.CatalogFactory
	fileOperations             vaultfiles.FileOperationPort
	// noteProps caches the reconcile backend; it depends only on the
	// fileOperations port and the session registry, both app-lifetime.
	noteProps             *vaultfiles.NoteProperties
	imageCacheStore       images.CacheStore
	imageLocalFiles       images.LocalFiles
	thumbnailCache        thumbnail.CacheStore
	thumbnails            *thumbnail.Store
	temporaryImageStore   document.TemporaryImageStore
	openExternal          func(string) error
	workspaceEvents       *events.Dispatcher[workspace.WorkspaceRestored]
	workspaceRestorer     *workspace.Restorer
	workspaceSubscription *events.Subscription
	documents             *documentdialogs.Handle
	migrationHost         *documentdialogs.MigrationHost
	exportMenu            *dialogsui.ExportController
	exportHost            *dialogsui.ExportHost
	vault                 *applicationvault.Session
	vaultSnapshot         applicationvault.Snapshot
	pendingLinks          bool
	pendingWiki           string
	workspaceSearch       *searchui.Host
	indexedPath           string
	indexedOffset         int
	indexedRevision       string
	win                   *mygo.Window
	// primary is the first window's session. It owns the state only the first
	// window has (its history today), so a window's state never lives in two
	// places. viewing stays nil for the first window: it follows the shared
	// workspace's active tab rather than a stored tab.
	primary *windowSession
	// sessions are the extra windows, each a view of the shared workspace.
	// viewing is the session whose frame is being built; nil for the first
	// window, which follows the workspace's active tab.
	sessions []*windowSession
	viewing  *windowSession
	// noteOnlyMenuItems are the native File menu's commands a picture tab must
	// not offer: Save and Save As. They are kept as state holders so the menu
	// can hide and restore them as the shown document changes.
	noteOnlyMenuItems []*mygo.MenuItem
	noteMenuSynced    bool
	noteMenuAvailable bool
	// focusedSession is the session whose window has the keyboard; app-wide
	// commands (menus, shortcuts) act on its document. nil is the first window,
	// which the workspace's own focus already names.
	focusedSession *windowSession
	// openWindow is the toolkit seam that gives a session a window. Run
	// installs the shell's factory; the headless toolkit has no application
	// to open windows in, so the seam stays nil until then.
	openWindow func(*windowSession) *mygo.Window
	// openToolWindow is the seam for a window that draws its own header and
	// close, as the font lab does. nil until Run installs the shell's factory.
	openToolWindow   func(func(*ui.Context), string, int, int, func()) *mygo.Window
	windows          *hostingui.Manager
	workspaceSession *workspace.Session
	// windowService applies a window's focus, tab activation, split and pane
	// close to the shared workspace and keeps that window's session in step.
	// The app passes the session it wants updated; the service owns the
	// transitions and the single-pane policy.
	windowService      *applicationwindow.Service
	workspaceHost      *workspaceui.Host
	workbench          *shellui.WorkbenchHost
	workspaceLifecycle *shellui.WorkspaceLifecycle
	workspaceState     workspace.State
	activePane         workspace.PaneID
	// paneDocuments is the persistence workflow of every live pane surface.
	// A pane's content creates it and that content's close releases it, so a
	// workflow never outlives the pane it saves.
	paneDocuments map[workspace.PaneID]*paneDocument
	imagePreview  imagepreviewui.Host
	tablePreview  tablepreviewui.Host
	// imageDocument is the focused-pane viewer an external caller can still
	// ask for (the assistant's "open this image" effect). An image note opened
	// by the user is an ordinary tab, and imagePanes owns those pane surfaces.
	imageDocument *imagepageui.Controller
	imagePanes    map[workspace.PaneID]*paneImage
	// mediaSizes caches a media document's intrinsic size by path. The
	// properties sheet asks once per frame while it is open; a header read per
	// frame would be a file read per frame.
	mediaSizes           sync.Map
	documentSave         *noteeditor.SaveActions
	quickOpen            *quickopenui.Controller
	mermaidPreviewHandle hostingui.Handle
	backlinksHandle      hostingui.Handle
	linkPreview          linkpreview.Host
	navIconPicker        *naviconpicker.Host
	navIconAnchor        ui.Element
	// typeDisplay is the per-vault icon and label registry of the sidebar's
	// type rows; rename is the one row being renamed in place, nil when none
	// is.
	typeDisplay *typeDisplay
	rename      *sidebar.RenameEdit
	// typeRename is the vault-wide type rename dialog, and typeRenameUndo the
	// last successful run it can reverse. typeRenameWrite is a test seam for
	// the vault write; nil uses the platform's atomic writer.
	typeRename      *typeRenameEverywhere
	typeRenameUndo  *lastTypeRename
	typeRenameWrite func(path string, data []byte) error
	// typeRenameRecover is the startup pass that finishes or restores a
	// journal an interrupted rename left; typeRenameRecoverSeam is a test
	// seam that holds that pass open across frames.
	typeRenameRecover     *typeRenameRecovery
	typeRenameRecoverSeam func()

	// commandpalette owns its transient query, selection, and open state.
	commandPalette *commandpalette.Host
	fileDialogs    *filedialogs.Host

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
	// flat 是"Anytype 那种扁平"：编辑器不再是一张浮起的卡片，没有描边、
	// 没有圆角、没有投影，和窗口同色，页面直接铺满。关掉就是现在的卡片。
	flat       bool
	flatForced bool
	// tabsInside keeps the tab strip on the editor surface. When false the
	// strip is a separate chrome bar above the editor.
	tabsInside bool
	tabsForced bool
	// homeVisible shows the active collection's overview instead of the
	// editor. Tabs stay alive behind it; selecting a tab returns to the note.
	homeVisible bool
	// collection-first sidebar state
	librarySnapshot      library.Snapshot
	libraryRoot          string
	libraryFilesRevision uint64
	libraryIndexRevision uint64
	libraryRecentKey     string
	libraryReady         bool
	activeCollection     string
	homeSearch           string
	homeMode             int
	homeScroll           ui.ScrollState
	homeScrollIndicator  scrollbar.Indicator
	homeGrid             vaulthome.GridState
	tabsScroll           ui.ScrollState
	// tabsDrag is the strip's reorder in flight: the tab out of the flow and
	// the gap where it would land.
	tabsDrag tabsui.DragState
	// tabPress is the pill's squeeze while it is held, tabPressed what the
	// strip reported this frame, and tabHover the pill the pointer rests on;
	// tabPreview owns the card's dwell, slide and leave grace.
	tabPress   tabsui.Press
	tabPressed tabsui.Pressed
	tabHold    tabPressState
	tabHover   tabsui.Hover
	// tabJoin is the chosen pill this frame, which the editor's own surface
	// reads to grow the joined tab's tongue under it.
	tabJoin    tabsui.Join
	tabPreview tabPreviewState
	// tabPreviewSnapshots keeps the page canvases of the tab under the pointer
	// and the few it just left, so returning to one is one image draw. It is
	// bounded; a snapshot is only ever taken on a miss, inside the card's
	// paint.
	tabPreviewSnapshots tabPreviewSnapshots
	sidebarScroll       ui.ScrollState
	// sidebarScrollIndicator keeps the sidebar's bar on screen only while a
	// real offset change is recent. The lane in the view reserves the bar's
	// width whenever the list overflows, so a bar appearing never narrows a
	// row and a bar fading never widens one.
	sidebarScrollIndicator scrollbar.Indicator
	// sidebarBarDrag is the list bar's press in flight.
	sidebarBarDrag sidebar.BarDrag
	// typesCollapsed, queriesCollapsed and foldersCollapsed fold a sidebar
	// section's rows away behind its label, as Craft's folder heading does.
	typesCollapsed   bool
	queriesCollapsed bool
	foldersCollapsed bool
	// sidebarReflow slides the tree rows that a drop, an open folder or a
	// removed note pushed aside.
	sidebarReflow dnd.Reflow
	// sidebarDrop holds the drag a tree folder is springing open for, so a
	// drop can reach a folder inside a closed one.
	sidebarDrop sidebar.DropState
	previewDocs map[string]*mdoc.Doc
	homeCards   map[homeCardKey]vaulthome.Card
	// homeView is the card slice the overview draws, rebuilt only when the
	// collection, the vault revision, the search text or the mode changes.
	homeViewKey      homeViewKey
	homeViewReady    bool
	homeViewCards    []vaulthome.Card
	homeViewCount    int
	homeViewRevision uint64
	// homeFilter is the search-filtered note list the view is built from; it
	// is reused as the query grows, so typing does not rescan the collection
	// from scratch for every keystroke.
	homeFilterKey   homeFilterKey
	homeFilterReady bool
	homeFilterNotes []library.Note
	// headerFade 让扁平风格下的头部浮在文档上：页面滚到它下面时模糊、
	// 淡出，而不是被头部的边缘切断（见 edgefade/blur.go）。关掉就
	// 退回一块不透明的头部底色。
	// The component cache retains its shader resources for this window lifetime.
	headerFadeCache edgefade.FadeCache
	themeApplied    int

	// context panel
	panel      shellui.Surface
	panelOpen  bool
	panelWidth float32
	// panelW is the animated width the last frame drew, 0 when collapsed.
	// The canvas reads it instead of panelOpen so it moves with the slide
	// instead of jumping at the ends.
	panelW float32
	// paneRect is the content pane the last first-window frame laid its canvas
	// out in. The shell measures it; nothing derives a canvas from the window.
	paneRect ui.Rect
	// drawnPage is the page surface the canvas actually drew in the last
	// frame: the value the shell handed down, not a second decision. Layout
	// tests read it to prove the chrome and the content saw one value.
	drawnPage shellui.PageSurface
	// overlayPane is the same pane as the overlay pass saw it. A floating
	// preview anchored to a note that has just been replaced by the overview
	// is placed against it, not against the editor's old insets.
	overlayPane ui.Rect
	// panelFitted records that the sidebar took its opening width from the
	// window's first frame; a later resize leaves the user's width alone.
	panelFitted bool
	// treeRevealedFor is the vault-relative note the sidebar tree last opened
	// its folders for.
	treeRevealedFor string
	// panelPrevTarget 是上一帧的宽度目标，用来识别「开着切换模块」。
	panelPrevTarget float32
	// panelDrag 累计一次边缘拖动，拖动期间面板宽度逐帧跟手；
	// panelNarrow 记录这次拖动已经越过了收起的阈值。
	// After edge-triggered opening, resize waits for the held pointer to
	// catch the final handle position rather than following its initial delta.
	panelAwaitHandle bool
	panelDragging    bool
	panelGripHeld    bool
	panelTransition  bool
	panelDirect      bool
	panelDrag        float32
	panelNarrow      bool

	// workspace
	recentItems *workspace.RecentItems
	// mainMu 在 headless 下把 onMain 和渲染帧串起来：没有窗口事件循环
	// 时 onMain 就地执行，后台 Agent 会与测试的帧同时改编辑器和 AI
	// 状态；有窗口时 onMain 本来就在帧的线程上，锁空转。
	mainMu                  sync.Mutex
	root                    string
	directoryCatalog        *vaultfiles.DirectoryCatalog
	fileTreeState           *explorer.Controller
	treeDragItem            dragdrop.VaultItem
	treeNativeHandoff       bool
	nativeDropHandled       bool
	treeNativeDropSuggested transfer.Operation
	outlinePanel            *outlineui.Handle
	findReplace             *findreplaceui.Host
	selectedPath            string
	focusedPanel            commands.PanelID
	treeFocusHandle         ui.Handle
	treeFocusRequested      bool
	panelKeySequences       *keybindings.KeySequenceMatcher
	treeHelpOpen            bool
	panelActions            *commands.ActionDispatcher
	lastPanelAction         commands.ActionID
	propertiesPanel         *propertypanel.Host

	// The active note pane is the sole owner of document identity, source,
	// line-ending policy, selection, and persistence state.
	activeLinkIndex *applicationvault.ActiveLinkIndex

	// settings
	settingsPanel          *Host
	mouseCursorHidden      bool
	mouseCursorHiddenUntil time.Time

	// AI
	assistant         *agentui.Host
	newAgentWorkspace func(string, applicationagent.CurrentDocument) (applicationagent.WorkspacePort, error)

	// outline rows

	// status line
	status   string
	statusAt time.Time

	// blocking dialog guard: one native dialog at a time, never on the UI thread
	busy bool

	// inline rename dialog
	renameOpen  bool
	renamePath  string
	renameValue string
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
// rebuild. SetDependencies keeps what it does not receive, so replace=false
// only assigns non-nil values.
func (a *App) applyDependencies(deps Dependencies, replace bool) {
	if a == nil {
		return
	}
	if replace || deps.Configuration != nil {
		a.configRepository = deps.Configuration
	}
	if replace || deps.AssistantSettingsLocation != "" {
		a.assistantSettingsLocation = deps.AssistantSettingsLocation
	}
	if replace || deps.NewWatcher != nil {
		a.newWatcher = deps.NewWatcher
	}
	if replace || deps.Documents != nil {
		a.documentRepository = deps.Documents
	}
	if replace || deps.Recovery != nil {
		a.documentRecovery = deps.Recovery
	}
	if replace || deps.History != nil {
		a.documentHistory = deps.History
	}
	if replace || deps.DocumentExportWriter != nil {
		a.documentExportWriter = deps.DocumentExportWriter
	}
	if replace || deps.DocumentMetadata != nil {
		a.metadataReader = deps.DocumentMetadata
	}
	if replace || deps.DocumentEvents != nil {
		a.documentEvents = deps.DocumentEvents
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
		a.fileOperations = deps.FileOperations
	}
	if replace || deps.RecentItems != nil {
		a.recentItems = deps.RecentItems
	}
	if replace || deps.ImageCacheStore != nil {
		a.imageCacheStore = deps.ImageCacheStore
	}
	if replace || deps.ImageLocalFiles != nil {
		a.imageLocalFiles = deps.ImageLocalFiles
	}
	if replace || deps.ThumbnailCache != nil {
		a.thumbnailCache = deps.ThumbnailCache
	}
	if replace || deps.TemporaryImages != nil {
		a.temporaryImageStore = deps.TemporaryImages
	}
	if replace || deps.NewAgentWorkspace != nil {
		a.newAgentWorkspace = deps.NewAgentWorkspace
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
		agentWorkspaceEvents: events.New[applicationagent.WorkspaceMutation](),
		panel:                shellui.SurfaceFiles,
		focusedPanel:         commands.PanelIDEditor,
		panelOpen:            true,
		flat:                 false,
		tabsInside:           true,
		panelWidth:           panelWidthCeiling,
		panelW:               156,
		homeVisible:          true,
		activeCollection:     library.IDRecent,
		previewDocs:          make(map[string]*mdoc.Doc),
		homeCards:            make(map[homeCardKey]vaulthome.Card),
		themeApplied:         -1,
		directoryCatalog:     vaultfiles.NewDirectoryCatalog(),
		primary:              &windowSession{Session: applicationwindow.NewSession("primary", "", "", true)},
		pendingRestores:      make(map[workspace.PaneID]historyRestore),
		fileTreeState:        explorer.NewController(),
		outlinePanel:         outlineui.NewHandle(),
		workspaceSearch:      searchui.NewHost(nil),
		commandPalette:       commandpalette.NewHost(),
		activeLinkIndex:      &applicationvault.ActiveLinkIndex{},
		documents:            documentdialogs.NewHandle(),
		paneDocuments:        make(map[workspace.PaneID]*paneDocument),
		imagePanes:           make(map[workspace.PaneID]*paneImage),
	}
	a.applyDependencies(deps, true)
	// The document facade owns the read-side use cases; App localizes the
	// errors a feature surface presents.
	a.documentsService = applicationdocuments.New(applicationdocuments.Ports{
		Repository: a.documentRepository, Recovery: a.documentRecovery, History: a.documentHistory,
	})
	a.findReplace = findreplaceui.NewHost(findreplaceui.Options{
		Handle: findreplaceui.NewHandle(),
		Ports: findreplaceui.Ports{
			Editor: findreplaceui.NewEditorAdapter(
				func() noteeditor.Commands { return a.noteEditor() },
				func(err error) { a.notice(err.Error()) },
			),
			Invalidate: a.invalidate,
		},
	})
	a.fileDialogs = filedialogs.NewHost(filedialogs.Ports{
		Busy: func() bool { return a.busy },
		Choose: func(_ context.Context, request filedialogs.Request) ([]string, error) {
			options := mygo.OpenDialogOptions{Parent: a.win, Title: request.Title, Directory: request.Kind == filedialogs.SelectFolder}
			if request.Kind == filedialogs.SelectFile && request.FilterName != "" {
				options.Filters = []mygo.FileFilter{{Name: request.FilterName, Extensions: append([]string(nil), request.Extensions...)}}
			}
			return openDialog(options)
		},
		ChooseSave: func(_ context.Context, request filedialogs.Request) (string, error) {
			options := mygo.SaveDialogOptions{Parent: a.win, Title: request.Title, DefaultPath: request.DefaultPath}
			if request.FilterName != "" {
				options.Filters = []mygo.FileFilter{{Name: request.FilterName, Extensions: append([]string(nil), request.Extensions...)}}
			}
			return saveDialog(options)
		},
		Start: func() {
			// Dialog actions already run on the UI callback path; re-entering
			// onMain here deadlocks headless serialization during App.View.
			a.busy = true
			a.invalidate()
		},
		Finish: func(callback func()) {
			a.onMain(func() {
				a.busy = false
				if callback != nil {
					callback()
				}
				a.invalidate()
			})
		},
		OnFile:   func(path string) { a.openNoteInTab(path) },
		OnFolder: func(path string) { a.setWorkspace(path) },
		OnSave: func(path string) {
			if a.documentSave != nil {
				a.documentSave.CommitSaveAs(path)
			}
		},
	})
	a.agentWorkspaceMutations = applicationagent.NewWorkspaceMutationService(
		a.documentRepository, a.documentRecovery, a.documentEvents,
		func(root string) *vaultfiles.FileUseCases {
			return vaultfiles.NewFileUseCases(root, a.fileOperations, a.catalogIsDirectory)
		}, a.agentWorkspaceEvents,
	)
	a.agentWorkspaceSubscription = a.agentWorkspaceEvents.Subscribe(a.handleAgentWorkspaceMutation)
	a.assistant = newAssistantHost(a)
	a.exportHost = dialogsui.NewExportHost(dialogsui.ExportPorts{
		Busy:              func() bool { return a.busy },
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
			extension := appFormat.Extension()
			return dialogsui.ExportSpec{Label: label, Extension: extension, DefaultName: baseName + "." + extension}
		},
		ChoosePath: func(_ context.Context, spec dialogsui.ExportSpec) (string, error) {
			return saveDialog(mygo.SaveDialogOptions{
				Parent: a.win, Title: spec.Label, DefaultPath: spec.DefaultName,
				Filters: []mygo.FileFilter{{Name: spec.Label, Extensions: []string{spec.Extension}}},
			})
		},
		Prepare: func(ctx context.Context, request dialogsui.ExportRequest) ([]byte, error) {
			appFormat := applicationExportFormat(request.Format)
			return exporter.PrepareExport(ctx, exporter.Request{
				Document: document.Record{Path: request.SourcePath, Source: request.Source},
				Format:   appFormat, Title: request.Title,
				BaseURL: exporter.FileBaseURL(request.SourcePath), Language: mygoi18n.Locale(),
			}, dialogsui.MyGoPDFRenderer{})
		},
		Write: func(ctx context.Context, path string, data []byte) error {
			if a.documentExportWriter == nil {
				return errors.New("document export writer is unavailable")
			}
			return a.documentExportWriter.WriteExport(ctx, path, data)
		},
		StartBusy: func() {
			a.busy = true
			a.invalidate()
		},
		Finish: func(callback func()) {
			a.onMain(func() {
				a.busy = false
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
	a.exportMenu = dialogsui.NewExportController(func(action dialogsui.ExportAction) {
		a.exportHost.Select(action.Format)
	})
	a.migrationHost = documentdialogs.NewMigrationHost(a.documents, documentdialogs.MigrationPorts{
		Source: a.coreMigrationSource,
		IsCurrent: func(source documentdialogs.MigrationSource) bool {
			return a.vault != nil && coreMigrationToken(a.vault) == source.Token
		},
		Preview: func(root, openPath string, candidates []document.CoreMetadataCandidate) (document.CoreMetadataPlan, error) {
			migration := document.NewCoreMetadataMigration(a.metadataReader, a.documentRepository, a.documentRecovery, a.documentEvents)
			return migration.Preview(root, openPath, candidates)
		},
		Apply: func(plan document.CoreMetadataPlan, openPath string) (document.CoreMetadataApplyResult, error) {
			migration := document.NewCoreMetadataMigration(a.metadataReader, a.documentRepository, a.documentRecovery, a.documentEvents)
			return migration.Apply(plan, openPath)
		},
		Refresh: func(source documentdialogs.MigrationSource, paths []string) {
			if a.vault == nil || coreMigrationToken(a.vault) != source.Token {
				return
			}
			for _, path := range paths {
				_ = a.vault.Refresh(path)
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
	a.windows = hostingui.NewManager(func() {
		if commands := a.noteEditor(); commands != nil {
			if focus := commands.FocusCommands(); focus != nil {
				focus.Focus()
			}
		}
	})
	a.imagePreview = imagepreviewui.NewNativeHost(imagepreviewui.NativePorts{
		Windows: a.windows, ImageCache: a.imageCacheStore, LocalFiles: a.imageLocalFiles,
		DocumentDir: a.docDir,
		CopyImage: func(source string) {
			if editor := a.noteEditor(); editor != nil {
				editor.ClipboardCommands().CopyImageObject(source)
			}
		},
		OnMain: a.onMain, Invalidate: a.invalidate,
		OnError: func(err error) { a.notice(err.Error()) },
	})
	a.tablePreview = tablepreviewui.NewNativeHost(tablepreviewui.NativePorts{
		Windows:    a.windows,
		Font:       a.tablePreviewFont,
		Invalidate: a.invalidate,
		OnError:    func(err error) { a.notice(err.Error()) },
	})
	a.imageDocument = newImageDocumentController(a)
	a.settingsPanel = NewNativeHost(NativePorts{
		Configuration: deps.Configuration,
		Assistant:     a.assistant,
		SettingsPath:  deps.AssistantSettingsLocation,
		ApplyEditor: func(settings Editor) {
			if commands := a.noteEditor(); commands != nil && commands.ModalCommands() != nil {
				commands.ModalCommands().SetKeymap(settings.Keymap)
			}
			a.configureActiveNote(0)
			a.invalidate()
		},
		ApplyLayout: func(flat, tabsInside bool) {
			if !a.flatForced {
				a.flat = flat
			}
			if !a.tabsForced {
				a.tabsInside = tabsInside
			}
			a.configureActiveNote(0)
			a.invalidate()
		},
		ApplyTheme: func(ThemeMode) {
			a.themeApplied = -1
			a.invalidate()
		},
		Notify: a.notice, Invalidate: a.invalidate,
	})
	if err := a.settingsPanel.Load(); err != nil {
		a.notice(i18n.CommonSettingSaveError(err.Error()))
	}
	a.propertiesPanel = propertypanel.NewNativeHost(propertypanel.NativePorts{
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
		Metadata:        a.metadataReader,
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
	a.quickOpen = quickopenui.NewNativeHost(quickopenui.NativePorts{
		Vault: a.vault, Windows: a.windows,
		OnOpen: func(path string) {
			a.selectedPath = path
			a.openNoteInTab(path)
		},
		OnClose: a.invalidate,
	})
	a.linkPreview = linkpreview.NewController(linkpreview.ControllerOptions{Ports: a.linkPreviewPorts()})
	a.initializeWorkspace(deps.Workspace)
	a.documentSave = noteeditor.NewSaveActions(noteeditor.SaveActionPorts{
		Workflows:    a.documentWorkflows,
		CurrentPath:  a.documentPath,
		UntitledName: i18n.DocumentUntitled,
		RequestSaveAs: func(defaultPath string) {
			if a.fileDialogs == nil {
				return
			}
			a.fileDialogs.SaveFile(filedialogs.Request{
				Title: i18n.CommonSaveFile(), DefaultPath: defaultPath,
				FilterName: i18n.CommonTextFiles(), Extensions: doctypes.EditableExtensions(),
			})
		},
		RecordSavedPath: func(path string) {
			if a.workspaceSession == nil {
				return
			}
			if plan, err := a.workspaceSession.RecordActiveDocument(workspace.ActiveDocumentSnapshot{Path: path, PaneID: a.focusedPane()}); err == nil {
				a.workspaceState, a.activePane = plan.State, plan.PaneID
				a.persistWorkspace(plan.State)
			}
		},
		SelectPath:  func(path string) { a.selectedPath = path },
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
	session, err := workspace.NewSession(repository, initial)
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
	a.workspaceSession = session
	a.windowService = applicationwindow.New(session, applicationwindow.Policy{MaxPanes: 1})
	a.workspaceState = session.Snapshot()
	if restoredRoot := plan.State.VaultPath; restoredRoot != "" {
		a.root = restoredRoot
	}
	a.workspaceHost = workspaceui.NewHost(workspaceui.Ports{
		Windows: a.windows, Host: workspaceui.MainHost, OpenPane: a.openWorkspacePane,
	})
	a.workspaceLifecycle = shellui.NewWorkspaceLifecycle(shellui.WorkspaceLifecyclePorts{
		Session: session, Restore: a.workspaceHost, CurrentDocument: a.documentPath,
		CloseVault: func() {
			if a.vault == nil {
				return
			}
			old := a.vault
			a.vault = nil
			a.vaultSnapshot = applicationvault.Snapshot{}
			a.directoryCatalog.CloseSession(old)
			go old.Close()
		},
		SetRoot: func(root string) {
			// The old vault's cache is written before the new vault's is
			// loaded; two vaults share the cache root but never a place.
			a.flushPlaces()
			a.root, a.selectedPath = root, ""
			a.places, a.placeRoot, a.placesDirty = nil, "", false
			// A workspace switch drops the previous document, so the new vault
			// opens on its collection landing instead of a blank editor.
			a.homeVisible = true
			a.directoryCatalog.Invalidate()
			a.panel, a.panelOpen = shellui.SurfaceFiles, true
		},
		Persist: a.workspaceRestorer.Persist,
	})
	if err := a.workspaceHost.OpenRestorePlan(plan); err != nil {
		panic(err)
	}
	a.activePane = a.workspaceHost.FocusedPane(workspace.PaneID(workspace.DefaultPaneID))
	if a.activePane == "" {
		a.activePane = workspace.PaneID(workspace.DefaultPaneID)
	}
	a.workspaceState = session.Snapshot()
	// A restored image tab is a document the window shows too: staying on the
	// landing grid would hide the picture the session asked to restore.
	if a.documentPath() != "" || a.documentSource() != "" || a.imageDocumentOpen() {
		a.homeVisible = false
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
	if a == nil || a.windows == nil {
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
		if a.documentsService == nil {
			return hostingui.Handle{}, errors.New("nativeui: document repository is unavailable")
		}
		loaded, err := a.documentsService.Open(request.Path)
		if err != nil {
			return hostingui.Handle{}, err
		}
		note = loaded
	}
	var owner *noteeditor.Content
	content, err := noteeditor.NewNativeContent(request.PaneID, note, request.CursorOffset,
		noteeditor.Dependencies{
			Documents: a.documentRepository, Recovery: a.documentRecovery,
			History: a.documentHistory, Events: a.documentEvents,
		}, noteeditor.NativeEditorOptions{Editor: a.editorOptionsFor(note.Path, note.Source)}, func(action noteeditor.Action) {
			switch action.Kind {
			case noteeditor.DocumentChanged:
				if a.activeLinkIndex != nil {
					a.activeLinkIndex.ScheduleDocument(action.Snapshot.Path, action.Snapshot.DiskSource, time.Now())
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
	if modal := content.ModalCommands(); modal != nil && a.settingsPanel != nil {
		modal.SetKeymap(a.settingsPanel.Runtime().Editor.Keymap)
	}
	handle, err := a.windows.Open(content, hostingui.Placement{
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
		a.activePane = request.PaneID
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
		ImageCacheStore:         a.imageCacheStore, ImageLocalFiles: a.imageLocalFiles,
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
		OutlineInSidebar:            func() bool { return a.panelOpen && a.panel == shellui.SurfaceOutline },
		OpenOutlineInSidebar:        func() { a.selectPanel(shellui.SurfaceOutline) },
		OnDiagramPreview:            a.openMermaidPreview,
		OnTablePreview:              a.openTablePreview,
		OnCopied:                    a.notice,
		SaveImage:                   a.saveEditorImage,
		OnDropFiles:                 a.openDroppedDocuments,
		OnVaultItemDragOver: func() {
			if a.fileTreeState != nil {
				a.fileTreeState.SetDragOperationDisplay(explorer.DragOperationDisplay{Kind: explorer.DragOperationInsertIntoEditor})
			}
		},
	}
	// A saved font choice leads the document and code faces; a launch without
	// one leaves them empty so the theme's font keeps driving the editor.
	if a == nil || a.settingsPanel == nil {
		return options
	}
	runtime := a.settingsPanel.Runtime()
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
	options.HideMouseCursor = a.mouseCursorHidden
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
	if markdown && a.propertiesPanel != nil {
		options.Header = func(c *ui.Context) { a.propertiesPanel.RenderSummary(c) }
		// The editor reserves the metadata row's height before the row has
		// drawn once, so it is only claimed when there is a row to claim it:
		// an empty row that gives its height back lifts the page a frame late.
		// The panel's projection is about the focused document, so it answers
		// only for that one; another pane's summary row arrives when it is
		// configured on activation.
		if a.documentPath() == path {
			if facts := a.propertiesPanel.PageFacts(); facts.Markdown && facts.SummaryRow {
				options.HeaderHeight = propertypanel.MetadataRowHeight
			}
		}
		// Visibility belongs to this document: its own frontmatter and the
		// source-mode preference. Nothing about another surface can clear it.
		options.HideFrontmatter = !a.propertiesPanel.IsSourceMode() && document.ValidFrontmatter(source)
	}
	return options
}

// editorBodySize is the note's own body size, the editor's lk.size: a hover
// preview continues the page's type instead of shrinking to a card's.
func (a *App) editorBodySize() float32 {
	if a == nil || a.settingsPanel == nil {
		return 15
	}
	if size := float32(a.settingsPanel.Runtime().Appearance.FontSize); size > 0 {
		return size
	}
	return 15
}

// editorBodyLineHeight is the body's line height, the editor's lk.lh, so a
// surface that continues the page's type keeps its leading.
func (a *App) editorBodyLineHeight() float32 {
	if a == nil || a.settingsPanel == nil {
		return 1.5
	}
	if line := float32(a.settingsPanel.Runtime().Appearance.LineHeight); line > 0 {
		return line
	}
	return 1.5
}

// noteEditor resolves the focused pane's feature-owned command port for use
// on the UI owner thread. The generic window manager remains the owner of the
// live handle and does not expose renderer state to App.
func (a *App) noteEditor() noteeditor.Commands {
	if a.viewing != nil {
		return a.noteEditorFor(a.viewing)
	}
	return a.noteEditorFor(a.focusedSession)
}

// noteEditorFor resolves a window's editor: the pane its session shows, or the
// workspace's focused pane for the first window. A second window therefore
// reads, saves and styles its own document while the vault and tabs stay one.
func (a *App) noteEditorFor(session *windowSession) noteeditor.Commands {
	if a == nil || a.workspaceHost == nil || a.windows == nil {
		return nil
	}
	pane := a.workspaceHost.FocusedPane(a.activePane)
	if session != nil && session.Pane != "" {
		pane = session.Pane
	}
	handle := a.workspaceHost.PaneHandle(pane)
	var commands noteeditor.Commands
	_ = noteeditor.WithCommands(a.windows, handle, func(value noteeditor.Commands) error {
		commands = value
		return nil
	})
	return commands
}

func (a *App) documentSnapshotFor(session *windowSession) noteeditor.Snapshot {
	if commands := a.noteEditorFor(session); commands != nil {
		return commands.Snapshot()
	}
	return noteeditor.Snapshot{}
}

func (a *App) documentSnapshot() noteeditor.Snapshot {
	if commands := a.noteEditor(); commands != nil {
		return commands.Snapshot()
	}
	return noteeditor.Snapshot{}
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
	if a.workspaceHost != nil {
		return a.workspaceHost.FocusedPane(a.activePane)
	}
	return a.activePane
}

func (a *App) openFileDialog() {
	if a == nil || a.fileDialogs == nil {
		return
	}
	// Opening one file does not need a vault: the picked file's folder becomes
	// the workspace once the note is open, which is how a first document is
	// opened from the landing screen.
	a.fileDialogs.OpenFile(filedialogs.Request{
		Title: i18n.CommonDialogFileTitle(), FilterName: i18n.CommonDialogOpenFileFilter(),
		Extensions: append(doctypes.EditableExtensions(), doctypes.ImageExtensions()...),
	})
}

func (a *App) openFolderDialog() {
	if a == nil || a.fileDialogs == nil {
		return
	}
	a.fileDialogs.OpenFolder(filedialogs.Request{Title: i18n.CommonDialogFolderTitle()})
}

func (a *App) setWorkspace(root string) {
	if a == nil || a.workspaceLifecycle == nil {
		return
	}
	if err := a.workspaceLifecycle.SwitchVault(root); err != nil {
		a.notice(err.Error())
		return
	}
	a.workspaceState = a.workspaceSession.Snapshot()
	a.activePane = a.workspaceHost.FocusedPane(a.activePane)
	a.ensureVaultSession()
	a.invalidate()
}

func (a *App) openWorkspaceSearch() {
	if a == nil || a.workspaceSearch == nil {
		return
	}
	a.closeQuickOpen()
	if a.commandPalette != nil {
		a.commandPalette.Close()
	}
	if a.root == "" && a.activeDocumentPath() != "" {
		a.root = filepath.Dir(a.activeDocumentPath())
	}
	a.workspaceSearch.Reset()
	a.workspaceSearch.Open()
	// The pane is drawn in this app's first window, but a shortcut can arrive
	// while another Muse window is key (the style lab is one). The field's
	// focus requests would then land in a background window: it would take
	// element focus, but no caret would blink and keys would go to the key
	// window. Make the pane's own window key before it asks for the field.
	if a.win != nil && !a.win.IsDestroyed() {
		a.win.Focus()
	}
	a.invalidate()
}

// selectPanel brings one module forward. Selecting the module already on
// screen is a view switch, not a collapse: the rail icons and the sidebar's
// module rows never hide the panel they just selected.
func (a *App) selectPanel(surface shellui.Surface) {
	if a == nil {
		return
	}
	if a.panelOpen && a.panel == surface {
		return
	}
	a.panel, a.panelOpen = surface, true
	if a.panelWidth <= 0 {
		a.panelWidth = 156
	}
	a.panelW = a.panelWidth
	a.invalidate()
}

// togglePanel folds the panel away when its module is already showing. It is
// the one sidebar toggle's behaviour, not the module selectors'.
func (a *App) togglePanel(surface shellui.Surface) {
	if a == nil {
		return
	}
	if a.panelOpen && a.panel == surface {
		a.panelOpen = false
		a.panelW = 0
	} else {
		a.panel, a.panelOpen = surface, true
		if a.panelWidth <= 0 {
			a.panelWidth = 156
		}
		a.panelW = a.panelWidth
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
	if a == nil || a.documentSave == nil {
		return
	}
	// Save belongs to a note the editor holds. A picture tab has no editor, so
	// the command is absent from the document menus; a keyboard route that
	// still reaches it does nothing instead of reporting a workflow failure.
	if a.noteEditor() == nil {
		return
	}
	a.documentSave.Save()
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
	if a.workspaceSession != nil {
		if plan, err := a.workspaceSession.RecordActiveDocument(workspace.ActiveDocumentSnapshot{PaneID: a.focusedPane()}); err == nil {
			a.workspaceState, a.activePane = plan.State, plan.PaneID
			a.persistWorkspace(plan.State)
		}
	}
	a.selectedPath = ""
	a.homeVisible = false
	a.invalidate()
}

func (a *App) catalogIsDirectory(path string) bool {
	return a != nil && a.vault != nil && path != "" &&
		a.vaultFileUseCases().IsCatalogDirectory(a.vault, path)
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
	if a.documentsService == nil {
		return nil
	}
	if _, err := a.documentsService.Open(path); err != nil {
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
	a.homeVisible = false
	a.markRecent(path)
	a.openInFocusedPane(path)
}

// openInFocusedPane installs a document in the focused pane through the
// durable workspace session. The caller has already announced the selection:
// this only performs the workspace transition and its bookkeeping.
func (a *App) openInFocusedPane(path string) {
	if a == nil || a.workspaceSession == nil || a.workspaceHost == nil {
		return
	}
	pane := a.focusedPane()
	if pane == "" {
		pane = workspace.PaneID(workspace.DefaultPaneID)
	}
	previous := a.workspaceSession.Snapshot()
	plan, err := a.workspaceSession.RecordActiveDocument(workspace.ActiveDocumentSnapshot{Path: path, PaneID: pane})
	if err != nil {
		a.notice(err.Error())
		return
	}
	request := workspaceui.PaneRequest{TabID: plan.TabID, PaneID: plan.PaneID, Path: path, Focused: true}
	if _, err := a.workspaceHost.OpenPane(request); err != nil {
		_, _ = a.workspaceSession.Restore(previous)
		a.notice(err.Error())
		return
	}
	a.workspaceState, a.activePane = plan.State, plan.PaneID
	a.selectedPath = path
	a.recordNavigation(path)
	a.configureActiveNote(0)
	a.queueLinkIndexSnapshot()
	a.persistWorkspace(plan.State)
	a.invalidate()
}

func (a *App) configureActiveNote(_ int) {
	if a == nil || a.settingsPanel == nil {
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
		modal.SetKeymap(a.settingsPanel.Runtime().Editor.Keymap)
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
	return a.vaultSnapshot.IndexRevision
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
		root = a.vaultSnapshot.Root
	}
	return filepath.Clean(root) + "\x00" + filepath.Clean(path)
}

// hideMouseCursorPreference reports whether the user asked for the pointer to
// hide while typing. The transient hidden state lives in mouseCursorHidden.
func (a *App) hideMouseCursorPreference() bool {
	if a == nil || a.settingsPanel == nil {
		return false
	}
	return a.settingsPanel.Runtime().Editor.HideMouseCursor
}

// editorTopTrim is how much of the reserved strip is given back to the page.
const editorTopTrim float32 = 4

// configureEditorTopInset reserves the strip the document header floats over.
// The header is an overlay in both layouts, so the note starts below the
// window's title bar instead of scrolling under it.
func (a *App) configureEditorTopInset(c *ui.Context) {
	commands := a.noteEditor()
	if commands == nil || commands.PresentationCommands() == nil || c == nil {
		return
	}
	inset := a.pageTopInset(c)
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
func (a *App) pageTopInset(c *ui.Context) float32 {
	inset := float32(editorHeaderH)
	if c != nil {
		if height := c.TitleBar().Height; height > inset {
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
		if a.temporaryImageStore == nil {
			return "", errors.New("temporary image store is unavailable")
		}
		path, err := a.temporaryImageStore.SaveTemporaryImage(data, ext)
		return filepath.ToSlash(path), err
	}
	root := a.root
	useCases := a.vaultFileUseCases()
	if _, ok := a.vaultRelativePath(directory); !ok {
		root = directory
		useCases = vaultfiles.NewFileUseCases(root, a.fileOperations, nil)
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

// SetDependencies exists for in-process NativeUI fixtures that need to replace
// a single injected capability after constructing an otherwise headless App.
// Production startup uses NewWithDependencies so construction observes one
// complete dependency set.
func (a *App) SetDependencies(deps Dependencies) {
	if a == nil {
		return
	}
	a.applyDependencies(deps, false)
	// The service captured the ports it was built with, so a replaced
	// repository must never stay behind in the old one.
	a.documentsService = applicationdocuments.New(applicationdocuments.Ports{
		Repository: a.documentRepository, Recovery: a.documentRecovery, History: a.documentHistory,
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
		a.thumbnails = nil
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
	a.win = w
	// The first window taking the keyboard takes the app-wide commands back
	// from whichever torn-out window held them.
	w.OnFocus(func() { a.focusedSession = nil })
}

// windowInvalidate asks a live window for a frame; a test replaces it to see
// that a state change schedules one.
var windowInvalidate = func(w *mygo.Window) { w.Invalidate() }

// invalidate schedules a redraw of every live window. Before the shell creates
// a window there is no presentation tree to invalidate.
func (a *App) invalidate() {
	if a == nil {
		return
	}
	if a.win != nil && !a.win.IsDestroyed() {
		windowInvalidate(a.win)
	}
	for _, session := range a.sessions {
		if session.win != nil && !session.win.IsDestroyed() {
			windowInvalidate(session.win)
		}
	}
}

// onMain executes root-owned UI state changes on MyGo's owner thread. Headless
// tests have no native event loop, so they serialize callbacks with mainMu.
func (a *App) onMain(fn func()) {
	if a == nil || fn == nil {
		return
	}
	if a.win != nil {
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
	a.status = message
	a.statusAt = time.Now()
	a.invalidate()
}

func (a *App) openSettings() {
	if a != nil && a.settingsPanel != nil {
		a.settingsPanel.OpenAt(AppearancePage)
		a.invalidate()
	}
}

func (a *App) settingsDialog(c *ui.Context) {
	if a != nil && a.settingsPanel != nil {
		a.settingsPanel.RenderDialog(c)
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
		a.propertiesPanel.Open()
	case propertypanel.OpenMigration:
		if a.migrationHost != nil {
			a.migrationHost.OpenPreview()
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
	if a == nil || a.vault == nil || !a.vaultSnapshot.Ready || path == "" {
		return nil
	}
	return a.vault.BacklinkSourcesForDocument(path)
}

func (a *App) openCommandPalette() {
	if a == nil || a.commandPalette == nil {
		return
	}
	a.commandPalette.Open(a.paletteCatalog())
	a.invalidate()
}

// paletteCatalog is the static catalog plus the commands whose availability
// depends on app state. Save and Save As write a note the editor holds, so an
// image tab removes them from the list rather than showing a command that
// cannot run.
func (a *App) paletteCatalog() []commandpalette.Command {
	commands := commandpalette.Catalog(a.settingsPanel != nil && a.settingsPanel.Runtime().AIEnabled)
	if a.imageDocumentOpen() {
		commands = slices.DeleteFunc(commands, func(command commandpalette.Command) bool {
			return command.ID == commandpalette.DocumentSave || command.ID == commandpalette.DocumentSaveAs
		})
	}
	if a.typeRenameUndo != nil {
		commands = append(commands, commandpalette.Command{ID: commandpalette.UndoTypeRename, Name: i18n.TypeRenameUndo()})
	}
	return commands
}

func (a *App) closeCommandPalette() {
	if a != nil && a.commandPalette != nil {
		a.commandPalette.Close()
		a.invalidate()
	}
}

func (a *App) dispatchCommandPaletteAction(action commandpalette.Action) {
	if a == nil || a.commandPalette == nil {
		return
	}
	routed := a.commandPalette.Apply(action)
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
		if a.documentSave != nil {
			a.documentSave.RequestSaveAs()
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
		a.newFileIn(a.fileTreeState.CreateTarget(a.root, a.selectedPath, a.catalogIsDirectory(a.selectedPath)))
	case commandpalette.WorkspaceNewFolder:
		a.newFolderIn(a.fileTreeState.CreateTarget(a.root, a.selectedPath, a.catalogIsDirectory(a.selectedPath)))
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

func (a *App) commandPaletteDialog(c *ui.Context) {
	if a != nil && a.commandPalette != nil {
		a.commandPalette.Render(c, a.dispatchCommandPaletteAction)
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
	if a == nil || a.vault == nil {
		return documentdialogs.MigrationSource{}
	}
	session := a.vault
	root := a.vaultSnapshot.Root
	if root == "" {
		root = session.Snapshot().Root
	}
	candidates := document.CollectCoreMetadataCandidates(appCoreMetadataSource{session: session, root: root})
	return documentdialogs.MigrationSource{
		Ready: a.vaultSnapshot.Ready, Token: coreMigrationToken(session),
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

func coreMigrationToken(session *applicationvault.Session) string {
	if session == nil {
		return ""
	}
	return fmt.Sprintf("%p", session)
}

// renderCoreMetadataMigration is called by the shell's overlay composition.
func (a *App) renderCoreMetadataMigration(c *ui.Context) {
	if a != nil && a.migrationHost != nil {
		a.migrationHost.Render(c)
	}
}

// newAssistantHost is the NativeUI composition root for the agent feature.
// The Host receives feature ports; all App and workspace adaptation remains
// here at the root boundary.
func newAssistantHost(app *App) *agentui.Host {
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
	return agentui.NewHost(agentui.HostOptions{
		Session: session, Settings: settings,
		Ports: agentui.Ports{
			Icon: func() *ui.SVG { return componenticons.AI() },
			RenderMarkdown: func(c *ui.Context, source string, width float32) {
				doc := mdoc.Parse(source)
				markdownui.BlocksView(c, doc.Blocks, assistantMarkdownOptions(app, width))
			},
			OpenSettings:      func() { app.settingsPanel.OpenAt(AssistantPage) },
			OpenImageDocument: func(path string) { app.openImageDocument(path, true) },
			OpenDocument:      app.requestOpen,
			InsertAtStart:     app.insertAIContentAtStart,
			InsertAtEnd:       app.insertAIContent,
			SaveSettings: func(settings config.AssistantSettings) error {
				if app.configRepository == nil {
					return applicationagent.ErrUnavailable
				}
				return app.configRepository.SaveAssistantSettings(settings)
			},
			RunOnMain: mygo.RunOnMain,
			SetDefaultModel: func(model string) {
				app.onMain(func() {
					settings := app.assistant.Settings()
					if strings.TrimSpace(settings.Model) == "" {
						settings.Model = model
						app.assistant.SetSettings(settings)
						app.invalidate()
					}
				})
			},
			Notify: app.notice, Invalidate: app.invalidate,
		},
	})
}

func (a *App) saveAssistantSettings() error {
	if a == nil || a.assistant == nil {
		return applicationagent.ErrUnavailable
	}
	return a.assistant.SaveSettings()
}

func (a *App) saveAITools() {
	if err := a.saveAssistantSettings(); err != nil {
		a.notice(i18n.CommonSaveFailed(err.Error()))
	}
	a.invalidate()
}

func (a *App) setAIService(magpie bool) {
	if a == nil || a.assistant == nil {
		return
	}
	current := a.assistant.Settings()
	updated := a.assistant.SelectProvider(magpie)
	if updated == current {
		return
	}
	a.invalidate()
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

func (a *App) fetchAIModels() {
	if a != nil && a.assistant != nil {
		a.assistant.FetchModels()
	}
}

func assistantMarkdownOptions(app *App, width float32) markdownui.Options {
	if app == nil {
		return markdownui.Options{}
	}
	return markdownui.Options{
		BodyFontSize: 12.5, SoftBreaksAsSpaces: true, ContentWidth: width,
		ImageTargetWidth: imagebitmap.TargetWidth(width),
		BaseDir:          app.docDir(), AssetRoot: app.root, LocalFiles: app.imageLocalFiles,
		ImageCacheStore: app.imageCacheStore, OnImagePreview: app.openImagePreview,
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
			if a == nil || a.newAgentWorkspace == nil {
				return nil, applicationagent.ErrUnavailable
			}
			return a.newAgentWorkspace(root, current)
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
		DestinationRevision: a.agentWorkspaceMutations.DestinationRevision,
		SaveDocument:        a.agentWorkspaceMutations.SaveDocument,
		MoveDocument:        a.agentWorkspaceMutations.MoveDocument,
		TrashDocuments:      a.agentWorkspaceMutations.TrashDocuments,
		CreateFolder: func(root, path string) error {
			return a.agentWorkspaceMutations.CreateFolder(root, path)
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
		if a.directoryCatalog != nil {
			a.directoryCatalog.Invalidate()
		}
		if a.fileTreeState != nil {
			a.fileTreeState.InvalidateRows()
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
				if pathAtOrInside(path, a.selectedPath) {
					a.selectedPath = ""
				}
			}
			if a.vault != nil {
				_ = a.vault.Refresh(mutation.Trashed...)
			}
		case applicationagent.WorkspaceFolderCreated:
			if a.vault != nil {
				_ = a.vault.Refresh(mutation.Path)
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
	if a.quickOpen == nil {
		a.notice(quickopenui.ErrWindowHostUnavailable.Error())
		return
	}
	if err := a.quickOpen.Open(); err != nil {
		a.notice(err.Error())
	}
}

func (a *App) closeQuickOpen() {
	if a != nil && a.quickOpen != nil {
		_ = a.quickOpen.Close()
	}
}

func (a *App) quickOpenOpen() bool {
	return a != nil && a.quickOpen != nil && a.quickOpen.IsOpen()
}

func newImageDocumentController(a *App) *imagepageui.Controller {
	return imagepageui.NewController(imagepageui.Ports{
		Host: a.windows,
		Placement: func() hostingui.Placement {
			return hostingui.Placement{Host: "main", Pane: hostingui.PaneID(a.focusedPane()), Layer: hostingui.PaneContent}
		},
		Cache:   func() images.CacheStore { return a.imageCacheStore },
		Files:   func() images.LocalFiles { return a.imageLocalFiles },
		Surface: a.imageSurfaceOptions(),
		OnSelectedPath: func(path string) {
			a.selectImageDocument(path)
		},
		OnRecordHistory: a.recordNavigation,
		OnNotice: func(err error) {
			if err != nil {
				a.notice(err.Error())
			}
		},
		OnDecodeError: func(path string) { a.notice(i18n.ImageDecodeError(filepath.Base(path))) },
		OnChanged: func() {
			a.invalidate()
		},
		OnMain: a.onMain,
	})
}

func (a *App) openImageDocument(path string, record bool) {
	if path == "" || a.imageDocument == nil {
		return
	}
	// The image document takes the pane next, so the note still showing keeps
	// its place in history. An image has no position of its own.
	if record {
		a.captureNavigationPosition()
	}
	_ = a.imageDocument.Open(path, record)
}

func (a *App) closeImageDocument() {
	if a.imageDocument != nil {
		a.imageDocument.Close()
	}
}

// imageDocumentOpen reports whether the window being drawn shows a picture.
// An image tab is the normal case; the focused-pane controller remains for the
// assistant's explicit "open this image" effect.
func (a *App) imageDocumentOpen() bool {
	if a == nil {
		return false
	}
	if a.imagePanePath(a.activeViewPane()) != "" {
		return true
	}
	return a.focusedPaneImageOpen()
}

func (a *App) focusedPaneImageOpen() bool {
	// The focused-pane viewer belongs to the first window: a torn-out window
	// shows its own tab's pane.
	return a.viewing == nil && a.imageDocument != nil && a.imageDocument.IsOpen()
}

func (a *App) imageDocumentPath() string {
	if a == nil {
		return ""
	}
	if path := a.imagePanePath(a.activeViewPane()); path != "" {
		return path
	}
	if !a.focusedPaneImageOpen() {
		return ""
	}
	if path, ok := a.activeHistory().Current(); ok && doctypes.IsImagePath(path) {
		return path
	}
	if path := a.imageDocument.Path(); path != "" {
		return path
	}
	return a.selectedPath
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
		a.selectedPath = action.ID
		a.openNoteInTab(action.ID)
		return
	case explorer.OpenRecent:
		if action.Recent.Path == "" {
			return
		}
		if action.Recent.IsDir {
			a.setWorkspace(action.Recent.Path)
		} else {
			a.selectedPath = action.Recent.Path
			a.openNoteInTab(action.Recent.Path)
		}
		return
	case explorer.StartDrag:
		a.treeDragItem = action.Payload
		return
	case explorer.EndDrag:
		a.treeDragItem = dragdrop.VaultItem{}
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
			if a.directoryCatalog != nil {
				a.directoryCatalog.Invalidate()
			}
			if a.fileTreeState != nil {
				a.fileTreeState.InvalidateRows()
			}
			a.invalidate()
		},
	})
}

// openNavIconPicker opens the navigation-icon picker for one tree row.
func (a *App) openNavIconPicker(path string) {
	if a == nil || a.navIconPicker == nil || path == "" {
		return
	}
	if a.navIconPicker.Open(path) {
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
	if a.directoryCatalog != nil {
		a.directoryCatalog.Invalidate()
	}
	if a.fileTreeState != nil {
		a.fileTreeState.InvalidateRows()
	}
	a.invalidate()
}

func (a *App) dropExplorerTransfer(drop transfer.Drop, destination string) {
	b, err := drop.Data.Read(transfer.Format("application/x-tarn-vault-item+json"))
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
	if drop.Operation == transfer.Move {
		a.moveTreeEntries(paths, destination)
		return
	}
	a.importExplorerFiles(paths, destination)
}

func (a *App) applyTreeMoves(moves []vaultfiles.FileMove) {
	if a == nil {
		return
	}
	for _, move := range moves {
		remap := func(path string) string { return remapMovedPath(path, move) }
		if a.fileTreeState != nil {
			a.fileTreeState.RemapIDs(remap)
		}
		selected := remap(a.selectedPath)
		// A document that left the vault's own tree — outside it, or in its
		// trash — cannot be a selection or a tab any more. Everything else
		// follows its file, whatever kind of document the pane shows.
		if a.tabTargetLeavesDocuments(move.Target) {
			if pathAtOrInside(move.Target, selected) {
				selected = ""
			}
			a.closeTabsUnder(move.Source)
		} else {
			if a.recentItems != nil {
				_ = a.recentItems.Add(move.Target, false)
			}
			a.relocateTabDocuments(move)
		}
		a.selectedPath = selected
		if a.vault != nil {
			_ = a.vault.Refresh(move.Source, move.Target)
		}
	}
	if a.directoryCatalog != nil {
		a.directoryCatalog.Invalidate()
	}
	if a.fileTreeState != nil {
		a.fileTreeState.InvalidateRows()
	}
}

func remapMovedPath(path string, move vaultfiles.FileMove) string {
	rel, err := filepath.Rel(move.Source, path)
	if err != nil || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.Join(move.Target, rel)
}

func (a *App) queueLinkIndexSnapshot() {
	if a == nil || a.activeLinkIndex == nil {
		return
	}
	if a.vault == nil {
		a.activeLinkIndex.Clear()
		return
	}
	a.activeLinkIndex.ScheduleDocument(a.documentPath(), a.diskSource(), time.Now())
}

func (a *App) linkIndexTick(c *ui.Context) {
	if a == nil || a.activeLinkIndex == nil || a.vault == nil {
		return
	}
	// While a write is in flight the durable revision, not the newer buffer,
	// is what the vault represents. Overlaying the buffer here would replace
	// the revision the save is about to acknowledge; the pending ticket is
	// applied once the write completes.
	if commands := a.noteEditor(); commands != nil && commands.PersistenceState().IsSaving() {
		return
	}
	ticket, remaining, ready := a.activeLinkIndex.Take(time.Now())
	if remaining > 0 {
		if c != nil {
			c.After(remaining)
		}
		return
	}
	if !ready {
		return
	}
	session := a.vault
	go func() {
		result := a.activeLinkIndex.Apply(ticket, session)
		a.onMain(func() {
			if a.vault != session {
				return
			}
			snapshot, accepted := a.activeLinkIndex.Accept(result, a.documentPath(), a.diskSource())
			if !accepted {
				return
			}
			a.vaultSnapshot = snapshot
			if a.noteEditor() != nil {
				a.configureActiveNote(0)
			}
			a.invalidate()
		})
	}()
}

func (a *App) indexedLink(target string) bool {
	if a == nil || a.vault == nil {
		return false
	}
	root := a.vaultSnapshot.Root
	current, err := filepath.Rel(root, a.documentPath())
	if err != nil {
		return false
	}
	if location, ok := a.vault.ResolveLink(filepath.ToSlash(current), target); ok {
		a.navigateIndexed(location.Path, location.Offset)
		return true
	}
	return false
}

func (a *App) openLinks() {
	if a == nil {
		return
	}
	session := a.vault
	if session == nil || !a.vaultSnapshot.Ready {
		a.pendingLinks = true
		return
	}
	if a.windows == nil {
		return
	}
	if a.windows.Contains(a.backlinksHandle) {
		_ = a.windows.Focus(a.backlinksHandle)
		return
	}
	a.backlinksHandle = hostingui.Handle{}
	path := a.documentPath()
	if a.imageDocumentOpen() && a.imageDocumentPath() != "" {
		path = a.imageDocumentPath()
	}
	rel, err := filepath.Rel(a.vaultSnapshot.Root, path)
	if err != nil {
		return
	}
	if err := session.OpenLinks(filepath.ToSlash(rel)); err != nil {
		a.notice(i18n.VaultIndexBuildingShort())
		return
	}
	rel = filepath.ToSlash(rel)
	content := backlinksui.NewHost(backlinksui.Ports{
		Data: func() backlinksui.Model {
			if a.vault != session {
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
			if a.vault != session {
				return backlinksui.Quote{}
			}
			if doc, ok := session.Document(path); ok {
				return backlinksui.SnippetQuote(doc.Source, offset)
			}
			return backlinksui.Quote{}
		},
		OpenSource: func(path string, offset int) {
			if a.vault == session {
				a.navigateIndexed(path, offset)
			}
		},
		OpenTarget: func(target string) {
			if a.vault == session {
				a.indexedLink(target)
			}
		},
		OnClose: func() {
			_ = session.CloseLinks()
			if a.vault == session {
				a.vaultSnapshot = session.Snapshot()
			}
			a.backlinksHandle = hostingui.Handle{}
			a.invalidate()
		},
	})
	handle, err := a.windows.Open(content, hostingui.Placement{Host: "main", Layer: hostingui.ModalOverlay})
	if err != nil {
		_ = session.CloseLinks()
		return
	}
	a.vaultSnapshot = session.Snapshot()
	a.backlinksHandle = handle
	a.invalidate()
}

func (a *App) closeLinks() {
	if a == nil {
		return
	}
	if a.windows != nil && a.windows.Contains(a.backlinksHandle) {
		_ = a.windows.Close(a.backlinksHandle)
		return
	}
	if a.vault != nil {
		_ = a.vault.CloseLinks()
		a.vaultSnapshot = a.vault.Snapshot()
	}
}

func (a *App) vaultFileUseCases() *vaultfiles.FileUseCases {
	if a == nil {
		return vaultfiles.NewFileUseCases("", nil, nil)
	}
	return vaultfiles.NewFileUseCases(a.root, a.fileOperations, func(path string) bool {
		if a.fileOperations == nil {
			return false
		}
		kind, err := a.fileOperations.Kind(path)
		return err == nil && kind == vaultfiles.EntryDirectory
	})
}

// outlineView adapts the editor's heading projection to the Outline feature
// and routes its typed selection action back through editor navigation.
func (a *App) outlineView(c *ui.Context) {
	if a == nil || a.noteEditor() == nil {
		return
	}
	navigation := a.noteEditor().NavigationCommands()
	parsed := navigation.Headings()
	headings := make([]outlineui.Heading, 0, len(parsed))
	for _, heading := range parsed {
		headings = append(headings, outlineui.Heading{Level: heading.Level, Text: heading.Text, Offset: heading.Offset})
	}
	a.outlinePanel.RenderSnapshot(c, outlineui.Snapshot{Headings: headings, Caret: navigation.Caret()}, func(action outlineui.Action) {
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
func (a *App) memoryDiagnosticsSnapshot() Snapshot {
	if a == nil {
		return Snapshot{}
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
	vaultReady := a.vault != nil && a.vaultSnapshot.Ready
	a.mainMu.Unlock()
	pending, active := markdownui.ImageDecodeQueueStats()
	cacheEntries, cacheBytes := markdownui.ImageAssetCacheStats()
	bitmapEntries, bitmapBytes := imagebitmap.Stats()
	io := images.LocalIOStats()
	encodedEntries, encodedBytes := images.EncodedCacheStats()
	return Snapshot{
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
	return applicationvault.NewLinkNavigation(a.fileOperations, a.imageLocalFiles)
}

func (a *App) linkPreviewPorts() linkpreview.Ports {
	return linkpreview.Ports{
		Suppressed: func() bool { return a.imagePreviewOpen() || a.tablePreviewOpen() || a.workspaceSearch.IsOpen() },
		ResolveImage: func(target string) (string, bool) {
			return a.linkNavigation().ResolveWikiImage(a.vault, a.documentPath(), target)
		},
		ResolveNote: func(target string) (linkpreview.NoteTarget, bool) {
			note, ok := a.linkNavigation().ResolveWikiPreview(a.vault, a.documentPath(), target)
			if !ok {
				return linkpreview.NoteTarget{}, false
			}
			return linkpreview.NoteTarget{Title: note.Title, Path: note.Path, Source: note.Source, Offset: note.Offset, Root: note.Root}, true
		},
		LoadImage: func(path string) *markdownui.ImageAsset {
			// The hover card draws a 280-DIP thumbnail; the shared display
			// density is all it can show, so the source's full plane never
			// reaches the GPU for a picture the card shrinks anyway.
			return markdownui.LoadImageAssetForDisplay(path, "", imagebitmap.TargetWidth(280), a.imageLocalFiles, a.imageCacheStore, nil, a.invalidate)
		},
		ResolveAnchor: a.resolvePreviewAnchor,
		// A preview is bounded by the editor's pane, not the window: it must not
		// sit over the sidebar, and the pane is also the room the above/below
		// choice counts.
		ContentPane: func() ui.Rect { return a.overlayPane },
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
				ImageCacheStore:  a.imageCacheStore, LocalFiles: a.imageLocalFiles,
				ResolveImage: func(src, base, root string) string {
					return a.linkNavigation().ResolveImageSource(a.vault, src, base, root, a.imageLocalFiles)
				},
				OnAsync: a.invalidate,
				OnImagePreview: func(src string) {
					base := filepath.Join(note.Root, filepath.Dir(note.Path))
					resolved := a.linkNavigation().ResolveImageSource(a.vault, src, base, note.Root, a.imageLocalFiles)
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
	if a == nil || a.linkPreview == nil {
		return
	}
	target = strings.TrimSpace(target)
	anchor := popup.Anchor{}
	if target != "" {
		anchor = popup.Anchor{Note: a.previewAnchorNote(), From: from, To: to}
	}
	a.linkPreview.Hover(target, anchor)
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

func (a *App) wikiLinkPreviewDialog(c *ui.Context) {
	if a != nil && a.linkPreview != nil {
		a.linkPreview.Render(c)
	}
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
	if a == nil || a.vault == nil || !a.vaultSnapshot.Ready {
		return nil
	}
	return a.vault.WikiSuggestions()
}

// wikiSuggestionThumbnail is the picker's row-picture gate: only an image
// target asks the store, and it asks at the picker's own indicator edge. The
// target is vault-relative, so it is joined to the vault root before the
// store sees it.
func (a *App) wikiSuggestionThumbnail(target string, size float32) *ui.Bitmap {
	if a == nil || a.vaultSnapshot.Root == "" || !doctypes.IsImagePath(target) {
		return nil
	}
	path := target
	if !filepath.IsAbs(path) {
		path = filepath.Join(a.vaultSnapshot.Root, filepath.FromSlash(path))
	}
	return a.thumbnailForSize(path, size)
}

// createWikiLinkNote makes the note an empty link picker offers to create. A
// query with folders creates them under the vault root; the returned target is
// the file's actual vault-relative stem, so a collision suffix still links.
func (a *App) createWikiLinkNote(target string) (string, error) {
	if a == nil || a.vault == nil || !a.vaultSnapshot.Ready || a.vaultSnapshot.Root == "" {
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
	dir := a.vaultSnapshot.Root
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
	rel, err := filepath.Rel(a.vaultSnapshot.Root, path)
	if err != nil {
		return "", err
	}
	a.invalidate()
	return strings.TrimSuffix(filepath.ToSlash(rel), ".md"), nil
}

func (a *App) clearWikiSuggestionCache() {
	if a != nil && a.vault != nil {
		a.vault.ClearWikiSuggestions()
	}
}

func (a *App) resolveWikiImageTarget(target string) string {
	return a.resolveWikiImageTargetFrom(a.documentPath(), target)
}

func (a *App) resolveWikiImageTargetFrom(currentPath, target string) string {
	path, _ := a.linkNavigation().ResolveWikiImage(a.vault, currentPath, target)
	return path
}

func (a *App) resolveVaultImage(src, base, root string) string {
	return a.linkNavigation().ResolveImageSource(a.vault, src, base, root, a.imageLocalFiles)
}

func (a *App) resolveWikiEmbed(currentPath, target string) (path, source string, ok bool) {
	embed, ok := a.linkNavigation().ResolveWikiEmbed(a.vault, currentPath, target)
	return embed.Path, embed.Source, ok
}

func (a *App) resolveWikiPreviewNote(target string) (linkpreview.NoteTarget, bool) {
	note, ok := a.linkNavigation().ResolveWikiPreview(a.vault, a.documentPath(), target)
	if !ok {
		return linkpreview.NoteTarget{}, false
	}
	return linkpreview.NoteTarget{Title: note.Title, Path: note.Path, Source: note.Source, Offset: note.Offset, Root: note.Root}, true
}

// resolvePreviewAnchor turns a preview's document anchor into the rect it
// covers this frame, through the editor's current layout. A note that is no
// longer the one on screen has no rect: the preview dismisses rather than
// keeping the place it opened at.
func (a *App) resolvePreviewAnchor(anchor popup.Anchor) (ui.Rect, bool) {
	if a == nil || a.homeVisible || anchor.Note == "" || anchor.Note != a.previewAnchorNote() {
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
	switch a.linkNavigation().WikiLinkValidity(a.vault, currentPath, target) {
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
	if a == nil || a.vault == nil {
		return true
	}
	destination := a.linkNavigation().ResolveClick(a.vault, a.documentPath(), href)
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
			root = a.vaultSnapshot.Root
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
	a.routeLinkDestination(a.linkNavigation().ResolveClick(a.vault, a.documentPath(), href))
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
	a.linkPreview.Clear()
	a.routeLinkDestination(a.linkNavigation().ResolveClick(a.vault, a.documentPath(), "wiki:"+target))
}

func (a *App) openImagePreview(source string) {
	if a != nil && a.imagePreview != nil {
		if a.linkPreview != nil {
			a.linkPreview.Clear()
		}
		_ = a.imagePreview.Open(source)
	}
}

func (a *App) openMermaidPreview(source string, result diagrams.Result) {
	if a == nil || a.windows == nil {
		return
	}
	if !a.mermaidPreviewHandle.IsZero() {
		_ = a.windows.Close(a.mermaidPreviewHandle)
		a.mermaidPreviewHandle = hostingui.Handle{}
	}
	content := mermaidpreview.NewContent(source, result, func() {
		a.mermaidPreviewHandle = hostingui.Handle{}
		a.invalidate()
	})
	handle, err := a.windows.Open(content, hostingui.Placement{Host: workspaceui.MainHost, Layer: hostingui.Overlay})
	if err != nil {
		content.Close()
		a.notice(err.Error())
		return
	}
	a.mermaidPreviewHandle = handle
	a.invalidate()
}

func (a *App) closeImagePreview() {
	if a != nil && a.imagePreview != nil {
		a.imagePreview.Close()
	}
}

func (a *App) imagePreviewOpen() bool {
	return a != nil && a.imagePreview != nil && a.imagePreview.IsOpen()
}

// openTablePreview opens the whole-table preview from the editor's detached
// snapshot. Table alignment types cross the seam unchanged; the preview copies
// the cells again, so later edits cannot reach it.
func (a *App) openTablePreview(snapshot editorui.TableSnapshot) {
	if a == nil || a.tablePreview == nil {
		return
	}
	if a.linkPreview != nil {
		a.linkPreview.Clear()
	}
	err := a.tablePreview.Open(tablepreviewui.Snapshot{
		Cells: snapshot.Cells, Alignments: snapshot.Alignments, HeaderRows: snapshot.HeaderRows,
	})
	if err != nil {
		a.notice(err.Error())
	}
}

// tablePreviewFont is the document's body type when the preview opens. The
// preview continues the page's type instead of shrinking to a card's.
func (a *App) tablePreviewFont() tablepreviewui.Font {
	family := ""
	if a != nil && a.settingsPanel != nil {
		font := a.settingsPanel.Runtime().Font
		if font.Document.Family != "" {
			family = editorFontFamily(font)
		}
	}
	return tablepreviewui.Font{Family: family, Size: a.editorBodySize(), LineHeight: a.editorBodyLineHeight()}
}

func (a *App) closeTablePreview() {
	if a != nil && a.tablePreview != nil {
		a.tablePreview.Close()
	}
}

func (a *App) tablePreviewOpen() bool {
	return a != nil && a.tablePreview != nil && a.tablePreview.IsOpen()
}

// persistWorkspace records state, ignoring the expected ErrUnavailable and showing other errors once.
func (a *App) persistWorkspace(state workspace.State) {
	if err := a.workspaceRestorer.Persist(state); err != nil && !errors.Is(err, workspace.ErrUnavailable) && err.Error() != a.status {
		a.notice(err.Error())
	}
}
