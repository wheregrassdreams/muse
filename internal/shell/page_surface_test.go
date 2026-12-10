package shell

// The page surface is one value: the chrome dresses it and the content
// switches on it. These tests are the audit's acceptance table made
// executable: an editor (including the no-vault blank note and an image) is
// always a card; the collection overview is always cardless; and the two
// halves of a frame never compute different answers.

import (
	"image"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/i18n"
	shellui "github.com/wheregrassdreams/tarn/internal/shell/workbench"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// pageSurfaceRender draws a state at 2x and returns the tester and its image.
func pageSurfaceRender(t *testing.T, a *App, dark bool) (*ui.Tester, *image.RGBA) {
	t.Helper()
	if dark {
		a.setThemeMode(themeDark)
	} else {
		a.setThemeMode(themeLight)
	}
	tt := ui.NewTesterWith(a.View, 1400, 900, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.SetScale(2)
	tt.SetFocused(false)
	tt.SetDark(dark)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	img := tt.Image()
	if img == nil {
		t.Fatal("the tester drew no image")
	}
	return tt, img
}

// pageCardCorner is the card's outer top-left in DIPs: the page starts one
// outline inside the card, and the card's own tab row sits above the page.
func pageCardCorner(a *App) (x, y float32) {
	return a.panelState.paneRect.X - theme.CardBorderWidth, a.panelState.paneRect.Y - shellui.TabsHeight - theme.CardBorderWidth
}

func assertPageIsACard(t *testing.T, a *App, img *image.RGBA) {
	t.Helper()
	p := a.panelState.paneRect
	if p.W <= 0 || p.H <= 0 {
		t.Fatalf("no page pane was laid out: %+v", p)
	}
	if got := pageSurfacePixel(img, p.X+p.W/2, p.Y+p.H/2); got.A < 250 {
		t.Fatalf("page centre is translucent (%v); the card's paper is missing", got)
	}
	cardX, cardY := pageCardCorner(a)
	edge := pageSurfacePixel(img, cardX, cardY+100)
	outside := pageSurfacePixel(img, cardX-1, cardY+100)
	paper := pageSurfacePixel(img, p.X+2, p.Y+100)
	if edge.A < 250 {
		t.Fatalf("page edge is translucent (%v); the 1 DIP PaperBorder is missing", edge)
	}
	if outside.A >= 250 {
		t.Fatalf("the material outside the card is opaque (%v); the card has no seat", outside)
	}
	if edge == paper {
		t.Fatalf("the page edge (%v) is the paper itself; no outline was drawn", edge)
	}
	// Radius 12, pinned by the curve rather than by "it looks round": at two
	// DIP down, the background starts about 5.4 DIP in. So four DIP in is
	// still material (a radius of 8 would have filled it), six DIP in is
	// painted, and eight DIP in is paper.
	if got := pageSurfacePixel(img, cardX+1, cardY+1); got.A >= 250 {
		t.Fatalf("card corner is opaque (%v); the 12 DIP radius is missing", got)
	}
	if got := pageSurfacePixel(img, cardX+4, cardY+2); got.A >= 250 {
		t.Fatalf("four DIP in at two DIP down is opaque (%v); that is a radius of 8, not 12", got)
	}
	if got := pageSurfacePixel(img, cardX+6, cardY+2); got.A < 250 {
		t.Fatalf("six DIP in at two DIP down is translucent (%v); the 12 DIP corner is not painted", got)
	}
	if got := pageSurfacePixel(img, cardX+8, cardY+8); got.A < 250 {
		t.Fatalf("eight DIP inside the corner is translucent (%v); the card is not there", got)
	}
}

func assertPageIsCanvas(t *testing.T, a *App, img *image.RGBA) {
	t.Helper()
	p := a.panelState.paneRect
	if p.W <= 0 || p.H <= 0 {
		t.Fatalf("no page pane was laid out: %+v", p)
	}
	if got := pageSurfacePixel(img, p.X+p.W/2, p.Y+p.H/2); got.A >= 250 {
		t.Fatalf("page centre is opaque (%v); the overview canvas grew a card", got)
	}
	// One DIP left of the page is the window material for the canvas kind, not
	// the card's outline.
	if got := pageSurfacePixel(img, p.X-1, p.Y+100); got.A >= 250 {
		t.Fatalf("page edge is opaque (%v); the overview canvas grew a card outline", got)
	}
}

// TestNoVaultEditorIsACard is acceptance (a): a window with no vault draws its
// blank untitled note on paper, with the 1 DIP outline, the seat and radius 12.
func TestNoVaultEditorIsACard(t *testing.T) {
	for _, dark := range []bool{true, false} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			a := pageSurfaceState(t, "no-vault")
			if got := a.pageSurface(nil); got.Kind != shellui.PageEditor {
				t.Fatalf("no vault page = %+v, want an editor page", got)
			}
			_, img := pageSurfaceRender(t, a, dark)
			assertPageIsACard(t, a, img)
		})
	}
}

// TestOverviewCanvasStaysCardless is acceptance (b): the design that made the
// overview cardless is untouched.
func TestOverviewCanvasStaysCardless(t *testing.T) {
	for _, dark := range []bool{true, false} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			a := pageSurfaceState(t, "vault-collection")
			if got := a.pageSurface(nil); got.Kind != shellui.PageHome {
				t.Fatalf("overview page = %+v, want the home canvas", got)
			}
			tt, img := pageSurfaceRender(t, a, dark)
			if !tt.HasText("Alpha") {
				t.Fatalf("the overview is not on screen; texts=%q", tt.Texts())
			}
			assertPageIsCanvas(t, a, img)
		})
	}
}

// TestImageOnACollectionKeepsItsCard is acceptance (c): clicking a collection
// while an image is showing once left the viewer full-bleed on the home
// canvas. The image is content, so the page stays an editor page.
func TestImageOnACollectionKeepsItsCard(t *testing.T) {
	a := pageSurfaceState(t, "image-open-collection")
	if !a.home.visible {
		t.Fatal("the fixture did not land on a collection")
	}
	if !a.imageDocumentOpen() {
		t.Fatal("the image document closed when the collection was selected")
	}
	if got := a.pageSurface(nil); got.Kind != shellui.PageEditor {
		t.Fatalf("image + collection page = %+v, want an editor page", got)
	}
	_, img := pageSurfaceRender(t, a, true)
	assertPageIsACard(t, a, img)
}

// TestChromeAndContentAgreeOnEveryPageSurface is acceptance (d): for every
// row of the audit's state table, the frame the chrome draws and the page the
// canvas draws are the same value, and that value is the expected kind. The
// value is passed, not recomputed, so a second predicate cannot drift back in;
// the pixel check fails if the content ever stops matching the kind.
func TestChromeAndContentAgreeOnEveryPageSurface(t *testing.T) {
	for _, tc := range []struct {
		state string
		kind  shellui.PageKind
	}{
		{"no-vault", shellui.PageEditor},
		{"vault-no-collection", shellui.PageHome},
		{"vault-empty-collection", shellui.PageHome},
		{"vault-collection", shellui.PageHome},
		{"note-open", shellui.PageEditor},
		{"image-open", shellui.PageEditor},
		{"last-tab-closed", shellui.PageHome},
		{"last-tab-closed-no-vault", shellui.PageEditor},
		{"image-open-collection", shellui.PageEditor},
	} {
		tc := tc
		t.Run(tc.state, func(t *testing.T) {
			a := pageSurfaceState(t, tc.state)
			_, img := pageSurfaceRender(t, a, true)
			frame := a.workbenchFrame(nil)
			if frame.Page.Kind != tc.kind {
				t.Fatalf("chrome page = %+v, want kind %v", frame.Page, tc.kind)
			}
			if frame.Page.Flat {
				t.Fatalf("chrome page = %+v, want the card style (the fixture is not flat)", frame.Page)
			}
			if a.panelState.drawnPage != frame.Page {
				t.Fatalf("chrome page = %+v, content page = %+v", frame.Page, a.panelState.drawnPage)
			}
			if tc.kind == shellui.PageEditor {
				assertPageIsACard(t, a, img)
			} else {
				assertPageIsCanvas(t, a, img)
			}
		})
	}
}

// TestThePageColumnKeepsTheChromeOnOneLine is the geometry half of the audit:
// the card's page starts one seat plus one outline inside the canvas column
// (5 DIP), but the strip and the document header add the same 12 DIP chrome
// inset to the page, so their ink stays on one column. The 5 DIP is the paper
// being set into the canvas, not a constant sprinkled on the no-vault branch.
func TestThePageColumnKeepsTheChromeOnOneLine(t *testing.T) {
	a, root := pageSurfaceVault(t, "page-column", map[string]string{
		// The tab title is the note's heading, so it is not also the sidebar
		// row's filename and Find can name the pill unambiguously.
		"Pill.md": "# Tab Alpha\n\nA note.\n",
	})
	// One panel width for every frame here, so the only x difference is the
	// page's own inset.
	a.panelState.panelWidth, a.panelState.panelW, a.panelState.panelFitted = 268, 268, true
	tt := ui.NewTesterWith(a.View, 1400, 900, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.Frame()
	tt.Frame()
	homePane := a.panelState.paneRect

	a.openNoteInTab(filepath.Join(root, "Pill.md"))
	tt.Frame()
	tt.Frame()
	cardPane := a.panelState.paneRect
	tab, ok := tt.Find("Tab Alpha")
	if !ok {
		t.Fatalf("no tab pill; texts=%q", tt.Texts())
	}
	back, ok := tt.Find(i18n.ToolbarBack())
	if !ok {
		t.Fatalf("no document header; texts=%q", tt.Texts())
	}
	// The document header's first control and the active pill both stand on
	// the page + the 12 DIP chrome inset. That is the card's column before
	// this change, and it must stay it.
	if back.X != tab.X {
		t.Fatalf("header back at %.1f, tab pill at %.1f; they must share one column", back.X, tab.X)
	}
	if got, want := back.X, cardPane.X+12; got != want {
		t.Fatalf("header back at %.1f, want the page column (%.1f) + 12 = %.1f", got, cardPane.X, want)
	}
	// The two page columns differ exactly by the card's seat and outline. That
	// is the paper being set into the canvas, not a fudge on the no-vault path.
	if got, want := cardPane.X-homePane.X, shellui.CardPageInset; got != want {
		t.Fatalf("card page x = %.1f, canvas page x = %.1f, difference %.1f, want %.1f (half the seam + the outline)",
			cardPane.X, homePane.X, got, want)
	}
	if cardPane.X <= homePane.X {
		t.Fatalf("the card page must be inset inside the canvas column: card %.1f, canvas %.1f", cardPane.X, homePane.X)
	}

	// The no-vault blank note is the same editor page column as a note, at the
	// same panel width: it inherits the card's column instead of the home
	// canvas's plus a correction.
	blank := pageSurfaceState(t, "no-vault")
	blank.panelState.panelWidth, blank.panelState.panelW, blank.panelState.panelFitted = 268, 268, true
	pageSurfaceRender(t, blank, true)
	if blank.panelState.paneRect.X != cardPane.X {
		t.Fatalf("no-vault page x = %.1f, note page x = %.1f; both are editor pages and must share the column",
			blank.panelState.paneRect.X, cardPane.X)
	}
}

// TestFlatIsADressingNotAKind keeps the flat editor style intact: the kind is
// still the editor, and the overview keeps its own kind while wearing the same
// dressing.
func TestFlatIsADressingNotAKind(t *testing.T) {
	noVault := pageSurfaceState(t, "no-vault")
	noVault.panelState.flat = true
	if got := noVault.pageSurface(nil); got.Kind != shellui.PageEditor || !got.Flat {
		t.Fatalf("flat no-vault page = %+v, want editor + flat", got)
	}
	overview := pageSurfaceState(t, "vault-collection")
	overview.panelState.flat = true
	if got := overview.pageSurface(nil); got.Kind != shellui.PageHome || !got.Flat {
		t.Fatalf("flat overview page = %+v, want home + flat", got)
	}
}
