package sidebar

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/i18n"
)

// TypeRenameEverywhereModel is the "rename this type everywhere" dialog's
// projection. The host owns the scan, the plan and the background run; this
// package only draws what they report.
type TypeRenameEverywhereModel struct {
	Open     bool
	OldLabel string
	NewName  string
	// Checking is true while the reference scan runs; Count is only meaningful
	// once it finishes.
	Checking bool
	Count    int
	Running  bool
	Done     int
	Total    int
	// Error is a readable failure: an engine refusal, a rollback, a cancelled
	// run. It replaces the form until the dialog is closed.
	Error string
	// Result is the successful outcome, including any skipped notes.
	Result string
	// UndoAvailable offers the undo of the run that just finished.
	UndoAvailable bool
}

// TypeRenameEverywhereActionKind is the dialog's own intent set.
type TypeRenameEverywhereActionKind uint8

const (
	// TypeRenameEverywhereDraft carries the name being typed.
	TypeRenameEverywhereDraft TypeRenameEverywhereActionKind = iota + 1
	// TypeRenameEverywhereConfirm asks the host to plan and apply.
	TypeRenameEverywhereConfirm
	// TypeRenameEverywhereDismiss closes the dialog.
	TypeRenameEverywhereDismiss
	// TypeRenameEverywhereCancelRun asks the host to cancel the running apply;
	// the engine then restores every file it already wrote.
	TypeRenameEverywhereCancelRun
	// TypeRenameEverywhereDisplayOnly opens the row's display-name field when
	// no note carries the type.
	TypeRenameEverywhereDisplayOnly
	// TypeRenameEverywhereUndo reverses the run that just finished.
	TypeRenameEverywhereUndo
)

// TypeRenameEverywhereAction is one dialog intent. Name is set on draft and
// confirm actions.
type TypeRenameEverywhereAction struct {
	Kind TypeRenameEverywhereActionKind
	Name string
}

// RenderTypeRenameEverywhere draws the rename dialog over the window. The
// form offers a vault-wide rename when the type has notes, a display-only one
// when it has none, progress and a cancel while it runs, and undo afterwards.
func RenderTypeRenameEverywhere(model TypeRenameEverywhereModel, dispatch func(TypeRenameEverywhereAction)) {
	c := ui.Current()
	if c == nil || !model.Open {
		return
	}
	open := model.Open
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	ui.Modal(&open, func() {
		ui.Column().Style(s.Width(480), s.Padding(20), s.Gap(12), s.Background(s.Palette.Background), s.Radius(12)).Children(func() {
			ui.Text(i18n.TypeRenameEverywhereTitle()).Style(s.FontWeight(700))
			ui.Text(model.OldLabel).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			switch {
			case model.Checking:
				ui.Text(i18n.TypeRenameEverywhereChecking())
			case model.Error != "":
				ui.Text(model.Error).Style(s.TextColor(s.Palette.Danger))
			case model.Running:
				ui.Text(i18n.TypeRenameEverywhereRunning())
				ui.Text(typeRenameProgress(model)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			case model.Result != "":
				ui.Text(model.Result)
			case model.Count == 0:
				ui.Text(i18n.TypeRenameEverywhereNoReferences())
			default:
				ui.Text(i18n.TypeRenameEverywhereCount(model.Count))
				draft := model.NewName
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep draft in a *ui.Signal and pass it
				ui.TextInput(&draft).
					Placeholder(model.OldLabel).OnSubmit(func() {
					dispatch(TypeRenameEverywhereAction{Kind: TypeRenameEverywhereConfirm, Name: draft})
				}).Key("type-rename-everywhere-field").Style(s.Width(s.Fill)).Label(i18n.TypeRenameEverywhereNewName()).
					AutoFocus()

				// The host keeps the draft, so the next frame shows the text.
				if draft != model.NewName {
					dispatch(TypeRenameEverywhereAction{Kind: TypeRenameEverywhereDraft, Name: draft})
				}
			}
			ui.Row().Style(s.Gap(8)).Children(func() {
				switch {
				case model.Checking:
				case model.Running:
					ui.Button(i18n.TypeRenameEverywhereCancelRun()).OnClick(func() {
						dispatch(TypeRenameEverywhereAction{Kind: TypeRenameEverywhereCancelRun})
					})
				case model.Error != "":
				case model.Result != "":
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if model.UndoAvailable && ui.Button(i18n.TypeRenameUndo()).Clicked() {
						dispatch(TypeRenameEverywhereAction{Kind: TypeRenameEverywhereUndo})
					}
				case model.Count == 0:
					ui.Button(i18n.TypeRenameEverywhereDisplayOnly()).OnClick(func() {
						dispatch(TypeRenameEverywhereAction{Kind: TypeRenameEverywhereDisplayOnly})
					})
				default:
					ui.Button(i18n.TypeRenameEverywhereConfirm()).OnClick(func() {
						dispatch(TypeRenameEverywhereAction{Kind: TypeRenameEverywhereConfirm, Name: model.NewName})
					})
				}
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if !model.Running && ui.Button(i18n.CommonClose()).Clicked() {
					dispatch(TypeRenameEverywhereAction{Kind: TypeRenameEverywhereDismiss})
				}
			})
		})
	})
	if !open {
		dispatch(TypeRenameEverywhereAction{Kind: TypeRenameEverywhereDismiss})
	}
}

func typeRenameProgress(model TypeRenameEverywhereModel) string {
	return i18n.TypeRenameEverywhereProgress(model.Done, model.Total)
}
