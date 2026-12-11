package platform

import (
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	"github.com/wheregrassdreams/tarn/platform/searchstore"
)

const WorkerArgument = searchstore.WorkerArgument

type VaultSearchStore = searchstore.VaultSearchStore
type VaultSearchFilesystem = searchstore.VaultSearchFilesystem
type VaultSearchReconciler = searchstore.VaultSearchReconciler
type WorkerFunc = searchstore.WorkerFunc

func NewVaultSearchStore(cacheRoot string) (*VaultSearchStore, error) {
	return searchstore.NewVaultSearchStore(cacheRoot)
}

func NewVaultSearchFilesystem(root string) (*VaultSearchFilesystem, error) {
	return searchstore.NewVaultSearchFilesystem(root)
}

func NewVaultSearchReconciler(store applicationvault.SearchIndexStore, newIndex applicationvault.IndexFactory) *VaultSearchReconciler {
	return searchstore.NewVaultSearchReconciler(store, newIndex)
}

func NewVaultSearchReconcilerWithWorker(store applicationvault.SearchIndexStore, newIndex applicationvault.IndexFactory, worker WorkerFunc) *VaultSearchReconciler {
	return searchstore.NewVaultSearchReconcilerWithWorker(store, newIndex, worker)
}
