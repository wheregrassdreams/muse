package nativeui

// TestShots renders the app's real window in a handful of fixed states, so a
// change can be looked at beside the revision it came from instead of being
// argued about from the description. It is inert without MUSE_SHOT_DIR, which
// keeps it out of every ordinary test run; the tool that sets it lives in
// scripts/shots.sh.
//
// Every scene uses the same 1400×900 window, the same synthetic note, the same
// throwaway vault and the same fixed theme, with reduced motion and the
// tester's clock standing still. Two runs of one revision on one machine write
// identical PNGs. They compare revisions on that machine; they do not
// reproduce a Windows window pixel for pixel, because Pango lays text out with
// the fonts this machine has.

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	shotWidth  = 1400
	shotHeight = 900
)

// shotDoc is long enough to scroll a line under the chrome band, and varied
// enough that headings, body text and a quote are all on screen at rest.
var shotDoc = "## 顶部模糊\n\n" +
	strings.Repeat("这是一行很长的正文，写满整个宽度，用来观察滚动时头部下面的模糊与淡出。", 120) +
	"\n\n> 引用的文字。\n\n- 一项\n- 两项\n"

// shotNotes are the tabs the sidebar scene opens: a fixed set, so their order
// in the strip is the order this test chose, not the filesystem's.
var shotNotes = []struct {
	path, body string
}{
	{"Home.md", shotDoc},
	{"Style Notes.md", "# Style Notes\n\nA note kept open beside the others.\n"},
	{"Projects/Atlas.md", "# Atlas\n\nA nested note.\n"},
	{"Journal/Day one.md", "# Day one\n\nA note in a folder.\n"},
}

func TestShots(t *testing.T) {
	dir := os.Getenv("MUSE_SHOT_DIR")
	if dir == "" {
		t.Skip("MUSE_SHOT_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	root := filepath.Join(t.TempDir(), "vault")
	for _, note := range shotNotes {
		path := filepath.Join(root, filepath.FromSlash(note.path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(note.body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	home := filepath.Join(root, "Home.md")

	t.Setenv("MUSE_CONFIG_DIR", t.TempDir())
	t.Setenv("MUSE_CACHE_DIR", t.TempDir())
	a := New()
	configureVaultPorts(t, a)
	withDocumentPorts(t, a)
	a.setWorkspace(root)
	a.requestOpen(home)
	t.Cleanup(func() {
		if a.vault != nil {
			_ = a.vault.Close()
		}
	})

	tt := ui.NewTesterWith(a.View, shotWidth, shotHeight, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	// Wait for the vault index before opening the rest of the tabs: the
	// sidebar scene reads the library the index builds, and a cold or busy
	// machine can take longer than the four seconds the shared fixture gives.
	deadline := time.Now().Add(30 * time.Second)
	for {
		tt.Frame()
		if a.vault != nil && a.vaultSnapshot.Ready &&
			(a.vaultSnapshot.SearchAvailable || a.vaultSnapshot.Search.Error != "") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("vault did not become ready: %+v", a.vaultSnapshot)
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, note := range shotNotes[1:] {
		a.openNoteInTab(filepath.Join(root, filepath.FromSlash(note.path)))
	}
	a.openNoteInTab(home)
	// A window that is not the active one draws no caret and no source
	// markers, which keeps the at-rest scene about the page, not a blink.
	tt.SetFocused(false)
	tt.Frame()
	tt.Frame()

	shot := func(name string) {
		t.Helper()
		img := tt.Image()
		if img == nil {
			t.Fatalf("%s: the tester drew no image", name)
		}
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
	setTheme := func(dark bool) {
		if dark {
			a.setThemeMode(themeDark)
		} else {
			a.setThemeMode(themeLight)
		}
		tt.SetDark(dark)
		tt.Frame()
		tt.Frame()
	}
	scrollTo := func(y float32) {
		t.Helper()
		nav := a.noteEditor().NavigationCommands()
		if !nav.RestorePosition(nav.Caret(), y) {
			t.Fatalf("the editor did not accept scroll %v", y)
		}
		tt.Frame()
		tt.Frame()
		if got := nav.ScrollY(); (y == 0 && got != 0) || (y != 0 && got == 0) {
			t.Fatalf("scroll %v settled at %v", y, got)
		}
	}

	// At rest, then with a line under the chrome band: the two states a change
	// to the band or the page is judged by.
	setTheme(true)
	scrollTo(0)
	shot("editor-dark")
	scrollTo(1600)
	shot("editor-dark-scrolled")

	// The same note in light, at the same two scroll positions.
	setTheme(false)
	scrollTo(0)
	shot("editor-light")
	scrollTo(1600)
	shot("editor-light-scrolled")

	// The sidebar with the four notes open as tabs, the first one showing.
	setTheme(true)
	scrollTo(0)
	shot("sidebar-tabs-dark")
}
