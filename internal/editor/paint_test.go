package editor

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"sync"
	"testing"
	"time"
)

// TestAppEditWaitsForPaint keeps the frame painter inside an invalidation
// callback while an app-style ReplaceAll arrives. MyGo paints after View has
// returned; without the editor's paint boundary, the replacement can swap
// the parser while that frame is still walking its old image leaf.
func TestAppEditWaitsForPaint(t *testing.T) {
	const before = "# 旧标题\n\n![图](a.png)\n\n正文\n"
	const after = "# 新标题\n"
	e := New(before, Options{})
	var picture *leaf
	for _, l := range e.leaves {
		if e.pictureBlock(l) {
			picture = l
			break
		}
	}
	if picture == nil || picture.id < 0 {
		t.Fatal("fixture has no parsed image paragraph")
	}

	paintEntered := make(chan struct{})
	resumePaint := make(chan struct{})
	var enteredOnce sync.Once
	forceWidthChange := false
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { e.View().Style(s.Grow(1)) })
		// Let the draw callback observe a changed width after View has laid
		// out the old document, giving the test a deterministic paint pause.
		if forceWidthChange {
			e.elemW = 0
		}
	}, 800, 600)
	e.opts.Invalidate = func() {
		if forceWidthChange {
			enteredOnce.Do(func() {
				close(paintEntered)
				<-resumePaint
			})
		}
	}
	forceWidthChange = true

	frameDone := make(chan struct{})
	go func() {
		tt.Frame()
		close(frameDone)
	}()
	select {
	case <-paintEntered:
	case <-time.After(2 * time.Second):
		close(resumePaint)
		t.Fatal("paint did not reach the synchronization point")
	}

	editStarted, editDone := make(chan struct{}), make(chan struct{})
	go func() {
		close(editStarted)
		e.ReplaceAll(after)
		close(editDone)
	}()
	<-editStarted
	select {
	case <-editDone:
		close(resumePaint)
		<-frameDone
		t.Fatal("ReplaceAll changed parser state during paint")
	case <-time.After(30 * time.Millisecond):
	}
	close(resumePaint)
	<-frameDone
	<-editDone

	forceWidthChange = false
	tt.Frame()
	if got := e.Source(); got != after {
		t.Fatalf("source after app edit = %q, want %q", got, after)
	}
	for _, l := range e.leaves {
		if l.id >= e.p.Parser().Len() {
			t.Fatalf("leaf id %d is outside current parser (%d blocks)", l.id, e.p.Parser().Len())
		}
		if l.kind == kPara {
			e.pictureBlock(l)
		}
	}
	if picture.id < e.p.Parser().Len() {
		t.Fatalf("old picture leaf id %d should be outside the replacement parser (%d blocks)", picture.id, e.p.Parser().Len())
	}
}

func TestPaintVisibleSpanIsOrderedAndExcludesFoldedLeaves(t *testing.T) {
	h := newHarness(t, foldTestSource())
	h.frame()
	clickFoldChevron(h, headingAtSource(t, h.e, "# Top"))
	h.e.layoutIfNeeded()

	for i, l := range h.e.visibleLeaves {
		if h.e.foldHidden(l) {
			t.Fatalf("visible layout index contains folded leaf at %d: %q", i, h.e.Source()[l.lineStart:l.end])
		}
		if i > 0 && l.y < h.e.visibleLeaves[i-1].y {
			t.Fatalf("visible layout index is not y-sorted at %d: %v < %v", i, l.y, h.e.visibleLeaves[i-1].y)
		}
	}

	next := headingAtSource(t, h.e, "# Next")
	span := h.e.paintVisibleSpan(next.y, next.y+next.h)
	if len(span) == 0 {
		t.Fatal("viewport span omitted the visible next heading")
	}
	found := false
	for _, l := range span {
		if l == next {
			found = true
		}
		if l.y+l.h < next.y-40 || l.y > next.y+next.h+40 {
			t.Fatalf("viewport span included a distant leaf: y=%v h=%v target=%v..%v", l.y, l.h, next.y, next.y+next.h)
		}
	}
	if !found {
		t.Fatal("viewport span did not contain its target leaf")
	}
}

func TestPaintVisibleSpanKeepsLeavesInsideViewportSpanningQuote(t *testing.T) {
	src := "> [!NOTE] Long note\n>\n" +
		"> first paragraph in the callout.\n>\n" +
		"> second paragraph in the callout.\n>\n" +
		"> third paragraph in the callout.\n\n" +
		"Outside paragraph.\n"
	h := newHarness(t, src)
	h.frame()

	var quote []*leaf
	for _, l := range h.e.visibleLeaves {
		for _, c := range l.conts {
			if isCalloutContainer(c) {
				quote = append(quote, l)
				break
			}
		}
	}
	if len(quote) < 3 {
		t.Fatalf("expected a multi-leaf callout, got %d leaves", len(quote))
	}
	middle := quote[len(quote)/2]
	span := h.e.paintVisibleSpan(middle.y, middle.y+middle.h)
	seen := false
	for _, l := range span {
		for _, c := range l.conts {
			if isCalloutContainer(c) && c.id == quote[0].conts[0].id {
				seen = true
			}
		}
	}
	if !seen {
		t.Fatal("viewport span omitted callout content while its container crosses the viewport")
	}
}
