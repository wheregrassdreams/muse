package shell

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
)

// frameUntil frames the window until ok reports what the test waits for. It
// bounds the wait so a host that never mounts fails here instead of hanging.
func frameUntil(t *testing.T, tt *ui.Tester, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		tt.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	tt.Frame()
	if !ok() {
		t.Fatalf("%s never happened", what)
	}
}

// TestSettingsDialogOpensAfterMount: the settings dialog is a host entry, so
// opening it after the window's view has already run mounts it instead of
// waiting for an unrelated rebuild.
func TestSettingsDialogOpensAfterMount(t *testing.T) {
	a := newConfigTestApp()
	tt := ui.NewTester(a.View, 1200, 800)
	defer tt.Close()
	tt.Frame()
	frameUntil(t, tt, "the overlay host binding", func() bool {
		return a.overlays != nil && a.overlays.Bound()
	})

	a.openSettings()
	frameUntil(t, tt, "the settings entry", func() bool {
		return a.overlays.Has(settingsOverlayID)
	})
	if !tt.HasText(i18n.SettingsAppearance()) {
		t.Fatalf("the settings dialog is mounted but does not draw: %q", tt.Texts())
	}
	top, ok := a.overlays.Top()
	if !ok || top.ID != settingsOverlayID {
		t.Fatalf("top overlay = %+v, want %q", top, settingsOverlayID)
	}
}

// TestOverlayEscapeClosesOnlyTheTopEntry: the host owns Escape, so one press
// closes the newest overlay and leaves the one under it.
func TestOverlayEscapeClosesOnlyTheTopEntry(t *testing.T) {
	a, tt, _ := runtimeFixtureCopy(t, filepath.Join("..", "..", "testdata", "vault-fixture"))
	waitDocument(t, tt, func() bool {
		return a.workspace.vault != nil && a.workspace.vaultSnapshot.Ready
	})
	frameUntil(t, tt, "the overlay host binding", func() bool {
		return a.overlays != nil && a.overlays.Bound()
	})

	a.openNavIconPicker(filepath.Join(a.root, "Home.md"))
	frameUntil(t, tt, "the icon picker entry", func() bool {
		return a.overlays.Has(navIconPickerOverlayID)
	})
	if !tt.HasText(i18n.IconPickerTitle()) {
		t.Fatalf("the icon picker is mounted but does not draw: %q", tt.Texts())
	}

	a.openSettings()
	frameUntil(t, tt, "the settings entry", func() bool {
		return a.overlays.Has(settingsOverlayID)
	})
	top, ok := a.overlays.Top()
	if !ok || top.ID != settingsOverlayID {
		t.Fatalf("top overlay = %+v, want settings above the popover picker", top)
	}

	tt.Key(0, ui.KeyEscape)
	frameUntil(t, tt, "Escape closing settings", func() bool {
		return !a.overlays.Has(settingsOverlayID) && !a.features.settings.IsOpen()
	})
	if !a.overlays.Has(navIconPickerOverlayID) {
		t.Fatal("Escape also closed the picker under the dialog")
	}
	tt.Key(0, ui.KeyEscape)
	frameUntil(t, tt, "Escape closing the picker", func() bool {
		return !a.overlays.Has(navIconPickerOverlayID) && !a.surfaces.navIconPicker.IsOpen()
	})
}

// TestNavIconPickerOpensAfterMount: the picker is a host entry anchored to a
// retained tree row, so it opens after the sidebar has already run.
func TestNavIconPickerOpensAfterMount(t *testing.T) {
	a, tt, _ := runtimeFixtureCopy(t, filepath.Join("..", "..", "testdata", "vault-fixture"))
	waitDocument(t, tt, func() bool {
		return a.workspace.vault != nil && a.workspace.vaultSnapshot.Ready
	})
	frameUntil(t, tt, "the overlay host binding", func() bool {
		return a.overlays != nil && a.overlays.Bound()
	})

	a.openNavIconPicker(filepath.Join(a.root, "Home.md"))
	frameUntil(t, tt, "the icon picker entry", func() bool {
		return a.overlays.Has(navIconPickerOverlayID)
	})
	if !tt.HasText(i18n.IconPickerTitle()) {
		t.Fatalf("the icon picker is mounted but does not draw: %q", tt.Texts())
	}
	top, ok := a.overlays.Top()
	if !ok || top.ID != navIconPickerOverlayID {
		t.Fatalf("top overlay = %+v, want the picker", top)
	}
}

// TestOverlayBackdropClickClosesSettings: the dialog's clear backdrop is its
// cancel target; the press never reaches the page behind it.
func TestOverlayBackdropClickClosesSettings(t *testing.T) {
	a := newConfigTestApp()
	tt := ui.NewTester(a.View, 1200, 800)
	defer tt.Close()
	tt.Frame()
	frameUntil(t, tt, "the overlay host binding", func() bool {
		return a.overlays != nil && a.overlays.Bound()
	})
	a.openSettings()
	frameUntil(t, tt, "the settings entry", func() bool {
		return a.overlays.Has(settingsOverlayID)
	})

	tt.ClickAt(ui.Point{X: 20, Y: 20})
	frameUntil(t, tt, "the backdrop click closing settings", func() bool {
		return !a.overlays.Has(settingsOverlayID) && !a.features.settings.IsOpen()
	})
	if len(a.overlays.Entries()) != 0 {
		t.Fatalf("the backdrop click left overlays open: %+v", a.overlays.Entries())
	}
}

// TestEmptyOverlayHostLeavesTheWindowInteractive: with no entries the host
// takes no pointer, so the rail's own settings button still works and asks for
// the dialog through the same opener.
func TestEmptyOverlayHostLeavesTheWindowInteractive(t *testing.T) {
	a := newConfigTestApp()
	tt := ui.NewTester(a.View, 1200, 800)
	defer tt.Close()
	tt.Frame()
	frameUntil(t, tt, "the overlay host binding", func() bool {
		return a.overlays != nil && a.overlays.Bound()
	})
	if a.overlays.Len() != 0 || a.overlays.BlocksInput() {
		t.Fatalf("a fresh host holds entries=%d blocks=%v", a.overlays.Len(), a.overlays.BlocksInput())
	}
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("clicking the settings button under an empty host: %v", err)
	}
	frameUntil(t, tt, "settings opening from the rail", func() bool {
		return a.overlays.Has(settingsOverlayID) && a.features.settings.IsOpen()
	})
}

// TestOverlayHostStaysIdleWhenNothingIsOpen: no frames, no remakes and no
// writes from an idle overlay layer, so the overlay scope cannot wake itself.
func TestOverlayHostStaysIdleWhenNothingIsOpen(t *testing.T) {
	a := newConfigTestApp()
	tt := ui.NewTester(a.View, 1200, 800)
	defer tt.Close()
	tt.Frame()
	frameUntil(t, tt, "the overlay host binding", func() bool {
		return a.overlays != nil && a.overlays.Bound()
	})
	// Settle the frames a newly mounted window spends on its own first
	// layout before budgeting the idle ones.
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	remakes, untracked := len(tt.Remakes()), len(tt.Untracked())
	tt.Frame()
	tt.Frame()
	if got := len(tt.Remakes()); got != remakes {
		t.Fatalf("idle frames remade %d overlay scopes", got-remakes)
	}
	if got := len(tt.Untracked()); got != untracked {
		t.Fatalf("idle frames read %d signals outside a binding", got-untracked)
	}
	if a.overlays.Following() {
		t.Fatal("an empty overlay host is asking for frames")
	}
}

// settlePickerRows frames until the picker row label has a laid-out box. The
// retained picker remakes its virtualized rows when results or the scroll
// settle, and a click before that box exists has nothing to hit.
func settlePickerRows(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	for i := 0; i < 20; i++ {
		if r, ok := tt.Find(label); ok && r.W > 0 && r.H > 0 {
			return
		}
		tt.Frame()
	}
	t.Fatalf("picker row %q never got a box: %q", label, tt.Texts())
}

// TestOverlayRefreshSkipsWhileBuilding: a refresh asked for inside the
// window's build must not write the revision the build is reading; it would
// re-run the overlay scope while it is being made.
func TestOverlayRefreshSkipsWhileBuilding(t *testing.T) {
	a := newConfigTestApp()
	overlayBefore, sidebarBefore := a.overlayRev.Peek(), a.sidebarRev.Peek()
	end := a.beginBuild()
	a.refreshOverlays()
	a.refreshSidebar()
	if a.overlayRev.Peek() != overlayBefore || a.sidebarRev.Peek() != sidebarBefore {
		t.Fatalf("a refresh during the build moved revisions: overlay %d->%d sidebar %d->%d",
			overlayBefore, a.overlayRev.Peek(), sidebarBefore, a.sidebarRev.Peek())
	}
	end()
	if a.building {
		t.Fatal("the build flag did not clear")
	}
	a.refreshOverlays()
	if a.overlayRev.Peek() != overlayBefore+1 {
		t.Fatalf("the overlay revision after the build = %d, want %d", a.overlayRev.Peek(), overlayBefore+1)
	}
}
