package shell

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	linkpreview "github.com/wheregrassdreams/tarn/internal/shell/features/linkpreview"
)

// The popover's own size, as the preview places it. The type rule lives with
// linkpreview; a test that checks the placement rule names the numbers it is
// checking against.
const (
	previewWidth  = 420
	previewHeight = 460
)

// anchorNote lays three wiki links down a long note: alpha where the popover
// stands below it, beta low enough that it stands above, and gamma below the
// fold so the note is a real scroll. The filler keeps every row on its own, so
// a link's rect moves with the page and nothing else moves with it.
func anchorNote() string {
	var b strings.Builder
	b.WriteString("# Anchor note\n\n")
	for i := 1; i <= 2; i++ {
		fmt.Fprintf(&b, "Anchor intro line %02d.\n\n", i)
	}
	b.WriteString("The low [[Projects/Target|alpha target]] sits here.\n\n")
	for i := 1; i <= 3; i++ {
		fmt.Fprintf(&b, "Anchor middle line %02d.\n\n", i)
	}
	b.WriteString("The lower [[Projects/Target|beta target]] sits here.\n\n")
	for i := 1; i <= 20; i++ {
		fmt.Fprintf(&b, "Anchor deep line %02d.\n\n", i)
	}
	b.WriteString("The deep [[Projects/Target|gamma target]] sits here.\n\n")
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&b, "Anchor tail line %02d.\n\n", i)
	}
	return b.String()
}

func anchorFixture(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	a, tt, _ := runtimeFixtureWithNotes(t, map[string]string{
		"Projects/Long.md":   anchorNote(),
		"Projects/Target.md": "# Target\n\nTarget body for the anchor test.",
	})
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Projects/Long.md")
		return ok
	})
	tt.SetSize(1200, 800)
	a.openPathNow(filepath.Join(a.root, "Projects", "Long.md"))
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	return a, tt
}

// linkRect returns the rect the label's link is drawn at this frame, from the
// editor's layout — the same place the preview's own anchor resolves through.
func linkRect(t *testing.T, a *App, label string) ui.Rect {
	t.Helper()
	source := a.noteEditor().Source()
	link := "[[" + "Projects/Target|" + label + "]]"
	from := strings.Index(source, link)
	if from < 0 {
		t.Fatalf("fixture has no %q link: %q", label, source)
	}
	rect, ok := a.noteEditor().NavigationCommands().RangeRect(from, from+len(link))
	if !ok {
		t.Fatalf("link %q has no rect at scroll %.1f", label, a.noteEditor().NavigationCommands().ScrollY())
	}
	return rect
}

// hoverLink puts the pointer on the middle of a link's current rect and
// settles the frame that reports it.
func hoverLink(t *testing.T, tt *ui.Tester, rect ui.Rect) {
	t.Helper()
	tt.Move(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Frame()
}

// previewCard returns the rendered popover's rect, failing when it is absent.
func previewCard(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	card, ok := tt.Find(i18n.LinkPreviewTitle())
	if !ok {
		t.Fatalf("no hover preview is drawn: %q", tt.Texts())
	}
	return card
}

// wantPlaced is the rect Place must put the popover in for this frame's link
// rect: the placement rule, resolved from the anchor the overlay holds now.
func wantPlaced(a *App, link ui.Rect) ui.Rect {
	return linkpreview.Place(a.panelState.overlayPane, link, previewWidth, previewHeight)
}

// pagePoint is a point in the document's left margin: the wheel there scrolls
// the page, not the popover's own reading area, and the pointer is on neither
// the link nor the card, so no hover event starts a dismissal.
func pagePoint(link ui.Rect) ui.Point {
	return ui.Point{X: link.X - 72, Y: link.Y + link.H/2}
}

// TestWikiHoverPreviewSitsOnItsLink: the popover's rect is the link's rect put
// through the placement rule, at the frame it was opened on.
func TestWikiHoverPreviewSitsOnItsLink(t *testing.T) {
	a, tt := anchorFixture(t)
	link := linkRect(t, a, "alpha target")
	hoverLink(t, tt, link)
	time.Sleep(linkpreview.DwellDelay + 40*time.Millisecond)
	tt.Frame()

	card := previewCard(t, tt)
	if want := wantPlaced(a, link); card != want {
		t.Fatalf("popover %+v, want %+v (link %+v, pane %+v)", card, want, link, a.panelState.overlayPane)
	}
	if card.Y < link.Y+link.H && card.Y+card.H > link.Y {
		t.Fatalf("popover %+v covers its own link %+v", card, link)
	}
}

// TestWikiHoverPreviewFollowsTheScrollingPage: the popover holds a document
// anchor, so scrolling the page moves it with the link by the same delta. A
// stored screen rect would leave it behind at the old coordinates.
func TestWikiHoverPreviewFollowsTheScrollingPage(t *testing.T) {
	a, tt := anchorFixture(t)
	before := linkRect(t, a, "alpha target")
	hoverLink(t, tt, before)
	time.Sleep(linkpreview.DwellDelay + 40*time.Millisecond)
	tt.Frame()
	old := previewCard(t, tt)

	// The page moves under a pointer that did not move: no hover event runs,
	// so what the popover does next is the anchor's doing alone.
	nav := a.noteEditor().NavigationCommands()
	if !nav.RestorePosition(nav.Caret(), 200) {
		t.Fatal("the editor did not take the scroll position")
	}
	tt.Frame()
	tt.Frame()
	if delta := nav.ScrollY(); delta != 200 {
		t.Fatalf("the page scrolled %.1f DIP, want 200", delta)
	}

	after := linkRect(t, a, "alpha target")
	if after.Y != before.Y-200 {
		t.Fatalf("link moved from %.1f to %.1f, want the 200 DIP scroll delta", before.Y, after.Y)
	}
	card := previewCard(t, tt)
	if want := wantPlaced(a, after); card != want {
		t.Fatalf("popover %+v after scrolling, want %+v for link %+v", card, want, after)
	}
	if card == old {
		t.Fatalf("popover stayed at its old rect %+v after the page scrolled", old)
	}
	if got, want := card.Y, old.Y-200; math.Abs(float64(got-want)) > 0.5 {
		t.Fatalf("popover moved to y=%.1f, want the scroll delta to take it to %.1f", got, want)
	}
}

// TestWikiHoverPreviewReHoverAfterScrollUsesTheCurrentRect: the reported bug.
// The popover was opened on a link low in the pane, so it stands above it; the
// page then scrolls until the link sits inside the rect the popover had. A
// popover that kept the rect from when it opened makes the link unhoverable
// there; the anchor must resolve to the link's rect now instead.
func TestWikiHoverPreviewReHoverAfterScrollUsesTheCurrentRect(t *testing.T) {
	a, tt := anchorFixture(t)
	before := linkRect(t, a, "beta target")
	hoverLink(t, tt, before)
	time.Sleep(linkpreview.DwellDelay + 40*time.Millisecond)
	tt.Frame()
	stale := previewCard(t, tt)
	if stale.Y+stale.H > before.Y {
		t.Fatalf("popover %+v is not above its link %+v: the fixture no longer exercises a link under the old rect", stale, before)
	}

	nav := a.noteEditor().NavigationCommands()
	scrollAt := pagePoint(before)
	tt.Scroll(scrollAt.X, scrollAt.Y, 0, 200)
	tt.Frame()
	tt.Frame()
	if got := nav.ScrollY(); got < 200 {
		t.Fatalf("the wheel scrolled %.1f DIP, want at least 200", got)
	}

	now := linkRect(t, a, "beta target")
	if !stale.Contains(now.X+now.W/2, now.Y+now.H/2) {
		t.Fatalf("link %+v does not sit inside the old popover %+v: the fixture no longer reproduces the report", now, stale)
	}
	// Leave, then come back to the link where it is now: the next hover must
	// open on the link's current rect, not the one the popover still shows.
	tt.Move(now.X+now.W/2, a.panelState.overlayPane.Y+8)
	tt.Frame()
	hoverLink(t, tt, now)
	time.Sleep(linkpreview.DwellDelay + 40*time.Millisecond)
	tt.Frame()

	card := previewCard(t, tt)
	if want := wantPlaced(a, now); card != want {
		t.Fatalf("re-hover popover %+v, want the link's current rect %+v placed at %+v (old popover %+v, old link %+v)", card, now, want, stale, before)
	}
	if card == stale {
		t.Fatalf("re-hover kept the popover's scrolled-wrong rect %+v", stale)
	}
}

// TestWikiHoverPreviewDismissesWhenItsLinkLeavesTheViewport: an overlay with
// no place on screen has no place to be. Scrolling the link away dismisses the
// popover instead of leaving it hanging over other text.
func TestWikiHoverPreviewDismissesWhenItsLinkLeavesTheViewport(t *testing.T) {
	a, tt := anchorFixture(t)
	link := linkRect(t, a, "alpha target")
	hoverLink(t, tt, link)
	time.Sleep(linkpreview.DwellDelay + 40*time.Millisecond)
	tt.Frame()
	previewCard(t, tt)

	// Scroll well past the link: the row the popover was placed on is gone.
	nav := a.noteEditor().NavigationCommands()
	if !nav.RestorePosition(nav.Caret(), link.Y+link.H+400) {
		t.Fatal("the editor did not take the scroll position")
	}
	tt.Frame()
	tt.Frame()
	if nav.ScrollY() < link.Y+link.H {
		t.Fatalf("only scrolled %.1f DIP past a link at %.1f", nav.ScrollY(), link.Y)
	}
	if card, ok := tt.Find(i18n.LinkPreviewTitle()); ok {
		t.Fatalf("popover %+v stayed after its link scrolled out at %.1f", card, nav.ScrollY())
	}
	if target := a.surfaces.linkPreview.Snapshot().Target; target != "" {
		t.Fatalf("preview state kept %q after its link scrolled out", target)
	}
}

// TestWikiHoverPreviewAnchorsTheLinkUnderThePointerAfterScroll: after a
// scroll, hovering another link resolves that link's rect, not the rect of the
// one the preview last showed.
func TestWikiHoverPreviewAnchorsTheLinkUnderThePointerAfterScroll(t *testing.T) {
	a, tt := anchorFixture(t)
	first := linkRect(t, a, "alpha target")
	hoverLink(t, tt, first)
	time.Sleep(linkpreview.DwellDelay + 40*time.Millisecond)
	tt.Frame()
	card := previewCard(t, tt)

	// Close it first: an open popover would cover the second link and take the
	// pointer's moves itself.
	tt.Move(pagePoint(first).X, pagePoint(first).Y)
	tt.Frame()
	time.Sleep(linkpreview.LeaveDelay + 40*time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find(i18n.LinkPreviewTitle()); ok {
		t.Fatal("the first popover did not close before the scroll")
	}

	scrollAt := pagePoint(first)
	tt.Scroll(scrollAt.X, scrollAt.Y, 0, 200)
	tt.Frame()
	tt.Frame()

	second := linkRect(t, a, "beta target")
	hoverLink(t, tt, second)
	time.Sleep(linkpreview.DwellDelay + 40*time.Millisecond)
	tt.Frame()

	card = previewCard(t, tt)
	if want := wantPlaced(a, second); card != want {
		t.Fatalf("popover %+v, want %+v for the link now under the pointer %+v", card, want, second)
	}
	if stale := wantPlaced(a, first); card == stale {
		t.Fatalf("popover stayed on the first link's rect %+v", stale)
	}
}
