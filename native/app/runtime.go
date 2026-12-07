// Package app assembles application use cases and platform adapters. Desktop
// entry points may inject the returned ports into a presentation, while other
// entry points can use the same application runtime without creating a workspaceui.
package app

import (
	"errors"
	"path/filepath"
	"sync"

	"muse/application/agent"
	applicationconfig "muse/application/config"
	documentapp "muse/application/document"
	applicationvault "muse/application/vault"
	vaultfilesapp "muse/application/vault/files"
	vaulticons "muse/application/vault/iconpreferences"
	workspaceapp "muse/application/workspace"
	"muse/document"
	"muse/events"
	"muse/markdown/images"
	platformagent "muse/platform/agent"
	"muse/platform/cachepath"
	"muse/platform/externalopener"
	"muse/platform/filesystem/agentworkspace"
	"muse/platform/filesystem/configstore"
	"muse/platform/filesystem/documentstore"
	"muse/platform/filesystem/exportstore"
	"muse/platform/filesystem/filemetadata"
	"muse/platform/filesystem/imagecache"
	"muse/platform/filesystem/imagefiles"
	"muse/platform/filesystem/naviconstore"
	"muse/platform/filesystem/placestore"
	"muse/platform/filesystem/recentstore"
	"muse/platform/filesystem/temporaryimages"
	"muse/platform/filesystem/vaultfiles"
	"muse/platform/filesystem/vaultfilessource"
	"muse/platform/filesystem/vaultindexsource"
	"muse/platform/filesystem/vaultsearchstore"
	filesystemwatcher "muse/platform/filesystem/watcher"
	"muse/platform/filesystem/workspacestore"
	"muse/platform/vaultsearchindexer"
	vaultfilecatalog "muse/vault/files"
	vaultindex "muse/vault/index"
	vaultwatch "muse/vault/watch"
	"muse/workspace"
)

// Runtime is the process-scoped set of feature ports selected by the
// composition root. Its event dispatchers are owned here and closed with it.
type Runtime struct {
	Configuration             applicationconfig.Repository
	AssistantSettingsLocation string
	AssistantProvider         agent.ProviderManagement
	AssistantStream           agent.StreamClient
	OpenExternal              func(string) error
	Workspace                 workspace.Repository
	WorkspaceEvents           *events.Dispatcher[workspace.WorkspaceRestored]
	Documents                 document.Repository
	DocumentExportWriter      documentapp.ExportWriter
	DocumentMetadata          documentapp.MetadataReader
	Recovery                  document.RecoveryRepository
	History                   document.HistoryRepository
	DocumentEvents            *events.Dispatcher[document.DocumentSaved]
	VaultSearchReconciler     applicationvault.SearchReconciler
	NewAgentWorkspace         func(root string, current agent.CurrentDocument) (agent.WorkspacePort, error)
	NewVaultIndex             applicationvault.IndexFactory
	NewVaultCatalog           applicationvault.CatalogFactory
	FileOperations            *vaultfilesapp.FileOperations
	RecentItems               *workspaceapp.RecentItems
	NavIcons                  vaulticons.NavigationIconRepository
	Places                    workspaceapp.PlaceRepository
	ImageCacheStore           images.CacheStore
	ImageLocalFiles           images.LocalFiles
	ThumbnailCache            *imagecache.ThumbnailStore
	TemporaryImages           documentapp.TemporaryImageStore
	NewWatcher                func(root string) (applicationvault.WatcherPort, error)
	vaultSearchWorker         *vaultsearchindexer.Reconciler

	closeOnce sync.Once
}

// NewRuntime constructs the process-wide application capabilities. The
// destructive trash operation is supplied by the selected desktop platform;
// the rest of the feature ports are platform adapters owned by this package.
func NewRuntime(trashItem func(string) error) (*Runtime, error) {
	cacheRoot, err := cachepath.Root()
	if err != nil {
		return nil, err
	}
	searchStore, err := vaultsearchstore.New(cacheRoot)
	if err != nil {
		return nil, err
	}
	navIcons, err := naviconstore.New(cacheRoot)
	if err != nil {
		return nil, err
	}
	places, err := placestore.New(cacheRoot)
	if err != nil {
		return nil, err
	}
	images, err := imagecache.New(cacheRoot)
	if err != nil {
		return nil, err
	}
	// Thumbnails get their own namespace and quota beside the remote image
	// cache. The store never fails construction: an unwritable cache directory
	// only disables persistence, and thumbnails keep decoding into memory.
	thumbnailCache := imagecache.NewThumbnailStore(cacheRoot, 0)
	imageLocalFiles := imagefiles.New()
	temporaryImageStore := temporaryimages.New()
	configuration := configstore.New()
	documents := documentstore.New(filepath.Join(configuration.Root(), "recovery"))
	documentExportWriter := exportstore.New()
	documentMetadata := filemetadata.New()
	workspaceEvents := events.New[workspace.WorkspaceRestored]()
	documentEvents := events.New[document.DocumentSaved]()
	assistantProvider := platformagent.NewProvider()
	assistantStream := platformagent.NewProviderClient(assistantProvider)
	searchWorker := vaultsearchindexer.New(searchStore, newVaultIndex)
	return &Runtime{
		Configuration:             configuration,
		AssistantSettingsLocation: configuration.AssistantSettingsLocation(),
		AssistantProvider:         assistantProvider,
		AssistantStream:           assistantStream,
		OpenExternal:              externalopener.Open,
		Workspace:                 workspacestore.New(workspacestore.DefaultPath()),
		WorkspaceEvents:           workspaceEvents,
		Documents:                 documents,
		DocumentExportWriter:      documentExportWriter,
		DocumentMetadata:          documentMetadata,
		Recovery:                  documents,
		History:                   documents,
		DocumentEvents:            documentEvents,
		VaultSearchReconciler:     searchWorker,
		NewAgentWorkspace: func(root string, current agent.CurrentDocument) (agent.WorkspacePort, error) {
			return agentworkspace.New(root, agentworkspace.CurrentDocument(current))
		},
		NewVaultIndex: newVaultIndex,
		NewVaultCatalog: func(root string) (applicationvault.CatalogPort, error) {
			source, err := vaultfilessource.New(root)
			if err != nil {
				return nil, err
			}
			return vaultfilecatalog.New(source), nil
		},
		FileOperations:    vaultfilesapp.NewFileOperations(vaultfiles.New(trashItem)),
		RecentItems:       workspaceapp.NewRecentItems(recentstore.New(recentstore.DefaultPath())),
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

// newVaultWatcher returns an untyped nil interface when the watch cannot be
// started. Returning vaultwatch.New's typed nil directly would make
// `watcher != nil` true in the session and panic on Events(); a vault on a
// filesystem the watcher cannot cover (a Windows build pointed at a WSL path)
// must still open, just without live invalidations.
func newVaultWatcher(root string) (applicationvault.WatcherPort, error) {
	backend, err := filesystemwatcher.New()
	if err != nil {
		return nil, err
	}
	watcher, err := vaultwatch.New(root, backend, filesystemwatcher.NewDirectoryAccess())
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
	cacheRoot, err := cachepath.Root()
	if err != nil {
		return err
	}
	store, err := vaultsearchstore.New(cacheRoot)
	if err != nil {
		return err
	}
	return vaultsearchindexer.New(store, newVaultIndex).Rebuild(root)
}

func newVaultIndex(root string) (applicationvault.IndexPort, error) {
	source, err := vaultindexsource.New(root)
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
