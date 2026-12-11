// Command muse-native opens Muse's fully native window: MyGo draws the icon
// rail, the context panel and the Markdown editor with no webview.
//
//	go run ./cmd/muse-native
package main

import (
	"log"
	"os"

	"github.com/egoist/mygo"

	boot "github.com/wheregrassdreams/tarn/internal/boot"
	"github.com/wheregrassdreams/tarn/internal/shell"
	"github.com/wheregrassdreams/tarn/platform"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == platform.WorkerArgument {
		if err := boot.RebuildVaultSearchIndex(os.Args[2]); err != nil {
			log.Fatal(err)
		}
		return
	}
	boot.ConfigureRuntimeGCPolicy()
	runtime, err := boot.NewRuntime(mygo.Shell.TrashItem)
	if err != nil {
		log.Fatal(err)
	}
	defer runtime.Close()
	if err := shell.Run(runtime.DesktopDeps()); err != nil {
		log.Fatal(err)
	}
}
