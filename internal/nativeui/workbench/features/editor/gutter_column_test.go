package editor

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	paragraphui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/blocks/paragraph"
)

// TestGutterColumnNumbers pins the one column's arithmetic: where it starts,
// how wide it is, the fixed slot gap, and the exact x each slot gets.
func TestGutterColumnNumbers(t *testing.T) {
	e := &Editor{}
	e.colX = 240
	e.lk.size = 16
	column := e.gutterColumn()
	foldSize := paragraphui.ChevronSize(16)
	wantWidth := foldSize + gutterSlotGap + blockGripW
	if column.W != wantWidth {
		t.Fatalf("column width = %v, want fold %v + gap %v + handle %v = %v",
			column.W, foldSize, gutterSlotGap, blockGripW, wantWidth)
	}
	wantX := float32(math.Round(float64(240 - gutterTextGap - wantWidth)))
	if column.X != wantX {
		t.Fatalf("column x = %v, want %v", column.X, wantX)
	}
	if column.Gap != gutterSlotGap {
		t.Fatalf("column gap = %v, want %v", column.Gap, gutterSlotGap)
	}
	slots := column.slots(120, foldSize)
	if slots.Handle.X != column.X || slots.Handle.W != blockGripW || slots.Handle.H != blockGripH {
		t.Fatalf("handle slot = %+v, want x %v, %vx%v", slots.Handle, column.X, blockGripW, blockGripH)
	}
	if slots.Fold.X != column.X+blockGripW+column.Gap || slots.Fold.W != foldSize || slots.Fold.H != foldSize {
		t.Fatalf("fold slot = %+v, want x %v, %vx%v", slots.Fold, column.X+blockGripW+column.Gap, foldSize, foldSize)
	}
	t.Logf("column x=%.1f width=%.1f gap=%.1f; handle x=%.1f..%.1f; fold x=%.1f..%.1f (DIP)",
		column.X, column.W, column.Gap,
		slots.Handle.X, slots.Handle.X+slots.Handle.W,
		slots.Fold.X, slots.Fold.X+slots.Fold.W)
}

// TestGutterSlotsNeverOverlap: whatever the anchor line or the fold size, the
// fold keeps the inner slot and the handle the outer one, with the column's
// fixed gap between their boxes and one shared vertical centre.
func TestGutterSlotsNeverOverlap(t *testing.T) {
	e := &Editor{}
	e.colX = 900
	for _, body := range []float32{8, 16, 24} {
		e.lk.size = body
		column := e.gutterColumn()
		foldSize := paragraphui.ChevronSize(body)
		for _, anchor := range []float32{0, 7.25, 120, 1099.5} {
			for _, size := range []float32{foldSize * 0.5, foldSize} {
				slots := column.slots(anchor, size)
				if slots.Handle.X+slots.Handle.W > slots.Fold.X {
					t.Fatalf("body %v anchor %v size %v: handle %+v reaches the fold %+v", body, anchor, size, slots.Handle, slots.Fold)
				}
				if got := slots.Fold.X - (slots.Handle.X + slots.Handle.W); got < column.Gap || (size == foldSize && math.Abs(float64(got-column.Gap)) > 0.001) {
					t.Fatalf("body %v anchor %v size %v: slot gap = %v, want %v at the fold's own size and never less", body, anchor, size, got, column.Gap)
				}
				if hc, fc := slots.Handle.Y+slots.Handle.H/2, slots.Fold.Y+slots.Fold.H/2; hc != anchor || fc != anchor {
					t.Fatalf("body %v anchor %v size %v: centres = %v and %v, want both on the anchor", body, anchor, size, hc, fc)
				}
				if slots.Handle.X < column.X || slots.Fold.X+slots.Fold.W > column.X+column.W {
					t.Fatalf("body %v anchor %v size %v: slots %+v and %+v leave the column %+v", body, anchor, size, slots.Handle, slots.Fold, column)
				}
			}
		}
	}
}

func handleColumnDoc() (string, map[string]int) {
	at := map[string]int{}
	var b strings.Builder
	b.WriteString("# Heading\n\n")
	at["heading"] = 0
	b.WriteString("paragraph text\n\n")
	at["paragraph"] = b.Len() - len("paragraph text\n\n")
	b.WriteString("- list one\n- list two\n\n")
	at["list"] = b.Len() - len("- list one\n- list two\n\n")
	b.WriteString("| a | b |\n| --- | --- |\n| c | d |\n\n")
	at["table"] = b.Len() - len("| a | b |\n| --- | --- |\n| c | d |\n\n")
	b.WriteString("```go\ncode line\n```\n")
	at["code"] = b.Len() - len("```go\ncode line\n```\n")
	at["codeText"] = at["code"] + len("```go\n")
	return b.String(), at
}

// TestEveryBlockUsesTheOneColumn: a heading, a paragraph, an indented list, a
// table and a code fence all take their handle x from the published column,
// even though their own left edges and indents differ.
func TestEveryBlockUsesTheOneColumn(t *testing.T) {
	src, at := handleColumnDoc()
	h := newDropHarness(t, src, Options{FontSize: 16})
	column := h.e.gutterColumn()
	if column.X < 0 {
		t.Fatalf("fixture has no column: %+v", column)
	}
	seen := map[string]ui.Rect{}
	for _, name := range []string{"heading", "paragraph", "list", "table", "code"} {
		l := h.e.blockLeafAt(at[name])
		if l == nil {
			t.Fatalf("%s: no leaf at %d", name, at[name])
		}
		r, ok := h.e.blockGripRect(l)
		if !ok {
			t.Fatalf("%s: no handle", name)
		}
		if r.X != column.X || r.W != blockGripW {
			t.Fatalf("%s: handle = %+v, want x %v width %v from the column", name, r, column.X, blockGripW)
		}
		seen[name] = r
	}
	if h.e.leafAt(at["list"]).x <= h.e.colX {
		t.Fatalf("the list is not indented, so the fixture proves nothing")
	}
	if h.e.leafAt(at["table"]).x != h.e.colX {
		t.Fatalf("the table is not on the text column")
	}
	// The heading's fold and handle share the column, fold inside, handle out.
	heading := h.e.blockLeafAt(at["heading"])
	fx, _, fw, ok := h.e.foldChevronRect(heading)
	if !ok {
		t.Fatal("the heading has no fold control")
	}
	handle := seen["heading"]
	if got := fx - (handle.X + handle.W); math.Abs(float64(got-column.Gap)) > 0.001 {
		t.Fatalf("fold x %v clears the handle by %v, want the column gap %v", fx, got, column.Gap)
	}
	if fx+fw != column.X+column.W {
		t.Fatalf("fold right = %v, want the column's inner edge %v", fx+fw, column.X+column.W)
	}
}

// TestCompactColumnYieldsTheHandleToTheFold: in a window too narrow for both
// slots, a foldable heading keeps the fold and suppresses its handle, so the
// fold can never be drawn over. A block that cannot fold keeps its handle in
// the same compact column.
func TestCompactColumnYieldsTheHandleToTheFold(t *testing.T) {
	src := "# Head\n\nbody text\n"
	h := newSizedDropHarnessWith(t, src, Options{FontSize: 16, PadX: 20}, 440, 220)
	column := h.e.gutterColumn()
	if !column.Compact {
		t.Fatalf("fixture's column is not compact: %+v", column)
	}
	heading := h.e.blockLeafAt(0)
	if heading == nil || heading.kind != kHeading {
		t.Fatal("fixture lost its heading")
	}
	if _, _, _, ok := h.e.foldChevronRect(heading); !ok {
		t.Fatal("the foldable heading lost its fold in the compact column")
	}
	if _, ok := h.e.blockGripRect(heading); ok {
		t.Fatal("the compact column drew a handle over the heading's fold")
	}
	body := h.e.blockLeafAt(strings.Index(src, "body text"))
	if body == nil {
		t.Fatal("fixture lost its body paragraph")
	}
	r, ok := h.e.blockGripRect(body)
	if !ok {
		t.Fatal("a non-folding block lost its handle in the compact column")
	}
	if r.X != column.X || r.W != blockGripW {
		t.Fatalf("compact handle = %+v, want x %v width %v", r, column.X, blockGripW)
	}
}
