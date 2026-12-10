package shell

// TestPageSurfaceShots renders the nine states around "nothing is open" at
// 2x, in both appearances, so the page-surface change can be compared with the
// commit it came from. It is inert without TARN_PAGE_SURFACE_DIR, like TestShots.
//
// The file deliberately uses nothing newer than the app's own state and
// a.panelState.paneRect, so the same file runs at the base commit (lab/inset-scale) and on
// lab/editor-card: the before and after images are produced by the same code.
//
// The vault roots are fixed paths under /tmp rather than t.TempDir(): the
// sidebar names the vault from its directory, and a random name would make the
// before and after images differ for a reason that is not the change.

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/application/library"
	"github.com/wheregrassdreams/tarn/platform"
)

const pageSurfaceShotRoot = "/tmp/muse-page-surface-shots"

func TestPageSurfaceShots(t *testing.T) {
	dir := os.Getenv("TARN_PAGE_SURFACE_DIR")
	if dir == "" {
		t.Skip("TARN_PAGE_SURFACE_DIR is unset; page-surface shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{true, false} {
		appearance := "light"
		if dark {
			appearance = "dark"
		}
		for _, name := range []string{
			"no-vault", "vault-no-collection", "vault-empty-collection",
			"vault-collection", "note-open", "image-open", "last-tab-closed",
			"last-tab-closed-no-vault", "image-open-collection",
		} {
			name, dark, appearance := name, dark, appearance
			t.Run(name+"-"+appearance, func(t *testing.T) {
				a := pageSurfaceState(t, name)
				capturePageSurface(t, dir, name+"-"+appearance, a, dark)
			})
		}
	}
}

func pageSurfaceState(t *testing.T, which string) *App {
	t.Helper()
	switch which {
	case "no-vault":
		return pageSurfaceNoVaultApp(t, "no-vault")
	case "vault-no-collection":
		a, _ := pageSurfaceVault(t, "vault-no-collection", map[string]string{"Alpha.md": "# Alpha\n\nA note.\n"})
		tt := ui.NewTester(a.View, 800, 600)
		tt.Frame()
		a.library.activeCollection = ""
		a.home.visible = true
		return a
	case "vault-empty-collection":
		a, _ := pageSurfaceVault(t, "vault-empty-collection", nil)
		return a
	case "vault-collection":
		a, _ := pageSurfaceVault(t, "vault-collection", map[string]string{
			"Alpha.md": "# Alpha\n\n" + pageSurfaceBody(),
			"Beta.md":  "# Beta\n\n" + pageSurfaceBody(),
		})
		return a
	case "note-open":
		a, root := pageSurfaceVault(t, "note-open", map[string]string{"Alpha.md": "# Alpha\n\n" + pageSurfaceBody()})
		a.openNoteInTab(filepath.Join(root, "Alpha.md"))
		return a
	case "image-open":
		a, root := pageSurfaceVault(t, "image-open", nil)
		path := filepath.Join(root, "picture.png")
		writePageSurfacePNG(t, path)
		a.openNoteInTab(path)
		return a
	case "last-tab-closed":
		a, root := pageSurfaceVault(t, "last-tab-closed", map[string]string{"Alpha.md": "# Alpha\n\nA note.\n"})
		a.openNoteInTab(filepath.Join(root, "Alpha.md"))
		tt := ui.NewTester(a.View, 1200, 800)
		tt.Frame()
		a.closeTab(a.workspace.state.ActiveTab)
		for i := 0; i < 3; i++ {
			tt.Frame()
		}
		return a
	case "last-tab-closed-no-vault":
		a := pageSurfaceNoVaultApp(t, "last-tab-closed-no-vault")
		path := filepath.Join(t.TempDir(), "Outside.md")
		if err := os.WriteFile(path, []byte("# Outside\n\nA note from outside any vault.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		a.openNoteInTab(path)
		tt := ui.NewTester(a.View, 1200, 800)
		tt.Frame()
		a.closeTab(a.workspace.state.ActiveTab)
		for i := 0; i < 3; i++ {
			tt.Frame()
		}
		return a
	case "image-open-collection":
		a, root := pageSurfaceVault(t, "image-open-collection", nil)
		path := filepath.Join(root, "picture.png")
		writePageSurfacePNG(t, path)
		a.openNoteInTab(path)
		tt := ui.NewTester(a.View, 1400, 900)
		tt.Frame()
		if err := tt.Click("全部笔记"); err != nil {
			t.Fatalf("clicking the collection row: %v", err)
		}
		tt.Frame()
		if !a.home.visible {
			t.Fatal("the collection click did not set home.visible")
		}
		return a
	}
	t.Fatalf("unknown state %q", which)
	return nil
}

func capturePageSurface(t *testing.T, dir, name string, a *App, dark bool) {
	t.Helper()
	if dark {
		a.setThemeMode(themeDark)
	} else {
		a.setThemeMode(themeLight)
	}
	tt := ui.NewTesterWith(a.View, 1400, 900, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.SetScale(2)
	tt.SetFocused(false)
	tt.SetDark(dark)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	img := tt.Image()
	if img == nil {
		t.Fatal("the tester drew no image")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeShot(t, dir, name, shotBackground(img))
	center := pageSurfacePixel(img, a.panelState.paneRect.X+a.panelState.paneRect.W/2, a.panelState.paneRect.Y+a.panelState.paneRect.H/2)
	edge := pageSurfacePixel(img, a.panelState.paneRect.X-1, a.panelState.paneRect.Y+100)
	outside := pageSurfacePixel(img, a.panelState.paneRect.X-2, a.panelState.paneRect.Y+100)
	paper := pageSurfacePixel(img, a.panelState.paneRect.X+2, a.panelState.paneRect.Y+100)
	t.Logf("%s: pane=%+.0f+%.0f center=%v edge=%v outside=%v paper=%v",
		name, a.panelState.paneRect.X, a.panelState.paneRect.W, center, edge, outside, paper)
}

func pageSurfacePixel(img *image.RGBA, x, y float32) color.RGBA {
	return img.RGBAAt(int(x*2), int(y*2))
}

func pageSurfaceNoVaultApp(t *testing.T, name string) *App {
	t.Helper()
	store := platform.NewDocumentStore(filepath.Join(t.TempDir(), "recovery"))
	a := NewWithDependencies(Dependencies{
		Workspace: platform.NewWorkspaceStore(filepath.Join(t.TempDir(), "workspace.json")),
		Documents: store, Recovery: store, History: store,
		ImageLocalFiles: platform.NewLocalImageFiles(),
	})
	pageSurfaceImageDeps(t, a)
	return a
}

func pageSurfaceVault(t *testing.T, name string, notes map[string]string) (*App, string) {
	t.Helper()
	root := filepath.Join(pageSurfaceShotRoot, name, "vault")
	if err := os.RemoveAll(filepath.Join(pageSurfaceShotRoot, name)); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, body := range notes {
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := newFileTreeTestApp(t, root)
	pageSurfaceImageDeps(t, a)
	a.home.visible = true
	a.library.activeCollection = library.IDAll
	return a, root
}

func pageSurfaceImageDeps(t *testing.T, a *App) {
	t.Helper()
	cache, err := platform.NewImageCacheStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.setDependencies(Dependencies{ImageCacheStore: cache, ImageLocalFiles: platform.NewLocalImageFiles()})
}

func pageSurfaceBody() string {
	var b strings.Builder
	for i := 0; i < 12; i++ {
		fmt.Fprintf(&b, "A paragraph of body text, long enough to give the card something to page.\n\n")
	}
	return b.String()
}

func writePageSurfacePNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 24, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 24; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x * 10), uint8(y * 10), 0x80, 0xff})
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
