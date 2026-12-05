package sidebar

import "github.com/egoist/mygo/ui"

// RenameKind says which row of the panel is being renamed in place.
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
	Ink    ui.Color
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
func inlineRenameField(c *ui.Context, r inlineRename) ui.Element {
	t := c.Theme()
	ring := t.FocusRingWidth
	if ring <= 0 {
		ring = 2
	}
	// The text's left edge is Bleed before the ring's edge, so the ring's
	// own stroke plus the inner padding has to spend exactly that much.
	pad := max(r.Bleed-ring, 0)
	region := ui.Row(c).Height(r.Height).MinWidth(0).Margin(0, 0, 0, -r.Bleed).
		Padding(0, pad).Radius(inlineRenameRadius).AlignItems(ui.Center).
		Border(ring, t.Focus)
	if r.Fill {
		region.FillWidth()
	}
	if r.Width > 0 {
		region.Width(r.Width)
	}
	region.Children(func() {
		draft := r.Edit.Draft
		field := ui.TextInputBase(c, &draft).FillWidth().MinWidth(0).
			Height(max(r.Height-2*ring, r.Size)).
			FontSize(r.Size).FontWeight(r.Weight).TextColor(r.Ink).
			MaxLength(r.MaxLength).Label(r.Label).AutoFocus()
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
