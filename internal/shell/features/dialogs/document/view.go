// Package documentdialogs renders the document recovery, history, and
// external-change dialogs and emits typed user actions.
package documentdialogs

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/i18n"
	scrollui "github.com/wheregrassdreams/tarn/internal/ui/scroll"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

// modalKind names the one document dialog that is open. The dialogs are
// mutually exclusive: opening one dismisses the other, so a single kind
// replaces four booleans that could not contradict each other.
type modalKind uint8

const (
	modalNone modalKind = iota
	modalConflict
	modalRecovery
	modalHistory
	modalMigration
)

type state struct {
	modal       modalKind
	drafts      []document.Draft
	historyPath string
	history     []document.HistoryEntry

	recoveryScroll, historyScroll       *ui.ScrollState
	recoveryIndicator, historyIndicator scrollbar.Indicator

	// The dialogs live as long as the window's view, not one frame: each open
	// signal is the retained equivalent of the old per-frame open bool.
	conflictOpen, recoveryOpen, historyOpen, migrationOpen *ui.Signal[bool]
	migrationModel                                         *ui.Signal[MigrationModel]
}

// DialogSnapshot exposes only the current document path needed by restore routing.
// Modal and list state remain private to this component.
type DialogSnapshot struct {
	HistoryPath string
}

// Handle is the only stateful capability exposed to the composition root.
// Dialog lifecycle, lists, and toolkit scroll state remain private here.
type Handle struct{ state *state }

func NewHandle() *Handle { return &Handle{state: newState()} }

func newState() *state {
	s := &state{}
	s.ensure()
	return s
}

// ensure makes a zero state usable, as NewHandle makes one.
func (s *state) ensure() {
	if s.conflictOpen == nil {
		s.conflictOpen = ui.NewSignal(s.modal == modalConflict)
	}
	if s.recoveryOpen == nil {
		s.recoveryOpen = ui.NewSignal(s.modal == modalRecovery)
	}
	if s.historyOpen == nil {
		s.historyOpen = ui.NewSignal(s.modal == modalHistory)
	}
	if s.migrationOpen == nil {
		s.migrationOpen = ui.NewSignal(s.modal == modalMigration)
	}
	if s.migrationModel == nil {
		s.migrationModel = ui.NewSignal(MigrationModel{})
	}
	if s.recoveryScroll == nil {
		s.recoveryScroll = ui.NewScrollState()
	}
	if s.historyScroll == nil {
		s.historyScroll = ui.NewScrollState()
	}
}

// setModal is the one place the retained dialogs and the logical modal move
// together: opening one closes the others, exactly as the single kind did.
func (s *state) setModal(kind modalKind) {
	s.ensure()
	s.modal = kind
	s.conflictOpen.Set(kind == modalConflict)
	s.recoveryOpen.Set(kind == modalRecovery)
	s.historyOpen.Set(kind == modalHistory)
	s.migrationOpen.Set(kind == modalMigration)
}

func (s *state) setMigrationModel(model MigrationModel) {
	s.ensure()
	s.migrationModel.Set(model)
}

// setMigrationModel publishes the application's current preview to the
// retained migration dialog.
func (h *Handle) setMigrationModel(model MigrationModel) {
	if s := h.ensureState(); s != nil {
		s.setMigrationModel(model)
	}
}

func (h *Handle) ensureState() *state {
	if h == nil {
		return nil
	}
	if h.state == nil {
		h.state = newState()
	}
	h.state.ensure()
	return h.state
}

type ActionKind uint8

const (
	TryMerge ActionKind = iota + 1
	KeepCopy
	ReloadDisk
	RestoreDraft
	RestoreHistory
	CloseConflict
	CloseRecovery
	CloseHistory
	ApplyCoreMigration
	CloseCoreMigration
	OpenConflict
	OpenCoreMigration
)

type Action struct {
	Kind ActionKind
	Key  string
	ID   string
}

// ExportFormat is a reusable user-facing document export choice.
type ExportFormat uint8

const (
	ExportMarkdown ExportFormat = iota + 1
	ExportHTML
	ExportPDF
)

// AddExportMenu contributes the common export submenu and emits the selected
// format. File dialogs, conversion and writing remain with the caller.
func AddExportMenu(menu *ui.Menu, dispatch func(ExportFormat)) {
	menu.Submenu(i18n.DocumentExport(), func(export *ui.Menu) {
		export.Item(i18n.DocumentExportMarkdown()).OnClick(func() {
			if dispatch != nil {
				dispatch(ExportMarkdown)
			}
		})
		export.Item(i18n.DocumentExportHTML()).OnClick(func() {
			if dispatch != nil {
				dispatch(ExportHTML)
			}
		})
		export.Item(i18n.DocumentExportPDF()).OnClick(func() {
			if dispatch != nil {
				dispatch(ExportPDF)
			}
		})
	})
}

func (h *Handle) Snapshot() DialogSnapshot {
	s := h.ensureState()
	if s == nil {
		return DialogSnapshot{}
	}
	return DialogSnapshot{
		HistoryPath: s.historyPath,
	}
}

func (h *Handle) ModalOpen() bool {
	s := h.ensureState()
	return s != nil && s.modal != modalNone
}

func (h *Handle) IsConflictOpen() bool {
	s := h.ensureState()
	return s != nil && s.modal == modalConflict
}

func (h *Handle) IsCoreMigrationOpen() bool {
	s := h.ensureState()
	return s != nil && s.modal == modalMigration
}

func (h *Handle) HistoryPath() string { return h.Snapshot().HistoryPath }

// HistoryEntries returns a detached copy for callers that need to map a
// selected history row to its restore workflow.
func (h *Handle) HistoryEntries() []document.HistoryEntry {
	s := h.ensureState()
	if s == nil {
		return nil
	}
	return append([]document.HistoryEntry(nil), s.history...)
}

func (h *Handle) OpenCoreMigration()  { h.Apply(Action{Kind: OpenCoreMigration}) }
func (h *Handle) CloseCoreMigration() { h.Apply(Action{Kind: CloseCoreMigration}) }

func (h *Handle) Apply(action Action) {
	s := h.ensureState()
	if s == nil {
		return
	}
	switch action.Kind {
	case OpenConflict:
		s.setModal(modalConflict)
	case CloseConflict:
		s.closeModal(modalConflict)
	case OpenCoreMigration:
		s.setModal(modalMigration)
	case CloseCoreMigration:
		s.closeModal(modalMigration)
	case CloseRecovery, RestoreDraft:
		s.closeModal(modalRecovery)
	case CloseHistory, RestoreHistory:
		s.closeModal(modalHistory)
	}
}

func (h *Handle) OpenRecovery(drafts []document.Draft) {
	s := h.ensureState()
	if s == nil {
		return
	}
	s.drafts = append(s.drafts[:0], drafts...)
	s.setModal(modalRecovery)
}

func (h *Handle) OpenHistory(path string, entries []document.HistoryEntry) {
	s := h.ensureState()
	if s == nil {
		return
	}
	s.historyPath = path
	s.history = append(s.history[:0], entries...)
	s.setModal(modalHistory)
}

// Close dismisses all dialogs and releases their document lists.
func (h *Handle) Close() {
	s := h.ensureState()
	if s == nil {
		return
	}
	s.setModal(modalNone)
	s.drafts = nil
	s.history = nil
	s.historyPath = ""
}

func Render(handle *Handle, dispatch func(Action)) {
	state := handle.ensureState()
	if state == nil {
		return
	}
	// Every dialog is declared once for the life of the window: its open signal
	// shows and hides it as the host opens and closes one. The core-migration
	// preview has its own exported entry point because the application supplies
	// its model.
	renderConflict(state, dispatch)
	renderRecovery(state, dispatch)
	renderHistory(state, dispatch)
}

// closeModal dismisses kind only while it is the open dialog, so a delayed
// close from the previous modal cannot dismiss the one that replaced it.
func (s *state) closeModal(kind modalKind) {
	if s.modal == kind {
		s.setModal(modalNone)
	}
}

// watchDismiss routes the toolkit's dismissal (Escape or a press outside) back
// to the feature, as the old per-frame open bool did.
func watchDismiss(open *ui.Signal[bool], state *state, kind modalKind, action Action, dispatch func(Action)) {
	ui.Watch(open.Get, func(value bool, prev bool) {
		if value || !prev || state.modal != kind {
			return
		}
		if dispatch != nil {
			dispatch(action)
			return
		}
		state.closeModal(kind)
	})
}

// MigrationModel contains display-ready progress and preview text. The
// application owns plan construction and mutation; this package owns only
// modal presentation and returns typed user intent.
type MigrationModel struct {
	Loading, Running, HasPlan, HasChanges bool
	Summary                               string
}

func RenderCoreMigration(handle *Handle, model MigrationModel, dispatch func(Action)) {
	state := handle.ensureState()
	if state == nil {
		return
	}
	state.setMigrationModel(model)
	modelSignal := state.migrationModel
	ui.Dialog(state.migrationOpen, func(panel ui.Element) {
		panel.Style(style.Width(560), style.MaxHeight(640), style.Padding(20), style.Gap(12), style.Background(style.Palette.Background), style.Radius(12))
		ui.Text(i18n.CoreMigrationPreview()).Style(style.FontWeight(700))
		ui.Text(func() string {
			m := modelSignal.Get()
			switch {
			case m.Loading:
				return i18n.CoreMigrationIndexing()
			case m.Running:
				return i18n.CoreMigrationApplying()
			case !m.HasPlan:
				return i18n.CoreMigrationNoPreview()
			default:
				return m.Summary
			}
		})
		ui.Row().Style(style.Gap(8)).Children(func() {
			ui.Show(func() bool {
				m := modelSignal.Get()
				return !m.Loading && !m.Running && m.HasPlan && m.HasChanges
			}, func() {
				ui.Button(i18n.CoreMigrationApply()).OnClick(func() {
					dispatch(Action{Kind: ApplyCoreMigration})
				})
			})
			ui.Show(func() bool {
				m := modelSignal.Get()
				return !m.Loading && !m.Running && !m.HasChanges
			}, func() {
				ui.Text(i18n.CoreMigrationNoChanges()).Style(style.TextColor(style.Palette.TextMuted))
			})
			ui.Button(i18n.CommonClose()).OnClick(func() {
				dispatch(Action{Kind: CloseCoreMigration})
			})
		})
	})
	watchDismiss(state.migrationOpen, state, modalMigration, Action{Kind: CloseCoreMigration}, dispatch)
}

func renderConflict(state *state, dispatch func(Action)) {
	ui.Dialog(state.conflictOpen, func(panel ui.Element) {
		panel.Style(style.Width(440), style.Padding(20), style.Gap(12), style.Background(style.Palette.Background), style.Radius(12))
		ui.Text(i18n.DocumentExternalChanged()).Style(style.FontWeight(700))
		ui.Text(i18n.DocumentExternalChangedDetail())
		ui.Button(i18n.CommonTryMerge()).OnClick(func() {
			dispatch(Action{Kind: TryMerge})
		})
		ui.Button(i18n.CommonKeepCopy()).OnClick(func() {
			dispatch(Action{Kind: KeepCopy})
		})
		ui.Button(i18n.CommonReloadDisk()).OnClick(func() {
			dispatch(Action{Kind: ReloadDisk})
		})
	})
	watchDismiss(state.conflictOpen, state, modalConflict, Action{Kind: CloseConflict}, dispatch)
}

func renderRecovery(state *state, dispatch func(Action)) {
	ui.Dialog(state.recoveryOpen, func(panel ui.Element) {
		panel.Style(style.Width(540), style.MaxHeight(600), style.Padding(20), style.Gap(10), style.Background(style.Palette.Background), style.Radius(12))
		ui.Text(i18n.DocumentRecoveryTitle()).Style(style.FontWeight(700))
		ui.Text(i18n.DocumentRecoveryDetail())
		ui.Show(func() bool { return len(state.drafts) == 0 }, func() {
			ui.Text(i18n.DocumentRecoveryEmpty())
		})
		scrollui.MutedScroll(state.recoveryScroll, &state.recoveryIndicator).Style(style.Height(300), style.Width(style.Fill)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
				for _, draft := range state.drafts {
					key := draft.Key
					ui.Button(key).OnClick(func() {
						dispatch(Action{Kind: RestoreDraft, Key: key})
					})
				}
			})
		})
		ui.Button(i18n.CommonClose()).OnClick(func() {
			dispatch(Action{Kind: CloseRecovery})
		})
	})
	watchDismiss(state.recoveryOpen, state, modalRecovery, Action{Kind: CloseRecovery}, dispatch)
}

func renderHistory(state *state, dispatch func(Action)) {
	ui.Dialog(state.historyOpen, func(panel ui.Element) {
		panel.Style(style.Width(540), style.MaxHeight(600), style.Padding(20), style.Gap(10), style.Background(style.Palette.Background), style.Radius(12))
		ui.Text(i18n.DocumentHistoryTitle()).Style(style.FontWeight(700))
		ui.Text(i18n.DocumentHistoryDetail())
		ui.Show(func() bool { return len(state.history) == 0 }, func() {
			ui.Text(i18n.DocumentHistoryEmpty())
		})
		scrollui.MutedScroll(state.historyScroll, &state.historyIndicator).Style(style.Height(300), style.Width(style.Fill)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
				for _, entry := range state.history {
					id := entry.ID
					label := i18n.DocumentHistoryVersionLabel(entry.CreatedAt.Local(), shortRevision(string(entry.Revision)))
					ui.Button(label).OnClick(func() {
						dispatch(Action{Kind: RestoreHistory, ID: id})
					})
				}
			})
		})
		ui.Button(i18n.CommonClose()).OnClick(func() {
			dispatch(Action{Kind: CloseHistory})
		})
	})
	watchDismiss(state.historyOpen, state, modalHistory, Action{Kind: CloseHistory}, dispatch)
}

func shortRevision(revision string) string {
	if len(revision) > 8 {
		return revision[:8]
	}
	return revision
}
