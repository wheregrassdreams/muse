package window

import (
	"testing"

	"github.com/wheregrassdreams/tarn/workspace"
)

func TestNewSessionStartsFocusedWithHistory(t *testing.T) {
	sess := NewWindowSession("win", "t1", "pane", true)
	if sess.ID != "win" || sess.Tab != "t1" || sess.Pane != "pane" || !sess.Primary {
		t.Fatalf("session = %+v, want win/t1/pane/primary", sess)
	}
	if sess.History == nil {
		t.Fatal("NewWindowSession() left History nil")
	}
	sess.Record("/note.md")
	if path, ok := sess.History.Current(); !ok || path != "/note.md" {
		t.Fatalf("history current = %q, %v; want /note.md", path, ok)
	}
}

func TestSessionAttach(t *testing.T) {
	sess := NewWindowSession("win", "t1", "left", false)
	sess.Attach("t2", "right")
	if sess.Tab != "t2" || sess.Pane != "right" {
		t.Fatalf("Attach() = tab:%q pane:%q, want t2/right", sess.Tab, sess.Pane)
	}
	sess.Attach("t2", "")
	if sess.Pane != "" {
		t.Fatalf("Attach() empty pane = %q, want empty", sess.Pane)
	}
}

func TestSessionHistoryBackAndForward(t *testing.T) {
	sess := NewWindowSession("win", "t1", "pane", true)
	sess.Record("/a.md")
	sess.Record("/b.md")
	sess.Record("/c.md")

	if !sess.CanMove(-1) || !sess.CanMove(-2) || sess.CanMove(-3) {
		t.Fatalf("CanMove() = -1:%v -2:%v -3:%v, want true/true/false", sess.CanMove(-1), sess.CanMove(-2), sess.CanMove(-3))
	}
	target, ok := sess.Plan(-1)
	if !ok || target.Path != "/b.md" {
		t.Fatalf("Plan(-1) = %+v, %v; want /b.md", target, ok)
	}
	if !sess.Commit(target) {
		t.Fatal("Commit() rejected a planned target")
	}
	if path, _ := sess.History.Current(); path != "/b.md" {
		t.Fatalf("current after back = %q, want /b.md", path)
	}

	target, ok = sess.Plan(1)
	if !ok || target.Path != "/c.md" {
		t.Fatalf("Plan(1) = %+v, %v; want /c.md", target, ok)
	}
	if !sess.Commit(target) {
		t.Fatal("Commit() rejected a forward target")
	}
	if sess.CanMove(1) {
		t.Fatal("CanMove(1) = true at the newest entry")
	}
	if _, ok := sess.Plan(0); ok {
		t.Fatal("Plan(0) reported a movement")
	}
	if _, ok := sess.Plan(5); ok {
		t.Fatal("Plan(5) moved past the newest entry")
	}
}

func TestSessionRecordTruncatesForwardAndIgnoresRepeats(t *testing.T) {
	sess := NewWindowSession("win", "t1", "pane", true)
	sess.Record("/a.md")
	sess.Record("/b.md")
	sess.Record("/c.md")

	target, ok := sess.Plan(-1)
	if !ok {
		t.Fatal("Plan(-1) failed")
	}
	if !sess.Commit(target) {
		t.Fatal("Commit() failed")
	}
	sess.Record("/d.md")
	if sess.CanMove(1) {
		t.Fatal("Record() did not truncate the forward branch")
	}
	sess.Record("/d.md")
	back, ok := sess.Plan(-1)
	if !ok || back.Path != "/b.md" {
		t.Fatalf("Plan(-1) after repeat = %+v, %v; want /b.md", back, ok)
	}
}

func TestSessionStaleCommitFails(t *testing.T) {
	sess := NewWindowSession("win", "t1", "pane", true)
	sess.Record("/a.md")
	sess.Record("/b.md")
	sess.Record("/c.md")
	back, ok := sess.Plan(-2)
	if !ok || !sess.Commit(back) {
		t.Fatal("moving back to /a.md failed")
	}
	stale, ok := sess.Plan(1) // /b.md
	if !ok {
		t.Fatal("Plan(1) failed")
	}
	sess.Record("/d.md") // truncates /b.md and /c.md
	if sess.Commit(stale) {
		t.Fatal("Commit() accepted a stale target")
	}
	if path, _ := sess.History.Current(); path != "/d.md" {
		t.Fatalf("current after stale commit = %q, want /d.md", path)
	}
}

func TestSessionNilHistoryIsSafe(t *testing.T) {
	sess := &WindowSession{ID: "win", Tab: "t1", Pane: "pane"}
	sess.Record("/a.md") // must not panic
	if sess.CanMove(-1) || sess.CanMove(1) {
		t.Fatal("CanMove() = true with nil history")
	}
	if target, ok := sess.Plan(-1); ok || target.Path != "" {
		t.Fatalf("Plan() = %+v, %v; want zero/false with nil history", target, ok)
	}
	if sess.Commit(workspace.NavigationTarget{}) {
		t.Fatal("Commit() = true with nil history")
	}
}

func TestNilSessionIsSafe(t *testing.T) {
	var sess *WindowSession
	sess.Attach("t1", "pane")
	sess.Record("/a.md")
	if sess.CanMove(-1) {
		t.Fatal("nil CanMove() = true")
	}
	if target, ok := sess.Plan(-1); ok || target.Path != "" {
		t.Fatalf("nil Plan() = %+v, %v; want zero/false", target, ok)
	}
	if sess.Commit(workspace.NavigationTarget{}) {
		t.Fatal("nil Commit() = true")
	}
}
