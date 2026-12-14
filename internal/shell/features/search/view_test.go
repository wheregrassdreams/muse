package search

import (
	"fmt"
	"image"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

func TestRenderRecentClickEmitsOpenRecent(t *testing.T) {
	state := newWorkspaceState()
	state.show()
	var actions []WorkspaceAction
	view := WorkspaceView{Recent: []RecentItem{{Path: "notes/recent.md", Title: "Recent note", PathLabel: "notes/recent.md"}}}
	tester := ui.NewTester(func() {
		render(&state, view, func(action WorkspaceAction) { actions = append(actions, action) })
	}, 900, 700)
	tester.Frame()
	if !tester.HasText("Recent note") || !tester.HasText(i18n.SearchSectionRecent()) {
		t.Fatalf("recent view missing content: %q", tester.Texts())
	}
	if err := tester.Click("Recent note"); err != nil {
		t.Fatal(err)
	}
	if len(actions) == 0 || actions[len(actions)-1].Kind != WorkspaceOpenRecent || actions[len(actions)-1].Recent.Path != "notes/recent.md" {
		t.Fatalf("actions = %+v, want open-recent action", actions)
	}
}

func TestRenderQueryModeAndResultActions(t *testing.T) {
	state := newWorkspaceState()
	state.show()
	state.setQuery("needle")
	var actions []WorkspaceAction
	view := WorkspaceView{
		Availability: Ready, CanChangeMode: true,
		Results: []Result{{Path: "notes/target.md", Title: "Target note", PathLabel: "notes/target.md", Snippet: "needle in body", Offset: 42, Revision: "r1"}},
	}
	tester := ui.NewTester(func() {
		render(&state, view, func(action WorkspaceAction) { actions = append(actions, action) })
	}, 1200, 900)
	tester.Frame()
	if !tester.HasText("Target note") || !tester.HasText("Markdown") {
		t.Fatalf("result view missing: %q", tester.Texts())
	}
	if err := tester.Click(i18n.WorkspaceSearchLiteral()); err != nil {
		t.Fatal(err)
	}
	if got := lastAction(t, actions); got.Kind != WorkspaceModeChanged || got.Mode != Literal {
		t.Fatalf("mode action = %+v", got)
	}
	if state.modeValue() != Literal {
		t.Fatalf("state mode = %v, want literal", state.modeValue())
	}
	if err := tester.Click("Target note"); err != nil {
		t.Fatal(err)
	}
	if got := lastAction(t, actions); got.Kind != WorkspaceOpenResult || got.Result.Path != "notes/target.md" || got.Result.Offset != 42 || got.Result.Revision != "r1" {
		t.Fatalf("result action = %+v", got)
	}
}

func TestRenderQueryInputAndDismissAreTypedActions(t *testing.T) {
	state := newWorkspaceState()
	state.show()
	var actions []WorkspaceAction
	view := WorkspaceView{Availability: VaultRequired}
	tester := ui.NewTester(func() {
		render(&state, view, func(action WorkspaceAction) { actions = append(actions, action) })
	}, 1200, 900)
	tester.Frame()
	tester.Type("draft")
	tester.Frame()
	if got := lastAction(t, actions); got.Kind != WorkspaceQueryChanged || got.Query != "draft" {
		t.Fatalf("query action = %+v", got)
	}
	if state.queryValue() != "draft" {
		t.Fatalf("state query = %q, want draft", state.queryValue())
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if got := lastAction(t, actions); got.Kind != WorkspaceDismiss {
		t.Fatalf("dismiss action = %+v", got)
	}
	if state.isOpen() {
		t.Fatal("dialog did not close on Escape")
	}
}

func TestRenderAvailabilityAndModePresentation(t *testing.T) {
	state := newWorkspaceState()
	state.show()
	state.setQuery("query")
	view := WorkspaceView{Availability: IndexBuilding}
	tester := ui.NewTester(func() { render(&state, view, nil) }, 1200, 900)
	tester.Frame()
	if !tester.HasText(i18n.VaultIndexBuilding()) {
		t.Fatalf("index building state missing: %q", tester.Texts())
	}
	if !tester.HasText(i18n.SearchKeyNavigate()) || !tester.HasText(i18n.SearchKeyClose()) {
		t.Fatalf("keyboard help missing: %q", tester.Texts())
	}
}

func lastAction(t *testing.T, actions []WorkspaceAction) WorkspaceAction {
	t.Helper()
	if len(actions) == 0 {
		t.Fatal("no action was dispatched")
	}
	return actions[len(actions)-1]
}

// TestSelectedResultIsNotAHover pins the search pane's selection as its own
// paint: the selected result takes theme.RowSelected, a hovered one the shared
// row hover, and the two differ from each other and from the page.
func TestSelectedResultIsNotAHover(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%v", dark), func(t *testing.T) {
			state := newWorkspaceState()
			state.show()
			state.setQuery("needle")
			view := WorkspaceView{
				Availability: Ready,
				Results: []Result{
					{Path: "notes/one.md", Title: "First hit", PathLabel: "notes/one.md", Snippet: "needle here"},
					{Path: "notes/two.md", Title: "Second hit", PathLabel: "notes/two.md", Snippet: "needle there"},
				},
			}
			var th ui.Theme
			tester := ui.NewTesterWith(func() {
				c := ui.Current()
				th = *c.Theme()
				render(&state, view, func(WorkspaceAction) {})
			}, 1200, 900, ui.TesterOptions{Dark: dark, Preferences: ui.Preferences{ReduceMotion: true}})
			tester.Frame()
			img := tester.Image()

			selected, ok := tester.Find("First hit")
			if !ok {
				t.Fatalf("the selected result is missing; texts=%q", tester.Texts())
			}
			other, ok := tester.Find("Second hit")
			if !ok {
				t.Fatalf("the unselected result is missing; texts=%q", tester.Texts())
			}
			// The row's own fill sits left of the title, past the glyph.
			page := pixel(img, int(other.X)-2, int(other.Y+other.H/2))
			got := pixel(img, int(selected.X)-2, int(selected.Y+selected.H/2))
			if want := over(theme.RowSelected(dark), page); !nearColor(got, want, 2) {
				t.Fatalf("selected result = %+v, want the row token over the pane %+v", got, want)
			}
			if got == page {
				t.Fatalf("the selected result is the page: %+v", got)
			}

			// The unselected row's media slot is a filled 40 DIP tile, not an
			// empty gap: its left edge sits 50 DIP left of the title's ink.
			tile := pixel(img, int(other.X)-49, int(other.Y+other.H/2))
			if want := over(theme.RowSelected(dark), page); !nearColor(tile, want, 3) {
				t.Fatalf("media slot = %+v, want the row tile %+v over the pane", tile, want)
			}
			if tile == page {
				t.Fatalf("the media slot is empty: %+v", tile)
			}

			tester.MoveTo(ui.Point{X: other.X + other.W/2, Y: other.Y + other.H/2})
			tester.Frame()
			img = tester.Image()
			hover := pixel(img, int(other.X)-2, int(other.Y+other.H/2))
			if want := over(theme.RowHover(th.SurfaceHover), page); !nearColor(hover, want, 2) {
				t.Fatalf("hovered result = %+v, want the row hover over the pane %+v", hover, want)
			}
			if hover == got {
				t.Fatalf("the selected result is painted like the hovered one: %+v", hover)
			}
			if hover == page {
				t.Fatalf("the hovered result is the page: %+v", hover)
			}
		})
	}
}

// TestKeyboardMovesSelection drives the same arrow and Ctrl+N/P paths a
// reader uses, and checks both the index and the paint of the row it lands
// on.
func TestKeyboardMovesSelection(t *testing.T) {
	state := newWorkspaceState()
	state.show()
	state.setQuery("needle")
	view := WorkspaceView{Availability: Ready, Results: []Result{
		{Path: "notes/a.md", Title: "Alpha", PathLabel: "notes/a.md"},
		{Path: "notes/b.md", Title: "Bravo", PathLabel: "notes/b.md"},
		{Path: "notes/c.md", Title: "Charlie", PathLabel: "notes/c.md"},
	}}
	tester := ui.NewTesterWith(func() {
		render(&state, view, func(WorkspaceAction) {})
	}, 1200, 900, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: true}})
	tester.Frame()
	tester.Key(0, ui.KeyDown)
	tester.Frame()
	tester.Key(0, ui.KeyDown)
	tester.Frame()
	if state.selection() != 2 {
		t.Fatalf("selection after two Downs = %d, want 2", state.selection())
	}
	if !selectedWash(t, tester, "Charlie") {
		t.Fatal("the third row does not carry the selection wash")
	}
	if selectedWash(t, tester, "Alpha") {
		t.Fatal("the first row still carries the selection wash")
	}
	tester.Key(ui.Ctrl, ui.KeyN)
	tester.Frame()
	if state.selection() != 0 {
		t.Fatalf("selection after Ctrl+N from the last row = %d, want 0", state.selection())
	}
	tester.Key(0, ui.KeyUp)
	tester.Frame()
	if state.selection() != 2 {
		t.Fatalf("selection after Up from the first row = %d, want 2", state.selection())
	}
}

// selectedWash samples the pane just left of a row's title, past its glyph.
func selectedWash(t *testing.T, tester *ui.Tester, title string) bool {
	t.Helper()
	r, ok := tester.Find(title)
	if !ok {
		t.Fatalf("row %q is missing; texts=%q", title, tester.Texts())
	}
	img := tester.Image()
	got := pixel(img, int(r.X)-2, int(r.Y+r.H/2))
	return nearColor(got, theme.RowSelected(true).Over(theme.Paper(true)), 3)
}

// TestSurfaceGeometry pins the frame's numbers to the reference's measured
// ones, and the row count the settled pane can hold.
func TestSurfaceGeometry(t *testing.T) {
	want := surfaceMetrics{
		paneW: 686, paneH: 640, paneRadius: 16,
		fieldH: 56, stripH: 44, sectionH: 36, rowH: 56, footerH: 40,
		rowInset: 10, rowRadius: 10, rowPad: 12, rowGap: 12,
		slotSize: 40, slotRadius: 10, glyphSize: 20,
		chipH: 28, chipRadius: 7, modeH: 22, modeRadius: 6, vaultH: 24, keycapH: 20,
	}
	if surface != want {
		t.Fatalf("surface = %+v, want %+v", surface, want)
	}
	listH := surface.paneH - (surface.fieldH + surface.stripH + surface.sectionH + surface.footerH + 3)
	if got := int(listH / surface.rowH); got != 8 {
		t.Fatalf("settled list holds %d rows, want 8 (list height %v)", got, listH)
	}
	if surface.slotSize >= surface.rowH {
		t.Fatalf("the media slot (%v) does not fit inside a row (%v)", surface.slotSize, surface.rowH)
	}
	if got := surface.rowInset + surface.rowPad; got != 22 {
		t.Fatalf("the section header edge = %v, want the slot's 22", got)
	}
}

// TestKeycapRendering draws one key and measures the box around its glyph,
// rather than trusting the row's number alone.
func TestKeycapRendering(t *testing.T) {
	var th ui.Theme
	tester := ui.NewTesterWith(func() {
		c := ui.Current()
		th = *c.Theme()
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Paper(true))).Children(func() {
			ui.Row().Style(s.Padding(20)).Children(func() {
				keycap("Esc", th.Surface, th.TextMuted)
			})
		})
	}, 240, 120, ui.TesterOptions{Dark: true})
	tester.Frame()
	r, ok := tester.Find("Esc")
	if !ok {
		t.Fatalf("the keycap glyph is missing; texts=%q", tester.Texts())
	}
	img := tester.Image()
	fill := th.Surface
	got := pixel(img, int(r.X-4), int(r.Y+r.H/2))
	if !nearColor(got, fill, 3) {
		t.Fatalf("keycap fill = %+v, want the surface token %+v", got, fill)
	}
	// The vertical centre of the key must run exactly the keycap height.
	x := int(r.X) - 3
	run := 0
	for y := 0; y < 120; y++ {
		if nearColor(pixel(img, x, y), fill, 3) {
			run++
		}
	}
	if run < int(surface.keycapH)-1 || run > int(surface.keycapH)+1 {
		t.Fatalf("keycap height = %d px, want about %v", run, surface.keycapH)
	}
}

// TestSurfaceMotionEndpoints pins both ends of the open and the close: the
// pane never grows from zero, and the open's first frame is already visible.
// The durations are the shared motion tokens, not numbers of this surface.
func TestSurfaceMotionEndpoints(t *testing.T) {
	if motion.Reveal.Duration != 180*time.Millisecond || motion.Scroll.Duration != 170*time.Millisecond {
		t.Fatalf("tokens = %v/%v, want the 180/170ms open/close", motion.Reveal.Duration, motion.Scroll.Duration)
	}
	openStartScale, openStartAlpha := surfacePose(0, false)
	openEndScale, openEndAlpha := surfacePose(1, false)
	closeStartScale, closeStartAlpha := surfacePose(1, true)
	closeEndScale, closeEndAlpha := surfacePose(0, true)

	if openStartScale != surfaceOpenScale {
		t.Fatalf("open starts at scale %v, want the chosen %v", openStartScale, surfaceOpenScale)
	}
	if openStartAlpha != surfaceOpenOpacity {
		t.Fatalf("open starts at alpha %v, want the chosen %v", openStartAlpha, surfaceOpenOpacity)
	}
	if openStartScale < 0.97 || openStartScale > 0.985 || openStartAlpha <= 0 {
		t.Fatalf("open start %v/%v is outside the 0.97..0.985 visible range", openStartScale, openStartAlpha)
	}
	if openEndScale != 1 || openEndAlpha != 1 {
		t.Fatalf("open ends at %v/%v, want 1/1", openEndScale, openEndAlpha)
	}
	if closeStartScale != 1 || closeStartAlpha != 1 {
		t.Fatalf("close starts at %v/%v, want 1/1", closeStartScale, closeStartAlpha)
	}
	if closeEndScale != surfaceOpenScale {
		t.Fatalf("close ends at scale %v, want the chosen %v", closeEndScale, surfaceOpenScale)
	}
	if closeEndAlpha != 0 {
		t.Fatalf("close ends at alpha %v, want 0", closeEndAlpha)
	}
}

// TestHandleStaysVisibleThroughTheClose proves the overlay pass still has a
// surface to draw after IsOpen goes false.
func TestHandleStaysVisibleThroughTheClose(t *testing.T) {
	h := NewWorkspaceHandle()
	h.Open()
	if !h.IsOpen() || !h.Visible() {
		t.Fatal("a new handle is not open and visible")
	}
	h.Close()
	if h.IsOpen() {
		t.Fatal("Close left the logical pane open")
	}
	if !h.Visible() {
		t.Fatal("Close hid the pane at once; there is nothing for the fade to draw")
	}
}

// TestSurfaceCloseStaysVisibleUntilTheEnd proves the close is a motion, not
// a cut: the pane is still visible while the animated value travels, and only
// disappears once the value has settled at its near endpoint.
func TestSurfaceCloseStaysVisibleUntilTheEnd(t *testing.T) {
	st := newWorkspaceState()
	st.show()
	view := WorkspaceView{Availability: Ready, Recent: []RecentItem{{Path: "Home.md", Title: "Home", PathLabel: "Home.md"}}}
	tt := ui.NewTester(func() {
		render(&st, view, func(WorkspaceAction) {})
	}, 1200, 800)
	tt.Frame()
	// Let the entrance land so the close starts from the full pane.
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if st.p == nil {
		t.Fatal("the open made no animated value")
	}
	if st.p.Peek() != 1 || !st.p.Settled() {
		t.Fatalf("the open did not land: p=%v settled=%v", st.p.Peek(), st.p.Settled())
	}
	st.close()
	if !st.closing || !st.visible || st.p.Target() != 0 {
		t.Fatalf("close start = closing %v visible %v target %v, want true/true/0", st.closing, st.visible, st.p.Target())
	}
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
	if !st.visible {
		t.Fatal("the close cut the surface before its end")
	}
	if p := st.p.Peek(); p <= 0 || p >= 1 {
		t.Fatalf("close middle = p %v, want between 0 and 1 while visible", p)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if st.visible || st.closing {
		t.Fatalf("after the close: visible %v closing %v, want both false", st.visible, st.closing)
	}
	// Reduce motion keeps the same endpoints without the travel: the close
	// settles at once and the pane goes with it.
	tt.SetReduceMotion(true)
	st.show()
	tt.Frame()
	st.close()
	tt.Frame()
	if st.visible {
		t.Fatal("reduce motion did not settle the close at once")
	}
}

// TestScopeAndSortProjectTheList proves the chip strip filters and the sort
// control reorders, without touching the engine's hit order in View.
func TestScopeAndSortProjectTheList(t *testing.T) {
	state := newWorkspaceState()
	state.show()
	state.setQuery("needle")
	view := WorkspaceView{Availability: Ready, Results: []Result{
		{Path: "Projects/Atlas/Overview.md", Title: "Zulu", PathLabel: "Projects/Atlas/Overview.md"},
		{Path: "Journal/Day one.md", Title: "Alpha", PathLabel: "Journal/Day one.md"},
		{Path: "Projects/Search.md", Title: "Bravo", PathLabel: "Projects/Search.md"},
		{Path: "Home.md", Title: "Charlie", PathLabel: "Home.md"},
	}}
	if got := state.scopes(view); fmt.Sprint(got) != "[Projects Journal]" {
		t.Fatalf("scopes = %v, want [Projects Journal]", got)
	}
	deep := WorkspaceView{Availability: Ready, Results: []Result{
		{Path: "A/one.md"}, {Path: "A/two.md"}, {Path: "B/one.md"}, {Path: "B/two.md"},
		{Path: "C/one.md"}, {Path: "C/two.md"}, {Path: "D/one.md"}, {Path: "E/one.md"}, {Path: "F/one.md"},
	}}
	if got := state.scopes(deep); fmt.Sprint(got) != "[A B C D]" {
		t.Fatalf("deep scopes = %v, want the four with the most hits [A B C D]", got)
	}
	state.setScope("Projects")
	items := state.items(view)
	if len(items) != 2 || items[0] != 0 || items[1] != 2 {
		t.Fatalf("scoped items = %v, want [0 2]", items)
	}
	state.setScope("")
	state.toggleSort()
	items = state.items(view)
	want := []int{1, 2, 3, 0}
	for i := range want {
		if items[i] != want[i] {
			t.Fatalf("title-sorted items = %v, want %v", items, want)
		}
	}
}

// pixel reads a rendered pixel as a theme colour.
func pixel(img *image.RGBA, x, y int) s.Color {
	c := img.RGBAAt(x, y)
	return s.RGB(c.R, c.G, c.B)
}

// over composites an alpha colour onto an opaque one, as the row's fill does.
func over(fg, bg s.Color) s.Color {
	a := float32(fg.A) / 255
	channel := func(f, b uint8) uint8 {
		return uint8(float32(f)*a + float32(b)*(1-a) + .5)
	}
	return s.RGB(channel(fg.R, bg.R), channel(fg.G, bg.G), channel(fg.B, bg.B))
}

func nearColor(a, b s.Color, tolerance int) bool {
	near := func(x, y uint8) bool {
		d := int(x) - int(y)
		return d >= -tolerance && d <= tolerance
	}
	return near(a.R, b.R) && near(a.G, b.G) && near(a.B, b.B)
}

// TestTheFieldTakesTheCaretOnTheFirstFrame is the pane's opening contract: the
// field holds the keyboard from the first painted frame, the hint is gone as
// if the field were being typed into, the first character lands in the query,
// and the animated frames do not hand the focus to anything else.
func TestTheFieldTakesTheCaretOnTheFirstFrame(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%v", dark), func(t *testing.T) {
			st := newWorkspaceState()
			st.show()
			view := WorkspaceView{
				Availability: Ready, CanChangeMode: true, VaultName: "Data Vault",
				Recent: []RecentItem{{Path: "Home.md", Title: "Home", PathLabel: "Home.md"}},
			}
			tt := ui.NewTesterWith(func() {
				render(&st, view, func(WorkspaceAction) {})
			}, 1200, 800, ui.TesterOptions{Dark: dark})
			tt.Frame()

			if !st.inputFocus.Focused() {
				t.Fatal("the query field does not hold the focus on the pane's first frame")
			}
			if _, hint := tt.Find(i18n.SearchFieldPlaceholder()); hint {
				t.Fatalf("the hint is still painted over the focused field: %q", tt.Texts())
			}
			// The caret sits on the field's leading edge, above the empty
			// input and the pane, not under the hint's word. v1 paints it in
			// the theme's own ink, which is not the accent on every
			// appearance, so the mark is what differs from the empty field's
			// ground rather than one hue.
			r := st.inputFocus.Bounds()
			img := tt.Image()
			ground := pixel(img, int(r.X+r.W/2), int(r.Y)+1)
			diff := func(a, b uint8) int {
				if a > b {
					return int(a - b)
				}
				return int(b - a)
			}
			caret := 0
			for x := int(r.X); x <= int(r.X)+8; x++ {
				run := 0
				for y := int(r.Y); y < int(r.Y+r.H); y++ {
					c := pixel(img, x, y)
					if diff(c.R, ground.R) > 60 || diff(c.G, ground.G) > 60 || diff(c.B, ground.B) > 60 {
						run++
					}
				}
				caret = max(caret, run)
			}
			if caret < int(r.H)/2 {
				t.Fatalf("no caret at the field's leading edge %+v", r)
			}

			tt.Type("n")
			tt.Frame()
			if st.queryValue() != "n" {
				t.Fatalf("the first character did not reach the query: %q", st.queryValue())
			}

			// Mid-animation, the same element must still own the keyboard.
			tt.Advance(40 * time.Millisecond)
			tt.Frame()
			if !st.inputFocus.Focused() {
				t.Fatal("the open animation moved the focus away from the field")
			}
			if _, hint := tt.Find(i18n.SearchFieldPlaceholder()); hint {
				t.Fatalf("the hint came back while the field had the focus: %q", tt.Texts())
			}
		})
	}
}

// TestReopeningThePaneKeepsTheField rules out the close's new frame: the pane
// is still mounted for 170 ms after IsOpen goes false, so a reopen can land on
// the same element identities. Even then the field must keep the keyboard, and
// a reopen after the close has finished must ask for it again.
func TestReopeningThePaneKeepsTheField(t *testing.T) {
	st := newWorkspaceState()
	st.show()
	view := WorkspaceView{Availability: Ready, VaultName: "Data Vault",
		Recent: []RecentItem{{Path: "Home.md", Title: "Home", PathLabel: "Home.md"}}}
	tt := ui.NewTester(func() {
		render(&st, view, func(WorkspaceAction) {})
	}, 1200, 800)
	tt.Frame()
	if !st.inputFocus.Focused() {
		t.Fatal("the first open left the field unfocused")
	}

	// Reopen while the close is still drawing the previous elements.
	st.close()
	tt.Frame()
	st.show()
	tt.Frame()
	if !st.inputFocus.Focused() {
		t.Fatal("a reopen during the close lost the field")
	}
	tt.Type("a")
	tt.Frame()
	if st.queryValue() != "a" {
		t.Fatalf("typing after a mid-close reopen landed %q", st.queryValue())
	}

	// And once more after the close has fully left the screen.
	st.close()
	for i := 0; i < 20 && st.visible; i++ {
		tt.Advance(motion.Scroll.Duration / 10)
		tt.Frame()
	}
	if st.visible {
		t.Fatalf("the close never finished after %v", motion.Scroll.Duration)
	}
	st.show()
	tt.Frame()
	if !st.inputFocus.Focused() {
		t.Fatal("a reopen after the close left the field unfocused")
	}
	tt.Type("b")
	tt.Frame()
	if got := st.queryValue(); got != "b" {
		t.Fatalf("typing after a fresh reopen landed %q", got)
	}
}

// TestTypeGlyphAndCaptionClassifyWithTheDocumentRegistry pins a result row's
// fallback mark and caption to the document registry. The old local image list
// missed .ico and .heif, so those rows never asked for a thumbnail; the old
// Markdown switch agreed with the registry but kept a second copy of the list.
func TestTypeGlyphAndCaptionClassifyWithTheDocumentRegistry(t *testing.T) {
	cases := []struct {
		path    string
		glyph   *ui.SVG
		name    string
		caption string
	}{
		{"notes/one.md", componenticons.Note(), "note", "Markdown"},
		{"notes/one.mdx", componenticons.Note(), "note", "Markdown"},
		{"notes/one.mdown", componenticons.Note(), "note", "Markdown"},
		{"notes/one.mkd", componenticons.Note(), "note", "Markdown"},
		{"assets/photo.png", componenticons.Image(), "image", i18n.SearchTypeImage()},
		{"assets/scan.bmp", componenticons.Image(), "image", i18n.SearchTypeImage()},
		{"assets/scan.tif", componenticons.Image(), "image", i18n.SearchTypeImage()},
		{"assets/scan.tiff", componenticons.Image(), "image", i18n.SearchTypeImage()},
		{"assets/icon.ico", componenticons.Image(), "image", i18n.SearchTypeImage()},
		{"assets/photo.heif", componenticons.Image(), "image", i18n.SearchTypeImage()},
		{"README", componenticons.File(), "file", i18n.SearchTypeFile()},
		{"notes/report.pdf", componenticons.File(), "file", i18n.SearchTypeFile()},
	}
	for _, tc := range cases {
		if got := typeGlyph(tc.path); got != tc.glyph {
			t.Errorf("typeGlyph(%q) is not the %s glyph", tc.path, tc.name)
		}
		if got := typeCaption(tc.path); got != tc.caption {
			t.Errorf("typeCaption(%q) = %q, want %q", tc.path, got, tc.caption)
		}
	}
}
