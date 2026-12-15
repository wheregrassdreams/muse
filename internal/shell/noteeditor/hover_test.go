package noteeditor

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/popup"
	"github.com/wheregrassdreams/tarn/workspace"
)

type hoverTestNav struct {
	NavigationCommands
	offset     int
	rect       ui.Rect
	rectOK     bool
	offsetX    float32
	offsetY    float32
	rangeCalls int
	from, to   int
}

func (n *hoverTestNav) OffsetAt(x, y float32) int {
	n.offsetX, n.offsetY = x, y
	return n.offset
}

func (n *hoverTestNav) RangeRect(from, to int) (ui.Rect, bool) {
	n.rangeCalls++
	n.from, n.to = from, to
	return n.rect, n.rectOK
}

type hoverTestCommands struct {
	Commands
	snapshot EditorSnapshot
	nav      NavigationCommands
}

func (c *hoverTestCommands) Snapshot() EditorSnapshot { return c.snapshot }

func (c *hoverTestCommands) NavigationCommands() NavigationCommands { return c.nav }

type hoverTestHost struct {
	calls        int
	target       string
	anchor       popup.Anchor
	hoveredEmpty bool
}

func (h *hoverTestHost) Hover(target string, anchor popup.Anchor) {
	h.calls++
	h.target = target
	h.anchor = anchor
	h.hoveredEmpty = target == "" && anchor == (popup.Anchor{})
}

func TestAnchorNoteUsesPathThenPaneIdentity(t *testing.T) {
	saved := &hoverTestCommands{snapshot: EditorSnapshot{Path: "/vault/Notes/Saved.md"}}
	if got, want := AnchorNote(saved, workspace.PaneID("left")), "/vault/Notes/Saved.md"; got != want {
		t.Fatalf("saved note identity = %q, want %q", got, want)
	}
	untitled := &hoverTestCommands{}
	if got, want := AnchorNote(untitled, workspace.PaneID("left")), "pane:left"; got != want {
		t.Fatalf("untitled note identity = %q, want %q", got, want)
	}
	if got, want := AnchorNote(nil, workspace.PaneID("right")), "pane:right"; got != want {
		t.Fatalf("nil commands identity = %q, want %q", got, want)
	}
}

func TestHoverBridgeRangeUsesNoteIdentityAndTrimsTarget(t *testing.T) {
	commands := &hoverTestCommands{snapshot: EditorSnapshot{Path: "/vault/Notes/Source.md"}}
	host := &hoverTestHost{}
	invalidated := 0
	bridge := &HoverBridge{
		Commands:   func() Commands { return commands },
		Pane:       func() workspace.PaneID { return workspace.PaneID("left") },
		Host:       func() HoverHost { return host },
		Invalidate: func() { invalidated++ },
	}
	bridge.HoverRange("  Projects/Target  ", 10, 24)
	if host.calls != 1 || host.target != "Projects/Target" {
		t.Fatalf("host call = %d target=%q, want one trimmed target", host.calls, host.target)
	}
	want := popup.Anchor{Note: "/vault/Notes/Source.md", From: 10, To: 24}
	if host.anchor != want {
		t.Fatalf("anchor = %+v, want %+v", host.anchor, want)
	}
	if invalidated != 1 {
		t.Fatalf("invalidation count = %d, want 1", invalidated)
	}

	commands.snapshot.Path = ""
	bridge.HoverRange("Target", 3, 9)
	if want := (popup.Anchor{Note: "pane:left", From: 3, To: 9}); host.anchor != want {
		t.Fatalf("untitled anchor = %+v, want %+v", host.anchor, want)
	}
}

func TestHoverBridgeEmptyTargetPassesZeroAnchor(t *testing.T) {
	host := &hoverTestHost{}
	invalidated := 0
	bridge := &HoverBridge{
		Commands:   func() Commands { return &hoverTestCommands{snapshot: EditorSnapshot{Path: "Note.md"}} },
		Host:       func() HoverHost { return host },
		Invalidate: func() { invalidated++ },
	}
	bridge.HoverRange("   ", 5, 8)
	if host.calls != 1 || !host.hoveredEmpty {
		t.Fatalf("host call = %d target=%q anchor=%+v, want one empty hover", host.calls, host.target, host.anchor)
	}
	if invalidated != 1 {
		t.Fatalf("invalidation count = %d, want 1", invalidated)
	}
}

func TestHoverBridgePointConvertsOffsetAndFallsBackToZero(t *testing.T) {
	nav := &hoverTestNav{offset: 42}
	commands := &hoverTestCommands{snapshot: EditorSnapshot{Path: "Note.md"}, nav: nav}
	host := &hoverTestHost{}
	bridge := &HoverBridge{
		Commands:   func() Commands { return commands },
		Pane:       func() workspace.PaneID { return workspace.PaneID("main") },
		Host:       func() HoverHost { return host },
		Invalidate: func() {},
	}
	bridge.HoverPoint("Target", 12, 34)
	if nav.offsetX != 12 || nav.offsetY != 34 {
		t.Fatalf("OffsetAt point = (%.1f,%.1f), want (12,34)", nav.offsetX, nav.offsetY)
	}
	if want := (popup.Anchor{Note: "Note.md", From: 42, To: 42}); host.anchor != want {
		t.Fatalf("point anchor = %+v, want %+v", host.anchor, want)
	}

	for name, bridge := range map[string]*HoverBridge{
		"negative offset": {
			Commands: func() Commands { return &hoverTestCommands{nav: &hoverTestNav{offset: -1}} },
			Pane:     func() workspace.PaneID { return workspace.PaneID("main") },
			Host:     func() HoverHost { return host },
		},
		"nil navigation": {
			Commands: func() Commands { return &hoverTestCommands{} },
			Pane:     func() workspace.PaneID { return workspace.PaneID("main") },
			Host:     func() HoverHost { return host },
		},
		"nil commands": {
			Commands: func() Commands { return nil },
			Pane:     func() workspace.PaneID { return workspace.PaneID("main") },
			Host:     func() HoverHost { return host },
		},
	} {
		t.Run(name, func(t *testing.T) {
			host.calls, host.anchor = 0, popup.Anchor{}
			bridge.HoverPoint("Target", 1, 2)
			if want := (popup.Anchor{Note: "pane:main"}); host.anchor != want {
				t.Fatalf("fallback anchor = %+v, want %+v", host.anchor, want)
			}
		})
	}
}

func TestHoverBridgeNilSafety(t *testing.T) {
	var bridge *HoverBridge
	bridge.HoverRange("Target", 0, 1)
	bridge.HoverPoint("Target", 1, 2)

	noHost := &HoverBridge{
		Commands: func() Commands { return nil },
		Host:     func() HoverHost { return nil },
	}
	noHost.HoverRange("Target", 0, 1)
	noHost.HoverPoint("Target", 1, 2)
}

func TestAnchorResolverResolvesCurrentDocumentRange(t *testing.T) {
	nav := &hoverTestNav{rect: ui.Rect{X: 20, Y: 40, W: 80, H: 18}, rectOK: true}
	commands := &hoverTestCommands{snapshot: EditorSnapshot{Path: "Note.md"}, nav: nav}
	resolver := &AnchorResolver{
		Commands: func() Commands { return commands },
		Pane:     func() workspace.PaneID { return workspace.PaneID("main") },
	}
	if got := resolver.Note(); got != "Note.md" {
		t.Fatalf("resolver note = %q, want Note.md", got)
	}
	rect, ok := resolver.Resolve(popup.Anchor{Note: "Note.md", From: 4, To: 12})
	if !ok || rect != nav.rect {
		t.Fatalf("Resolve = (%+v, %v), want (%+v, true)", rect, ok, nav.rect)
	}
	if nav.rangeCalls != 1 || nav.from != 4 || nav.to != 12 {
		t.Fatalf("RangeRect calls=%d (%d,%d), want 1 (4,12)", nav.rangeCalls, nav.from, nav.to)
	}

	nav.rectOK = false
	if rect, ok := resolver.Resolve(popup.Anchor{Note: "Note.md", From: 4, To: 12}); ok || rect != nav.rect {
		t.Fatalf("unavailable range resolved to (%+v, %v), want (%+v, false)", rect, ok, nav.rect)
	}
}

func TestAnchorResolverRejectsDisabledOtherNoteAndMissingCommands(t *testing.T) {
	nav := &hoverTestNav{rect: ui.Rect{X: 1, Y: 2, W: 3, H: 4}, rectOK: true}
	commands := &hoverTestCommands{snapshot: EditorSnapshot{Path: "Note.md"}, nav: nav}

	cases := []struct {
		name     string
		resolver *AnchorResolver
		anchor   popup.Anchor
	}{
		{
			name: "disabled",
			resolver: &AnchorResolver{
				Commands: func() Commands { return commands },
				Pane:     func() workspace.PaneID { return workspace.PaneID("main") },
				Enabled:  func() bool { return false },
			},
			anchor: popup.Anchor{Note: "Note.md", From: 0, To: 4},
		},
		{
			name: "empty note",
			resolver: &AnchorResolver{
				Commands: func() Commands { return commands },
				Pane:     func() workspace.PaneID { return workspace.PaneID("main") },
			},
			anchor: popup.Anchor{From: 0, To: 4},
		},
		{
			name: "other document",
			resolver: &AnchorResolver{
				Commands: func() Commands { return commands },
				Pane:     func() workspace.PaneID { return workspace.PaneID("main") },
			},
			anchor: popup.Anchor{Note: "Other.md", From: 0, To: 4},
		},
		{
			name: "no commands",
			resolver: &AnchorResolver{
				Commands: func() Commands { return nil },
				Pane:     func() workspace.PaneID { return workspace.PaneID("main") },
			},
			anchor: popup.Anchor{Note: "Note.md", From: 0, To: 4},
		},
		{
			name: "no navigation",
			resolver: &AnchorResolver{
				Commands: func() Commands { return &hoverTestCommands{snapshot: EditorSnapshot{Path: "Note.md"}} },
				Pane:     func() workspace.PaneID { return workspace.PaneID("main") },
			},
			anchor: popup.Anchor{Note: "Note.md", From: 0, To: 4},
		},
		{
			name:     "nil resolver",
			resolver: nil,
			anchor:   popup.Anchor{Note: "Note.md", From: 0, To: 4},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			nav.rangeCalls = 0
			rect, ok := tc.resolver.Resolve(tc.anchor)
			if ok || rect != (ui.Rect{}) {
				t.Fatalf("Resolve = (%+v, %v), want zero and false", rect, ok)
			}
			if nav.rangeCalls != 0 {
				t.Fatalf("RangeRect called %d times for rejected anchor", nav.rangeCalls)
			}
			if tc.resolver == nil {
				if got := tc.resolver.Note(); got != "" {
					t.Fatalf("nil resolver note = %q, want empty", got)
				}
			}
		})
	}
}
