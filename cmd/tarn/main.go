// Command muse-native opens Muse's fully native window: MyGo draws the icon
// rail, the context panel and the Markdown editor with no webview.
//
//	go run ./cmd/muse-native
package main

import (
	"log"
	"os"

	"github.com/egoist/mygo"

	"github.com/wheregrassdreams/tarn/internal/boot"
	"github.com/wheregrassdreams/tarn/internal/nativeui"
	"github.com/wheregrassdreams/tarn/platform"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == platform.WorkerArgument {
		if err := app.RebuildVaultSearchIndex(os.Args[2]); err != nil {
			log.Fatal(err)
		}
		return
	}
	app.ConfigureRuntimeGCPolicy()
	runtime, err := app.NewRuntime(mygo.Shell.TrashItem)
	if err != nil {
		log.Fatal(err)
	}
	defer runtime.Close()
	if err := nativeui.Run(nativeui.Dependencies{
		Configuration:             runtime.Configuration,
		AssistantSettingsLocation: runtime.AssistantSettingsLocation,
		AssistantProvider:         runtime.AssistantProvider,
		AssistantStream:           runtime.AssistantStream,
		OpenExternal:              runtime.OpenExternal,
		Workspace:                 runtime.Workspace,
		WorkspaceEvents:           runtime.WorkspaceEvents,
		Documents:                 runtime.Documents,
		DocumentExportWriter:      runtime.DocumentExportWriter,
		DocumentMetadata:          runtime.DocumentMetadata,
		Recovery:                  runtime.Recovery,
		History:                   runtime.History,
		DocumentEvents:            runtime.DocumentEvents,
		VaultSearchReconciler:     runtime.VaultSearchReconciler,
		NewAgentWorkspace:         runtime.NewAgentWorkspace,
		NewVaultIndex:             runtime.NewVaultIndex,
		NewVaultCatalog:           runtime.NewVaultCatalog,
		FileOperations:            runtime.FileOperations,
		RecentItems:               runtime.RecentItems,
		NavIcons:                  runtime.NavIcons,
		Places:                    runtime.Places,
		ImageCacheStore:           runtime.ImageCacheStore,
		ImageLocalFiles:           runtime.ImageLocalFiles,
		ThumbnailCache:            runtime.ThumbnailCache,
		TemporaryImages:           runtime.TemporaryImages,
		NewWatcher:                runtime.NewWatcher,
	}); err != nil {
		log.Fatal(err)
	}
}
