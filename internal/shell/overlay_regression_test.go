package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/noteeditor"
)

// TestCommandPaletteOpensClosesAndRunsCommandAfterMount drives the palette
// through the same handler the menu uses after the window is already mounted,
// and checks the open, inside-card, backdrop, Escape and execute paths all
// rebuild the overlay pass.
func TestCommandPaletteOpensClosesAndRunsCommandAfterMount(t *testing.T) {
	a := newConfigTestApp()
	tt := ui.NewTester(a.View, 1200, 800)
	defer tt.Close()
	tt.Frame()
	frameUntil(t, tt, "the overlay host binding", func() bool {
		return a.overlays != nil && a.overlays.Bound()
	})

	a.openCommandPalette()
	tt.Frame()
	if !a.dialogs.commandPalette.IsOpen() {
		t.Fatal("opening the command palette did not set its state")
	}
	if _, ok := tt.Find(i18n.CommandPaletteTitle()); !ok {
		t.Fatalf("the command palette did not render after its opener: %q", tt.Texts())
	}
	if !tt.HasText(i18n.DocumentNew()) {
		t.Fatalf("the command palette has no command rows: %q", tt.Texts())
	}

	// A blank press inside the card belongs to the card, not the scrim. The
	// card is 560 DIP wide, centered at the top margin; this point is in its
	// top-left padding, outside the input and rows.
	tt.ClickAt(ui.Point{X: 325, Y: 115})
	tt.Frame()
	if !a.dialogs.commandPalette.IsOpen() {
		t.Fatal("clicking inside the command palette card dismissed it")
	}

	tt.ClickAt(ui.Point{X: 20, Y: 20})
	tt.Frame()
	frameUntil(t, tt, "the command palette backdrop dismissal", func() bool {
		return !a.dialogs.commandPalette.IsOpen()
	})
	tt.Frame()
	if _, ok := tt.Find(i18n.CommandPaletteTitle()); ok {
		t.Fatal("the command palette stayed painted after its backdrop click")
	}

	a.openCommandPalette()
	tt.Frame()
	if _, ok := tt.Find(i18n.CommandPaletteTitle()); !ok {
		t.Fatal("reopening the command palette did not render it")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.dialogs.commandPalette.IsOpen() {
		t.Fatal("Escape did not close the command palette")
	}
	tt.Frame()
	if _, ok := tt.Find(i18n.CommandPaletteTitle()); ok {
		t.Fatal("the command palette stayed painted after Escape")
	}

	// Enter runs the selected command and closes the palette on the same
	// overlay pass, without waiting for another overlay signal.
	a.openCommandPalette()
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.dialogs.commandPalette.IsOpen() {
		t.Fatal("executing a command left the command palette open")
	}
	tt.Frame()
	if _, ok := tt.Find(i18n.CommandPaletteTitle()); ok {
		t.Fatal("the command palette stayed painted after executing a command")
	}
}

// TestQuickOpenOpensAndBackdropClosesAfterMount: Quick Open is painted inside
// the overlay pass by the hosting manager; opening it after mount must render
// it immediately and a scrim click must both close the controller and remove
// the painted palette.
func TestQuickOpenOpensAndBackdropClosesAfterMount(t *testing.T) {
	a := newConfigTestApp()
	a.root = t.TempDir()
	tt := ui.NewTester(a.View, 1200, 800)
	defer tt.Close()
	tt.Frame()
	frameUntil(t, tt, "the overlay host binding", func() bool {
		return a.overlays != nil && a.overlays.Bound()
	})

	a.openQuickOpen()
	tt.Frame()
	if !a.quickOpenOpen() {
		t.Fatal("opening Quick Open did not open its hosted content")
	}
	if _, ok := tt.Find(i18n.QuickOpenTitle()); !ok {
		t.Fatalf("Quick Open did not render after its opener: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: 20, Y: 20})
	tt.Frame()
	frameUntil(t, tt, "the Quick Open backdrop dismissal", func() bool {
		return !a.quickOpenOpen()
	})
	tt.Frame()
	if _, ok := tt.Find(i18n.QuickOpenTitle()); ok {
		t.Fatal("Quick Open stayed painted after its backdrop click")
	}

	a.openQuickOpen()
	tt.Frame()
	if _, ok := tt.Find(i18n.QuickOpenTitle()); !ok {
		t.Fatal("reopening Quick Open did not render it")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	frameUntil(t, tt, "Escape closing Quick Open", func() bool {
		return !a.quickOpenOpen()
	})
	tt.Frame()
	if _, ok := tt.Find(i18n.QuickOpenTitle()); ok {
		t.Fatal("Quick Open stayed painted after Escape")
	}
}

// TestDocumentDialogOpensAndBackdropClosesAfterMount: a header action opens
// the retained document recovery dialog after the window mounted; the shared
// modal backdrop cancels it and the overlay pass removes it.
func TestDocumentDialogOpensAndBackdropClosesAfterMount(t *testing.T) {
	a, tt, _ := runtimeFixture(t)
	frameUntil(t, tt, "the overlay host binding", func() bool {
		return a.overlays != nil && a.overlays.Bound()
	})

	a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderOpenHistory})
	tt.Frame()
	if !a.dialogs.documentDialogs.ModalOpen() {
		t.Fatal("opening history from the header did not set the dialog state")
	}
	if !tt.HasText(i18n.DocumentHistoryTitle()) {
		t.Fatalf("the history dialog did not render after its trigger: %q", tt.Texts())
	}

	tt.ClickAt(ui.Point{X: 20, Y: 20})
	tt.Frame()
	frameUntil(t, tt, "the history backdrop dismissal", func() bool {
		return !a.dialogs.documentDialogs.ModalOpen()
	})
	tt.Frame()
	if tt.HasText(i18n.DocumentHistoryTitle()) {
		t.Fatal("the history dialog stayed painted after its backdrop click")
	}
}

// TestTypeRenameAndMigrationDialogsOpenAndBackdropCloseAfterMount covers the
// two remaining overlay-pass dialogs through a live window: both open from a
// handler after mount and both cancel on a blank backdrop press.
func TestTypeRenameAndMigrationDialogsOpenAndBackdropCloseAfterMount(t *testing.T) {
	a, tt, _ := typeRenameFixture(t)

	a.openTypeRenameEverywhere("type:project")
	tt.Frame()
	if a.renameState.everywhere == nil {
		t.Fatal("openTypeRenameEverywhere did not create the dialog state")
	}
	if !tt.HasText(i18n.TypeRenameEverywhereTitle()) {
		t.Fatalf("the rename-everywhere dialog did not render: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: 20, Y: 20})
	tt.Frame()
	frameUntil(t, tt, "the rename-everywhere backdrop dismissal", func() bool {
		return a.renameState.everywhere == nil
	})
	tt.Frame()
	if tt.HasText(i18n.TypeRenameEverywhereTitle()) {
		t.Fatal("the rename-everywhere dialog stayed painted after its backdrop click")
	}

	a.dialogs.migrationHost.OpenPreview()
	tt.Frame()
	frameUntil(t, tt, "the core migration dialog", func() bool {
		return a.dialogs.migrationHost.Snapshot().Open && tt.HasText(i18n.CoreMigrationPreview())
	})
	tt.ClickAt(ui.Point{X: 20, Y: 20})
	tt.Frame()
	frameUntil(t, tt, "the core migration backdrop dismissal", func() bool {
		return !a.dialogs.migrationHost.Snapshot().Open
	})
	tt.Frame()
	if tt.HasText(i18n.CoreMigrationPreview()) {
		t.Fatal("the core migration dialog stayed painted after its backdrop click")
	}
}

// TestOverlayRefreshRequestedDuringBuildShowsAfterBuild: an opener whose
// handler runs while the build guard is set must not write overlayRev inside
// the build, but must still schedule the pass that shows the overlay once the
// build ends.
func TestOverlayRefreshRequestedDuringBuildShowsAfterBuild(t *testing.T) {
	a := newConfigTestApp()
	opened := false
	tt := ui.NewTester(func() {
		a.View()
		if opened {
			return
		}
		opened = true
		end := a.beginBuild()
		a.openSettings()
		end()
	}, 1200, 800)
	defer tt.Close()
	frameUntil(t, tt, "the settings overlay opened during build", func() bool {
		return a.overlays != nil && a.overlays.Has(settingsOverlayID) && a.features.settings.IsOpen()
	})
	if !tt.HasText(i18n.SettingsAppearance()) {
		t.Fatalf("the settings dialog opened during build never rendered: %q", tt.Texts())
	}
}
