package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
	uieditor "github.com/egoist/mygo/ui/editor"
)

func TestNewDiffMapsOptionsToMyGoState(t *testing.T) {
	theme := &uieditor.Theme{}
	font := uieditor.Font{Family: "Test Mono", Size: 15, Weight: 500}
	diff := NewDiff("old", "new", DiffOptions{})
	if got := diff.state.Layout; got != uieditor.DiffSplit {
		t.Fatalf("zero Layout = %v, want split", got)
	}
	if got := diff.state.Inline; got != uieditor.DiffInlineWordAlt {
		t.Fatalf("zero Inline = %v, want word-alt", got)
	}
	if got := diff.state.Indicators; got != uieditor.DiffBars {
		t.Fatalf("zero Indicators = %v, want bars", got)
	}
	if diff.state.ContextLines != 0 || diff.state.ExpansionLines != 0 ||
		diff.state.ExpandUnchanged || diff.state.Editable || diff.state.Connectors ||
		diff.state.NoBackground || diff.state.NoLineNumbers || diff.state.Wrap ||
		diff.state.SplitPercent != 0 || diff.state.Theme != nil || diff.state.Font != (uieditor.Font{}) {
		t.Fatalf("zero DiffOptions did not leave MyGo defaults: %+v", diff.state)
	}

	diff = NewDiff("old", "new", DiffOptions{
		Layout:          DiffUnified,
		Editable:        true,
		Inline:          DiffInlineChar,
		Indicators:      DiffIndicatorsClassic,
		ContextLines:    5,
		ExpansionLines:  12,
		ExpandUnchanged: true,
		Connectors:      true,
		NoBackground:    true,
		NoLineNumbers:   true,
		Wrap:            true,
		SplitPercent:    37,
		Theme:           theme,
		Font:            font,
	})
	defer diff.Close()
	if diff.state.Layout != uieditor.DiffUnified || !diff.state.Editable ||
		diff.state.Inline != uieditor.DiffInlineChar ||
		diff.state.Indicators != uieditor.DiffClassic ||
		diff.state.ContextLines != 5 || diff.state.ExpansionLines != 12 ||
		!diff.state.ExpandUnchanged || !diff.state.Connectors ||
		!diff.state.NoBackground || !diff.state.NoLineNumbers || !diff.state.Wrap ||
		diff.state.SplitPercent != 37 || diff.state.Theme != theme || diff.state.Font != font {
		t.Fatalf("DiffOptions not mapped: %+v", diff.state)
	}
	if old, nw := diff.Texts(); old != "old" || nw != "new" {
		t.Fatalf("Texts = %q, %q", old, nw)
	}
	if diff.state.Old.String() != "old" || diff.state.New.String() != "new" {
		t.Fatalf("buffers = %q, %q", diff.state.Old, diff.state.New)
	}
}

func TestDiffCloseAndZeroValueSafety(t *testing.T) {
	var nilDiff *Diff
	if nilDiff.View() != (ui.Element{}) {
		t.Fatal("nil View returned an element")
	}
	if old, nw := nilDiff.Texts(); old != "" || nw != "" {
		t.Fatalf("nil Texts = %q, %q", old, nw)
	}
	nilDiff.SetTexts("a", "b")
	nilDiff.Close()

	d := NewDiff("a", "b", DiffOptions{})
	d.Close()
	d.Close()
	if d.View() != (ui.Element{}) {
		t.Fatal("closed View returned an element")
	}
	if old, nw := d.Texts(); old != "" || nw != "" {
		t.Fatalf("closed Texts = %q, %q", old, nw)
	}
	d.SetTexts("c", "d")
}
