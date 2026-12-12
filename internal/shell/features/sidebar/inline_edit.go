package sidebar

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// RenameKind says which row of the panel is being renamed in place.
)

type RenameKind uint8

const (
	// RenameKindType edits a type row's display label. Only how the type is
	// shown changes; no note is touched.
	RenameKindType RenameKind = iota + 1
	// RenameKindTree edits a folder's or a note's name in the tree.
	RenameKindTree
	// RenameKindVault edits the vault's shown name in the brand row.
	RenameKindVault
)

// RenameEdit is the one row being renamed in place. The host owns it so the
// field keeps its text between frames, and the row that matches it draws its
// own label as the field instead of a second control.
type RenameEdit struct {
	Kind RenameKind
	// ID is the type's collection ID, the tree row's path, or empty for the
	// vault.
	ID    string
	Draft string
	// Focused remembers that the field has held the keyboard focus, so the
	// frame it is born in cannot read as a click-away.
	Focused bool
}

// The in-place field is the row's own text, not a control laid over it: the
// same face and ink as the label, the same baseline, and a focus ring around
// the text's own region in place of a box. These are the region's metrics.
const (
	// inlineRenameRadius rounds the ring. It is smaller than the row's own 12
	// so the ring reads as a field inside the row rather than a second row.
	inlineRenameRadius float32 = 8
	// inlineRenameInset leaves the ring this far inside a row's edge, so the
	// ring never touches the row's fill even at 2 DIP.
	inlineRenameInset float32 = 2
)

// inlineRename is one row's in-place field: the edit the host owns, the face
// the label already draws in, and the row's own intent callbacks.
type inlineRename struct {
	Edit *RenameEdit
	// Label is the field's accessible name.
	Label string
	Size  float32
	// Weight is the label's weight, so the field is the same face as the
	// text it replaces.
	Weight int
	Ink    s.Color
	// MaxLength bounds the value, counted in runes as the host counts it.
	MaxLength int
	// Height is the ring's height. The text keeps its own line box inside.
	Height float32
	// Bleed is how far the ring reaches left of the label's text. The row
	// passes its icon-to-label gap, so the ring starts where the gap does and
	// the text keeps the column it had.
	Bleed float32
	// Fill stretches the ring across the row. The brand row sets Width
	// instead, so a short vault name does not ring the whole row.
	Fill  bool
	Width float32
	// OnDraft, OnCommit and OnCancel are the host's intents. OnCommit gets
	// the text the field holds; an empty one is the host's to fall back on.
	OnDraft  func(string)
	OnCommit func(string)
	OnCancel func()
}

// inlineRenameField draws the row's text as an editable field in place: same
// size, weight, ink and baseline, with the app's focus ring around the text
// region. It returns the ring so a caller can place it.
//
// Enter commits, Escape cancels and losing the focus commits. The text and
// its selection are the input's own, so Cmd+A selects the whole name and the
// caret behaves exactly as in any other field.
func inlineRenameField(r inlineRename) ui.Element {
	c := ui.Current()
	t := c.Theme()
	ring := t.FocusRingWidth
	if ring <= 0 {
		ring = 2
	}
	// The text's left edge is Bleed before the ring's edge, so the ring's
	// own stroke plus the inner padding has to spend exactly that much.
	pad := max(r.Bleed-ring, 0)
	// TODO(mygo 1.0): .Height(r.Height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin(-r.Bleed) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Margin(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	region := ui.Row().Style(s.Height(r.Height), s.MinWidth(0), s.Margin(0, 0, 0, -r.Bleed), s.Padding(0, pad), s.Radius(inlineRenameRadius), s.Align(s.Center), s.BorderWidth(ring), s.BorderColor(s.Palette.
		Focus))
	if r.Fill {
		// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
		region.FillWidth()
	}
	if r.Width > 0 {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		region.Width(r.Width)
	}
	region.Children(func() {
		draft := r.Edit.Draft
		// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep draft in a *ui.Signal and pass it
		// TODO(mygo 1.0): .Height(max(r.Height-2*ring, r.Size)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontSize(r.Size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(r.Weight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(r.Ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		field := ui.TextInputBase(&draft).
			MaxLength(r.MaxLength).Style(s.Width(s.Fill), s.MinWidth(0), s.Height(max(r.Height-2*ring, r.Size)), s.FontSize(r.Size), s.FontWeight(s.Weight(

			r.Weight)), s.TextColor(r.Ink)).
			Label(r.Label).AutoFocus()
		// Escape is the field's own key: the caret and the selection are the
		// input's, so no row-level key handler second-guesses it.
		// The intents settle the edit in the host; clearing the remembered
		// focus here keeps a frame the host has not rebuilt yet from firing
		// the same commit again.
		commit := func() {
			r.Edit.Focused = false
			r.OnCommit(draft)
		}
		cancel := func() {
			r.Edit.Focused = false
			r.OnCancel()
		}
		field.OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEscape && k.Mods == 0 {
				cancel()
				return true
			}
			return false
		})
		if draft != r.Edit.Draft {
			r.OnDraft(draft)
		}
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		switch {
		case field.Submitted():
			commit()
		case field.Focused():
			r.Edit.Focused = true
		case r.Edit.Focused && !field.FocusWithin():
			// The click that took the focus elsewhere commits what was typed,
			// as clicking away from a name does.
			commit()
		}
	})
	return region
}
