package shell

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/i18n"
	linkpreview "github.com/wheregrassdreams/tarn/internal/shell/features/linkpreview"
	"github.com/wheregrassdreams/tarn/internal/shell/features/vaulthome"
)

// paneFrame is one build of the first window while an overview is on screen:
// where the shell laid the canvas out and the width the grid gave a card. Both
// are recorded per build, so a single bad frame cannot hide behind the next.
type paneFrame struct {
	paneX, paneW, panelW float32
	cardW                float32
}

// homeCanvasFixture opens two titled notes as tabs in a throwaway vault, so the
// overview's cards carry a title the sidebar's file rows do not, and returns a
// tester that records every build of the real window.
func homeCanvasFixture(t *testing.T) (*App, *ui.Tester, *[]paneFrame) {
	t.Helper()
	body := strings.Repeat("body line\n\n", 40)
	a, _ := windowTestApp(t, map[string]string{
		"Alpha.md": "---\ntitle: Card Alpha\n---\n# Card Alpha\n\n" + body,
		"Beta.md":  "---\ntitle: Card Beta\n---\n# Card Beta\n\n" + body,
	})
	frames := &[]paneFrame{}
	tt := ui.NewTester(func(c *ui.Context) {
		a.View(c)
		if a.home.visible {
			*frames = append(*frames, paneFrame{
				paneX: a.panelState.paneRect.X, paneW: a.panelState.paneRect.W,
				panelW: a.panelState.panelW, cardW: a.home.grid.CardWidth(),
			})
		}
	}, 1200, 800)
	tt.Frame()
	tt.Frame()
	return a, tt, frames
}

// openOverview clicks the sidebar's collection row, the gesture that swaps the
// note canvas for the overview.
func openOverview(t *testing.T, tt *ui.Tester) {
	t.Helper()
	row, ok := tt.Find("全部笔记")
	if !ok {
		t.Fatalf("no collection row; texts=%q", tt.Texts())
	}
	tt.ClickAt(row.X+20, row.Y+row.H/2)
	tt.Frame()
}

// assertPaneSized checks that every recorded overview build laid the canvas out
// in the content pane and gave the cards a column width. The overview used to
// fall back to cards laid out at their parent's width whenever it had no width
// of its own, which is how one card ended up across the pane.
func assertPaneSized(t *testing.T, step string, frames []paneFrame) {
	t.Helper()
	if len(frames) == 0 {
		t.Fatalf("%s: the overview built no frame", step)
	}
	for i, f := range frames {
		if f.paneX < f.panelW-1 {
			t.Fatalf("%s: build %d laid the canvas at x=%.1f, left of the sidebar edge %.1f", step, i, f.paneX, f.panelW)
		}
		if f.cardW <= 0 {
			t.Fatalf("%s: build %d drew cards without a width", step, i)
		}
		if f.cardW > f.paneW/2 {
			t.Fatalf("%s: build %d drew a card %.1f wide in a %.1f-wide pane, not a grid column", step, i, f.cardW, f.paneW)
		}
	}
}

// TestHomeCanvasIsLaidOutAgainstTheContentPane: returning to a collection puts
// the overview in the content pane, with the strip and the sidebar still
// painted, on the first frame and after — never across the window.
func TestHomeCanvasIsLaidOutAgainstTheContentPane(t *testing.T) {
	a, tt, frames := homeCanvasFixture(t)
	if a.home.visible {
		t.Fatal("the fixture must open on a note")
	}
	*frames = nil
	openOverview(t, tt)
	assertPaneSized(t, "clicking the collection row", *frames)

	// The shell's own rect, not a guess: the overview starts where the sidebar
	// ends, and the grid's column stays inside it.
	if a.panelState.paneRect.X < a.panelState.panelW-1 {
		t.Fatalf("overview canvas x = %.1f, sidebar edge = %.1f", a.panelState.paneRect.X, a.panelState.panelW)
	}
	card, ok := tt.Find("Card Alpha")
	if !ok {
		t.Fatalf("no Card Alpha card; texts=%q", tt.Texts())
	}
	if card.X < a.panelState.panelW-1 {
		t.Fatalf("the card starts at x=%.1f, over the sidebar (%.1f)", card.X, a.panelState.panelW)
	}
	if card.W <= 0 || card.W > a.panelState.paneRect.W/2 {
		t.Fatalf("the card is %.1f wide in a %.1f-wide pane, not a grid column", card.W, a.panelState.paneRect.W)
	}
	// The tab strip and the sidebar still paint around it.
	if _, ok := tt.Find("Card Beta"); !ok {
		t.Fatalf("the tab strip lost its pill; texts=%q", tt.Texts())
	}
	if _, ok := tt.Find(i18n.WorkspaceNoteCount(2)); !ok {
		t.Fatalf("the overview header is missing; texts=%q", tt.Texts())
	}
	if _, ok := tt.Find("全部笔记"); !ok {
		t.Fatalf("the sidebar lost its collection row; texts=%q", tt.Texts())
	}
}

// TestHomeCanvasStaysPaneSizedAcrossATabLoop: collection, tab, collection,
// tab — the canvas follows the window's pane every time, with no stale width
// or session surviving the swap.
func TestHomeCanvasStaysPaneSizedAcrossATabLoop(t *testing.T) {
	a, tt, frames := homeCanvasFixture(t)
	for round := 0; round < 4; round++ {
		*frames = nil
		openOverview(t, tt)
		assertPaneSized(t, "round "+string(rune('0'+round))+" collection", *frames)

		tab, ok := tt.Find("Card Beta")
		if !ok || tab.Y > 60 {
			t.Fatalf("round %d: no tab pill to return to; rect=%v texts=%q", round, tab, tt.Texts())
		}
		tt.ClickAt(tab.X+10, tab.Y+tab.H/2)
		tt.Frame()
		tt.Frame()
		if a.home.visible {
			t.Fatalf("round %d: clicking the tab left the overview up", round)
		}
	}
}

// TestTornOutWindowKeepsTheSourceHomePaneSized: a second window looking at a
// torn-out tab does not change the first window's pane or its overview.
func TestTornOutWindowKeepsTheSourceHomePaneSized(t *testing.T) {
	a, tt, frames := homeCanvasFixture(t)
	tab, ok := a.tabByID(a.workspace.state.ActiveTab)
	if !ok {
		t.Fatal("no active tab")
	}
	opened := recordWindows(a)
	a.openTabWindow(tab.ID, "")
	if len(*opened) != 1 {
		t.Fatalf("opened %d windows, want 1", len(*opened))
	}
	torn := ui.NewTester(a.viewFor((*opened)[0]), 900, 600)
	torn.Frame()
	torn.Frame()
	if torn.HasText(i18n.WorkspaceNoteCount(2)) {
		t.Fatal("the torn-out window drew the overview instead of its note")
	}

	*frames = nil
	openOverview(t, tt)
	assertPaneSized(t, "overview with a torn-out window", *frames)
	if a.panelState.paneRect.X < a.panelState.panelW-1 {
		t.Fatalf("the torn-out window moved the first window's canvas to x=%.1f", a.panelState.paneRect.X)
	}
}

// TestHoverPreviewClosesWithTheCanvasItWasAnchoredTo: a preview belongs to a
// place in the note's document, so the note canvas becoming the overview takes
// its anchor away and the preview closes. It never picks up the new canvas'
// rect, which would cover the pane, and it is never left where the old note
// was.
func TestHoverPreviewClosesWithTheCanvasItWasAnchoredTo(t *testing.T) {
	a, tt, _ := runtimeFixtureCopy(t, "../../testdata/vault-fixture")
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Projects/Atlas/Overview.md")
		return ok
	})
	tt.SetSize(1200, 800)
	tt.SetWindowActive(true)
	tt.Frame()
	tt.Frame()
	trigger := ui.Rect{X: 300, Y: 60, W: 120, H: 18}
	a.hoverWikiLink("Projects/Atlas/Overview#Architecture", trigger.X, trigger.Y)
	time.Sleep(linkpreview.DwellDelay + 30*time.Millisecond)
	tt.Frame()
	before, ok := tt.Find(i18n.LinkPreviewTitle())
	if !ok {
		t.Fatalf("no hover preview; texts=%q", tt.Texts())
	}
	if before.W <= 0 || before.W >= 1200/2 {
		t.Fatalf("the preview is %.1f wide, not a card-sized popover", before.W)
	}
	openOverview(t, tt)
	if after, ok := tt.Find(i18n.LinkPreviewTitle()); ok {
		t.Fatalf("the preview hung over the overview after its note left: %v", after)
	}
	if a.surfaces.linkPreview.Snapshot().Target != "" {
		t.Fatalf("the preview stayed open without an anchor: %+v", a.surfaces.linkPreview.Snapshot())
	}
	if before.W >= a.panelState.paneRect.W-1 {
		t.Fatalf("the preview took the pane's width: %.1f of %.1f", before.W, a.panelState.paneRect.W)
	}
}

// TestGridTakesItsWidthFromTheHost: the overview lays out on the first build
// from the width the shell hands it, so a card is a column and never the
// parent's width.
func TestGridTakesItsWidthFromTheHost(t *testing.T) {
	var state vaulthome.GridState
	model := vaulthome.ViewModel{
		Title: "全部笔记", Width: 600, Grid: &state,
		Cards: []vaulthome.Card{
			{Path: "a.md", Title: "Alpha"}, {Path: "b.md", Title: "Beta"},
			{Path: "c.md", Title: "Gamma"}, {Path: "d.md", Title: "Delta"},
		},
	}
	tt := ui.NewTester(func(c *ui.Context) {
		vaulthome.Render(c, model, nil)
	}, 900, 700)
	tt.Frame()
	want := float32(600-2*16) / 3 // the 600-wide page's three columns
	if got := state.CardWidth(); math.Abs(float64(got-want)) > 1 {
		t.Fatalf("card width = %.1f, want a %.1f column", got, want)
	}
}
