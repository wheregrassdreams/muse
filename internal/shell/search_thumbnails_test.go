package shell

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	workspaceapp "github.com/wheregrassdreams/tarn/internal/core/workspace"
	"github.com/wheregrassdreams/tarn/platform"
)

// TestSearchRowsAskTheThumbnailStoreOnlyForImages pins the pane's one store
// gate: a Markdown row is refused before the shared store is asked, an image
// row asks at the pane's own 40 DIP slot, and the answer arrives off the frame
// path. The pane builds its View only while it is on screen, so closing it
// stops these calls at the call site in renderOverlays.
func TestSearchRowsAskTheThumbnailStoreOnlyForImages(t *testing.T) {
	config := t.TempDir()
	t.Setenv("TARN_CONFIG_DIR", config)
	root := t.TempDir()
	home := filepath.Join(root, "Home.md")
	if err := os.WriteFile(home, []byte("# Home\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The picture lives outside the vault, so the sidebar's own 14 DIP lookup
	// cannot add to the store's counters: every request counted here is the
	// search pane's gate.
	picture := filepath.Join(t.TempDir(), "picture.png")
	writeSolidPNG(t, picture, color.RGBA{R: 220, G: 30, B: 30, A: 255})

	a := New()
	a.setDependencies(Dependencies{RecentItems: workspaceapp.NewRecentItems(platform.NewRecentStore(filepath.Join(config, "recent.json")))})
	a.storage.imageFiles = platform.NewLocalImageFiles()
	a.setWorkspace(root)
	if err := a.storage.recents.Add(home, false); err != nil {
		t.Fatal(err)
	}
	store := a.thumbnailStore()
	if store == nil {
		t.Fatal("the app has no thumbnail store")
	}
	a.openWorkspaceSearch()
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if got := store.Stats().Requests; got != 0 {
		t.Fatalf("the Markdown-only pane asked the thumbnail store %d times", got)
	}

	if bmp := a.searchThumbnail(home); bmp != nil {
		t.Fatal("a Markdown note produced a thumbnail")
	}
	if got := store.Stats().Requests; got != 0 {
		t.Fatalf("a Markdown row asked the store: %d requests", got)
	}
	if bmp := a.searchThumbnail(picture); bmp != nil {
		t.Fatal("an image row drew a picture before the store decoded one")
	}
	if got := store.Stats().Requests; got != 1 {
		t.Fatalf("an image row asked the store %d times, want 1", got)
	}
	deadline := time.Now().Add(5 * time.Second)
	for a.searchThumbnail(picture) == nil {
		if time.Now().After(deadline) {
			t.Fatal("the 40 DIP thumbnail never became ready")
		}
		time.Sleep(time.Millisecond)
	}
	// Asking never decoded on the frame path: the ready picture is drawn in
	// a later frame, not returned by the call that started the work.
	if ready := store.Stats().Ready; ready == 0 {
		t.Fatal("the store decoded no picture for the pane's slot")
	}
	// The pane is drawn while closing too, so the view is still built during
	// the fade; once Visible() is false nothing asks.
	a.features.workspaceSearch.ClosePanel()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.features.workspaceSearch.Visible() {
		t.Fatal("the pane is still on screen after its close")
	}
}

// writeSolidPNG writes one small picture for the store to decode.
func writeSolidPNG(t *testing.T, path string, fill color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 40; x++ {
			img.SetRGBA(x, y, fill)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
