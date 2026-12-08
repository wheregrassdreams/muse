package previewcard

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/grip"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/icons"
	markdownui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/markdown"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/overflowfade"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/wheelscope"
	"github.com/wheregrassdreams/tarn/internal/theme"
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
func Render(c *ui.Context, m ViewModel) ui.Element {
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

	offset, maxOffset, progress, moved := m.syncScroll(c, geom, viewportMax)
	if moved && m.Dispatch != nil {
		m.Dispatch(Action{Kind: Scrolled, Offset: offset, Max: maxOffset, Progress: progress})
		m.Dispatch(Action{Kind: Visible, Blocks: m.visibleBlocks(c, geom, offset, viewportMax), Progress: progress})
	}

	cardEl := m.surface(c)
	if m.Height > 0 {
		cardEl = cardEl.Height(m.Height)
	} else if m.AspectRatio > 0 {
		cardEl = cardEl.AspectRatio(m.AspectRatio)
	}
	cardEl = cardEl.Bind(&geom.Card)
	if m.OnClick != nil {
		label := m.Label
		if label == "" {
			label = m.Title
		}
		cardEl = cardEl.Role(ui.RoleButton).Label(label).Cursor(ui.CursorPointer).OnClick(m.OnClick)
		// The pose is the card's press language. Hover raises it a step and
		// into the floating stack (see surface); a held press squeezes it
		// into the page by the tab pill's own depth — a wash of selected
		// tint would say "chosen", and a card under the pointer is not one.
		// AnimatePose runs the raise on the compositor and steps aside for
		// ReduceMotion, as every pose in the app does.
		if m.Surface.Lift {
			pose := ui.Pose{}
			if cardEl.Pressed() {
				pose = ui.Pose{Scale: 1 - theme.PressDepth}
			} else if cardEl.Hovered() {
				pose = ui.Pose{Y: -theme.LiftRise, Scale: theme.LiftScale}
			}
			motion := grip.LiftMotion
			if cardEl.Pressed() {
				motion = grip.PressMotion
			}
			cardEl = cardEl.TransformOrigin(0.5, 0.5).AnimatePose(pose, motion)
		} else if m.Surface.Paper && cardEl.Pressed() {
			cardEl = cardEl.Background(theme.SidebarSelected(m.Dark).Over(theme.Paper(m.Dark)))
		}
	}
	m.bindKeys(c, cardEl, viewportMax)

	overflow := m.overflowing(metrics, bodyLimit)
	if m.Scroll.EdgeFade > 0 && m.Scroll.Enabled {
		overflow = m.scrolledOverflow(c, geom, offset, viewportMax)
	}

	var body ui.Element
	cardEl.Children(func() {
		viewport := ui.Box(c).FillWidth().MinHeight(0)
		if fixed {
			viewport = viewport.FillHeight()
		}
		// A pinned scrolling card leaves clipping to its scroll container,
		// which clips the note itself: clipping here as well would cut the
		// bar's edge in the card's gutter.
		viewport = viewport.Bind(&geom.Viewport)
		if m.Scroll.Enabled {
			if !fixed {
				viewport = viewport.Clip()
			}
		} else {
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
						c.After(m.Scroll.Indicator.Remaining(c.Now()))
					}
				}
				scroller := ui.Scroll(c).FillWidth().Scrollbars(showBar).
					ScrollbarInsets(0, barInset, 0, 0)
				body = scroller
				if fixed {
					scroller = scroller.FillHeight()
				}
				if m.Scroll.State != nil {
					scroller = scroller.TrackScroll(m.Scroll.State)
				}
				scroller.Children(func() {
					m.contentElement(c, geom, metrics, ramp, bodyLimit)
				})
			} else {
				m.contentElement(c, geom, metrics, ramp, bodyLimit)
			}
			m.scrollEdges(c, offset, maxOffset, overflow)
		})
		m.expandAffordance(c, cardEl, geom)
	})

	if m.Measure != nil {
		m.report(c, geom, offset, maxOffset, progress)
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
func (m ViewModel) surface(c *ui.Context) ui.Element {
	card, _, _ := m.pads()
	var el ui.Element
	if m.OnClick != nil {
		el = ui.ButtonBase(c).MinWidth(0).Padding(card).Radius(m.Surface.Radius).AlignItems(ui.Start)
	} else {
		el = ui.Box(c).MinWidth(0).Padding(card).Radius(m.Surface.Radius).AlignItems(ui.Start)
	}
	if m.Width > 0 {
		el = el.Width(m.Width)
	} else {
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
func (m ViewModel) expandAffordance(c *ui.Context, card ui.Element, geom *Geometry) {
	if m.OnExpand == nil || !card.Hovered() {
		return
	}
	label := m.ExpandLabel
	if label == "" {
		label = i18n.CommonExpand()
	}
	insetX, insetY := m.expandInsets()
	button := ui.ButtonBase(c).Absolute().Top(insetY).Right(insetX).
		Size(expandButton, expandButton).Radius(expandRadius).Padding(0).
		Justify(ui.Center).AlignItems(ui.Center).Label(label)
	hover := float32(0)
	if button.Hovered() {
		hover = 1
		button = button.Background(c.Theme().SurfaceHover)
	}
	ink := button.AnimateTo("expand-ink", hover, grip.InkMotion)
	button = button.OnClick(m.OnExpand)
	button.Children(func() {
		ui.Icon(c, icons.Fullscreen()).Size(expandIcon, expandIcon).
			TextColor(expandInk(m.Dark, ink)).Bind(&geom.Expand)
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
func expandInk(dark bool, hover float32) ui.Color {
	lit := theme.SidebarText(dark).Alpha(expandHoverInk)
	return theme.SidebarActionIcon(dark).Mix(lit, min(max(hover, 0), 1))
}

// contentElement builds the reading column inside the viewport.
func (m ViewModel) contentElement(c *ui.Context, geom *Geometry, metrics markdownui.PreviewMetrics, ramp TypeRamp, bodyLimit float32) ui.Element {
	// The reading padding is split: the sides may take more than the top and
	// the foot, so a card can breathe without changing its vertical rhythm.
	padX, padY := m.contentPads()
	padBottom := padY
	content := ui.Column(c).FillWidth().MinHeight(0).Padding(padY, padX, padBottom, padX).Bind(&geom.Content)
	if m.Scroll.Enabled {
		if floor := m.viewportMax() - padY - padBottom; floor > 0 {
			// A note's list measures its rows in slices: a content box that
			// knows only the rows measured so far clips the rest, so the
			// first frame shows a picture's top strip. The viewport is the
			// floor the scrolling note will fill anyway.
			content = content.MinHeight(floor)
		}
	}
	content.Children(func() {
		if m.Eyebrow != "" {
			ui.Text(c, m.Eyebrow).FontSize(ramp.Meta).FontWeight(600).
				LineHeight(1.2).TextColor(theme.Eyebrow(m.Dark)).SingleLine().Ellipsis("…")
			ui.Box(c).Height(eyebrowGap)
		}
		if !HasLeadingH1(m.Body) && m.Title != "" {
			ui.Text(c, m.Title).FontSize(ramp.Title).FontWeight(650).
				LineHeight(1.3).TextColor(theme.SidebarText(m.Dark)).Wrap().MaxLines(2).Ellipsis("…")
			ui.Box(c).Height(titleGap)
		}
		if m.preparing() {
			textSkeleton(c, metrics)
		} else if text, ok := m.State.text(); ok {
			color := c.Theme().TextMuted
			if m.State.Error != "" {
				color = c.Theme().Danger
			}
			ui.Text(c, text).FontSize(metrics.BodySize()).LineHeight(metrics.Leading()).
				TextColor(color).Wrap()
		} else if m.Body != nil {
			body := markdownui.View(c, m.Body, m.bodyOptions(geom, metrics, ramp))
			if bodyLimit > 0 {
				body = body.MaxHeight(bodyLimit)
			}
			body.Bind(&geom.Body)
		}
		if m.Footer != "" {
			ui.Box(c).Height(footerGap)
			ui.Text(c, m.Footer).FontSize(ramp.Footer).LineHeight(1.2).
				TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…")
		}
	})
	return content
}

// textSkeleton is the card's text while the note is being prepared: three
// rounded bars at the body's line pitch, the first full width and the last
// short, as a page's first paragraph reads. The body text replaces them in
// the same column, so the card's chrome does not move when it arrives.
func textSkeleton(c *ui.Context, metrics markdownui.PreviewMetrics) {
	body := metrics.BodySize()
	if body <= 0 {
		return
	}
	line := max(body*0.72, 4)
	gap := max(body*metrics.Leading()-line, 2)
	for i, share := range [...]float32{1, 0.94, 0.62} {
		if i > 0 {
			ui.Box(c).Height(gap)
		}
		bar := ui.Box(c).FillWidth().Height(line).Radius(min(line/2, 4)).
			Background(c.Theme().Border.Alpha(0.35))
		if share < 1 {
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
func (m ViewModel) scrollEdges(c *ui.Context, offset, maxOffset float32, overflow bool) {
	if m.Scroll.EdgeFade <= 0 {
		return
	}
	top, bottom := overflowfade.Cut(offset, maxOffset, overflow)
	top = top && m.Scroll.Enabled
	if !top && !bottom {
		return
	}
	overflowfade.Show(c, ui.Rect{}, overflowfade.Fade{
		Edges:   overflowfade.Edges{Top: top, Bottom: bottom},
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
func (m ViewModel) scrolledOverflow(c *ui.Context, geom *Geometry, offset, viewportMax float32) bool {
	contentH := geom.Content.Bounds(c).H
	viewH := geom.Viewport.Bounds(c).H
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
func (m ViewModel) syncScroll(c *ui.Context, geom *Geometry, viewportMax float32) (offset, maxOffset, progress float32, moved bool) {
	state := m.Scroll.State
	if state == nil {
		return m.Scroll.Offset, 0, 0, false
	}
	offset, maxOffset = state.Y, state.MaxY
	switch {
	case m.Scroll.To != nil:
		to := m.targetOffset(c, geom, *m.Scroll.To, viewportMax)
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
func (m ViewModel) targetOffset(c *ui.Context, geom *Geometry, target ScrollTarget, viewportMax float32) float32 {
	viewH := geom.Viewport.Bounds(c).H
	if viewH <= 0 {
		viewH = viewportMax
	}
	var top, height float32
	switch {
	case target.Block >= 0 && target.Block < len(geom.Blocks):
		r := geom.Blocks[target.Block].Bounds(c)
		if r.H > 0 {
			top = r.Y - geom.Content.Bounds(c).Y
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
	if limit := m.maxOffset(c, geom); limit > 0 {
		to = min(max(to, 0), limit)
	} else {
		to = max(to, 0)
	}
	return to
}

// maxOffset is how far the card's viewport can scroll.
func (m ViewModel) maxOffset(c *ui.Context, geom *Geometry) float32 {
	if m.Scroll.State != nil && m.Scroll.State.MaxY > 0 {
		return m.Scroll.State.MaxY
	}
	return max(geom.Content.Bounds(c).H-geom.Viewport.Bounds(c).H, 0)
}

// visibleBlocks reports the top-level blocks the viewport shows at offset.
func (m ViewModel) visibleBlocks(c *ui.Context, geom *Geometry, offset, viewportMax float32) []int {
	if m.Body == nil || len(m.Body.Blocks) == 0 {
		return nil
	}
	viewH := geom.Viewport.Bounds(c).H
	if viewH <= 0 {
		viewH = viewportMax
	}
	var tops, heights []float32
	if len(geom.Blocks) == len(m.Body.Blocks) {
		contentY := geom.Content.Bounds(c).Y
		tops = make([]float32, len(geom.Blocks))
		heights = make([]float32, len(geom.Blocks))
		for i := range geom.Blocks {
			r := geom.Blocks[i].Bounds(c)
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
func (m ViewModel) report(c *ui.Context, geom *Geometry, offset, maxOffset, progress float32) {
	viewport := geom.Viewport.Bounds(c)
	layout := Layout{
		Card: geom.Card.Bounds(c), Viewport: viewport,
		Content: geom.Content.Bounds(c), Body: geom.Body.Bounds(c),
		ContentHeight: geom.Content.Bounds(c).H,
		Offset:        offset, Max: maxOffset, Progress: progress,
		Expand:  geom.Expand.Bounds(c),
		Scrolls: viewport.H > 0 && geom.Content.Bounds(c).H > viewport.H+0.5,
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
			layout.Blocks[i] = geom.Blocks[i].Bounds(c)
		}
	}
	m.Measure(layout)
}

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
func (m ViewModel) bindKeys(c *ui.Context, el ui.Element, viewportMax float32) {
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
