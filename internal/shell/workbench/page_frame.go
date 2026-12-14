package workbench

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/shell/layout"
	"github.com/wheregrassdreams/tarn/internal/ui/band"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// sidebarRowContentInset is where a sidebar row's content ends, measured from
// the panel's trailing edge: the frame's correction + the band pad 4 + the
// row's own 8. It is a function, not a constant, so a change to FrameInsets
// moves the panel's anchor with the rows.
func sidebarRowContentInset() float32 {
	return appearance.FrameInsets().Right + 4 + 8
}

// titleBandHeight is the height of the strip's band when the tabs sit outside
// the card. macOS centres the strip between the window edge and the card, but
// Windows and Linux centre their caption buttons in TitleBarHeight, so the band
// must be that height for the strip and the buttons to share one axis.
func titleBandHeight() float32 {
	// One band on every platform: the strip, the sidebar's top row and the
	// caption buttons share a single 44-DIP centre line, so the window is the
	// same shape on macOS and Windows and the card below keeps its own margin.
	return TabsHeight
}

// The page's chrome numbers keep one owner each: the band and the canvas inset
// are theme tokens, and the seam is layout's page-layer constant. The workbench
// names them because its tests and chrome_host read them in the shell's
// vocabulary; it does not own them.
const (
	// TabsHeight is the global document-tab strip above the editor area. It is
	// the chrome band, and the band's height lives in theme so the sidebar and
	// the shell's bands are built from one number.
	TabsHeight float32 = appearance.ChromeBand
	// CanvasInset is the floating editor card's margin inside the canvas. It
	// lives in theme because the completion picker clamps to the same two
	// numbers; a local copy is how those drift apart.
	CanvasInset float32 = appearance.CanvasInset
	// PaneSeam is the air between the panel and the page: layout.DefaultSeam,
	// the page geometry's one owner. It is a seam, so it is wider than the
	// window's own edge (FrameInsets): an enclosed gap reads larger than the
	// same gap on the window's rim, and halving the two sides keeps the page's
	// left edge from drifting as the panel changes.
	PaneSeam float32 = layout.DefaultSeam
	// CardPageInset is where an editor's page starts inside the canvas column:
	// the seat plus the card's own outline. The overview's page starts at the
	// column itself, so the two page columns differ by exactly this. Both
	// numbers belong to layout and theme; this is the sum, not a third owner.
	CardPageInset = layout.DefaultSeam/2 + appearance.CardBorderWidth
)

// InspectorColumnWidth is layout's open trailing column for a caller that
// composes the host before the window's first frame (the app's sidebar
// config): half the seam, the card, and the frame's own trailing correction.
func InspectorColumnWidth(card float32) float32 {
	return layout.InspectorColumnWidth(card, CanvasInset, PaneSeam, appearance.FrameInsets().Right)
}

// contentPane is the rect the canvas content occupies this frame, in window
// coordinates: layout.Output's pane for the same frame. Features never see the
// previous frame's committed bounds, so a canvas that appears, moves or gives
// up the inspector's column is laid out correctly on its first frame. The
// page's own column inside it is layout.ComputePage's Page (see observeCanvas).
func (l *Composer) contentPane(out layout.Output) ui.Rect {
	return out.PaneArea
}

// canvasScaffold is the chrome one canvas frame shares: the strip row, and the
// row the inspector sheet sits on beside the mode's own body. It exists so a
// mode body states where the strip and the sheet go instead of recomposing the
// band spec, the fill and the sheet's placement at each call site.
type canvasScaffold struct {
	l     *Composer
	frame Frame
	band  band.Frame
	// pane is the content pane the renderers receive: layout.Output.PaneArea.
	pane ui.Rect
	// pageIn is layout.ComputePage's input for this frame, including the page's
	// real origin. pageOut is its build-time output: the mode reads the
	// reveal-free rects (where the card and the strip row start) from it,
	// while the animated trailing edge is recomputed per paint (pageTrailing).
	pageIn  layout.PageInput
	pageOut layout.PageOutput
	// trafficInset is where the native controls end, so the strip clears them
	// while the panel has not reached them.
	trafficInset float32
	trailing     float32
	// stripInBand says the window's title band owns the strip this frame:
	// layout placed it in Output.Tabs and the host draws it. The mode then
	// reserves the band's floor and draws no row of its own.
	stripInBand bool
	// bandFloor is where the band's floor sits in the window: the frame's
	// optical correction plus layout's band height.
	bandFloor float32
}

// pageTrailing is the page's share of the trailing edge this paint: layout's
// PageTrailing for the trailing host's own reveal frame by frame, so the seam
// follows the sheet with no second animated value to keep in step. Flat paper
// and the overview reach the window's rim, and layout is what says so.
func (s canvasScaffold) pageTrailing() style.Attr {
	reveal := s.l.inspectorReveal()
	return style.PaddingRight(func() float32 {
		in := s.pageIn
		in.InspectorReveal = reveal.Get()
		return layout.ComputePage(in).PageTrailing
	})
}

// pageTop is where the page's first row starts inside the canvas column: the
// inset and the card's outline when the page draws the strip itself, zero when
// the window band already supplied that distance.
func (s canvasScaffold) pageTop() float32 {
	if s.pageOut.TabsRow.Empty() {
		// A pane with no room left the row unplaced; keep the line the input
		// states so a degenerate frame still draws the strip where it would.
		if s.pageIn.Flags.Flat {
			return 0
		}
		return s.pageIn.Inset + s.pageIn.Border
	}
	return s.pageOut.TabsRow.Y - s.pageIn.Pane.Y
}

// cardTop is where the floating card starts inside the canvas column: the
// band's floor after the spacer when the window band owns the strip, or the
// canvas inset when the card draws its own strip row.
func (s canvasScaffold) cardTop() float32 {
	if s.pageOut.Card.Empty() {
		// No card fits the pane; the mode still starts on the line its input
		// states instead of subtracting an origin the card does not have.
		if s.pageIn.Flags.TabsInside {
			return s.pageIn.Inset
		}
		return 0
	}
	return s.pageOut.Card.Y - s.pageIn.Pane.Y
}

// cardRing is the card's outer air: the seat on the leading edge, and the
// window's inset plus bottom correction under it. It is read from the page
// output rather than restated; a pane too small to hold a card keeps the ring
// the input states so the degenerate frame still composes the same tree.
func (s canvasScaffold) cardRing() (leading, bottom float32) {
	card := s.pageOut.Card
	if card.Empty() {
		return s.pageIn.Seam / 2, s.pageIn.Inset + s.pageIn.FrameBottom
	}
	return card.X - s.pageIn.Pane.X,
		s.pageIn.Pane.Y + s.pageIn.Pane.H - (card.Y + card.H)
}

// stripSpec is the strip's band whichever constructor places it.
func (s canvasScaffold) stripSpec(background style.Color, horizontal float32) band.Spec {
	return band.Spec{
		Leading: horizontal, Trailing: s.trailing,
		Background: background, Drag: true, Center: true,
	}
}

// fillStrip fills a band with the strip's rows.
func (s canvasScaffold) fillStrip(row ui.Element) {
	row.Style(style.Width(style.Fill)).Children(func() {
		if s.l.ports.RenderTabs != nil {
			s.l.ports.RenderTabs()
			ui.Spacer()
		}
	})
}

// stripRow draws the strip at an explicit top: 0 when another band or the card
// above supplied the distance, or the mode's own line.
func (s canvasScaffold) stripRow(background style.Color, top, horizontal float32) {
	spec := s.stripSpec(background, horizontal)
	spec.Top = top
	s.fillStrip(s.band.Row(spec))
}

// bandSpacer reserves the band's floor in the canvas column when the window's
// band owns the strip. The band itself is drawn by the retained host above the
// content, so the mode only states how much room it takes: the frame's
// correction and layout's band height, the two numbers the host's seat is
// placed by.
func (s canvasScaffold) bandSpacer() {
	ui.Box().Style(style.Height(s.bandFloor), style.NoShrink(true))
}

// underBand places the mode's own content on one row under the band: the band
// is the window's chrome, so the page starts on its floor and the top-right of
// the window stays chrome — draggable, with the toggle's own place. The
// inspector is the trailing sidebar and is composed beside the canvas by the
// composer, not inside this row.
//
// top is the content line the mode starts on — the card's own canvas inset
// while the tabs sit on it, zero once the band is the window's.
func (s canvasScaffold) underBand(top float32, buildBody func()) {
	ui.Row().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0), style.Padding(top, 0, 0, 0)).Children(func() {
		buildBody()
	})
}

// observeCanvas reports the page column after layout: layout.ComputePage's
// Page for the frame that is on screen, in window coordinates. The application
// keeps that rect as its page pane; the renderers themselves receive
// layout.Output's content pane, which is the column the whole canvas occupies.
// The callback runs at paint time, so the rect follows the trailing host's
// reveal on the frame that shows it.
func (s canvasScaffold) observeCanvas(el ui.Element) ui.Element {
	if s.l.ports.PageBounds != nil {
		reveal := s.l.inspectorReveal()
		el.DrawOver(func(_ *ui.Painter, _ ui.Rect) {
			in := s.pageIn
			in.InspectorReveal = reveal.Peek()
			s.l.ports.PageBounds(layout.ComputePage(in).Page)
		})
	}
	return el
}

// pageInput is layout.ComputePage's input for this frame. Pane is the page's
// real origin, not Output.PaneArea: with the strip in the window band the page
// starts on the band's floor, and with the strip docked in the page it starts
// at the window's top, because the card's own inset supplies the distance. The
// box ends where MainArea ends, which is the window's bottom.
func (l *Composer) pageInput(frame Frame, frameBand band.Frame, out layout.Output) layout.PageInput {
	pane := out.PaneArea
	bottom := pane.Y + pane.H
	top := float32(0)
	if out.TabsVisible {
		top = appearance.FrameInsets().Top + out.BandHeight
	}
	return layout.PageInput{
		Pane: ui.Rect{X: pane.X, Y: top, W: pane.W, H: max(bottom-top, 0)},
		Flags: layout.PageFlags{
			TabsInside: !out.TabsVisible,
			Flat:       frame.Main.Flat,
			Home:       frame.Main.Kind == Overview,
		},
		Inset:         CanvasInset,
		Seam:          PaneSeam,
		Border:        appearance.CardBorderWidth,
		TabsHeight:    TabsHeight,
		InspectorCard: frame.InspectorWidth,
		FrameTrailing: frameBand.Right,
		FrameBottom:   frameBand.Bottom,
	}
}

func (l *Composer) renderCanvas(frame Frame, frameBand band.Frame, out layout.Output) {
	if l.ports.RenderCanvas == nil {
		return
	}
	// The canvas is composed in its own scope so the pane it hands the
	// features is the layout output of the frame it composes in, not the
	// output the view was first built with.
	l.followPane(out, func(live layout.Output) {
		l.renderCanvasBody(frame, frameBand, live)
	})
}

// followPane runs build in a scope that follows the window's size: a resize
// reruns it on the frame the size moves, and the geometry is then read afresh
// so the pane build receives is layout.Output's for that same frame. Only the
// size is tracked: a sidebar reveal moves the columns through their own
// bindings and must not remake the feature content beside them.
func (l *Composer) followPane(out layout.Output, build func(layout.Output)) {
	ui.Dynamic(func() {
		live := out
		if c := ui.Current(); c != nil {
			c.Size().Get()
			live = ui.Untrack(func() layout.Output { return l.chrome.Geometry() })
		}
		build(live)
	})
}

func (l *Composer) renderCanvasBody(frame Frame, frameBand band.Frame, out layout.Output) {
	pane := l.contentPane(out)
	// The band's leading inset is layout's: the content clears the native
	// controls while the panel has not reached them, and the panel's own edge
	// owns that space once it has. The strip row and the flat sheet's row read
	// it, so a folded panel and the content beside it cannot disagree about
	// where the lights end.
	trafficInset := max(out.ContentLeading-out.PaneArea.X, 0)
	// The strip's trailing air is the window's one trailing inset: the native
	// controls plus the app's own band slot (the inspector toggle when it
	// stands in the band). The inspector is the trailing column under the band,
	// and the band spans the window above it, so the strip keeps no reserve.
	scaffold := canvasScaffold{
		l: l, frame: frame, band: frameBand, pane: pane,
		pageIn:       l.pageInput(frame, frameBand, out),
		trafficInset: trafficInset,
		trailing:     out.Trailing,
		stripInBand:  out.TabsVisible,
		bandFloor:    appearance.FrameInsets().Top + out.BandHeight,
	}
	// The mode's build-time page geometry: the rects the flow needs (where the
	// card and the mode's own strip row start). The trailing edge and the
	// reported page column are recomputed per paint, because the inspector's
	// reveal moves without a rebuild.
	scaffold.pageOut = layout.ComputePage(scaffold.pageIn)
	switch {
	case frame.Main.Kind == Overview:
		l.renderHomeCanvas(scaffold)
	case frame.Main.Flat:
		l.renderFlatCanvas(scaffold)
	default:
		l.renderCardCanvas(scaffold)
	}
}

// renderHomeCanvas builds the collection overview's body on the frame's band.
func (l *Composer) renderHomeCanvas(s canvasScaffold) {
	frame := s.frame
	pane := s.pane
	home := ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0))
	home.Children(func() {
		// The overview draws the editor's own strip line, so a click that
		// swaps an overview for a note never moves the tabs: with the tabs in
		// the window band the band itself is that line; otherwise the page's
		// row sits at layout's TabsRow line (the canvas top in the flat style,
		// below the canvas inset and the card's outline otherwise). Centring a
		// shorter band instead stepped every pill when the two surfaces
		// swapped.
		if s.stripInBand {
			s.bandSpacer()
		} else {
			top := s.pageTop()
			s.stripRow(style.Color{}, top, s.trafficInset+top)
		}
		s.underBand(0, func() {
			s.observeCanvas(ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0), s.pageTrailing())).Children(func() {
				l.ports.RenderCanvas(pane, frame.Main)
			})
		})
	})
}

// renderFlatCanvas builds the flat page's body on the frame's band.
func (l *Composer) renderFlatCanvas(s canvasScaffold) {
	frame := s.frame
	pane := s.pane
	theme := currentTheme()
	frameBand := s.band
	if !s.stripInBand {
		// Tabs on the editor paper: the whole canvas is one continuous
		// sheet. The tab row must live *inside* the paper column, not
		// above it, or the window background shows as a grey band.
		outer := ui.Column().Key("shell-editor-canvas").Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0))
		outer.Children(func() {
			s.underBand(0, func() {
				ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0), s.pageTrailing()).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip), style.Background(appearance.Paper(theme.Dark))).Children(func() {
						frameBand.Row(band.Spec{Leading: s.trafficInset + CanvasInset, Trailing: s.trailing}).Children(func() {
							if l.ports.RenderTabs != nil {
								l.ports.RenderTabs()
								ui.Spacer()
							}
						})
						s.observeCanvas(ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0))).Children(func() {
							l.ports.RenderCanvas(pane, frame.Main)
						})
					})
				})
			})
		})
		return
	}
	// Browser-like strip above a flush editor. The window's band owns the
	// strip here, so the canvas reserves its floor and the host paints it. The
	// document header is the main area's first in-flow row, drawn by the
	// canvas body, so this layer adds no row of its own.
	outer := ui.Column().Key("shell-editor-canvas").Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0))
	outer.Children(func() {
		s.bandSpacer()
		s.underBand(0, func() {
			paper := ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0), s.pageTrailing(), style.Overflow(style.Clip), style.Background(appearance.Paper(theme.Dark)))
			if l.ports.DrawEditorJoin != nil {
				l.ports.DrawEditorJoin(paper, 0, appearance.Paper(theme.Dark), 0)
			}
			paper.Children(func() {
				s.observeCanvas(ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0))).Children(func() {
					l.ports.RenderCanvas(pane, frame.Main)
				})
			})
		})
	})
}

// renderCardCanvas builds the floating card page's body on the frame's band.
func (l *Composer) renderCardCanvas(s canvasScaffold) {
	frame := s.frame
	pane := s.pane
	theme := currentTheme()
	frameBand := s.band
	leading, bottom := s.cardRing()
	// Card band. Tabs can sit inside the card or on the canvas above it.
	ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0)).Children(func() {
		if s.stripInBand {
			// The window's band owns the strip: the canvas reserves its floor
			// and the retained host paints the strip at layout's Tabs rect.
			// The one deliberate zero: the card takes no top inset of its own
			// here. The band above already ends on the frame's floor, so the
			// card starts on that same line and the sidebar's identity row and
			// the document header meet as one seam across the window.
			s.bandSpacer()
		}
		// The seam between the panel and the page is its own measure, not the
		// sum of two unrelated insets: each side gives half of PaneSeam, so the
		// seam stays what it was defined as when either side's padding changes
		// for another reason. The card's outer edge takes the frame's
		// correction once, through layout's PageOutput, on the right and
		// bottom.
		s.underBand(s.cardTop(), func() {
			ui.Row().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0),
				s.pageTrailing(), style.PaddingBottom(bottom), style.PaddingLeft(leading)).Children(func() {
				// The card itself does not clip: the join paints on its
				// background, under the content, and a card that clipped would
				// paint its own outline over that join at the end. The content
				// keeps the same rounded box through an inner clip, inset by the
				// outline's width.
				card := appearance.DressCard(ui.Column().Key("shell-editor-card").Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(appearance.CardRadius)), theme.Dark)
				// The join's open stroke and the card's outline are one line, so
				// both take PaperBorder. Only the top span is skipped; the join
				// strokes it with the tab's sides.
				card.Style(style.BorderColor(appearance.PaperBorder(theme.Dark)))
				if l.ports.DrawEditorJoin != nil {
					l.ports.DrawEditorJoin(card, appearance.CardBorderWidth, appearance.Paper(theme.Dark), appearance.CardRadius)
				}
				card.Children(func() {
					content := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip), style.Radius(appearance.ConcentricRadius(appearance.CardRadius, appearance.CardBorderWidth)))
					content.Children(func() {
						if !s.stripInBand {
							frameBand.Row(band.Spec{Leading: s.trafficInset, Trailing: s.trailing, Drag: true}).Children(func() {
								if l.ports.RenderTabs != nil {
									l.ports.RenderTabs()
									ui.Spacer()
								}
							})
						}
						s.observeCanvas(ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0))).Children(func() {
							l.ports.RenderCanvas(pane, frame.Main)
						})
					})
				})
			})
		})
	})
}
