package shell

import (
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/shell/features/palette"
)

func (a *App) openWorkspaceSearch() {
	if a == nil || a.features.workspaceSearch == nil {
		return
	}
	a.closeQuickOpen()
	if a.dialogs.commandPalette != nil {
		a.dialogs.commandPalette.Close()
	}
	if a.root == "" && a.activeDocumentPath() != "" {
		a.root = filepath.Dir(a.activeDocumentPath())
	}
	a.features.workspaceSearch.Reset()
	a.features.workspaceSearch.Open()
	a.refreshOverlays()
	// The pane is drawn in this app's first window, but a shortcut can arrive
	// while another Muse window is key (the style lab is one). The field's
	// focus requests would then land in a background window: it would take
	// element focus, but no caret would blink and keys would go to the key
	// window. Make the pane's own window key before it asks for the field.
	if a.windowing.win != nil && !a.windowing.win.IsDestroyed() {
		a.windowing.win.Focus()
	}
	a.invalidate()
}

func (a *App) openQuickOpen() {
	if a == nil {
		return
	}
	if a.root == "" {
		a.openFileDialog()
		return
	}
	if a.surfaces.quickOpen == nil {
		a.notice(palette.ErrWindowHostUnavailable.Error())
		return
	}
	if err := a.surfaces.quickOpen.Open(); err != nil {
		a.notice(err.Error())
		return
	}
	// Quick Open paints inside the overlay revision's Dynamic, so its opener
	// must request that pass just as the settings/search openers do.
	a.refreshOverlays()
	a.invalidate()
}

func (a *App) closeQuickOpen() {
	if a != nil && a.surfaces.quickOpen != nil {
		_ = a.surfaces.quickOpen.Close()
		a.refreshOverlays()
		a.invalidate()
	}
}

func (a *App) quickOpenOpen() bool {
	return a != nil && a.surfaces.quickOpen != nil && a.surfaces.quickOpen.IsOpen()
}

func (a *App) queueLinkIndexSnapshot() {
	if a == nil || a.features.activeLinks == nil {
		return
	}
	if a.workspace.vault == nil {
		a.features.activeLinks.Clear()
		return
	}
	a.features.activeLinks.ScheduleDocument(a.documentPath(), a.diskSource(), time.Now())
}

func (a *App) linkIndexTick() {
	c := ui.Current()
	if a == nil || a.features.activeLinks == nil || a.workspace.vault == nil {
		return
	}
	// While a write is in flight the durable revision, not the newer buffer,
	// is what the vault represents. Overlaying the buffer here would replace
	// the revision the save is about to acknowledge; the pending ticket is
	// applied once the write completes.
	if commands := a.noteEditor(); commands != nil && commands.PersistenceState().IsSaving() {
		return
	}
	ticket, remaining, ready := a.features.activeLinks.Take(time.Now())
	if remaining > 0 {
		if c != nil {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(remaining, a.invalidate)
		}
		return
	}
	if !ready {
		return
	}
	session := a.workspace.vault
	go func() {
		result := a.features.activeLinks.Apply(ticket, session)
		a.onMain(func() {
			if a.workspace.vault != session {
				return
			}
			snapshot, accepted := a.features.activeLinks.Accept(result, a.documentPath(), a.diskSource())
			if !accepted {
				return
			}
			a.workspace.vaultSnapshot = snapshot
			if a.noteEditor() != nil {
				a.configureActiveNote(0)
			}
			a.invalidate()
		})
	}()
}
