// Package app assembles application use cases and platform adapters. Desktop
// entry points may inject the returned ports into a presentation, while other
// entry points can use the same application runtime without creating a workspaceui.
package app

import (
	shell "github.com/wheregrassdreams/tarn/internal/shell"
	"errors"
	"path/filepath"
	"sync"

	"github.com/wheregrassdreams/tarn/agent"
	"github.com/wheregrassdreams/tarn/config"
	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/events"
	"github.com/wheregrassdreams/tarn/internal/exporter"
	"github.com/wheregrassdreams/tarn/markdown/images"
	"github.com/wheregrassdreams/tarn/platform"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	vaultfilecatalog "github.com/wheregrassdreams/tarn/vault/files"
	vaulticons "github.com/wheregrassdreams/tarn/vault/iconpreferences"
	vaultindex "github.com/wheregrassdreams/tarn/vault/index"
	vaultwatch "github.com/wheregrassdreams/tarn/vault/watch"
	"github.com/wheregrassdreams/tarn/workspace"
)

// Runtime is the process-scoped set of feature ports selected by the
// composition root. Its event dispatchers are owned here and closed with it.
type Runtime struct {
	Configuration             config.Repository
	AssistantSettingsLocation string
	OpenExternal              func(string) error
	Workspace                 workspace.Repository
	WorkspaceEvents           *events.Dispatcher[workspace.WorkspaceRestored]
	Documents                 document.Repository
	DocumentExportWriter      exporter.Writer
	DocumentMetadata          document.MetadataReader
	Recovery                  document.RecoveryRepository
	History                   document.HistoryRepository
	DocumentEvents            *events.Dispatcher[document.DocumentSaved]
	VaultSearchReconciler     applicationvault.SearchReconciler
	NewAgentWorkspace         func(root string, current agent.CurrentDocument) (agent.WorkspacePort, error)
	NewVaultIndex             applicationvault.IndexFactory
	NewVaultCatalog           applicationvault.CatalogFactory
	FileOperations            *vaultfilecatalog.FileOperations
	RecentItems               *workspace.RecentItems
	NavIcons                  vaulticons.NavigationIconRepository
	Places                    workspace.PlaceRepository
	ImageCacheStore           images.CacheStore
	ImageLocalFiles           images.LocalFiles
	ThumbnailCache            *platform.ThumbnailStore
	TemporaryImages           document.TemporaryImageStore
	NewWatcher                func(root string) (applicationvault.WatcherPort, error)
	vaultSearchWorker         *platform.VaultSearchReconciler

	closeOnce sync.Once
}

// NewRuntime constructs the process-wide application capabilities. The
// destructive trash operation is supplied by the selected desktop platform;
// the rest of the feature ports are platform adapters owned by this package.
// RuntimeOptions selects the process-scoped paths and platform callbacks the
// composition root normally reads from the environment. Zero values keep the
// shipped desktop defaults.
type RuntimeOptions struct {
	CacheRoot          string
	ConfigRoot         string
	WorkspaceStorePath string
	OpenExternal       func(string) error
	TrashItem          func(string) error
}

// Repositories are the durable stores the runtime owns.
type Repositories struct {
	Configuration config.Repository
	Workspace     workspace.Repository
	Documents     document.Repository
	Recovery      document.RecoveryRepository
	History       document.HistoryRepository
}

// Caches are the process-scoped media stores.
type Caches struct {
	ImageCacheStore images.CacheStore
	ThumbnailCache  *platform.ThumbnailStore
	TemporaryImages document.TemporaryImageStore
}

// Factories construct vault/search capabilities on demand.
type Factories struct {
	NewAgentWorkspace func(root string, current agent.CurrentDocument) (agent.WorkspacePort, error)
	NewVaultIndex     applicationvault.IndexFactory
	NewVaultCatalog   applicationvault.CatalogFactory
	NewWatcher        func(root string) (applicationvault.WatcherPort, error)
}

// Services are the long-lived application capabilities.
type Services struct {
	DocumentExportWriter  exporter.Writer
	DocumentMetadata      document.MetadataReader
	VaultSearchReconciler applicationvault.SearchReconciler
	FileOperations        *vaultfilecatalog.FileOperations
	RecentItems           *workspace.RecentItems
	NavIcons              vaulticons.NavigationIconRepository
	Places                workspace.PlaceRepository
	ImageLocalFiles       images.LocalFiles
}

// Events are the process dispatchers the runtime closes.
type Events struct {
	Workspace *events.Dispatcher[workspace.WorkspaceRestored]
	Documents *events.Dispatcher[document.DocumentSaved]
}

// Desktop is the grouped view of one desktop runtime.
type Desktop struct {
	Repositories Repositories
	Caches       Caches
	Factories    Factories
	Services     Services
	Events       Events
}

// Desktop returns the grouped dependencies for composition.
func (r *Runtime) Desktop() Desktop {
	if r == nil {
		return Desktop{}
	}
	return Desktop{
		Repositories: Repositories{Configuration: r.Configuration, Workspace: r.Workspace, Documents: r.Documents, Recovery: r.Recovery, History: r.History},
		Caches:       Caches{ImageCacheStore: r.ImageCacheStore, ThumbnailCache: r.ThumbnailCache, TemporaryImages: r.TemporaryImages},
		Factories:    Factories{NewAgentWorkspace: r.NewAgentWorkspace, NewVaultIndex: r.NewVaultIndex, NewVaultCatalog: r.NewVaultCatalog, NewWatcher: r.NewWatcher},
		Services:     Services{DocumentExportWriter: r.DocumentExportWriter, DocumentMetadata: r.DocumentMetadata, VaultSearchReconciler: r.VaultSearchReconciler, FileOperations: r.FileOperations, RecentItems: r.RecentItems, NavIcons: r.NavIcons, Places: r.Places, ImageLocalFiles: r.ImageLocalFiles},
		Events:       Events{Workspace: r.WorkspaceEvents, Documents: r.DocumentEvents},
	}
}

// DesktopDeps projects the process runtime onto the shell composition ports.
// cmd no longer hand-copies two dozen fields.
func (r *Runtime) DesktopDeps() shell.Dependencies {
	if r == nil {
		return shell.Dependencies{}
	}
	d := r.Desktop()
	return shell.Dependencies{
		Configuration: d.Repositories.Configuration, AssistantSettingsLocation: r.AssistantSettingsLocation,
		OpenExternal: r.OpenExternal, Workspace: d.Repositories.Workspace, WorkspaceEvents: d.Events.Workspace,
		Documents: d.Repositories.Documents, DocumentExportWriter: d.Services.DocumentExportWriter,
		DocumentMetadata: d.Services.DocumentMetadata, Recovery: d.Repositories.Recovery, History: d.Repositories.History,
		DocumentEvents: d.Events.Documents, VaultSearchReconciler: d.Services.VaultSearchReconciler,
		NewAgentWorkspace: d.Factories.NewAgentWorkspace, NewVaultIndex: d.Factories.NewVaultIndex,
		NewVaultCatalog: d.Factories.NewVaultCatalog, FileOperations: d.Services.FileOperations,
		RecentItems: d.Services.RecentItems, NavIcons: d.Services.NavIcons, Places: d.Services.Places,
		ImageCacheStore: d.Caches.ImageCacheStore, ImageLocalFiles: d.Services.ImageLocalFiles,
		ThumbnailCache: d.Caches.ThumbnailCache, TemporaryImages: d.Caches.TemporaryImages,
		NewWatcher: d.Factories.NewWatcher,
	}
}

// NewRuntimeWithOptions constructs the desktop runtime with explicit options.
func NewRuntimeWithOptions(opts RuntimeOptions) (*Runtime, error) {
	cacheRoot := opts.CacheRoot
	if cacheRoot == "" {
		var err error
		cacheRoot, err = platform.CacheRoot()
		if err != nil {
			return nil, err
		}
	}
	searchStore, err := platform.NewVaultSearchStore(cacheRoot)
	if err != nil {
		return nil, err
	}
	navIcons, err := platform.NewNavIconStore(cacheRoot)
	if err != nil {
		return nil, err
	}
	places, err := platform.NewPlaceStore(cacheRoot)
	if err != nil {
		return nil, err
	}
	images, err := platform.NewImageCacheStore(cacheRoot)
	if err != nil {
		return nil, err
	}
	// Thumbnails get their own namespace and quota beside the remote image
	// cache. The store never fails construction: an unwritable cache directory
	// only disables persistence, and thumbnails keep decoding into memory.
	thumbnailCache := platform.NewThumbnailStore(cacheRoot, 0)
	imageLocalFiles := platform.NewLocalImageFiles()
	temporaryImageStore := platform.NewTemporaryImageStore()
	configuration := platform.NewConfigStore()
	if opts.ConfigRoot != "" {
		configuration = platform.NewConfigStoreAt(opts.ConfigRoot)
	}
	documents := platform.NewDocumentStore(filepath.Join(configuration.Root(), "recovery"))
	documentExportWriter := platform.NewExportWriter()
	documentMetadata := platform.NewFileMetadataReader()
	workspaceEvents := events.New[workspace.WorkspaceRestored]()
	documentEvents := events.New[document.DocumentSaved]()
	searchWorker := platform.NewVaultSearchReconciler(searchStore, newVaultIndex)
	openExternal := opts.OpenExternal
	if openExternal == nil {
		openExternal = platform.OpenExternal
	}
	workspaceStorePath := opts.WorkspaceStorePath
	if workspaceStorePath == "" {
		workspaceStorePath = platform.DefaultWorkspaceStorePath()
	}
	return &Runtime{
		Configuration:             configuration,
		AssistantSettingsLocation: configuration.AssistantSettingsLocation(),
		OpenExternal:              openExternal,
		Workspace:                 platform.NewWorkspaceStore(workspaceStorePath),
		WorkspaceEvents:           workspaceEvents,
		Documents:                 documents,
		DocumentExportWriter:      documentExportWriter,
		DocumentMetadata:          documentMetadata,
		Recovery:                  documents,
		History:                   documents,
		DocumentEvents:            documentEvents,
		VaultSearchReconciler:     searchWorker,
		NewAgentWorkspace: func(root string, current agent.CurrentDocument) (agent.WorkspacePort, error) {
			return platform.NewAgentWorkspace(root, platform.CurrentDocument(current))
		},
		NewVaultIndex: newVaultIndex,
		NewVaultCatalog: func(root string) (applicationvault.CatalogPort, error) {
			source, err := platform.NewVaultIndexSource(root)
			if err != nil {
				return nil, err
			}
			return vaultfilecatalog.New(source), nil
		},
		FileOperations:    vaultfilecatalog.NewFileOperations(platform.NewVaultFileSystem(opts.TrashItem)),
		RecentItems:       workspace.NewRecentItems(platform.NewRecentStore(platform.DefaultRecentStorePath())),
		NavIcons:          navIcons,
		Places:            places,
		ImageCacheStore:   images,
		ImageLocalFiles:   imageLocalFiles,
		ThumbnailCache:    thumbnailCache,
		TemporaryImages:   temporaryImageStore,
		NewWatcher:        newVaultWatcher,
		vaultSearchWorker: searchWorker,
	}, nil
}

// NewRuntime keeps the desktop constructor: the shipped trash callback plus
// environment-derived paths.
func NewRuntime(trashItem func(string) error) (*Runtime, error) {
	return NewRuntimeWithOptions(RuntimeOptions{TrashItem: trashItem})
}

// newVaultWatcher returns an untyped nil interface when the watch cannot be
// started. Returning vaultwatch.New's typed nil directly would make
// `watcher != nil` true in the session and panic on Events(); a vault on a
// filesystem the watcher cannot cover (a Windows build pointed at a WSL path)
// must still open, just without live invalidations.
func newVaultWatcher(root string) (applicationvault.WatcherPort, error) {
	backend, err := platform.NewWatcherBackend()
	if err != nil {
		return nil, err
	}
	watcher, err := vaultwatch.New(root, backend, platform.NewDirectoryAccess())
	if err != nil {
		return nil, err
	}
	return watcher, nil
}

// RebuildVaultSearchIndex constructs only the ports required by the headless
// indexer command. It deliberately avoids desktop settings, AI providers,
// window services, and image caches so background indexing remains a narrow
// application entry point.
func RebuildVaultSearchIndex(root string) error {
	cacheRoot, err := platform.CacheRoot()
	if err != nil {
		return err
	}
	store, err := platform.NewVaultSearchStore(cacheRoot)
	if err != nil {
		return err
	}
	return platform.NewVaultSearchReconciler(store, newVaultIndex).Rebuild(root)
}

func newVaultIndex(root string) (applicationvault.IndexPort, error) {
	source, err := platform.NewVaultIndexSource(root)
	if err != nil {
		return nil, err
	}
	return vaultindex.New(source), nil
}

// RebuildVaultSearchIndex performs the child-process indexing operation.
func (r *Runtime) RebuildVaultSearchIndex(root string) error {
	if r == nil || r.vaultSearchWorker == nil {
		return errors.New("app: vault search indexer is unavailable")
	}
	return r.vaultSearchWorker.Rebuild(root)
}

// Close releases process-scoped event subscriptions and is safe to call more
// than once, including after a partially used runtime.
func (r *Runtime) Close() {
	if r == nil {
		return
	}
	r.closeOnce.Do(func() {
		if r.WorkspaceEvents != nil {
			r.WorkspaceEvents.Close()
		}
		if r.DocumentEvents != nil {
			r.DocumentEvents.Close()
		}
	})
}
