// Package dialogs renders the document recovery, history, and
// external-change dialogs and emits typed user actions.
package dialogs

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/i18n"
	scrollui "github.com/wheregrassdreams/tarn/internal/ui/scroll"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	"strings"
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

type documentDialogState struct {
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

// DocumentDialogHandle is the only stateful capability exposed to the composition root.
// Dialog lifecycle, lists, and toolkit scroll state remain private here.
type DocumentDialogHandle struct{ state *documentDialogState }

func NewDocumentDialogHandle() *DocumentDialogHandle {
	return &DocumentDialogHandle{state: newDocumentDialogState()}
}

func newDocumentDialogState() *documentDialogState {
	s := &documentDialogState{}
	s.ensure()
	return s
}

// ensure makes a zero state usable, as NewHandle makes one.
func (s *documentDialogState) ensure() {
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
func (s *documentDialogState) setModal(kind modalKind) {
	s.ensure()
	s.modal = kind
	s.conflictOpen.Set(kind == modalConflict)
	s.recoveryOpen.Set(kind == modalRecovery)
	s.historyOpen.Set(kind == modalHistory)
	s.migrationOpen.Set(kind == modalMigration)
}

func (s *documentDialogState) setMigrationModel(model MigrationModel) {
	s.ensure()
	s.migrationModel.Set(model)
}

// setMigrationModel publishes the application's current preview to the
// retained migration dialog.
func (h *DocumentDialogHandle) setMigrationModel(model MigrationModel) {
	if s := h.ensureState(); s != nil {
		s.setMigrationModel(model)
	}
}

func (h *DocumentDialogHandle) ensureState() *documentDialogState {
	if h == nil {
		return nil
	}
	if h.state == nil {
		h.state = newDocumentDialogState()
	}
	h.state.ensure()
	return h.state
}

type DocumentDialogActionKind uint8

const (
	TryMerge DocumentDialogActionKind = iota + 1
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

type DocumentDialogAction struct {
	Kind DocumentDialogActionKind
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

func (h *DocumentDialogHandle) Snapshot() DialogSnapshot {
	s := h.ensureState()
	if s == nil {
		return DialogSnapshot{}
	}
	return DialogSnapshot{
		HistoryPath: s.historyPath,
	}
}

func (h *DocumentDialogHandle) ModalOpen() bool {
	s := h.ensureState()
	return s != nil && s.modal != modalNone
}

func (h *DocumentDialogHandle) IsConflictOpen() bool {
	s := h.ensureState()
	return s != nil && s.modal == modalConflict
}

func (h *DocumentDialogHandle) IsCoreMigrationOpen() bool {
	s := h.ensureState()
	return s != nil && s.modal == modalMigration
}

func (h *DocumentDialogHandle) HistoryPath() string { return h.Snapshot().HistoryPath }

// HistoryEntries returns a detached copy for callers that need to map a
// selected history row to its restore workflow.
func (h *DocumentDialogHandle) HistoryEntries() []document.HistoryEntry {
	s := h.ensureState()
	if s == nil {
		return nil
	}
	return append([]document.HistoryEntry(nil), s.history...)
}

func (h *DocumentDialogHandle) OpenCoreMigration() {
	h.Apply(DocumentDialogAction{Kind: OpenCoreMigration})
}
func (h *DocumentDialogHandle) CloseCoreMigration() {
	h.Apply(DocumentDialogAction{Kind: CloseCoreMigration})
}

func (h *DocumentDialogHandle) Apply(action DocumentDialogAction) {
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

func (h *DocumentDialogHandle) OpenRecovery(drafts []document.Draft) {
	s := h.ensureState()
	if s == nil {
		return
	}
	s.drafts = append(s.drafts[:0], drafts...)
	s.setModal(modalRecovery)
}

func (h *DocumentDialogHandle) OpenHistory(path string, entries []document.HistoryEntry) {
	s := h.ensureState()
	if s == nil {
		return
	}
	s.historyPath = path
	s.history = append(s.history[:0], entries...)
	s.setModal(modalHistory)
}

// Close dismisses all dialogs and releases their document lists.
func (h *DocumentDialogHandle) Close() {
	s := h.ensureState()
	if s == nil {
		return
	}
	s.setModal(modalNone)
	s.drafts = nil
	s.history = nil
	s.historyPath = ""
}

func RenderDocumentDialog(handle *DocumentDialogHandle, dispatch func(DocumentDialogAction)) {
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
func (s *documentDialogState) closeModal(kind modalKind) {
	if s.modal == kind {
		s.setModal(modalNone)
	}
}

// watchDismiss routes the toolkit's dismissal (Escape or a press outside) back
// to the feature, as the old per-frame open bool did.
func watchDismiss(open *ui.Signal[bool], state *documentDialogState, kind modalKind, action DocumentDialogAction, dispatch func(DocumentDialogAction)) {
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

func RenderCoreMigration(handle *DocumentDialogHandle, model MigrationModel, dispatch func(DocumentDialogAction)) {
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
					dispatch(DocumentDialogAction{Kind: ApplyCoreMigration})
				})
			})
			ui.Show(func() bool {
				m := modelSignal.Get()
				return !m.Loading && !m.Running && !m.HasChanges
			}, func() {
				ui.Text(i18n.CoreMigrationNoChanges()).Style(style.TextColor(style.Palette.TextMuted))
			})
			ui.Button(i18n.CommonClose()).OnClick(func() {
				dispatch(DocumentDialogAction{Kind: CloseCoreMigration})
			})
		})
	})
	watchDismiss(state.migrationOpen, state, modalMigration, DocumentDialogAction{Kind: CloseCoreMigration}, dispatch)
}

func renderConflict(state *documentDialogState, dispatch func(DocumentDialogAction)) {
	ui.Dialog(state.conflictOpen, func(panel ui.Element) {
		panel.Style(style.Width(440), style.Padding(20), style.Gap(12), style.Background(style.Palette.Background), style.Radius(12))
		ui.Text(i18n.DocumentExternalChanged()).Style(style.FontWeight(700))
		ui.Text(i18n.DocumentExternalChangedDetail())
		ui.Button(i18n.CommonTryMerge()).OnClick(func() {
			dispatch(DocumentDialogAction{Kind: TryMerge})
		})
		ui.Button(i18n.CommonKeepCopy()).OnClick(func() {
			dispatch(DocumentDialogAction{Kind: KeepCopy})
		})
		ui.Button(i18n.CommonReloadDisk()).OnClick(func() {
			dispatch(DocumentDialogAction{Kind: ReloadDisk})
		})
	})
	watchDismiss(state.conflictOpen, state, modalConflict, DocumentDialogAction{Kind: CloseConflict}, dispatch)
}

func renderRecovery(state *documentDialogState, dispatch func(DocumentDialogAction)) {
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
						dispatch(DocumentDialogAction{Kind: RestoreDraft, Key: key})
					})
				}
			})
		})
		ui.Button(i18n.CommonClose()).OnClick(func() {
			dispatch(DocumentDialogAction{Kind: CloseRecovery})
		})
	})
	watchDismiss(state.recoveryOpen, state, modalRecovery, DocumentDialogAction{Kind: CloseRecovery}, dispatch)
}

func renderHistory(state *documentDialogState, dispatch func(DocumentDialogAction)) {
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
						dispatch(DocumentDialogAction{Kind: RestoreHistory, ID: id})
					})
				}
			})
		})
		ui.Button(i18n.CommonClose()).OnClick(func() {
			dispatch(DocumentDialogAction{Kind: CloseHistory})
		})
	})
	watchDismiss(state.historyOpen, state, modalHistory, DocumentDialogAction{Kind: CloseHistory}, dispatch)
}

func shortRevision(revision string) string {
	if len(revision) > 8 {
		return revision[:8]
	}
	return revision
}

// MigrationSource is the detached vault snapshot used to preview a metadata
// migration. The feature never receives a vault session or App pointer.
type MigrationSource struct {
	Ready      bool
	Token      string
	Root       string
	OpenPath   string
	Candidates []document.CoreMetadataCandidate
}

// MigrationPorts expose only the application workflow and platform scheduling
// needed by the dialog. Preview and Apply decisions remain in application/document.
type MigrationPorts struct {
	Source     func() MigrationSource
	IsCurrent  func(MigrationSource) bool
	Preview    func(root, openPath string, candidates []document.CoreMetadataCandidate) (document.CoreMetadataPlan, error)
	Apply      func(plan document.CoreMetadataPlan, openPath string) (document.CoreMetadataApplyResult, error)
	Refresh    func(MigrationSource, []string)
	Go         func(func())
	OnMain     func(func())
	Notify     func(string)
	Applied    func()
	Invalidate func()
}

// MigrationHost owns migration dialog lifecycle and transient preview state.
// It delegates the data migration policy and mutation to application ports.
type MigrationHost struct {
	handle     *DocumentDialogHandle
	controller *MigrationController
	ports      MigrationPorts
	plan       *document.CoreMetadataPlan
	loading    bool
	running    bool
	source     *MigrationSource
}

func NewMigrationHost(handle *DocumentDialogHandle, ports MigrationPorts) *MigrationHost {
	if handle == nil {
		handle = NewDocumentDialogHandle()
	}
	host := &MigrationHost{handle: handle, ports: ports}
	host.controller = NewMigrationController(handle, MigrationActions{
		Apply: host.apply,
		Close: host.invalidate,
	})
	return host
}

func (h *MigrationHost) OpenPreview() {
	if h == nil || h.ports.Source == nil || h.ports.Preview == nil {
		return
	}
	source := h.ports.Source()
	if !source.Ready {
		if h.ports.Notify != nil {
			h.ports.Notify(i18n.VaultOpenFirst())
		}
		return
	}
	h.plan = nil
	h.loading = true
	h.source = &source
	// The retained dialog draws from the signal: publish the loading model
	// before it opens, or its first frame shows the empty preview.
	h.handle.setMigrationModel(h.model())
	h.handle.OpenCoreMigration()
	h.invalidate()
	work := func() {
		plan, err := h.ports.Preview(source.Root, source.OpenPath, source.Candidates)
		h.onMain(func() {
			if h.ports.IsCurrent != nil && !h.ports.IsCurrent(source) {
				h.loading = false
				h.plan = nil
				h.source = nil
				h.source = nil
				h.handle.CloseCoreMigration()
				h.invalidate()
				return
			}
			h.loading = false
			if err != nil {
				h.plan = nil
				h.source = nil
				if h.ports.Notify != nil {
					h.ports.Notify(err.Error())
				}
			} else {
				h.plan = &plan
			}
			h.invalidate()
		})
	}
	h.goAsync(work)
}

func (h *MigrationHost) Render() {
	if h == nil {
		return
	}
	h.controller.Render(h.model())
}

// model is the dialog's current projection. The retained dialog follows it as
// a signal, so every change of loading, running or the plan publishes it.
func (h *MigrationHost) model() MigrationModel {
	model := MigrationModel{Loading: h.loading, Running: h.running, HasPlan: h.plan != nil}
	if h.plan != nil {
		model.Summary = migrationPreviewSummary(h.plan)
		model.HasChanges = len(h.plan.Changes) > 0
	}
	return model
}

func (h *MigrationHost) HandleAction(action DocumentDialogAction) {
	if h == nil {
		return
	}
	h.controller.HandleAction(action)
}

// Close releases the transient preview and dismisses the migration dialog.
func (h *MigrationHost) Close() {
	if h == nil {
		return
	}
	h.plan = nil
	h.source = nil
	h.loading = false
	h.running = false
	h.handle.CloseCoreMigration()
	h.invalidate()
}

func (h *MigrationHost) Snapshot() MigrationSnapshot {
	if h == nil {
		return MigrationSnapshot{}
	}
	return MigrationSnapshot{Open: h.handle != nil && h.handle.IsCoreMigrationOpen(), Loading: h.loading, Running: h.running, HasPlan: h.plan != nil}
}

type MigrationSnapshot struct {
	Open, Loading, Running, HasPlan bool
}

func (h *MigrationHost) apply() {
	if h.plan == nil || h.loading || h.running || h.ports.Source == nil || h.ports.Apply == nil {
		return
	}
	if h.source == nil {
		return
	}
	previewSource := *h.source
	source := h.ports.Source() // re-read open path before applying the preview.
	if h.ports.IsCurrent != nil && !h.ports.IsCurrent(previewSource) {
		h.plan = nil
		h.source = nil
		h.handle.CloseCoreMigration()
		h.invalidate()
		return
	}
	plan := *h.plan
	h.running = true
	h.handle.CloseCoreMigration()
	h.invalidate()
	work := func() {
		result, err := h.ports.Apply(plan, source.OpenPath)
		h.onMain(func() {
			h.running = false
			if h.ports.IsCurrent != nil && !h.ports.IsCurrent(previewSource) {
				h.plan = nil
				h.source = nil
				h.invalidate()
				return
			}
			if err != nil {
				if h.ports.Notify != nil {
					h.ports.Notify(err.Error())
				}
				h.invalidate()
				return
			}
			h.plan = nil
			h.source = nil
			if h.ports.Refresh != nil {
				h.ports.Refresh(source, result.AppliedPaths)
			}
			if h.ports.Notify != nil {
				h.ports.Notify(i18n.CoreMigrationCompleted(len(result.AppliedPaths), result.Skipped))
			}
			if h.ports.Applied != nil {
				h.ports.Applied()
			}
			h.invalidate()
		})
	}
	h.goAsync(work)
}

func (h *MigrationHost) goAsync(fn func()) {
	if h.ports.Go != nil {
		h.ports.Go(fn)
	} else {
		go fn()
	}
}

func (h *MigrationHost) onMain(fn func()) {
	if h.ports.OnMain != nil {
		h.ports.OnMain(fn)
	} else {
		fn()
	}
}

func (h *MigrationHost) invalidate() {
	if h.handle != nil {
		h.handle.setMigrationModel(h.model())
	}
	if h.ports.Invalidate != nil {
		h.ports.Invalidate()
	}
}

func migrationPreviewSummary(p *document.CoreMetadataPlan) string {
	if p == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(i18n.CoreMigrationSummary(len(p.Changes)))
	b.WriteString("\n\n" + i18n.CoreMigrationCreationBreakdown(p.CreatedFromBirth, p.UnknownCreation, p.UpdatedFromMod))
	if p.OpenDocument > 0 {
		b.WriteString("\n" + i18n.CoreMigrationOpenSkipped())
	}
	if p.Invalid > 0 {
		b.WriteString("\n" + i18n.CoreMigrationInvalidCount(p.Invalid))
	}
	if len(p.Samples) > 0 {
		b.WriteString("\n\n" + i18n.CoreMigrationExamples(strings.Join(p.Samples, "、")))
	}
	return b.String()
}

// MigrationActions are the only application capabilities needed by the
// migration dialog controller. The composition root owns both use cases.
type MigrationActions struct {
	Apply func()
	Close func()
}

// MigrationController coordinates migration dialog state and user actions.
// Preview construction and applying a migration remain application concerns.
type MigrationController struct {
	handle  *DocumentDialogHandle
	actions MigrationActions
}

func NewMigrationController(handle *DocumentDialogHandle, actions MigrationActions) *MigrationController {
	return &MigrationController{handle: handle, actions: actions}
}

// Render shows the migration dialog and routes its typed actions to the
// callbacks supplied by the composition root.
func (c *MigrationController) Render(model MigrationModel) {
	if c == nil || c.handle == nil {
		return
	}
	RenderCoreMigration(c.handle, model, c.HandleAction)
}

// HandleAction is exported so non-UI command sources can use the same action
// routing and dialog lifecycle behavior.
func (c *MigrationController) HandleAction(action DocumentDialogAction) {
	if c == nil || c.handle == nil {
		return
	}
	switch action.Kind {
	case ApplyCoreMigration:
		if c.actions.Apply != nil {
			c.actions.Apply()
		}
	case CloseCoreMigration:
		c.handle.CloseCoreMigration()
		if c.actions.Close != nil {
			c.actions.Close()
		}
	}
}
