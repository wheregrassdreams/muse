package nativeui

import (
	"time"

	"github.com/egoist/mygo/ui"

	"muse/nativeui/workbench/framework/paperflight"
	shellui "muse/nativeui/workbench/framework/shell"
	"muse/theme"
)

// homeReveal is the app's memory of the one collection card unfolding into the
// note page it opened.
//
// It is presentation only. The click has already opened the tab, moved the
// focus and recorded the navigation before this starts; nothing here gates any
// of that. The state is derived away on the next frame as soon as the window no
// longer shows the note it belongs to, which is the whole interruption policy:
// the animation can only ever describe the document that is actually on screen.
type homeReveal struct {
	flight   paperflight.Flight
	document string
	// homePane is where the overview was laid out when the card was clicked.
	// The overview recedes from there, so it starts from exactly the frame the
	// reader clicked instead of re-measuring a page that is no longer built.
	homePane ui.Rect
}

// revealFrame is the transition as one frame reads it: the timeline's sample,
// where the sheet lands, and the overview's last place.
type revealFrame struct {
	paperflight.Frame
	target   paperflight.Target
	homePane ui.Rect
}

// homeRevealEnabled draws the transition at all. The house keeps it off for a
// desktop that asked for less motion, which is the whole fallback: the note
// opens on the click either way, so leaving the sheet out is all there is to
// do.
func (a *App) homeRevealEnabled(c *ui.Context) bool {
	return a != nil && c != nil && !c.Preferences().ReduceMotion
}

// beginHomeReveal starts the transition for the note a card opened. The tab and
// the document are already open by the time this runs; a state that does not
// match, or a window that asked for less motion, leaves the plain note page.
func (a *App) beginHomeReveal(c *ui.Context, document string, anchor ui.Rect, radius float32, homePane ui.Rect) {
	if a == nil || c == nil || document == "" {
		return
	}
	// A card that never had a committed rect (a view embedding without a
	// window, a build the click outran) opens the note with no animation.
	if anchor.W <= 2 || anchor.H <= 2 || homePane.W <= 2 || homePane.H <= 2 {
		return
	}
	if !a.homeRevealEnabled(c) || a.homeVisible || !sameDocumentPath(a.documentPath(), document) {
		return
	}
	// A second press on the same card before the frame that takes the
	// overview away is the same open, not a new one: keep the sheet that is
	// already flying rather than restarting it under the pointer.
	if !a.reveal.flight.Start.IsZero() && a.reveal.document == document {
		return
	}
	if _, ok := a.homeRevealTarget(c); !ok {
		return
	}
	a.reveal = homeReveal{
		flight:   paperflight.Begin(c.Now(), paperflight.Anchor{Rect: anchor, Radius: radius}),
		document: document,
		homePane: homePane,
	}
	a.revealNow = revealFrame{}
	a.revealNoteDraws = 0
}

// advanceHomeReveal samples the transition before the window is built. It is
// the only place the state is dropped, so an interruption (another tab, Home,
// a resize into nowhere) costs exactly one frame and leaves no overlay behind.
func (a *App) advanceHomeReveal(c *ui.Context) {
	a.revealNow = revealFrame{}
	if a == nil || a.reveal.flight.Start.IsZero() {
		return
	}
	// The transition belongs to the document it opened and to the overview
	// canvas. Anything else that becomes the window's subject first — Home,
	// another note, a torn-out window, a reduced-motion change — retires it
	// before a single frame of it is drawn.
	if a.homeVisible || !a.homeRevealEnabled(c) || !sameDocumentPath(a.documentPath(), a.reveal.document) {
		a.reveal = homeReveal{}
		return
	}
	target, ok := a.homeRevealTarget(c)
	if !ok {
		a.reveal = homeReveal{}
		return
	}
	frame, live := a.reveal.flight.At(c.Now(), target)
	if !live {
		a.reveal = homeReveal{}
		return
	}
	a.revealNow = revealFrame{Frame: frame, target: target, homePane: a.reveal.homePane}
	// The flight is sampled from the clock, not stepped: a missed frame moves
	// the sheet further instead of slowing the move down.
	c.After(16 * time.Millisecond)
}

// homeRevealTarget is where the sheet lands this frame, measured from the
// window and the sidebar's visible width rather than from the stale canvas
// pane: a window resize or a panel sliding open mid-flight retargets the sheet
// on the very frame it happens.
func (a *App) homeRevealTarget(c *ui.Context) (paperflight.Target, bool) {
	if a == nil || c == nil {
		return paperflight.Target{}, false
	}
	width, height := c.Size()
	if width <= 1 || height <= 1 {
		return paperflight.Target{}, false
	}
	left := min(max(a.panelW, 0), width)
	content := ui.Rect{X: left, W: width - left, H: height}
	return revealTarget(content, a.flat, !a.tabsInside)
}

// revealTarget turns the canvas' content rect into the paper the sheet lands
// on. The tab strip is never covered: in card mode the sheet stops below the
// band inside the card, and in flat mode below the band the strip owns. The
// band is then tinted by the shell with the sheet's progress, so the page's
// paper arrives exactly when the sheet does.
func revealTarget(content ui.Rect, flat, tabsOutside bool) (paperflight.Target, bool) {
	paper, radius := shellui.CanvasPaper(content, flat, tabsOutside)
	if paper.W <= 2 || paper.H <= 2 {
		return paperflight.Target{}, false
	}
	sheet := paper
	corners := [4]float32{radius, radius, radius, radius}
	switch {
	case !flat && !tabsOutside:
		// The strip is inside the card: the page it can be seen on starts
		// under the band, past the card's own 1 DIP hairline.
		trim := 1 + shellui.TabsHeight
		sheet = ui.Rect{X: sheet.X, Y: sheet.Y + trim, W: sheet.W, H: sheet.H - trim}
		corners = [4]float32{0, 0, radius, radius}
	case flat && !tabsOutside:
		// The strip sits on the flush page; the sheet is the page below it.
		sheet = ui.Rect{X: sheet.X, Y: sheet.Y + shellui.TabsHeight, W: sheet.W, H: sheet.H - shellui.TabsHeight}
		corners = [4]float32{}
	case flat && tabsOutside:
		// The chrome strip is above the paper and the document's header row
		// is chrome on it: the sheet is the page under both, and their bands
		// take the paper as it arrives.
		trim := shellui.TabsHeight
		sheet = ui.Rect{X: sheet.X, Y: sheet.Y + trim, W: sheet.W, H: sheet.H - trim}
		corners = [4]float32{}
	}
	if sheet.W <= 2 || sheet.H <= 2 {
		return paperflight.Target{}, false
	}
	target := paperflight.Target{Rect: sheet, Radius: corners}
	// The page is the canvas' own rect: the card paper less its 1 DIP
	// hairline, or the flush page exactly. Mapping the note's layout to it and
	// reaching it exactly is what makes the landing frame the ordinary page.
	switch {
	case !flat && tabsOutside:
		target.Page = ui.Rect{X: sheet.X + 1, Y: sheet.Y + 1, W: sheet.W - 2, H: sheet.H - 2}
	case !flat:
		// The sheet starts under the band, where the card has no top hairline:
		// only the left, right and bottom borders cut into the canvas.
		target.Page = ui.Rect{X: sheet.X + 1, Y: sheet.Y, W: sheet.W - 2, H: sheet.H - 1}
	default:
		target.Page = sheet
	}
	if target.Page.W <= 2 || target.Page.H <= 2 {
		return paperflight.Target{}, false
	}
	return target, true
}

// renderCanvasNote draws the window's note: as the flying sheet while a home
// card is still expanding, and as the plain workspace in every other frame.
func (a *App) renderCanvasNote(c *ui.Context, session *windowSession) {
	if session == nil && a.revealNow.Live && a.revealNow.Bare {
		a.renderFlightCanvas(c, session)
		return
	}
	a.renderWorkspace(c, session)
}

// renderFlightCanvas draws the flying sheet inside the canvas, under the
// workspace: the paper first, then the real note page scaled onto it. The
// note is laid out once, at the page's own size, and only its paint is
// transformed, so nothing is reshaped and the ink is on the paper from the
// first frame. The overview still recedes above it, in the overlay.
func (a *App) renderFlightCanvas(c *ui.Context, session *windowSession) {
	frame := a.revealNow
	if session != nil || !frame.Live || !frame.Bare {
		a.renderWorkspace(c, session)
		return
	}
	// The shell has settled the sidebar's width by now, so the sheet aims at
	// the page the canvas was actually laid out in. The note's page rect is
	// also the origin of the canvas' own coordinate space.
	target, ok := a.homeRevealTarget(c)
	if !ok {
		a.renderWorkspace(c, session)
		return
	}
	progress := frame.Progress
	sheet, radii := paperflight.SheetAt(a.reveal.flight.Anchor, target, progress)
	content := paperflight.ContentAt(a.reveal.flight.Anchor, target.Page, progress)
	// The spring never quite reaches 1. Once the paper and the note are
	// within two DIPs of the page, draw them on it exactly, so the last frame
	// of the flight and the page after the hand-off are the same geometry.
	if rectDelta(sheet, target.Rect) < 2 && rectDelta(content, target.Page) < 2 {
		progress = 1
		sheet, radii = paperflight.SheetAt(a.reveal.flight.Anchor, target, progress)
		content = paperflight.ContentAt(a.reveal.flight.Anchor, target.Page, progress)
	}
	a.revealNow.Sheet, a.revealNow.Radius, a.revealNow.Content = sheet, radii, content
	a.revealNow.target = target
	page := target.Page
	dark := c.Theme().Dark

	// The paper, under the ink. A flush page casts and draws no edge, so in
	// flat mode the sheet gives both up over its last stretch.
	edge := float32(1)
	if a.flat {
		edge = sheetEdgeAt(progress)
	}
	paperEl := ui.Box(c).Absolute().
		Left(sheet.X - page.X).Top(sheet.Y - page.Y).
		Width(sheet.W).Height(sheet.H).
		Background(theme.Paper(dark))
	if edge > 0 {
		paperEl = paperEl.Border(1, theme.CardBorder(dark).Alpha(edge))
		paperEl = theme.CardShadows(paperEl, dark, edge)
	}
	_ = paperEl.Radius(radii[0], radii[1], radii[2], radii[3]).
		Opacity(frame.SheetAlpha).IgnoreInput(true)

	// And the note's page, mapped from its own layout onto the content rect.
	// The clip is the content rect the scale produces, so the miniature never
	// spills outside the paper.
	sx := content.W / page.W
	sy := content.H / page.H
	a.revealNoteDraws++
	ui.Box(c).Absolute().
		Left(content.X-page.X).Top(content.Y-page.Y).
		Width(page.W).Height(page.H).
		TransformOrigin(0, 0).Scale(sx, sy).Clip().
		Opacity(frame.ContentAlpha).Children(func() {
		ui.Column(c).Width(page.W).Height(page.H).Children(func() {
			a.renderWorkspace(c, session)
		})
	})
}

// renderHomeReveal draws the overview receding over the note canvas. The
// sheet and its ink are in the canvas below, so the overview is drawn after
// them: its transparent page lets the growing sheet show through, and its own
// cards stay above until they fade.
func (a *App) renderHomeReveal(c *ui.Context) {
	frame := a.revealNow
	if a == nil || c == nil || !frame.Live || frame.HomeAlpha <= 0.002 || frame.homePane.W <= 0 {
		return
	}
	pane := frame.homePane
	ui.Box(c).Absolute().Left(pane.X).Top(pane.Y).Size(pane.W, pane.H).
		Opacity(frame.HomeAlpha).
		Scale(frame.HomeScale, frame.HomeScale).TransformOrigin(0.5, 0.5).
		IgnoreInput(true).Children(func() {
		// The overview is still the live view model, so the outgoing page is
		// redrawn from the same cached grid the click was aimed at: no
		// snapshot to allocate and no stale copy to drift.
		a.renderCollectionHome(c, pane)
	})
}

// rectDelta is the largest distance between two rects' edges, in DIPs.
func rectDelta(a, b ui.Rect) float32 {
	return max(max(absF(a.X-b.X), absF(a.Y-b.Y)), max(absF(a.W-b.W), absF(a.H-b.H)))
}

func absF(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// sheetEdgeAt is how much of the card's hairline and shadow the sheet still
// wears at progress: everything until the sheet is nearly the page, then none.
func sheetEdgeAt(progress float32) float32 {
	const from = 0.82
	if progress <= from {
		return 1
	}
	return 1 - ui.EaseInOut(min((progress-from)/(1-from), 1))
}
