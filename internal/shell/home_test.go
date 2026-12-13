package shell

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/application/library"
	linkpreview "github.com/wheregrassdreams/tarn/internal/shell/features/linkpreview"
	"github.com/wheregrassdreams/tarn/internal/shell/features/vaulthome"
	"image/color"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// overviewApp is a bare application with a fixed library projection: enough
// for the overview's caches, which are pure functions of it.
func overviewApp(t *testing.T) *App {
	t.Helper()
	a := New()
	a.root = t.TempDir()
	a.library.snapshot = library.CollectionSnapshot{
		Notes: []library.Note{
			{Path: "a.md", Title: "Alpha", Body: "# Alpha\n\none"},
			{Path: "b.md", Title: "Beta", Body: "# Beta\n\ntwo alpha"},
			{Path: "c.md", Title: "Gamma", Body: "# Gamma\n\nthree"},
		},
		Collections: []library.Collection{{
			ID: library.IDAll, Kind: library.All, Notes: []int{0, 1, 2},
		}},
	}
	a.library.activeCollection = library.IDAll
	a.library.filesRevision, a.library.indexRevision = 7, 11
	a.home.mode = int(vaulthome.Grid)
	return a
}

// TestOverviewCardsAreCachedByRevision pins the frame's shortcut: the card
// slice is built once per (collection, revision, search, mode), not once per
// frame, and a search change rebuilds it.
func TestOverviewCardsAreCachedByRevision(t *testing.T) {
	a := overviewApp(t)
	cards, count, revision := a.homeCardList()
	if count != 3 || len(cards) != 3 {
		t.Fatalf("%d cards for %d notes", len(cards), count)
	}
	for i, card := range cards {
		if card.Variant != i {
			t.Fatalf("card %d has variant %d", i, card.Variant)
		}
	}
	again, count2, revision2 := a.homeCardList()
	if revision2 != revision || count2 != count {
		t.Fatalf("a second frame rebuilt the cards: revision %d then %d", revision, revision2)
	}
	if len(again) != len(cards) || &again[0] != &cards[0] {
		t.Fatal("the frame did not reuse the card slice")
	}

	a.home.search = "alpha"
	filtered, count3, revision3 := a.homeCardList()
	if revision3 == revision {
		t.Fatal("a search did not change the card revision")
	}
	if count3 != 2 || len(filtered) != 2 {
		t.Fatalf("search matched %d notes, want 2", count3)
	}
	if _, _, revision4 := a.homeCardList(); revision4 != revision3 {
		t.Fatal("the same search rebuilt the cards")
	}

	// A growing query narrows the previous result; a broken one starts from
	// the whole collection again.
	a.home.search = "alph"
	if _, count5, _ := a.homeCardList(); count5 != 2 {
		t.Fatalf("prefix %q matched %d notes, want 2", a.home.search, count5)
	}
	a.home.search = "alphab"
	if _, count6, _ := a.homeCardList(); count6 != 0 {
		t.Fatalf("prefix %q matched %d notes, want 0", a.home.search, count6)
	}

	// A new vault revision re-projects even with the same query.
	a.home.search = ""
	_, _, before := a.homeCardList()
	a.library.indexRevision++
	if _, _, after := a.homeCardList(); after == before {
		t.Fatal("a new index revision did not rebuild the cards")
	}
}

// TestOverviewSearchFilterIsCached checks the filtered-note cache the cards
// are projected from: the same query returns the same list, and a new query
// scans for itself.
func TestOverviewSearchFilterIsCached(t *testing.T) {
	a := overviewApp(t)
	a.home.search = "alpha"
	first := a.activeCollectionNotes()
	if len(first) != 2 {
		t.Fatalf("search matched %d notes, want 2", len(first))
	}
	if second := a.activeCollectionNotes(); len(second) != len(first) || &second[0] != &first[0] {
		t.Fatal("the same query rescanned the collection")
	}
	a.home.search = "three"
	third := a.activeCollectionNotes()
	if len(third) != 1 || third[0].Path != "c.md" {
		t.Fatalf("new query matched %+v", third)
	}
	a.home.search = "  ALPHA "
	if fourth := a.activeCollectionNotes(); len(fourth) != 2 {
		t.Fatalf("the query's case or padding changed the match: %+v", fourth)
	}
}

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
	tt := ui.NewTester(func() {
		a.View()
		if a.home.visible {
			*frames = append(*frames, paneFrame{
				paneX: a.panelState.paneRect.X, paneW: a.panelState.paneRect.W,
				panelW: a.sidebarState(nil).Reveal, cardW: a.home.grid.CardWidth(),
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
	tt.ClickAt(ui.Point{X: row.X + 20, Y: row.Y + row.H/2})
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
	if a.panelState.paneRect.X < a.sidebarState(nil).Reveal-1 {
		t.Fatalf("overview canvas x = %.1f, sidebar edge = %.1f", a.panelState.paneRect.X, a.sidebarState(nil).Reveal)
	}
	card, ok := tt.Find("Card Alpha")
	if !ok {
		t.Fatalf("no Card Alpha card; texts=%q", tt.Texts())
	}
	if card.X < a.sidebarState(nil).Reveal-1 {
		t.Fatalf("the card starts at x=%.1f, over the sidebar (%.1f)", card.X, a.sidebarState(nil).Reveal)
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
		tt.ClickAt(ui.Point{X: tab.X + 10, Y: tab.Y + tab.H/2})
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
	if a.panelState.paneRect.X < a.sidebarState(nil).Reveal-1 {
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
	tt.Resize(float32(1200), float32(800))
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
	tt := ui.NewTester(func() {
		vaulthome.Render(model, nil)
	}, 900, 700)
	tt.Frame()
	want := float32(600-2*16) / 3 // the 600-wide page's three columns
	if got := state.CardWidth(); math.Abs(float64(got-want)) > 1 {
		t.Fatalf("card width = %.1f, want a %.1f column", got, want)
	}
}

// TestCollectionFaceForEveryKind pins the presentation table: every Kind has
// a label, a non-nil icon, and the sidebar/count policy the old switches
// encoded.
func TestCollectionFaceForEveryKind(t *testing.T) {
	app := &App{}
	cases := []struct {
		kind      library.Kind
		label     string
		inSidebar bool
		counted   bool
	}{
		{library.Inbox, i18n.CollectionInbox(), true, true},
		{library.All, i18n.CollectionAll(), true, true},
		{library.Recent, i18n.CollectionRecent(), true, false},
		{library.Archive, i18n.CollectionArchive(), true, false},
		{library.Folder, "Projects", false, false},
		{library.Type, "Project", true, false},
		{library.Query, "Work", true, false},
	}
	for _, tc := range cases {
		collection := library.Collection{
			Kind: tc.kind, Label: tc.label, Folder: "Projects",
			Notes: []int{0, 1, 2, 3},
		}
		face := collectionFaceFor(tc.kind)
		if got := app.collectionLabel(collection); got != tc.label {
			t.Errorf("Kind %d label = %q, want %q", tc.kind, got, tc.label)
		}
		if got := face.label(collection); got != tc.label {
			t.Errorf("Kind %d face label = %q, want %q", tc.kind, got, tc.label)
		}
		if icon := app.collectionIcon(collection); icon == nil {
			t.Errorf("Kind %d has no icon", tc.kind)
		}
		if face.inSidebar != tc.inSidebar {
			t.Errorf("Kind %d inSidebar = %v, want %v", tc.kind, face.inSidebar, tc.inSidebar)
		}
		if face.counted != tc.counted {
			t.Errorf("Kind %d counted = %v, want %v", tc.kind, face.counted, tc.counted)
		}
	}
}

// TestCollectionFaceUnknownKind pins the fallback: a Kind the table does not
// know still renders as a listed, uncounted folder row named by its label.
func TestCollectionFaceUnknownKind(t *testing.T) {
	app := &App{}
	collection := library.Collection{Kind: library.Kind(250), Label: "Custom", Folder: "Custom"}
	face := collectionFaceFor(collection.Kind)
	if !face.inSidebar || face.counted || face.folderScoped {
		t.Fatalf("unknown face = %#v", face)
	}
	if got := app.collectionLabel(collection); got != "Custom" {
		t.Fatalf("unknown label = %q, want Custom", got)
	}
	if app.collectionIcon(collection) == nil {
		t.Fatal("unknown Kind has no icon")
	}
}

// TestActiveDirectoryFollowsFolderFace pins that only a folder-scoped face
// sends a new note into a subdirectory; every other Kind keeps the vault root.
func TestActiveDirectoryFollowsFolderFace(t *testing.T) {
	cases := []struct {
		name   string
		kind   library.Kind
		folder string
		want   string
	}{
		{"folder", library.Folder, "Projects", filepath.Join("/vault", "Projects")},
		{"empty folder", library.Folder, "", "/vault"},
		{"query", library.Query, "", "/vault"},
		{"all", library.All, "", "/vault"},
		{"type", library.Type, "", "/vault"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := &App{root: "/vault"}
			app.library.activeCollection = "test"
			app.library.snapshot = library.CollectionSnapshot{Collections: []library.Collection{{
				ID: "test", Kind: tc.kind, Folder: tc.folder,
			}}}
			if got := app.activeDirectory(); got != tc.want {
				t.Fatalf("activeDirectory() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestDarkIconsStayReadable checks that the shell's thin line icons keep
// enough contrast in the dark theme: the muted grey that reads well on
// white nearly disappears against the near-black surface, so the icons
// draw lighter than the labels beside them there. The token is a translucent
// white now, so measure the rendered stroke against its own surface rather
// than a fixed luminance the old opaque colour used to reach.
func TestDarkIconsStayReadable(t *testing.T) {
	a := New()
	a.setAIEnabled(true)
	a.setThemeMode(themeDark)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()

	r, ok := tt.Find("AI 助手")
	if !ok {
		t.Fatal("the AI button is not on screen")
	}
	img := tt.Image()
	brightest := 0.0
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if l := iconLuminance(img.RGBAAt(x, y)); l > brightest {
				brightest = l
			}
		}
	}
	// The band behind the button. The row packs its buttons edge to edge, so
	// the gutter on the right is already the search icon's stroke; the button
	// itself paints only on hover, so its left padding is bare band.
	surface := img.RGBAAt(int(r.X)+2, int(r.Y+r.H/2))
	ratio := contrastRatio(brightest, iconLuminance(surface))
	if ratio < 4.5 {
		t.Fatalf("the icon's brightest stroke has %.2f:1 contrast against its surface, want at least 4.5:1", ratio)
	}
}

func contrastRatio(a, b float64) float64 {
	if b > a {
		a, b = b, a
	}
	return (a + 0.05) / (b + 0.05)
}

func iconLuminance(c color.RGBA) float64 {
	linear := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}
