package shell

// TestImageTabPolishShots renders the three states this change is about, at
// two device pixels per DIP in both appearances, when TARN_SHOT_DIR is set:
// an image tab's hover card, the strip's More menu on an image tab, and the
// recent list with a picture in it. Inert otherwise, like TestShots.

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	workspaceapp "github.com/wheregrassdreams/tarn/internal/core/workspace"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/platform"
)

func shotTheme(a *App, tt *ui.Tester, dark bool) {
	if dark {
		a.setThemeMode(themeDark)
	} else {
		a.setThemeMode(themeLight)
	}
	tt.SetDark(dark)
	tt.Frame()
	tt.Frame()
}

func writePolishShot(t *testing.T, dir, name string, tt *ui.Tester) {
	t.Helper()
	img := tt.Image()
	if img == nil {
		t.Fatalf("%s: the tester drew no image", name)
	}
	img = shotBackground(img)
	f, err := os.Create(filepath.Join(dir, name+".png"))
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

func polishShotApp(t *testing.T) (*App, string, string) {
	t.Helper()
	config := t.TempDir()
	t.Setenv("TARN_CONFIG_DIR", config)
	t.Setenv("TARN_CACHE_DIR", t.TempDir())
	root := filepath.Join(t.TempDir(), "vault")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	thumbnailShotImage(t, filepath.Join(root, "Sunset.png"), sunset())
	note := filepath.Join(root, "Reading list.md")
	if err := os.WriteFile(note, []byte("# Reading list\n\nA note beside the picture.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, root)
	a.setDependencies(Dependencies{
		RecentItems:     workspaceapp.NewRecentItems(platform.NewRecentStore(filepath.Join(config, "recent.json"))),
		ImageLocalFiles: platform.NewLocalImageFiles(),
	})
	a.setWorkspace(root)
	a.openNoteInTab(note)
	a.openNoteInTab(filepath.Join(root, "Sunset.png"))
	return a, root, note
}

func TestImageTabPolishShots(t *testing.T) {
	dir := os.Getenv("TARN_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_SHOT_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	a, root, _ := polishShotApp(t)
	imagePath := filepath.Join(root, "Sunset.png")
	t.Cleanup(func() {
		if a.workspace.vault != nil {
			_ = a.workspace.vault.Close()
		}
	})

	// The hover card, over a strip that holds a note and a picture so the
	// comparison the state needs is in the same frame.
	strip := func() *ui.Tester {
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetMenuPresentation(ui.PopoverMenus)
			ui.Column(c).Children(func() {
				ui.Row(c).Height(44).Shrink(0).Children(func() { a.renderTabsBar(c) })
			})
		}, 900, 420)
		tt.SetScale(shotScale)
		tt.Frame()
		return tt
	}
	hoverShot := func(dark bool, appearance string) {
		tt := strip()
		shotTheme(a, tt, dark)
		pill := hoverTab(t, a, tt, tabByPath(t, a, "Sunset.png"))
		tt.Move(pill.X+pill.W/2, pill.Y+pill.H/2)
		tt.Frame()
		tt.Advance(800 * time.Millisecond)
		if !a.tabs.preview.shown {
			t.Fatalf("%s: the image tab's card did not open", appearance)
		}
		waitTabPreviewPicture(t, tt, a)
		tt.Frame()
		writePolishShot(t, dir, "image-tab-hover-"+appearance, tt)
	}
	hoverShot(true, "dark")
	hoverShot(false, "light")

	// The strip's More menu on the image tab: the note commands are absent,
	// the document ones remain.
	moreShot := func(dark bool, appearance string) {
		a.activateTab(tabByPath(t, a, "Sunset.png"))
		a.panelState.flat, a.panelState.tabsInside = true, true
		tt := strip()
		shotTheme(a, tt, dark)
		// Let the hover card that the previous shot opened finish leaving, so
		// this frame is only about the menu.
		tt.Move(880, 360)
		tt.Advance(500 * time.Millisecond)
		tt.Frame()
		if err := tt.Click(i18n.DocumentMore()); err != nil {
			t.Fatalf("%s: open the strip's More menu: %v", appearance, err)
		}
		tt.Frame()
		writePolishShot(t, dir, "image-tab-more-"+appearance, tt)
	}
	moreShot(true, "dark")
	moreShot(false, "light")

	// The recent list: the picture opened last is first, with its own picture
	// in the media slot and "Image" as its caption.
	recentShot := func(dark bool, appearance string) {
		a.openWorkspaceSearch()
		tt := ui.NewTester(a.View, 1200, 800)
		tt.SetScale(shotScale)
		shotTheme(a, tt, dark)
		deadline := time.Now().Add(5 * time.Second)
		for {
			ready := false
			for _, item := range a.workspaceSearchRecentItems() {
				ready = ready || item.Path == imagePath && item.Thumbnail != nil
			}
			if ready {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: the recent picture never decoded", appearance)
			}
			tt.Frame()
			time.Sleep(2 * time.Millisecond)
		}
		tt.Frame()
		writePolishShot(t, dir, "image-recent-"+appearance, tt)
	}
	recentShot(true, "dark")
	recentShot(false, "light")
}
