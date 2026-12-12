package peek

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	"github.com/wheregrassdreams/tarn/internal/ui/icons"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll/wheelscope"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/grip"
)

const (
	// expandButton is the affordance's field: a 28 DIP square, the size the
	// sidebar's small controls use, on the app's 4 DIP grid. The glyph sits
	// centred in it, so the field is the hit box and the visual box at once.
	expandButton = 28
	// expandIcon is the mark inside the field. Lucide's fullscreen ink spans
	// two thirds of its 24-unit box, so 16 DIP reads at the weight of the
	// sidebar's 16 DIP glyphs rather than looking small inside 28.
	expandIcon = 16
	// expandRadius is the app's control radius: the sidebar's 32 DIP action
	// rows use 12. The bar's 16 at 36 is rounder still, and would make a 28
	// field read as a capsule on a card.
	expandRadius = 12
	// expandHoverInk is the pointer's ink for the glyph. At rest the mark is
	// the sidebar action ink (white 60% dark / black 66% light); under the
	// pointer it lifts to the text ink at 85%, as the panel toggle does.
	expandHoverInk float32 = 0.85
	// scrollbarLane is the width of the scrollbar's lane at the card's right
	// edge. The bar is 6 DIP of thumb inside a 12 DIP track, painted flush
	// after the card's own inset, so the field has to end before the
	// outermost 12 DIP or it sits under the track.
	scrollbarLane = 12
	// expandLaneGutter is the air the field keeps past that lane when a
	// card's own pad is narrower than the lane, so the two never touch.
	expandLaneGutter = 4
)

// Render draws one card: its surface, a content viewport that clips (and
// scrolls when asked) in the card's small padding, and the reading padding
// around the eyebrow, title, body and footer.
func Render(m ViewModel) ui.Element {
	c := ui.Current()
	card, _, padY := m.pads()
	padBottom := padY
	geom := m.Geometry
	if geom == nil {
		geom = &Geometry{}
	}
	viewportMax := m.viewportMax()
	fixed := m.Height > 0 || m.AspectRatio > 0

	// The body is bounded only when the card cannot scroll: a scrollable
	// card draws the whole note and lets the viewport clip it, while a
	// clipped card shapes exactly the lines that can show.
	bodyLimit := float32(0)
	if !m.Scroll.Enabled {
		bound := viewportMax
		if m.Height > 0 {
			bound = max(m.Height-2*card, 0)
		}
		if bound > 0 {
			bodyLimit = max(bound-padY-padBottom, 0)
		}
	}
	metrics := m.metrics(bodyLimit)
	ramp := m.ramp(metrics)
	chrome := chromeHeight(m, metrics)
	if bodyLimit > chrome {
		bodyLimit -= chrome
	} else if bodyLimit > 0 {
		bodyLimit = 0
	}
	// The image cap is a share of MaxHeight, never of what is left, so the
	// estimate and the drawing agree on a picture's box.
	metrics.ImageMaxHeight = m.imageCap()

	offset, maxOffset, progress, moved := m.syncScroll(geom, viewportMax)
	if moved && m.Dispatch != nil {
		m.Dispatch(Action{Kind: Scrolled, Offset: offset, Max: maxOffset, Progress: progress})
		m.Dispatch(Action{Kind: Visible, Blocks: m.visibleBlocks(geom, offset, viewportMax), Progress: progress})
	}

	cardEl := m.surface()
	if m.Height > 0 {
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		cardEl = cardEl.Height(m.Height)
	} else if m.AspectRatio > 0 {
		// TODO(mygo 1.0): .AspectRatio is an attribute now: put s.AspectRatio(…) in the element's Style, given a signal or a function of the state
		cardEl = cardEl.AspectRatio(m.AspectRatio)
	}
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	cardEl = cardEl.Bind(&geom.Card)
	if m.OnClick != nil {
		label := m.Label
		if label == "" {
			label = m.Title
		}
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		cardEl = cardEl.Role(ui.RoleButton).Label(label).Cursor(s.CursorPointer).OnClick(m.OnClick)
		// The pose is the card's press language. Hover raises it a step and
		// into the floating stack (see surface); a held press squeezes it
		// into the page by the tab pill's own depth — a wash of selected
		// tint would say "chosen", and a card under the pointer is not one.
		// AnimatePose runs the raise on the compositor and steps aside for
		// ReduceMotion, as every pose in the app does.
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		if m.Surface.Lift {
			pose := s.Transform{}
			// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if cardEl.Pressed() {
				pose = s.Transform{Scale: 1 - theme.PressDepth}
			} else if cardEl.Hovered() {
				pose = s.Transform{Y: -theme.LiftRise, Scale: theme.LiftScale}
			}
			motion := grip.LiftMotion
			// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
			if cardEl.Pressed() {
				motion = grip.PressMotion
			}
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			// TODO(mygo 1.0): a transform's origin is an attribute in 1.0 (s.Origin(x, y), fractions of the box, its center when not set)
			cardEl = cardEl.TransformOrigin(0.5, 0.5).AnimatePose(pose, motion)
		} else if m.Surface.Paper && cardEl.Pressed() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			cardEl = cardEl.Background(theme.SidebarSelected(m.Dark).Over(theme.Paper(m.Dark)))
		}
	}
	m.bindKeys(cardEl, viewportMax)

	overflow := m.overflowing(metrics, bodyLimit)
	if m.Scroll.EdgeFade > 0 && m.Scroll.Enabled {
		overflow = m.scrolledOverflow(geom, offset, viewportMax)
	}

	var body ui.Element
	cardEl.Children(func() {
		viewport := ui.Box().Style(s.Width(s.Fill), s.MinHeight(0))
		if fixed {
			// TODO(mygo 1.0): .FillHeight is an attribute now: put s.Height(s.Fill) in the element's Style, given a signal or a function of the state
			viewport = viewport.FillHeight()
		}
		// A pinned scrolling card leaves clipping to its scroll container,
		// which clips the note itself: clipping here as well would cut the
		// bar's edge in the card's gutter.
		viewport = viewport.Bind(&geom.Viewport)
		if m.Scroll.Enabled {
			if !fixed {
				// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
				viewport = viewport.Clip()
			}
		} else {
			// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
			viewport = viewport.Clip().IgnoreInput(true)
		}
		viewport.Children(func() {
			if m.Scroll.Enabled {
				// The inset belongs to the scrollbar's gutter: a card that
				// draws no bar must not reserve the band, or its text ends up
				// with more room on the right than on the left.
				barInset := float32(0)
				if m.Scroll.Scrollbar {
					barInset = -m.viewportInset()
				}
				// The bar belongs to the wheel, not to the pointer: it shows
				// while the viewport's offset is moving and fades one window
				// later. Without the host's indicator the card draws none.
				showBar := false
				if m.Scroll.Scrollbar && m.Scroll.Indicator != nil {
					showBar = m.Scroll.Indicator.Visible(c.Now(), 0, offset)
					if showBar {
						// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
						c.After(m.Scroll.Indicator.Remaining(c.Now()))
					}
				}
				scroller := ui.ScrollView().Style(s.Width(s.Fill)).Scrollbars(showBar).
					ScrollbarInsets(s.Pad(0, barInset, 0, 0))
				body = scroller
				if fixed {
					// TODO(mygo 1.0): .FillHeight is an attribute now: put s.Height(s.Fill) in the element's Style, given a signal or a function of the state
					scroller = scroller.FillHeight()
				}
				if m.Scroll.State != nil {
					scroller = scroller.TrackScroll(m.Scroll.State)
				}
				scroller.Children(func() {
					m.contentElement(geom, metrics, ramp, bodyLimit)
				})
			} else {
				m.contentElement(geom, metrics, ramp, bodyLimit)
			}
			m.scrollEdges(offset, maxOffset, overflow)
		})
		m.expandAffordance(cardEl, geom)
	})

	if m.Measure != nil {
		m.report(geom, offset, maxOffset, progress)
	}
	if m.Scroll.Enabled || m.Scroll.Floating {
		// A card with content to scroll owns the wheel, and so does one
		// floating over the page even when it has nothing to scroll: the
		// whole card is the surface, its padding included. What the wheel
		// cannot move stops at the card's edge. A card in the page's flow
		// with nothing to scroll leaves the wheel to the page.
		cardEl = wheelscope.Claim(cardEl, body, m.Scroll.State)
	}
	return cardEl
}

// surface builds the card's outer element: paper and shadow for a card, a
// bare column for one the host already wrapped.
func (m ViewModel) surface() ui.Element {
	card, _, _ := m.pads()
	var el ui.Element
	if m.OnClick != nil {
		// TODO(mygo 1.0): .Padding(card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(m.Surface.Radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		el = ui.ButtonBase().Style(s.MinWidth(0), s.Padding(card), s.Radius(m.Surface.Radius), s.Align(s.Start))
	} else {
		// TODO(mygo 1.0): .Padding(card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(m.Surface.Radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		el = ui.Box().Style(s.MinWidth(0), s.Padding(card), s.Radius(m.Surface.Radius), s.Align(s.Start))
	}
	if m.Width > 0 {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		el = el.Width(m.Width)
	} else {
		// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
		el = el.FillWidth()
	}
	if !m.Surface.Paper {
		return el
	}
	// A liftable card rests on the page step of the ladder and wears the
	// floating stack only while the pointer holds it — through a press too:
	// the press squeezes the card 3 % toward its centre, so a pointer near
	// the edge leaves and re-enters the shrunken box, and a hover-tested
	// shadow here would flicker between the two stacks while it is held.
	// Everything else keeps the floating card's dress.
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if m.Surface.Lift && (el.Hovered() || el.Pressed()) {
		return theme.DressCard(el, m.Dark).Clip()
	}
	return theme.DressPageCard(el, m.Dark).Clip()
}

// expandAffordance draws the card's open-in-a-pane control in the card's own
// top-right pad, above the note. It shows only while the card is hovered: a
// preview should not keep a button on every sheet. The field is the hit box
// and the visual box; the ink lifts as the sidebar's icons do, on the chrome's
// 120 ms fade, and the field itself is not animated.
func (m ViewModel) expandAffordance(card ui.Element, geom *Geometry) {
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if m.OnExpand == nil || !card.Hovered() {
		return
	}
	label := m.ExpandLabel
	if label == "" {
		label = i18n.CommonExpand()
	}
	insetX, insetY := m.expandInsets()
	// TODO(mygo 1.0): .Top(insetY) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Right(insetX) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	button := ui.ButtonBase().Style(s.Position(s.Absolute), s.Top(insetY), s.Right(insetX), s.Width(expandButton), s.Height(expandButton), s.Radius(expandRadius), s.Padding(0), s.Justify(s.Center), s.Align(s.Center)).Label(label)
	hover := float32(0)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if button.Hovered() {
		hover = 1
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button = button.Background(s.Palette.SurfaceHover)
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	ink := button.AnimateTo("expand-ink", hover, grip.InkMotion)
	button = button.OnClick(m.OnExpand)
	button.Children(func() {
		// TODO(mygo 1.0): .TextColor(expandInk(m.Dark, ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		ui.Icon(icons.Fullscreen()).Style(s.Width(expandIcon), s.Height(expandIcon), s.TextColor(expandInk(m.Dark, ink))).Bind(&geom.Expand)
	})
}

// expandInsets is the field's inset from the card's top-right edge: the card's
// own reading pad, so the control stands on the content column instead of in
// the window gutter. A pad narrower than the scrollbar's lane is floored past
// it, because the field's right edge must clear the bar in every card size.
func (m ViewModel) expandInsets() (x, y float32) {
	card, padX, padY := m.pads()
	if padX <= 0 {
		padX = card
	}
	if padY <= 0 {
		padY = card
	}
	return max(padX, scrollbarLane+expandLaneGutter), padY
}

// expandInk steps the glyph from the sidebar's action ink to the text ink at
// 85%: the field alone leaves the mark dim, so the pointer lights the glyph
// rather than only a patch. The caller drives hover 0..1 with grip.InkMotion,
// the same fade the chrome's small affordances use.
func expandInk(dark bool, hover float32) s.Color {
	lit := theme.SidebarText(dark).Alpha(expandHoverInk)
	return theme.SidebarActionIcon(dark).Mix(lit, min(max(hover, 0), 1))
}

// contentElement builds the reading column inside the viewport.
func (m ViewModel) contentElement(geom *Geometry, metrics markdownui.PreviewMetrics, ramp TypeRamp, bodyLimit float32) ui.Element {
	// The reading padding is split: the sides may take more than the top and
	// the foot, so a card can breathe without changing its vertical rhythm.
	padX, padY := m.contentPads()
	padBottom := padY
	// TODO(mygo 1.0): .Padding(padY) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	content := ui.Column().Style(s.Width(s.Fill), s.MinHeight(0), s.Padding(padY, padX, padBottom, padX)).Bind(&geom.Content)
	if m.Scroll.Enabled {
		if floor := m.viewportMax() - padY - padBottom; floor > 0 {
			// A note's list measures its rows in slices: a content box that
			// knows only the rows measured so far clips the rest, so the
			// first frame shows a picture's top strip. The viewport is the
			// floor the scrolling note will fill anyway.
			// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
			content = content.MinHeight(floor)
		}
	}
	content.Children(func() {
		if m.SectionLabel != "" {
			// TODO(mygo 1.0): .FontSize(ramp.Meta) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(theme.SectionLabel(m.Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(m.SectionLabel).Style(s.FontSize(ramp.Meta), s.FontWeight(600), s.LineHeight(1.2), s.TextColor(theme.SectionLabel(m.Dark)), s.SingleLine(true), s.Ellipsis("…"))
			ui.Box().Style(s.Height(eyebrowGap))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !HasLeadingH1(m.Body) && m.Title != "" {
			// TODO(mygo 1.0): .FontSize(ramp.Title) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(theme.SidebarText(m.Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(m.Title).Style(s.FontSize(ramp.Title), s.FontWeight(650), s.LineHeight(1.3), s.TextColor(theme.SidebarText(m.Dark)), s.MaxLines(2), s.Ellipsis("…"))
			ui.Box().Style(s.Height(titleGap))
		}
		if m.preparing() {
			textSkeleton(metrics)
		} else if text, ok := m.State.text(); ok {
			color := s.Palette.TextMuted
			if m.State.Error != "" {
				color = s.Palette.Danger
			}
			// TODO(mygo 1.0): .FontSize(metrics.BodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .LineHeight(metrics.Leading()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LineHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(text).Style(s.FontSize(metrics.BodySize()), s.LineHeight(metrics.Leading()), s.TextColor(color))
		} else if m.Body != nil {
			body := markdownui.View(m.Body, m.bodyOptions(geom, metrics, ramp))
			if bodyLimit > 0 {
				body = body.MaxHeight(bodyLimit)
			}
			body.Bind(&geom.Body)
		}
		if m.Footer != "" {
			ui.Box().Style(s.Height(footerGap))
			// TODO(mygo 1.0): .FontSize(ramp.Footer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(m.Footer).Style(s.FontSize(ramp.Footer), s.LineHeight(1.2), s.TextColor(s.Palette.
				TextMuted), s.SingleLine(true), s.Ellipsis("…"))
		}
	})
	return content
}

// textSkeleton is the card's text while the note is being prepared: three
// rounded bars at the body's line pitch, the first full width and the last
// short, as a page's first paragraph reads. The body text replaces them in
// the same column, so the card's chrome does not move when it arrives.
func textSkeleton(metrics markdownui.PreviewMetrics) {
	body := metrics.BodySize()
	if body <= 0 {
		return
	}
	line := max(body*0.72, 4)
	gap := max(body*metrics.Leading()-line, 2)
	for i, share := range [...]float32{1, 0.94, 0.62} {
		if i > 0 {
			// TODO(mygo 1.0): .Height(gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Height(gap))
		}
		// TODO(mygo 1.0): .Height(line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(min(line/2, 4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(s.Palette.Border.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		bar := ui.Box().Style(s.Width(s.Fill), s.Height(line), s.Radius(min(line/2, 4)), s.Background(s.Palette.
			Border.Alpha(0.35)))
		if share < 1 {
			// TODO(mygo 1.0): .MaxWidthPercent is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
			bar = bar.MaxWidthPercent(share * 100)
		}
	}
}

// contentPads is the reading padding the content column draws on each axis.
func (m ViewModel) contentPads() (x, y float32) {
	_, x, y = m.pads()
	return x, y
}

// bodyOptions is the renderer's environment with the card's own layout on
// top: the host may keep its resolvers, but never its type scale, its
// callbacks or its image policy.
func (m ViewModel) bodyOptions(geom *Geometry, metrics markdownui.PreviewMetrics, ramp TypeRamp) markdownui.Options {
	opts := m.Markdown
	opts.BodyFontSize = ramp.Body
	opts.Padding = contentPad
	if width := m.contentWidth(); width > 0 {
		opts.ContentWidth = width
	} else {
		opts.ContentWidth = 0
	}
	opts.SoftBreaksAsSpaces = true
	opts.CompactTables = true
	opts.CodeNoWrap = m.CodeNoWrap
	opts.CodeScroll = nil
	if m.CodeNoWrap && geom != nil {
		// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
		opts.CodeScroll = func(start int) *ui.ScrollState {
			if geom.CodeScrolls == nil {
				geom.CodeScrolls = map[int]*ui.ScrollState{}
			}
			state := geom.CodeScrolls[start]
			if state == nil {
				state = &ui.ScrollState{}
				geom.CodeScrolls[start] = state
			}
			return state
		}
	}
	opts.Preview = &metrics
	opts.RenderBlock = nil
	opts.OnBlockClick = nil
	opts.OnTask = nil
	opts.OnCell = nil
	opts.OnCellCommit = nil
	opts.CellEdit = nil
	opts.OnImagePreview = m.OnImagePreview
	opts.ImageFit = imageFit(m.Images)
	// A fitted picture is decoded for the box it is drawn in, not for the
	// source: a 3000-pixel photo in a 380-DIP card keeps 0.4 megapixels.
	opts.ImageTargetWidth = m.imageTargetWidth()
	opts.ImageMaxWidth = 0
	opts.ImageMaxHeight = 0
	opts.ImageRadius = m.Images.Radius
	if m.Images.Mode == ImageBox {
		opts.ImageMaxWidth = m.Images.BoxWidth
		opts.ImageMaxHeight = m.Images.BoxHeight
	}
	if m.Scroll.Enabled {
		opts.PreviewBudgets = nil
	} else {
		opts.PreviewBudgets = markdownui.PlanPreview(m.Body, metrics, chromeHeight(m, metrics))
	}
	opts.Marks = m.debugMarks()
	opts.BlockHandles = geom.blockHandles(m, cBlocks(m.Body))
	return opts
}

// cBlocks is the note's top-level block count.
func cBlocks(doc *markdownui.Doc) int {
	if doc == nil {
		return 0
	}
	return len(doc.Blocks)
}

func imageFit(p ImagePolicy) markdownui.ImageFit {
	switch p.Mode {
	case ImageFit:
		return markdownui.ImageFitContent
	case ImageBox:
		return markdownui.ImageFitBox
	}
	return markdownui.ImageNatural
}

// debugMarks converts the card's marks and selection to the renderer's.
func (m ViewModel) debugMarks() []markdownui.Mark {
	if len(m.Marks) == 0 && m.Selection == nil {
		return nil
	}
	out := make([]markdownui.Mark, 0, len(m.Marks)+1)
	for _, mark := range m.Marks {
		out = append(out, markdownui.Mark{
			Block: mark.Block, Start: mark.Start, End: mark.End,
			Kind: markdownui.MarkKind(mark.Kind), Tone: mark.Tone, Label: mark.Label,
		})
	}
	if sel := m.Selection; sel != nil {
		out = append(out, markdownui.Mark{
			Block: sel.Block, Start: sel.Start, End: sel.End,
			Kind: markdownui.MarkSelection,
		})
	}
	return out
}

// scrollEdges draws the paper fades where the viewport clips content, with the
// shared overflow semantic: the paper thins on the edge content continues
// past, and nowhere else. The strips stop short of the scrollbar's band, so
// the bar painted with the scroller keeps its colour.
func (m ViewModel) scrollEdges(offset, maxOffset float32, overflow bool) {
	if m.Scroll.EdgeFade <= 0 {
		return
	}
	top, bottom := edgefade.Cut(offset, maxOffset, overflow)
	top = top && m.Scroll.Enabled
	if !top && !bottom {
		return
	}
	edgefade.Show(ui.Rect{}, edgefade.Fade{
		Edges:   edgefade.Edges{Top: top, Bottom: bottom},
		Reach:   m.Scroll.EdgeFade,
		Tint:    theme.Paper(m.Dark),
		KeepOut: fadeBarBand,
	})
}

// overflowing reports whether the note has more blocks than the clipped body
// can show, which is when the card's foot fades.
func (m ViewModel) overflowing(metrics markdownui.PreviewMetrics, bodyLimit float32) bool {
	if bodyLimit <= 0 || m.Body == nil {
		return false
	}
	return markdownui.EstimateBlocks(m.Body, metrics, bodyLimit) > bodyLimit-0.01
}

// scrolledOverflow reports whether a scrolling card has content below or
// above what the viewport shows.
func (m ViewModel) scrolledOverflow(geom *Geometry, offset, viewportMax float32) bool {
	contentH := geom.Content.Bounds().H
	viewH := geom.Viewport.Bounds().H
	if viewH <= 0 {
		viewH = viewportMax
	}
	if contentH <= 0 || viewH <= 0 {
		return false
	}
	return contentH > viewH+0.5
}

// syncScroll applies the host's offset, resolves a target, and reports a
// move the pointer made. It runs before the content is built, so the frame
// shows the offset it reports.
func (m ViewModel) syncScroll(geom *Geometry, viewportMax float32) (offset, maxOffset, progress float32, moved bool) {
	state := m.Scroll.State
	if state == nil {
		return m.Scroll.Offset, 0, 0, false
	}
	offset, maxOffset = state.Y, state.MaxY
	switch {
	case m.Scroll.To != nil:
		to := m.targetOffset(geom, *m.Scroll.To, viewportMax)
		if !geom.appliedSet || abs(to-geom.applied) > 0.5 || abs(state.Y-to) > 0.5 {
			state.Y = to
			geom.applied, geom.appliedSet = to, true
			offset, moved = to, true
		}
	case !geom.lastOffsetSet || abs(m.Scroll.Offset-geom.lastOffset) > 0.5:
		// The host asked for another place; applying it is not a move to
		// report back.
		state.Y = m.Scroll.Offset
		geom.applied, geom.appliedSet = m.Scroll.Offset, true
		geom.lastOffset, geom.lastOffsetSet = m.Scroll.Offset, true
		offset = m.Scroll.Offset
	case abs(state.Y-geom.applied) > 0.5:
		// The pointer moved the viewport since the last frame.
		offset = state.Y
		geom.applied = offset
		moved = true
	}
	geom.lastOffset, geom.lastOffsetSet = m.Scroll.Offset, true
	progress = 0
	if state.MaxY > 0 {
		progress = min(max(offset/state.MaxY, 0), 1)
	}
	return offset, state.MaxY, progress, moved
}

// targetOffset resolves a passage to the offset that shows it at the
// requested alignment. Measured blocks win; the estimate model answers
// before the first frame has laid them out.
func (m ViewModel) targetOffset(geom *Geometry, target ScrollTarget, viewportMax float32) float32 {
	viewH := geom.Viewport.Bounds().H
	if viewH <= 0 {
		viewH = viewportMax
	}
	var top, height float32
	switch {
	case target.Block >= 0 && target.Block < len(geom.Blocks):
		r := geom.Blocks[target.Block].Bounds()
		if r.H > 0 {
			top = r.Y - geom.Content.Bounds().Y
			height = r.H
		}
	}
	if height <= 0 {
		boxes := markdownui.EstimateBlockBoxes(m.Body, m.metrics(0))
		if target.Block >= 0 && target.Block < len(boxes) {
			_, padY := m.contentPads()
			top = padY + boxes[target.Block].Top
			height = boxes[target.Block].Height
		}
	}
	if target.Block < 0 {
		top, height = target.Rect.Y, max(target.Rect.H, 0)
	}
	to := top
	switch target.Align {
	case AlignCenter:
		to = top - (viewH-height)/2
	case AlignBottom:
		to = top - (viewH - height)
	}
	if limit := m.maxOffset(geom); limit > 0 {
		to = min(max(to, 0), limit)
	} else {
		to = max(to, 0)
	}
	return to
}

// maxOffset is how far the card's viewport can scroll.
func (m ViewModel) maxOffset(geom *Geometry) float32 {
	if m.Scroll.State != nil && m.Scroll.State.MaxY > 0 {
		return m.Scroll.State.MaxY
	}
	return max(geom.Content.Bounds().H-geom.Viewport.Bounds().H, 0)
}

// visibleBlocks reports the top-level blocks the viewport shows at offset.
func (m ViewModel) visibleBlocks(geom *Geometry, offset, viewportMax float32) []int {
	if m.Body == nil || len(m.Body.Blocks) == 0 {
		return nil
	}
	viewH := geom.Viewport.Bounds().H
	if viewH <= 0 {
		viewH = viewportMax
	}
	var tops, heights []float32
	if len(geom.Blocks) == len(m.Body.Blocks) {
		contentY := geom.Content.Bounds().Y
		tops = make([]float32, len(geom.Blocks))
		heights = make([]float32, len(geom.Blocks))
		for i := range geom.Blocks {
			r := geom.Blocks[i].Bounds()
			tops[i], heights[i] = r.Y-contentY, r.H
		}
	} else {
		boxes := markdownui.EstimateBlockBoxes(m.Body, m.metrics(0))
		tops = make([]float32, len(boxes))
		heights = make([]float32, len(boxes))
		_, padY := m.contentPads()
		for i, box := range boxes {
			tops[i], heights[i] = padY+box.Top, box.Height
		}
	}
	if viewH <= 0 {
		return nil
	}
	out := make([]int, 0, 4)
	for i := range tops {
		if tops[i]+heights[i] > offset && tops[i] < offset+viewH {
			out = append(out, i)
		}
	}
	return out
}

// report hands the host the card's last measured layout.
func (m ViewModel) report(geom *Geometry, offset, maxOffset, progress float32) {
	viewport := geom.Viewport.Bounds()
	layout := Layout{
		Card: geom.Card.Bounds(), Viewport: viewport,
		Content: geom.Content.Bounds(), Body: geom.Body.Bounds(),
		ContentHeight: geom.Content.Bounds().H,
		Offset:        offset, Max: maxOffset, Progress: progress,
		Expand:  geom.Expand.Bounds(),
		Scrolls: viewport.H > 0 && geom.Content.Bounds().H > viewport.H+0.5,
	}
	// The fades are anchored to the viewport's edges, so their rects are
	// the viewport's width whatever the content column is padded to.
	if m.Scroll.EdgeFade > 0 {
		fadeW := max(viewport.W-fadeBarBand, 0)
		if m.Scroll.Enabled && offset > 0.5 {
			layout.FadeTop = ui.Rect{X: viewport.X, Y: viewport.Y, W: fadeW, H: m.Scroll.EdgeFade}
		}
		if layout.Scrolls {
			layout.FadeBottom = ui.Rect{
				X: viewport.X, Y: viewport.Y + viewport.H - m.Scroll.EdgeFade,
				W: fadeW, H: m.Scroll.EdgeFade,
			}
		}
	}
	if len(geom.Blocks) > 0 {
		layout.Blocks = make([]ui.Rect, len(geom.Blocks))
		for i := range geom.Blocks {
			layout.Blocks[i] = geom.Blocks[i].Bounds()
		}
	}
	m.Measure(layout)
}

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// blockHandles returns one bound handle per top-level block, when the host
// wants measurements.
func (g *Geometry) blockHandles(m ViewModel, n int) []*ui.Handle {
	if m.Geometry == nil {
		return nil
	}
	if cap(g.Blocks) < n {
		g.Blocks = make([]ui.Handle, n)
	} else {
		g.Blocks = g.Blocks[:n]
	}
	out := make([]*ui.Handle, n)
	for i := range g.Blocks {
		out[i] = &g.Blocks[i]
	}
	return out
}

// bindKeys makes a focused card answer its page and mark keys.
func (m ViewModel) bindKeys(el ui.Element, viewportMax float32) {
	if !m.Focused {
		return
	}
	el = el.Focusable()
	state := m.Scroll.State
	page := func(dir float32, kind ActionKind) {
		if state != nil {
			step := viewportMax
			if step <= 0 {
				step = m.Height
			}
			state.Y = max(0, state.Y+dir*step*0.9)
			if state.MaxY > 0 {
				state.Y = min(state.Y, state.MaxY)
			}
		}
		if m.Dispatch != nil {
			m.Dispatch(Action{Kind: kind})
		}
	}
	if m.Dispatch != nil {
		el.OnShortcut(0, ui.KeyPageDown, func() { page(1, PageDown) })
		el.OnShortcut(0, ui.KeyPageUp, func() { page(-1, PageUp) })
		el.OnShortcut(0, ui.KeyDown, func() { m.Dispatch(Action{Kind: NextMark}) })
		el.OnShortcut(0, ui.KeyUp, func() { m.Dispatch(Action{Kind: PrevMark}) })
	}
	if m.OnDismiss != nil || m.Dispatch != nil {
		el.OnShortcut(0, ui.KeyEscape, func() {
			if m.Dispatch != nil {
				m.Dispatch(Action{Kind: Escape})
			}
			if m.OnDismiss != nil {
				m.OnDismiss()
			}
		})
	}
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
