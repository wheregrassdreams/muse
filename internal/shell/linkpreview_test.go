package shell

import (
	"bytes"
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	inlineui "github.com/wheregrassdreams/tarn/internal/editor/blocks/inline"
	linkpreview "github.com/wheregrassdreams/tarn/internal/shell/features/linkpreview"
	mdoc "github.com/wheregrassdreams/tarn/markdown/render"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	vaultlinks "github.com/wheregrassdreams/tarn/vault/links"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	tt.Resize(float32(1200), float32(800))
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
	tt.MoveTo(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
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

// mainPoint is a point in the document's left margin: the wheel there scrolls
// the page, not the popover's own reading area, and the pointer is on neither
// the link nor the card, so no hover event starts a dismissal.
func mainPoint(link ui.Rect) ui.Point {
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
	scrollAt := mainPoint(before)
	tt.Scroll(ui.Point{X: scrollAt.X, Y: scrollAt.Y}, 0, 200)
	tt.Frame()
	tt.Frame()
	if got := nav.ScrollY(); got < 200 {
		t.Fatalf("the wheel scrolled %.1f DIP, want at least 200", got)
	}

	now := linkRect(t, a, "beta target")
	if !stale.Contains(ui.Point{X: now.X + now.W/2, Y: now.Y + now.H/2}) {
		t.Fatalf("link %+v does not sit inside the old popover %+v: the fixture no longer reproduces the report", now, stale)
	}
	// Leave, then come back to the link where it is now: the next hover must
	// open on the link's current rect, not the one the popover still shows.
	tt.MoveTo(ui.Point{X: now.X + now.W/2, Y: a.panelState.overlayPane.Y + 8})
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
	tt.MoveTo(ui.Point{X: mainPoint(first).X, Y: mainPoint(first).Y})
	tt.Frame()
	time.Sleep(linkpreview.LeaveDelay + 40*time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find(i18n.LinkPreviewTitle()); ok {
		t.Fatal("the first popover did not close before the scroll")
	}

	scrollAt := mainPoint(first)
	tt.Scroll(ui.Point{X: scrollAt.X, Y: scrollAt.Y}, 0, 200)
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

func TestWikiLinkHoverPreviewDelayAndDismissal(t *testing.T) {
	a, tt, _ := runtimeFixtureWithNotes(t, map[string]string{"Projects/Atlas/Target.md": "# Preview section\n\nPreview body that should appear in the hover card."})
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Projects/Atlas/Target.md")
		return ok
	})
	a.hoverWikiLink("Projects/Atlas/Target#Preview-section", 120, 80)
	tt.Frame()
	if tt.HasText("Preview body that should appear in the hover card.") {
		t.Fatal("wiki link preview appeared before the hover delay")
	}
	time.Sleep(linkpreview.DwellDelay + 30*time.Millisecond)
	tt.Frame()
	if !tt.HasText("Preview body that should appear in the hover card.") {
		t.Fatalf("wiki preview missing after delay; text=%q", tt.Texts())
	}
	runtimeShot(t, tt, "wiki-link-preview")
	a.hoverWikiLink("", 0, 0)
	time.Sleep(linkpreview.LeaveDelay + 30*time.Millisecond)
	tt.Frame()
	if tt.HasText("Preview body that should appear in the hover card.") {
		t.Fatal("wiki preview remained after pointer left the link")
	}
}

func TestWorkspaceSearchModalCoversWikiPreview(t *testing.T) {
	a, tt, _ := runtimeFixtureWithNotes(t, map[string]string{
		"Target.md": "# Preview target\n\nThis hover preview must stay below the search dialog.",
	})
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Target.md")
		return ok
	})
	trigger := ui.Rect{X: 1000, Y: 700, W: 80, H: 20}
	a.hoverWikiLink("Target", trigger.X, trigger.Y)
	time.Sleep(linkpreview.DwellDelay + 20*time.Millisecond)
	a.openWorkspaceSearch()
	tt.Frame()
	if !a.features.workspaceSearch.IsOpen() || !tt.HasText("搜索笔记库") {
		t.Fatal("workspace search did not open over the hover preview")
	}

	// The preview is positioned partly under the dialog. A pointer over that
	// overlap must belong to the modal, not activate the obscured preview.
	tt.MoveTo(ui.Point{X: 940, Y: 600})
	tt.Frame()
	if tt.HasText("This hover preview must stay below the search dialog") || a.surfaces.linkPreview.Snapshot().OverlayHovered {
		t.Fatal("hover preview stayed visible or received the pointer above the search dialog")
	}
	runtimeShot(t, tt, "workspace-search-over-link-preview")
}

func TestWikiPreviewClosesAfterScrolledExit(t *testing.T) {
	a, tt, _ := runtimeFixtureCopy(t, filepath.Join("..", "..", "testdata", "vault-fixture"))
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Projects/Atlas/Overview.md")
		return ok
	})
	trigger := ui.Rect{X: 300, Y: 80, W: 140, H: 20}
	a.hoverWikiLink("Projects/Atlas/Overview", trigger.X, trigger.Y)
	time.Sleep(linkpreview.DwellDelay + 20*time.Millisecond)
	tt.Frame()
	card, ok := tt.Find("链接预览")
	if !ok {
		t.Fatalf("preview overlay did not appear after delay: %q", tt.Texts())
	}
	runtimeShot(t, tt, "wiki-preview-trigger-visible")

	tt.MoveTo(ui.Point{X: card.X + card.W/2, Y: card.Y + card.H/2})
	tt.Frame()
	tt.Scroll(ui.Point{X: card.X + card.W/2, Y: card.Y + card.H/2}, 0, 90)
	tt.Frame()
	if !tt.HasText("链接预览") || !a.surfaces.linkPreview.Snapshot().LeaveAt.IsZero() || !a.surfaces.linkPreview.Snapshot().OverlayHovered {
		t.Fatalf("scrolling inside preview lost its hover grace: state=%+v text=%q", a.surfaces.linkPreview.Snapshot(), tt.Texts())
	}
	tt.MoveTo(ui.Point{X: 0, Y: 0})
	tt.Frame()
	time.Sleep(linkpreview.LeaveDelay + time.Millisecond)
	tt.Frame()
	if tt.HasText("链接预览") || a.surfaces.linkPreview.Snapshot().Target != "" {
		t.Fatalf("preview did not close after pointer left: state=%+v text=%q", a.surfaces.linkPreview.Snapshot(), tt.Texts())
	}
}

func TestWikiHoverPreviewRendersMarkdownAndRelativeImage(t *testing.T) {
	a, tt, _ := runtimeFixtureCopy(t, filepath.Join("..", "..", "testdata", "vault-fixture"))
	path := filepath.Join(a.root, "Projects", "Atlas", "Overview.md")
	source := "---\naliases: [Preview]\n---\n# Atlas Overview\n\n## Architecture\n\nThe **rendered section** has a [link](https://example.test).\n\n![A diagram](../../Attachments/diagram.png)\n\n![Bare vault attachment](landscape.webp)\n"
	if err := os.WriteFile(path, []byte(source), 0644); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool {
		doc, ok := a.workspace.vault.Document("Projects/Atlas/Overview.md")
		return ok && doc.Source == source
	})
	preview := linkpreview.PreviewSource(source, strings.Index(source, "Architecture"))
	doc := mdoc.Parse(preview)
	if len(doc.Blocks) < 3 || doc.Blocks[0].Kind != mdoc.Heading || doc.Blocks[0].Level != 2 {
		t.Fatalf("hover markdown heading not preserved: %#v", doc.Blocks)
	}
	var strong, link bool
	for _, block := range doc.Blocks {
		for _, span := range block.Inlines {
			strong = strong || span.Bold && span.Text == "rendered section"
			link = link || span.Link == "https://example.test"
		}
	}
	if !strong || !link {
		t.Fatalf("hover markdown lost emphasis or link: %#v", doc.Blocks)
	}
	a.hoverWikiLink("Projects/Atlas/Overview#Architecture", 150, 90)
	time.Sleep(linkpreview.DwellDelay + 30*time.Millisecond)
	tt.Frame()
	if !tt.HasText("Architecture") || !tt.HasText("rendered section") || !tt.HasText("link") {
		t.Fatalf("rendered Markdown overlay missing expected content: %q", tt.Texts())
	}
	if tt.HasText("找不到“landscape.webp”") {
		t.Fatalf("bare vault attachment failed to resolve in preview: %q", tt.Texts())
	}
	if len(doc.Blocks) < 3 || doc.Blocks[2].Kind != mdoc.Image || doc.Blocks[2].Src != "../../Attachments/diagram.png" {
		t.Fatalf("relative image block did not reach Markdown renderer: %#v", doc.Blocks)
	}
	runtimeShot(t, tt, "wiki-link-preview-rendered-markdown")
	a.hoverWikiLink("", 0, 0)
	time.Sleep(linkpreview.LeaveDelay + 30*time.Millisecond)
	tt.Frame()
	if tt.HasText("rendered section") {
		t.Fatal("rendered preview did not close after pointer left")
	}
}

func TestWikiPreviewUsesActualHoveredLinkBounds(t *testing.T) {
	a, tt, _ := runtimeFixtureCopy(t, filepath.Join("..", "..", "testdata", "vault-fixture"))
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Projects/Atlas/Overview.md")
		return ok && a.noteEditor().Source() != ""
	})
	// Resolve the visible label's current location from the editor layout. The
	// document's first-frame caret must not add a phantom row that shifts this
	// hit target away from the link.
	labelOffset := strings.Index(a.noteEditor().Source(), "the Atlas overview") + 2
	if labelOffset < 2 {
		t.Fatal("fixture is missing the visible Home wiki-link label")
	}
	_, y, ok := a.noteEditor().NavigationCommands().WindowPoint(labelOffset)
	if !ok {
		t.Fatal("editor did not report the visible wiki-link label position")
	}
	// Keep the fixture's in-label x coordinate, while deriving its row from the
	// current editor layout so first-frame geometry changes do not stale it.
	x := float32(540)
	runtimeShot(t, tt, "wiki-preview-actual-link-before")
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	preview := a.surfaces.linkPreview.Snapshot()
	if preview.Target != "Projects/Atlas/Overview" || !preview.Anchor.Valid() {
		t.Fatalf("actual pointer hover did not report the link anchor: preview=%+v moved=(%.1f,%.1f) source=%q texts=%q", preview, x, y, a.noteEditor().Source(), tt.Texts())
	}
	// The anchor is the document place, and this frame's rect out of it still
	// holds the pointer: the preview is placed on the link the pointer found.
	bounds, ok := a.noteEditor().NavigationCommands().RangeRect(preview.Anchor.From, preview.Anchor.To)
	if !ok || bounds.W <= 0 || !bounds.Contains(ui.Point{X: x, Y: y}) {
		t.Fatalf("resolved preview anchor %+v (ok=%v) does not hold the hovered point (%.1f,%.1f)", bounds, ok, x, y)
	}
	time.Sleep(linkpreview.DwellDelay + 30*time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("链接预览"); !ok {
		t.Fatalf("preview overlay did not render for the actual hovered link: %q", tt.Texts())
	}
	runtimeShot(t, tt, "wiki-preview-actual-link-hover")
}

func TestWikiLinkClickUsesVaultIndexAndHeadingAnchor(t *testing.T) {
	a, tt, note := runtimeFixtureWithNotes(t, map[string]string{
		"Projects/Source.md":       "[[Atlas/Target#Second heading]]",
		"Projects/Atlas/Target.md": "# First heading\n\nfirst\n\n## Second heading\n\nsecond",
	})
	root := filepath.Dir(note)
	source := filepath.Join(root, "Projects", "Source.md")
	target := filepath.Join(root, "Projects", "Atlas", "Target.md")
	waitDocument(t, tt, func() bool {
		_, sourceIndexed := a.workspace.vault.Document("Projects/Source.md")
		_, targetIndexed := a.workspace.vault.Document("Projects/Atlas/Target.md")
		return sourceIndexed && targetIndexed
	})
	a.openPathNow(source)
	a.openLink("wiki:Atlas/Target#Second heading")
	waitDocument(t, tt, func() bool { return a.documentPath() == target })
	// The heading marker is hidden in the rendered document, so the caret
	// stops at the heading text, the first visible caret stop of its line.
	if got, want := a.noteEditor().NavigationCommands().Caret(), strings.Index(a.documentSource(), "Second heading"); got != want {
		t.Fatalf("wiki click caret = %d, want heading text offset %d", got, want)
	}
	current := a.documentPath()
	a.openWiki("note#Missing heading")
	if a.documentPath() != current {
		t.Fatalf("unresolved heading fell back to opening note %q", a.documentPath())
	}
}

func TestBacklinkListDisplaysAndNavigatesToNestedSource(t *testing.T) {
	a, tt, target := runtimeFixtureWithNotes(t, map[string]string{"Projects/Atlas/Source.md": "This note links to [[note]]."})
	root := filepath.Dir(target)
	source := filepath.Join(root, "Projects", "Atlas", "Source.md")
	waitDocument(t, tt, func() bool {
		got := a.workspace.vault.Backlinks("note.md")
		return len(got) == 1 && got[0].Source == "Projects/Atlas/Source.md"
	})
	a.openLinks()
	waitDocument(t, tt, func() bool {
		return !a.workspace.vaultSnapshot.LinksBusy && len(a.workspace.vaultSnapshot.Incoming) == 1
	})
	// A source row reads as the note's name with its folder beside it.
	if !tt.HasText("Source.md") || !tt.HasText("Projects/Atlas") {
		t.Fatalf("backlink source is not visible in the backlinks dialog: %q", tt.Texts())
	}
	if err := tt.Click("Source.md"); err != nil {
		t.Fatalf("click backlink source: %v", err)
	}
	waitDocument(t, tt, func() bool { return filepath.Clean(a.documentPath()) == filepath.Clean(source) })
}

func TestFixtureBacklinksDisplayAndNavigateNestedVaultSource(t *testing.T) {
	a, tt, _ := runtimeFixtureCopy(t, filepath.Join("..", "..", "testdata", "vault-fixture"))
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Projects/Atlas/Overview.md")
		return ok
	})
	target := filepath.Join(a.root, "Projects", "Atlas", "Overview.md")
	a.openPathNow(target)
	a.openLinks()
	waitDocument(t, tt, func() bool {
		if a.workspace.vaultSnapshot.LinksBusy {
			return false
		}
		seen := map[string]bool{}
		for _, link := range a.workspace.vaultSnapshot.Incoming {
			seen[link.Source] = true
		}
		return seen["Home.md"] && seen["Journal/2026-11-12.md"] && seen["Projects/Atlas/Design Notes.md"] && seen["Projects/Atlas/Rendering Notes.md"]
	})
	for _, notePath := range []string{"Home.md", "Journal/2026-11-12.md", "Projects/Atlas/Design Notes.md", "Projects/Atlas/Rendering Notes.md"} {
		// The row shows the note's name, the folder beside it, and the count
		// on its own, so the path is read from its parts.
		if name := path.Base(notePath); !tt.HasText(name) {
			t.Errorf("fixture backlinks UI omitted %q: %q", notePath, tt.Texts())
		}
		if got := strings.Count(strings.Join(tt.Texts(), "\n"), "反向链接："+notePath); got != 1 {
			t.Errorf("fixture backlink %q rendered %d backlink rows, want one grouped row; UI text=%q", notePath, got, tt.Texts())
		}
	}
	runtimeShot(t, tt, "fixture-backlinks-overview")
	if err := tt.Click("2026-11-12.md"); err != nil {
		t.Fatalf("click nested fixture backlink: %v", err)
	}
	waitDocument(t, tt, func() bool { return a.documentPath() == filepath.Join(a.root, "Journal", "2026-11-12.md") })
}

func TestWikiLinkSuggestionsUseVaultRelativePaths(t *testing.T) {
	a, tt, _ := runtimeFixtureWithNotes(t, map[string]string{"Projects/Atlas/Note.md": "---\naliases: [Quick Tag]\n---\n# Display title\n\nnested"})
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Projects/Atlas/Note.md")
		return ok && a.workspace.vaultSnapshot.Ready
	})
	want := []string{"Projects/Atlas/Note", "note"}
	got := a.wikiLinkSuggestions("Not")
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("wiki suggestion targets = %#v, want %#v", got, want)
	}
	details := a.wikiLinkSuggestionDetails("Quick Tag")
	var alias *vaultlinks.Suggestion
	for i := range details {
		if details[i].Target == "Projects/Atlas/Note" {
			alias = &details[i]
			break
		}
	}
	if alias == nil || alias.Title != "Display title" || len(alias.Aliases) != 1 || alias.Aliases[0] != "Quick Tag" {
		t.Fatalf("wiki suggestion details omitted the vault-relative alias projection: %#v", details)
	}
}

func TestResolveWikiEmbedUsesIndexedVaultSource(t *testing.T) {
	a, tt, _ := runtimeFixtureCopy(t, filepath.Join("..", "..", "testdata", "vault-fixture"))
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Projects/Atlas/Overview.md")
		return ok
	})
	path, source, ok := a.resolveWikiEmbed(a.documentPath(), "Atlas Overview")
	if !ok || path != "Projects/Atlas/Overview.md" || !strings.Contains(source, "vaultfixturedeepsearchunique") {
		t.Fatalf("resolved embedded note = %q, %v, %q", path, ok, source)
	}
	if path, source, ok := a.resolveWikiEmbed(a.documentPath(), "Missing note"); ok || path != "" || source != "" {
		t.Fatalf("unresolved embedded note = %q, %v, %q", path, ok, source)
	}
}

func TestFixtureEmbeddedNoteRendersReadOnlyWithoutLinkPreview(t *testing.T) {
	a, tt, _ := runtimeFixtureCopy(t, filepath.Join("..", "..", "testdata", "vault-fixture"))
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Projects/Atlas/Overview.md")
		return ok
	})
	a.loadDoc("![[Projects/Atlas/Overview]]")
	hostSource := a.noteEditor().Source()
	tt.Frame()
	if path, source, ok := a.resolveWikiEmbed(a.documentPath(), "Projects/Atlas/Overview"); !ok || path != "Projects/Atlas/Overview.md" || !strings.Contains(source, "vaultfixturedeepsearchunique") {
		t.Fatalf("embedded note resolver returned path=%q ok=%v source=%q", path, ok, source)
	}
	runtimeShot(t, tt, "wiki-note-embed")
	tt.MoveTo(ui.Point{X: 430, Y: 536})
	tt.Frame()
	time.Sleep(linkpreview.DwellDelay + 30*time.Millisecond)
	tt.Frame()
	if a.noteEditor().Source() != hostSource || a.documentDirty() {
		t.Fatalf("read-only embedded content changed host source or dirty state: dirty=%v", a.documentDirty())
	}
	if a.surfaces.linkPreview.Snapshot().Target != "" {
		t.Fatalf("embedded note opened a wiki hover preview for %q", a.surfaces.linkPreview.Snapshot().Target)
	}
}

func TestWikiImageLinksSuggestResolveAndOpenImagePreview(t *testing.T) {
	a, tt, _ := runtimeFixtureCopy(t, filepath.Join("..", "..", "testdata", "vault-fixture"))
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Home.md")
		return ok
	})
	suggestions := a.wikiLinkSuggestions("land")
	for _, target := range []string{
		"Attachments/landscape.webp",
		"Attachments/diagram.png",
		"Attachments/photo.jpg",
		"Attachments/animation.gif",
		"Assets/diagram.png",
	} {
		if !containsString(suggestions, target) {
			t.Errorf("wiki suggestions omitted attachment %q", target)
		}
	}
	root := a.workspace.vaultSnapshot.Root
	resolved := a.resolveWikiImageTarget("Attachments/diagram.png")
	if resolved != filepath.Join(root, "Attachments", "diagram.png") {
		t.Fatalf("vault-relative image target resolved to %q", resolved)
	}
	setDocumentPathForTest(a, filepath.Join(root, "Projects", "Atlas", "Design Notes.md"))
	resolved = a.resolveWikiImageTarget("../../Attachments/landscape.webp")
	if resolved != filepath.Join(root, "Attachments", "landscape.webp") {
		t.Fatalf("note-relative image target resolved to %q", resolved)
	}
	setDocumentPathForTest(a, filepath.Join(root, "Home.md"))
	if got := a.resolveWikiLinkStyle(a.documentPath(), "Attachments/diagram.png"); got != inlineui.LinkTargetValid {
		t.Fatalf("attachment link style state = %v, want valid", got)
	}
	a.openLink("wiki:Attachments/diagram.png")
	if !a.imagePreviewOpen() {
		t.Fatal("wiki image click did not open the managed image preview surface")
	}
}

func TestWikiImageHoverShowsThumbnailBeforeFullPreviewClick(t *testing.T) {
	a, tt, _ := runtimeFixtureCopy(t, filepath.Join("..", "..", "testdata", "vault-fixture"))
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Home.md")
		return ok
	})
	a.hoverWikiLink("Attachments/diagram.png", 120, 80)
	time.Sleep(linkpreview.DwellDelay + 30*time.Millisecond)
	tt.Frame()
	if a.surfaces.linkPreview.Snapshot().ImageBitmap == nil || !tt.HasText("diagram.png") {
		t.Fatalf("wiki image hover thumbnail missing: image=%v text=%q", a.surfaces.linkPreview.Snapshot().ImageBitmap != nil, tt.Texts())
	}
	runtimeShot(t, tt, "wiki-image-hover-thumbnail")
	a.openLink("wiki:Attachments/diagram.png")
	if !a.imagePreviewOpen() || a.surfaces.linkPreview.Snapshot().Target != "" {
		t.Fatalf("image click did not replace thumbnail with full preview: preview=%v hover=%+v", a.imagePreviewOpen(), a.surfaces.linkPreview.Snapshot())
	}
	if a.surfaces.linkPreview.Snapshot().ImagePath != "" || a.surfaces.linkPreview.Snapshot().HasImageAsset || a.surfaces.linkPreview.Snapshot().ImageBitmap != nil {
		t.Fatal("opening the full image preview retained hover thumbnail resources")
	}
}

func TestWikiAnimatedImageHoverAdvancesThumbnailFrames(t *testing.T) {
	a, tt, _ := runtimeFixtureCopy(t, filepath.Join("..", "..", "testdata", "vault-fixture"))
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Home.md")
		return ok
	})
	a.hoverWikiLink("Attachments/animation.gif", 120, 80)
	time.Sleep(linkpreview.DwellDelay + 30*time.Millisecond)
	deadline := time.Now().Add(2 * time.Second)
	for a.surfaces.linkPreview.Snapshot().ImageBitmap == nil && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if !a.surfaces.linkPreview.Snapshot().HasImageAsset || a.surfaces.linkPreview.Snapshot().ImageBitmap == nil {
		t.Fatalf("GIF thumbnail asset did not load: image=%v target=%q", a.surfaces.linkPreview.Snapshot().ImageBitmap != nil, a.surfaces.linkPreview.Snapshot().Target)
	}
	runtimeShot(t, tt, "wiki-gif-hover-thumbnail")
	first := append([]byte(nil), tt.Image().Pix...)
	// Advance through the controller's scheduled next-frame deadline and
	// verify the rendered thumbnail changed without exposing its asset handle.
	tt.Advance(750 * time.Millisecond)
	if bytes.Equal(first, tt.Image().Pix) {
		t.Fatal("hover GIF thumbnail did not repaint with a later frame")
	}
}

func TestVaultDocumentPathHeaderIsVaultRelative(t *testing.T) {
	a, tt, _ := runtimeFixtureCopy(t, filepath.Join("..", "..", "testdata", "vault-fixture"))
	waitDocument(t, tt, func() bool { return a.workspace.vault != nil && a.workspace.vaultSnapshot.Ready })
	tt.Frame()
	if got := a.docPath(); got != "Home.md" {
		t.Fatalf("root note header path = %q, want Home.md", got)
	}
	// The floating card reveals its document header while the pointer is over
	// the card's top strip.
	ed, ok := tt.Find("文档")
	if !ok {
		t.Fatal("no editor")
	}
	hoverHeader := func() {
		tt.MoveTo(ui.Point{X: ed.X + ed.W/2, Y: ed.Y + 6})
		tt.Frame()
		tt.Frame()
	}
	hoverHeader()
	if tt.HasText(filepath.Base(a.root) + "/Home.md") {
		t.Fatalf("header leaked vault root into path: %q", tt.Texts())
	}
	if !tt.HasText("Home.md") {
		t.Fatalf("root-relative title missing from header: %q", tt.Texts())
	}
	nested := filepath.Join(a.root, "Projects", "Atlas", "Overview.md")
	a.openPathNow(nested)
	tt.Frame()
	if got := a.docPath(); got != "Projects/Atlas/Overview.md" {
		t.Fatalf("nested note header path = %q, want vault-relative path", got)
	}
	hoverHeader()
	if tt.HasText(filepath.Base(a.root) + "/Projects/Atlas/Overview.md") {
		t.Fatalf("nested header leaked vault root into path: %q", tt.Texts())
	}
	if !tt.HasText("Projects/Atlas/Overview.md") {
		t.Fatalf("nested header path missing: %q", tt.Texts())
	}
}

func containsString(haystack []string, needle string) bool {
	for _, value := range haystack {
		if value == needle {
			return true
		}
	}
	return false
}

func TestRouteLinkDestinationClearsPendingWikiUnlessStillPending(t *testing.T) {
	var a App
	a.routeLinkDestination(applicationvault.LinkDestination{Kind: applicationvault.LinkDestinationPending, Value: "First"})
	if a.pendingWiki != "First" {
		t.Fatalf("pending wiki after pending destination = %q, want First", a.pendingWiki)
	}
	a.routeLinkDestination(applicationvault.LinkDestination{Kind: applicationvault.LinkDestinationPending, Value: "Second"})
	if a.pendingWiki != "Second" {
		t.Fatalf("pending wiki after newer pending destination = %q, want Second", a.pendingWiki)
	}
	for _, destination := range []applicationvault.LinkDestination{
		{Kind: applicationvault.LinkDestinationIgnored},
		{Kind: applicationvault.LinkDestinationHeading, Value: "Section"},
		{Kind: applicationvault.LinkDestinationImage, Path: "assets/image.png"},
		{Kind: applicationvault.LinkDestinationNote, Path: "notes/other.md"},
	} {
		a.pendingWiki = "Stale"
		a.routeLinkDestination(destination)
		if a.pendingWiki != "" {
			t.Fatalf("pending wiki after %v destination = %q, want cleared", destination.Kind, a.pendingWiki)
		}
	}
}

// The media page is a document page, not a viewer. These are the integration
// checks: the registered type is reported, the page mounts the note's frame
// (column, chrome band, metadata line), the view controls are gone from the
// page and still work in the overlay, and the open properties sheet projects
// media facts instead of note fields.

func TestMediaDocumentOpensAsMediaTypeAndSharesTheNoteFrame(t *testing.T) {
	root := t.TempDir()
	notePath := filepath.Join(root, "note.md")
	if err := os.WriteFile(notePath, []byte("---\ntype: project\n---\n# Note\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	picture := writeImageTabPicture(t, root, "pic.png")
	a, tt, _ := runtimeFixtureAt(t, root, notePath)

	noteType, ok := tt.Find("project")
	if !ok {
		t.Fatalf("the note page shows no type label; texts=%v", tt.Texts())
	}
	noteBack, ok := tt.Find(i18n.ToolbarBack())
	if !ok {
		t.Fatalf("the note header shows no back control; texts=%v", tt.Texts())
	}

	a.openImageInTab(picture)
	for range 4 {
		tt.Frame()
	}
	if got := a.documentTypeID(); got != "media" {
		t.Fatalf("the open document's type = %q, want media", got)
	}
	if got := a.features.properties.ViewModel().DocumentType; got != i18n.MediaDocumentType() {
		t.Fatalf("metadata type = %q, want %q", got, i18n.MediaDocumentType())
	}

	mediaType, ok := tt.Find(i18n.MediaDocumentType())
	if !ok {
		t.Fatalf("the media page shows no type label; texts=%v", tt.Texts())
	}
	mediaBack, ok := tt.Find(i18n.ToolbarBack())
	if !ok {
		t.Fatalf("the media header shows no back control; texts=%v", tt.Texts())
	}
	// The page column and the metadata line are one implementation: the two
	// type labels stand on one x and one y, and the two chrome rows on one y.
	if math.Abs(float64(mediaType.X-noteType.X)) > 0.5 || math.Abs(float64(mediaType.Y-noteType.Y)) > 0.5 {
		t.Fatalf("the media line starts at %.1f,%.1f; the note line at %.1f,%.1f",
			mediaType.X, mediaType.Y, noteType.X, noteType.Y)
	}
	if math.Abs(float64(mediaBack.Y-noteBack.Y)) > 0.5 {
		t.Fatalf("the media chrome band starts at %.1f, the note's at %.1f", mediaBack.Y, noteBack.Y)
	}
	if math.Abs(float64(mediaBack.X-noteBack.X)) > 0.5 {
		t.Fatalf("the media chrome band starts at x=%.1f, the note's at x=%.1f", mediaBack.X, noteBack.X)
	}
}

func TestMediaPageHasNoViewControlsAndTheOverlayKeepsThem(t *testing.T) {
	root := t.TempDir()
	notePath := filepath.Join(root, "note.md")
	if err := os.WriteFile(notePath, []byte("# Note\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	picture := writeImageTabPicture(t, root, "pic.png")
	a, tt, _ := runtimeFixtureAt(t, root, notePath)

	a.openImageInTab(picture)
	for range 4 {
		tt.Frame()
	}
	for _, label := range []string{
		i18n.ImageZoomOut(), i18n.ImageZoomIn(),
		i18n.ImageFitWindow(), i18n.ImagePreviewTitle(),
	} {
		if tt.HasText(label) {
			t.Fatalf("the media page still shows the %q control", label)
		}
	}

	if _, ok := tt.Find(i18n.ImageOpenPreview()); !ok {
		t.Fatalf("the media page shows no picture; texts=%v", tt.Texts())
	}
	if err := tt.Click(i18n.ImageOpenPreview()); err != nil {
		t.Fatalf("click the picture: %v", err)
	}
	for range 3 {
		tt.Frame()
	}
	if !a.imagePreviewOpen() {
		t.Fatal("clicking the picture did not open the preview overlay")
	}
	for _, label := range []string{
		i18n.ImageZoomOut(), i18n.ImageZoomIn(),
		i18n.ImageFitWindow(), i18n.ImageClosePreview(),
	} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("the overlay is missing the %q control; texts=%v", label, tt.Texts())
		}
	}
	if err := tt.Click(i18n.ImageFitWindow()); err != nil {
		t.Fatalf("fit on the overlay: %v", err)
	}
	tt.Frame()
	// The picture remains the page's own content after the overlay closes.
	if err := tt.Click(i18n.ImageClosePreview()); err != nil {
		t.Fatalf("close the overlay: %v", err)
	}
	tt.Frame()
	if a.imagePreviewOpen() {
		t.Fatal("the overlay did not close")
	}
	if _, ok := tt.Find(i18n.ImageOpenPreview()); !ok {
		t.Fatal("the media page lost its picture after the overlay closed")
	}
}

func TestMediaPropertiesShowMediaNotNoteFields(t *testing.T) {
	root := t.TempDir()
	notePath := filepath.Join(root, "note.md")
	note := "---\ntype: project\ntags: [design]\naliases: [Atlas]\nstatus: draft\n---\n# Note\n\nbody\n"
	if err := os.WriteFile(notePath, []byte(note), 0o644); err != nil {
		t.Fatal(err)
	}
	picture := writeImageTabPicture(t, root, "pic.png")
	a, tt, _ := runtimeFixtureAt(t, root, notePath)
	a.features.properties.Open()
	// The sheet slides in the panel's own way, so the clock moves past the
	// motion before the tree is read.
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if !tt.HasText(i18n.PropertyTagsFieldLabel()) {
		t.Fatalf("the note sheet lost its tags field; texts=%v", tt.Texts())
	}

	a.openImageInTab(picture)
	for range 4 {
		tt.Frame()
	}
	model := a.features.properties.ViewModel()
	if !model.Media || model.Title != i18n.MediaDocumentType() {
		t.Fatalf("media panel model = media=%v title=%q", model.Media, model.Title)
	}
	for _, label := range []string{
		i18n.PropertyFileName(), i18n.PropertyDimensions(), i18n.PropertyFormat(),
		i18n.PropertyFileSize(), i18n.PropertyCreationDate(), i18n.PropertyPath(),
	} {
		if !tt.HasText(label) {
			t.Errorf("the media sheet is missing %q; texts=%v", label, tt.Texts())
		}
	}
	for _, label := range []string{
		i18n.PropertyTagsFieldLabel(), i18n.PropertyAliasesFieldLabel(),
		i18n.PropertyStatusFieldLabel(), i18n.PropertyEditType(),
	} {
		if tt.HasText(label) {
			t.Errorf("the media sheet still shows the note control %q", label)
		}
	}

	// Switching back re-projects the same open sheet, and the panel stays
	// open across the switch.
	if !a.features.properties.IsOpen() {
		t.Fatal("the media projection closed the properties sheet")
	}
	a.requestOpen(notePath)
	for range 3 {
		tt.Frame()
	}
	if !a.features.properties.IsOpen() {
		t.Fatal("returning to the note closed the properties sheet")
	}
	if !tt.HasText(i18n.PropertyTagsFieldLabel()) {
		t.Fatalf("the note sheet did not return; texts=%v", tt.Texts())
	}
	if got := a.features.properties.ViewModel().Media; got {
		t.Fatal("the note projection is still marked media")
	}
}
