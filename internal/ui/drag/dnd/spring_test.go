package dnd

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// springFixture builds a test window and hands back the context the spring
// arms its timers on. The Tester's clock is the only clock the test moves.
func springFixture(t *testing.T, view func()) (*ui.Tester, *ui.Context) {
	t.Helper()
	var ctx *ui.Context
	tester := ui.NewTester(func() {
		ctx = ui.Current()
		if view != nil {
			view()
		}
	}, 200, 120)
	tester.Frame()
	if ctx == nil {
		t.Fatal("the frame did not make a context")
	}
	return tester, ctx
}

// A target rests for the delay, opens once, and does not open again while the
// pointer stays on it.
func TestSpringLoadOpensOnceAfterTheDelay(t *testing.T) {
	tester, ctx := springFixture(t, nil)
	spring := NewSpringLoad()
	var opened []string

	spring.Hover(ctx, "Box", func(target string) { opened = append(opened, target) })
	tester.Advance(400 * time.Millisecond)
	if len(opened) != 0 {
		t.Fatalf("the spring opened before its delay: %v", opened)
	}
	// The same rest is reported again: it must not restart the wait.
	spring.Hover(ctx, "Box", func(target string) { opened = append(opened, target) })
	if spring.Target() != "Box" {
		t.Fatalf("the repeated rest forgot its target: %q", spring.Target())
	}
	tester.Advance(200 * time.Millisecond)
	if len(opened) != 1 || opened[0] != "Box" {
		t.Fatalf("opened = %v, want one Box", opened)
	}
	// Opening ends the wait: the same target is not armed again by a still
	// pointer.
	spring.Hover(ctx, "Box", func(target string) { opened = append(opened, target) })
	tester.Advance(2 * time.Second)
	if len(opened) != 1 {
		t.Fatalf("the spring opened the same target again: %v", opened)
	}
	if spring.OpenedTarget() != "Box" {
		t.Fatalf("opened target = %q, want Box", spring.OpenedTarget())
	}
}

// Leaving before the delay cancels the wait, and coming back arms a fresh one.
func TestSpringLoadLeavingCancelsTheWait(t *testing.T) {
	tester, ctx := springFixture(t, nil)
	spring := NewSpringLoad()
	var opened []string
	open := func(target string) { opened = append(opened, target) }

	spring.Hover(ctx, "Box", open)
	tester.Advance(200 * time.Millisecond)
	spring.Leave()
	if spring.Target() != "" {
		t.Fatalf("leaving kept the target %q armed", spring.Target())
	}
	tester.Advance(2 * time.Second)
	if len(opened) != 0 {
		t.Fatalf("a wait cancelled by leaving opened: %v", opened)
	}

	// The next rest starts from now, not from the cancelled entry.
	spring.Hover(ctx, "Box", open)
	tester.Advance(400 * time.Millisecond)
	if len(opened) != 0 {
		t.Fatalf("the new wait used the old entry time: %v", opened)
	}
	tester.Advance(200 * time.Millisecond)
	if len(opened) != 1 {
		t.Fatalf("the new wait did not open: %v", opened)
	}
}

// Moving to another target cancels the first wait: only the one the pointer
// rests on opens.
func TestSpringLoadKeepsOneWaitForTheHoveredTarget(t *testing.T) {
	tester, ctx := springFixture(t, nil)
	spring := NewSpringLoad()
	var opened []string
	open := func(target string) { opened = append(opened, target) }

	spring.Hover(ctx, "First", open)
	tester.Advance(300 * time.Millisecond)
	spring.Hover(ctx, "Second", open)
	if spring.Target() != "Second" {
		t.Fatalf("target = %q, want Second", spring.Target())
	}
	tester.Advance(600 * time.Millisecond)
	if len(opened) != 1 || opened[0] != "Second" {
		t.Fatalf("opened = %v, want only Second", opened)
	}
}

// A retained view follows the opened target through the primitive's signal,
// so the expansion is not only a callback with nothing to repaint.
func TestSpringLoadOpenedSignalReachesARetainedView(t *testing.T) {
	spring := NewSpringLoad()
	var ctx *ui.Context
	tester := ui.NewTester(func() {
		ctx = ui.Current()
		ui.Dynamic(func() { ui.Text("opened:" + spring.Opened.Get()) })
	}, 240, 120)
	tester.Frame()
	if !tester.HasText("opened:") {
		t.Fatalf("the view did not read the signal; texts=%v", tester.Texts())
	}
	spring.Hover(ctx, "Box", nil)
	tester.Advance(600 * time.Millisecond)
	if !tester.HasExactText("opened:Box") {
		t.Fatalf("the view did not follow the opening; texts=%v", tester.Texts())
	}
}
