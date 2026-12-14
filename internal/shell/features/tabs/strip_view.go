package tabs

import (
	"path/filepath"
	"strings"

	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	icons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/image/thumbnail"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
	scrollui "github.com/wheregrassdreams/tarn/internal/ui/scroll"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// build makes the retained bar for the configuration the strip holds now. Tab
// data is not read as a constant here: the For list follows it.
func (s *Strip) build() {
	c := ui.Current()
	if c == nil {
		return
	}
	dark := c.Theme().Dark
	mode := s.opts.Mode
	style := s.opts.Style
	chrome := s.chrome.Peek()
	items := s.menu.Peek()
	tooltipHidden := s.hideTooltip.Peek()

	// The bar's horizontal padding is a deliberate zero: the strip's leading
	// and trailing air live in the content's own margins, so the scroll's clip
	// — and the overflow fade drawn on it — is the bar's own edge.
	bar := ui.Row().Style(
		sty.Height(barHeight), sty.Width(sty.Fill), sty.NoShrink(true),
		sty.Padding(0, 0, 0, 0), sty.Gap(barGap), sty.Align(sty.Center),
	)
	// Empty parts of the bar drag the window; the tabs keep their own targets.
	bar.DragWindow()

	leftWidth := float32(0)
	if mode == ModeFlat && chrome.ShowHistory {
		leftWidth += 2 * navSize
	}
	stripLeft := barPadding + leftWidth + s.homeRoom()
	if mode == ModeFlat && chrome.ShowHistory {
		stripLeft += 2 * barGap
	}
	s.installDrag(bar, stripLeft, mode)

	// The strip takes what is carried onto it: a note from an overview opens
	// as a tab, a pill from the strip reorders.
	s.installZone(bar, dark)

	bar.Children(func() {
		if mode == ModeFlat && chrome.ShowHistory {
			navs := ui.Row().Style(sty.NoShrink(true), sty.Gap(barGap), sty.Align(sty.Center), sty.Padding(0, 0, 0, barPadding))
			navs.Children(func() {
				navButton(icons.ChevronLeft(), i18n.ToolbarBack(), chrome.CanBack, s, Back)
				navButton(icons.Chevron(), i18n.ToolbarForward(), chrome.CanForward, s, Forward)
			})
		}
		ui.Show(func() bool { return len(s.tabs.Get()) > 0 }, func() {
			s.tabsBranch(mode, style, dark, tooltipHidden)
		}, func() {
			s.emptyBranch(mode, style, dark)
		})
		if mode == ModeFlat {
			ui.Box().Style(sty.Width(minTrailing), sty.NoShrink(true))
			if chrome.ShowInfo {
				iconButton(icons.Info(), i18n.DocumentInfo(), s, Info)
			}
			if chrome.ShowMore {
				moreButton(items, s)
			}
		}
	})

	s.watchReveal()
	s.watchClamp()
	s.showDragGhost(style, dark)
}

// showDragGhost keeps the pill in the hand over the strip, under the pointer,
// for as long as the drag lasts. It is an overlay, not the strip's own row:
// the held row is out of the flow and clipped, and the toolkit's copy of it is
// invisible under the transparent source.
func (s *Strip) showDragGhost(style Style, dark bool) {
	ui.Show(func() bool { return s.dragging.Get() }, func() {
		id := s.dragID.Peek()
		tab, ok := s.tabByID(id)
		if !ok {
			return
		}
		width := s.ghostWidth(id)
		ui.Overlay(func() {
			s.dragGhost(tab, width, style, dark)
		})
	})
}

// dragGhost is the picture the hand carries: the lifted pill's surface with
// its icon and title, moved by the pointer at paint.
func (s *Strip) dragGhost(tab StripTab, width float32, style Style, dark bool) {
	height := float32(tabHeight)
	radius := []float32{tabRadius}
	if style == StyleChrome {
		height = 34
		radius = []float32{tabRadius, tabRadius, 0, 0}
	}
	ink := s.pillBackground(tab, style, dark)
	if ink == (sty.Color{}) {
		ink = theme.Paper(dark)
	}
	box := ui.Box().Key(dragGhostKey).Label(dragGhostKey).Style(
		sty.Position(sty.Absolute), sty.Left(0), sty.Top(0),
		sty.Width(width), sty.Height(height), sty.NoShrink(true),
		sty.Radius(radius[0], radius[1:]...),
		ui.LivePose(ui.AnimatedPose{X: s.ghostX, Y: s.ghostY}),
	)
	// A pill in the hand is an object, not a patch of the bar: it wears the
	// card's outline and lift, then the lifted pill's own surface.
	box = theme.DressCard(box, dark)
	box.Style(sty.Background(ink))
	box.IgnoreInput(true)
	box.Children(func() {
		content := ui.Row().Style(
			sty.Width(sty.Fill), sty.Height(sty.Fill),
			sty.Padding(0, tabPadEndFor(), 0, tabPadX),
			sty.Gap(tabInnerGap), sty.Align(sty.Center),
		)
		content.Children(func() {
			thumbnail.Draw(thumbnail.Request{
				Bitmap: tab.Thumbnail, Size: tabIcon, Tint: theme.SidebarIcon(dark),
				Fallback: tabLeadingIcon(tab), Edge: theme.PaperBorder(dark),
			})
			ui.Text(tab.Title).Style(
				sty.FontSize(13), sty.SingleLine(true), sty.Ellipsis("…"),
				sty.Grow(1), sty.MinWidth(0), sty.TextColor(theme.SidebarText(dark)),
			)
		})
	})
}

// tabsBranch is the scrolling strip of pills and its trailing plus.
func (s *Strip) tabsBranch(mode Mode, style Style, dark bool, tooltipHidden bool) {
	chrome := s.chrome.Peek()
	lead := s.contentLead()
	homeRoom := s.homeRoom()
	// The viewport takes the bar's flexible room, so its right edge is the
	// bar's — inside the window.
	viewport := ui.Box().Style(sty.Grow(1), sty.MinWidth(0), sty.Height(tabHeight), sty.NoShrink(true))
	// The strip takes the wheel that moves it sideways before the scroll view
	// under it does, and keeps the notch at its end.
	viewport = viewport.OnScroll(func(ev ui.ScrollEvent) bool {
		x, ok := scrollui.HorizontalWheelTarget(ev, s.scroll)
		if !ok {
			return false
		}
		s.scroll.ScrollTo(x, s.scroll.Y())
		return true
	})
	var edged ui.Element
	viewport.Children(func() {
		scroll := ui.ScrollView().Style(
			sty.Direction(sty.Horizontal), sty.Overflow(sty.ScrollX),
			sty.Width(sty.Fill), sty.Height(tabHeight),
		).Scrollbars(false)
		scroll = scroll.TrackScroll(s.scroll)
		scroll = scroll.Ref(&edged)
		scroll.Children(func() {
			content := ui.Row().Style(
				sty.Height(tabHeight), sty.NoShrink(true), sty.Gap(barGap), sty.Align(sty.Center),
				// The content's width is the bar's whole scrolling range, so the
				// scroll can go neither past the end nor short of it.
				sty.Width(func() float32 { return s.contentWidth() }),
			)
			content.Children(func() {
				if homeRoom > 0 {
					homeButton(chrome.HomeActive, style, dark, s).Style(sty.Margin(0, 0, 0, lead))
				}
				pills := ui.Row().Style(sty.Height(tabHeight), sty.NoShrink(true), sty.Gap(tabGap), sty.Align(sty.Center))
				pills.Children(func() {
					s.pills(style, dark, tooltipHidden)
				})
				if homeRoom == 0 {
					pills.Style(sty.Margin(0, 0, 0, lead))
				}
				plusButton(s).Style(sty.Margin(0, s.tail(), 0, 0))
			})
		})
		// The side the strip can still go to dissolves: the pills give up
		// their own alpha rather than the bar taking a shadow. An edge with
		// nothing beyond it keeps its alpha, and content that fits keeps both.
		ui.Effect(func() {
			size := viewport.Size().Get()
			s.viewportW = size.Width
			if size.Width <= 0 || size.Height <= 0 {
				return
			}
			x := s.scroll.X()
			maxX := s.scroll.MaxX()
			_ = s.tabs.Get()
			overflow := s.contentWidth()-x > size.Width+0.5
			left, right := edgefade.Cut(x, maxX, overflow)
			s.edgeLeft, s.edgeRight = left, right
			if left || right {
				edgefade.ScrollEdge{
					Edges:     edgefade.Edges{Left: left, Right: right},
					Treatment: edgefade.Dissolve,
					Reach:     tabEdgeReach,
				}.Apply(edged, ui.Rect{W: size.Width, H: size.Height})
				return
			}
			// A strip that fit, or was scrolled to its foot, must not keep
			// the mask of the frame before.
			edged.Mask()
		})
	})
}

// emptyBranch draws the Home pill and the plus flush, with no strip to scroll.
func (s *Strip) emptyBranch(mode Mode, style Style, dark bool) {
	chrome := s.chrome.Peek()
	lead := s.contentLead()
	if s.homeRoom() > 0 {
		homeButton(chrome.HomeActive, style, dark, s).Style(sty.Margin(0, 0, 0, lead))
		plusButton(s).Style(sty.Margin(0, s.tail(), 0, 0))
		return
	}
	plusButton(s).Style(sty.Margin(0, s.tail(), 0, lead))
}

// pills makes the strip's rows: tabs, the gap a drag opens, and the held tab
// out of flow.
func (s *Strip) pills(style Style, dark bool, tooltipHidden bool) {
	ui.For(s.slots, func(sl slot) slotKey { return sl.key }, func(sl slot) {
		if sl.gap {
			if sl.ghost {
				tab, ok := s.tabByID(s.dragID.Get())
				if !ok || tab.ID == "" {
					return
				}
				ghost := ui.Box().Style(
					sty.Width(sl.width), sty.Height(tabHeight), sty.NoShrink(true),
					sty.Radius(tabRadius),
				).IgnoreInput(true)
				ghost = theme.DressCard(ghost, false)
				ghost.Children(func() {
					s.pill(tab.ID, s.tabFunc(tab.ID), sl.width, style, dark, true)
				})
				return
			}
			ui.Box().Key(dragGapKey).Label(dragGapKey).Style(
				sty.Width(sl.width), sty.Height(tabHeight), sty.NoShrink(true),
				sty.Radius(tabRadius),
				sty.Background(theme.SidebarSelected(dark).Alpha(0.55)),
				ui.Animate(&ui.Transition{Position: true, Animation: motion.Reorder}),
			)
			return
		}
		s.pillRow(sl, style, dark, tooltipHidden)
	})
}

// pillRow is one tab's row: the row that glides when the list reorders, and
// the box that collapses when the tab arrives or leaves. Its identity is the
// tab's key and place only; the tab's fields are read by the pill inside, so
// choosing another tab moves no row.
func (s *Strip) pillRow(sl slot, style Style, dark bool, tooltipHidden bool) {
	id := sl.key.id
	live := s.tabFunc(id)
	held := func() bool {
		return s.dragShown.Get() && (s.dragging.Get() || s.freeze.Get()) && s.dragID.Get() == id
	}
	row := ui.Box().Style(
		sty.NoShrink(true),
		// The held row starts at the ghost's place under the hand, so the drop
		// travels from where the pill is seen to the gap, not from x=0. Only
		// the held, absolute row takes the offset; in-flow rows sit at 0.
		sty.Dynamic(func() sty.Attr {
			if held() {
				return sty.Left(s.ghostLocal.Get())
			}
			return sty.Left(0)
		}),
		ui.Animate(&ui.Transition{Position: true, Animation: motion.Grow}),
		sty.Enter(sty.Of(sty.Collapse(true))),
		sty.Exit(sty.Of(sty.Collapse(true))),
	)
	// A held pill goes out of the flow but keeps its full pill inside, so the
	// toolkit's own copy is the picture that follows the hand.
	row.Style(sty.When(held, sty.Of(
		sty.Position(sty.Absolute), sty.Top(0),
		sty.Width(0), sty.Height(tabHeight), sty.Overflow(sty.Clip), sty.Opacity(0),
	)))
	row.IgnoreInput(held)
	height := float32(tabHeight)
	if style == StyleChrome {
		height = 34
	}
	row.Children(func() {
		grow := ui.Box().Style(
			sty.Width(sl.width), sty.Height(height), sty.NoShrink(true), sty.Overflow(sty.Clip),
		)
		grow.Children(func() {
			s.pill(id, live, sl.width, style, dark, tooltipHidden)
		})
	})
}

// pill is the button and its content: icon, title, close slot, and the drag
// source that carries the tab. It reads its tab through live inside every
// binding that shows a mutable field, so an active mark or a dirty dot does
// not depend on the row being made again.
func (s *Strip) pill(id string, live func() StripTab, width float32, style Style, dark bool, tooltipHidden bool) {
	c := ui.Current()
	height := float32(tabHeight)
	radius := []float32{tabRadius}
	if style == StyleChrome {
		height = 34
		radius = []float32{tabRadius, tabRadius, 0, 0}
	}
	others := len(s.tabs.Peek()) > 1
	carried := func() dnd.Item {
		t := live()
		return dnd.Item{Kind: dnd.Note, ID: t.Path, Tab: t.ID, Label: t.Title}
	}
	b := ui.ButtonBase().Key("tab-pill-"+id).Style(
		sty.Width(width), sty.Height(height), sty.NoShrink(true), sty.Padding(0),
		sty.Radius(radius[0], radius[1:]...),
	).Label(func() string { return live().Title })
	// The pill itself carries the tab, as the old strip did: a press on the
	// title, the icon or the padding must start a tab drag, not fall through
	// to the bar's window drag. The transparent handle adds the same source
	// over the body, so both paths report the same carry.
	b = b.DragFrom(func() any {
		return dnd.Carried{Item: carried(), From: dnd.FromTabs}
	})
	if !tooltipHidden {
		// The tip is reactive: dnd.SuppressWhile empties it while the strip
		// drags a pill, and the host's hover card empties it too, so a tip
		// already attached goes as the press becomes a carry and the normal
		// text returns with the pill. A build-time test for dragging would
		// leave the tip that was attached before the drag started.
		b = b.Tooltip(dnd.SuppressWhile(func() string {
			if s.hideTooltip.Get() {
				return ""
			}
			return pillTooltip(live())
		}, s.dragging))
	}
	b.OnHover(func(in bool) {
		t := live()
		if in {
			s.hover.Set(HoverInfo{TabID: id, Title: t.Title, Path: t.Path, Rect: b.Bounds(), Valid: true})
			return
		}
		if s.hover.Peek().TabID == id {
			s.hover.Set(HoverInfo{})
		}
	})
	b.OnPress(func(down bool) { s.holdPress(id, down) })
	b.OnClick(func() { s.emit(StripAction{Kind: Activate, TabID: id}) })
	b.ContextMenu(func(m *ui.Menu) { tabMenu(m, live(), others, s) })
	hovered := func() bool { return s.hover.Get().TabID == id }
	bg := func() sty.Color { return s.pillBackground(live(), style, dark) }
	b.Children(func() {
		pressedInset := func() float32 {
			info := s.pressInfo.Get()
			if info.TabID != id {
				return 0
			}
			return width * (1 - s.press.Get()) / 2
		}
		// The fill is a layer of the pill's own, never a child in its row. It is
		// always there and follows the state, so a pill lifted into the hand
		// takes its surface without the row being made anew under the drag.
		ui.Box().Key("tab-pill-bg-"+id).Style(
			sty.Position(sty.Absolute),
			sty.Left(pressedInset), sty.Right(pressedInset), sty.Top(0), sty.Bottom(0),
			sty.Radius(radius[0], radius[1:]...), sty.Background(bg),
		).IgnoreInput(true)
		attrs := []sty.Attr{
			sty.Width(sty.Fill), sty.Height(sty.Fill),
			sty.Padding(0, tabPadEndFor(), 0, tabPadX),
			sty.Gap(tabInnerGap), sty.Align(sty.Center), sty.ZIndex(1),
		}
		content := ui.Row().Style(attrs...)
		content.Children(func() {
			// The leading picture follows the tab's own state and thumbnail: it
			// is one row's paint, so remaking it moves no neighbour.
			ui.Dynamic(func() {
				t := live()
				iconTint := theme.SidebarIconQuiet(dark)
				if t.Active {
					iconTint = theme.SidebarIcon(dark)
				}
				thumbnail.Draw(thumbnail.Request{
					Bitmap: t.Thumbnail, Size: tabIcon, Tint: iconTint,
					Fallback: tabLeadingIcon(t), Edge: theme.PaperBorder(dark),
				})
			})
			titleTint := func() sty.Color {
				if live().Active || hovered() {
					return theme.SidebarText(dark)
				}
				return theme.SidebarIcon(dark)
			}
			title := ui.Text(func() string { return live().Title }).Style(
				sty.FontSize(13), sty.SingleLine(true), sty.Ellipsis("…"),
				sty.Grow(1), sty.MinWidth(0), sty.TextColor(titleTint),
			)
			title.OnClick(func() { s.emit(StripAction{Kind: Activate, TabID: id}) })
			title.OnPress(func(down bool) { s.holdPress(id, down) })
			closeButton(id, live, dark, hovered, s)
			// The interaction layer is transparent: it takes the pointer over the
			// pill's body and is the toolkit's drag source, so the copy the
			// engine paints follows the hand without adding a second picture of
			// the pill over the bar. The close slot keeps its own hit area.
			handle := ui.Box().Style(
				sty.Position(sty.Absolute), sty.Left(-tabPadX), sty.Top(0),
				sty.Right(tabClose+tabPadEndFor()+4), sty.Bottom(0),
				sty.ZIndex(2), sty.Cursor(sty.CursorPointer),
			)
			handle.OnClick(func() { s.emit(StripAction{Kind: Activate, TabID: id}) })
			handle.OnPress(func(down bool) { s.holdPress(id, down) })
			// The pill itself owns the hover, not this body layer: the close
			// slot is inside the pill too, and moving from the body onto it must
			// not clear the hover that keeps the slot visible and clickable.
			handle.ContextMenu(func(m *ui.Menu) { tabMenu(m, live(), others, s) })
			handle = handle.DragFrom(func() any {
				return dnd.Carried{Item: carried(), From: dnd.FromTabs}
			})
			handle.OnDragging(func(on bool) {
				if on {
					s.beginDrag(id)
					return
				}
				s.endDrag()
			})
			handle.OnDragMissed(func(at ui.Point) {
				t := live()
				size := c.Size().Get()
				if decision := DecideRelease(t, at, ui.Rect{W: size.Width, H: size.Height}); decision.Kind == ReleaseOpenElsewhere {
					s.emit(StripAction{Kind: OpenInNewWindow, TabID: decision.TabID, Path: decision.Path})
				}
			})
		})
	})
	// A transparent resting pill takes the hover fill; the chosen one has its
	// own surface. This follows the live active mark, so the two pills that
	// trade it when another tab is chosen trade the hover state too.
	b.Style(sty.When(func() bool {
		return s.restingBackground(live(), style, dark) == (sty.Color{})
	}, sty.Of(sty.Hover(sty.Background(sty.Palette.SurfaceHover)))))
}

// pillBackground is the pill's own fill for its state. A lifted pill is an
// object: it takes the surface the chosen tab would have in this style.
func (s *Strip) pillBackground(tab StripTab, style Style, dark bool) sty.Color {
	held := s.dragging.Get() && s.dragID.Get() == tab.ID
	switch {
	case held:
		switch style {
		case StyleInline:
			return theme.SidebarSelected(dark).Over(theme.Paper(dark))
		case StyleChrome:
			return theme.SidebarSelected(dark).Over(theme.Chrome(dark))
		default:
			return liftedPaper(dark)
		}
	}
	return s.restingBackground(tab, style, dark)
}

// restingBackground is the pill's fill when it is not in the hand.
func (s *Strip) restingBackground(tab StripTab, style Style, dark bool) sty.Color {
	switch {
	case tab.Active && style == StyleInline:
		return theme.SidebarSelected(dark).Over(theme.Paper(dark))
	case tab.Active:
		return theme.Paper(dark)
	case style == StyleChrome:
		return theme.SidebarSelected(dark).Over(theme.Chrome(dark))
	}
	return sty.Color{}
}

// installDrag wires the bar's pointer moves into the strip's own reorder. The
// bar is the drag's one drop target while a pill is carried — the pills below
// it name no target of their own — so every move reaches this, over a pill as
// well as over the space between two.
func (s *Strip) installDrag(bar ui.Element, stripLeft float32, mode Mode) {
	bar.OnDragMove(func(carried dnd.Carried, at ui.Point) {
		if carried.From != dnd.FromTabs || !s.dragging.Peek() {
			return
		}
		px, _, ok := bar.WindowToLocal(at.X, at.Y)
		if !ok {
			return
		}
		tabs := s.rows()
		dragged := -1
		for i, tab := range tabs {
			if tab.ID == carried.Tab {
				dragged = i
				break
			}
		}
		if dragged < 0 {
			return
		}
		local := px - stripLeft + s.scroll.X()
		// Entering a pill from its left and from its right are two different
		// places. A move under half a DIP keeps the last direction, so a hand
		// resting on a pill cannot flip the place.
		if !s.hasLast || local-s.lastX > 0.5 {
			s.forward = true
		} else if local-s.lastX < -0.5 {
			s.forward = false
		}
		s.lastX, s.hasLast = local, true
		widths := allocateTabs(tabs, s.ctx)
		insert := dropIndex(local, widths, restPlaces(widths), dragged, s.forward)
		insert = max(0, min(insert, len(tabs)-1))
		// The place the gap shows and the place a release asks for are one
		// value, decided here, on every move.
		s.gapIndex, s.hasGap = insert, true
		s.gapAt.Set(insert)
		s.dropIndex.Set(insert)
		width := s.gapWidth(tabs, widths, carried.Tab)
		s.ghostLocal.Set(local - width/2)
		s.moveGhost(at, width)
	})
}

// moveGhost puts the drag's ghost where the hand is, centred on the pointer.
// The values are paint-time poses, so the ghost travels with no rebuild.
func (s *Strip) moveGhost(at ui.Point, width float32) {
	s.ghostX.Jump(at.X - width/2)
	s.ghostY.Jump(at.Y - tabHeight/2)
}

// installZone makes the bar a drop target for notes and for its own pills.
func (s *Strip) installZone(bar ui.Element, dark bool) {
	over := dnd.Takes(bar, dnd.Zone{
		Accepts: []dnd.Kind{dnd.Note, dnd.File},
		Refuse: func(carried dnd.Carried) bool {
			return carried.From != dnd.FromTabs && carried.ID == ""
		},
		Drop: func(carried dnd.Carried) {
			if carried.From == dnd.FromTabs {
				to := s.lastDrop
				if s.hasGap {
					to = s.gapIndex
				}
				s.lastDrop = -1
				if to >= 0 {
					// The drop lands in the order the hand promised, without
					// waiting for the host to apply it. The held row started at
					// the ghost's place, so its ordinary transition carries it
					// from the hand to the gap.
					s.tabs.Set(moveTabTo(s.rows(), carried.Tab, to))
					s.dragID.Set("")
					s.setDragShown(false)
					s.emit(StripAction{Kind: MoveTab, TabID: carried.Tab, Index: to})
				}
				return
			}
			s.emit(StripAction{Kind: OpenPath, Path: carried.ID})
		},
	})
	carriedOver := dnd.Over(bar)
	ui.Show(func() bool {
		from := carriedOver.Get().From
		return over.Get() && from != "" && from != dnd.FromTabs
	}, func() {
		bar.DrawOver(func(p *ui.Painter, box ui.Rect) {
			dnd.DropOverlay(p, box, tabRadius, dark)
		})
	})
}

// beginDrag takes the pill out of the flow at its own place and opens the gap
// there at once: the strip answers the pickup, not the first move off the pill.
func (s *Strip) beginDrag(id string) {
	tabs := s.rows()
	index := 0
	for i, tab := range tabs {
		if tab.ID == id {
			index = i
			break
		}
	}
	s.dragID.Set(id)
	s.gapIndex, s.hasGap = index, true
	s.gapAt.Set(index)
	s.dropIndex.Set(index)
	s.lastDrop = -1
	s.lastX, s.hasLast, s.forward = 0, false, true
	s.freeze.Set(false)
	s.dragging.Set(true)
	s.dragShown.Set(true)
	// The first move lands the ghost exactly; this keeps the pickup frame from
	// showing it at the strip's origin.
	widths := allocateTabs(tabs, s.ctx)
	if index < len(widths) {
		s.ghostLocal.Set(restPlaces(widths)[index])
	}
	if h := s.hover.Peek(); h.Valid && h.TabID == id {
		s.moveGhost(ui.Point{X: h.Rect.X + h.Rect.W/2, Y: h.Rect.Y + h.Rect.H/2}, h.Rect.W)
	}
}

// endDrag puts the pill back. The place the strip last promised is kept for
// the drop callback, which the toolkit runs just after this.
func (s *Strip) endDrag() {
	if s.hasGap {
		s.lastDrop = s.gapIndex
	}
	s.dragging.Set(false)
	s.dragID.Set("")
	s.setDragShown(false)
	s.freeze.Set(false)
	s.hasGap = false
	s.gapAt.Set(-1)
	s.dropIndex.Set(0)
	s.lastX, s.hasLast = 0, false
}

// holdPress squeezes the pill while the pointer holds it and springs it back,
// with a small overshoot, when it is let go.
func (s *Strip) holdPress(id string, down bool) {
	if down {
		if s.pressInfo.Peek().Valid {
			return
		}
		s.pressInfo.Set(PressInfo{TabID: id, Valid: true})
		s.press.Animate(1-theme.PressDepth, motion.Press)
		return
	}
	if s.pressInfo.Peek().TabID != id {
		return
	}
	s.pressInfo.Set(PressInfo{})
	// The sprung release starts from the full squeeze, as the house press
	// curve did, then overshoots a hair and settles.
	start := 1 - theme.PressDepth
	s.press.Jump(start)
	overshoot := 1 + theme.PressDepth*0.33
	frames := []ui.Keyframe{
		{At: 0, Value: start},
		{At: motion.PressRelease * 35 / 100, Value: overshoot, Ease: ui.EaseOut},
		{At: motion.PressRelease, Value: 1, Ease: ui.EaseInOut},
	}
	s.press.Play(frames)
}

// watchReveal follows the active tab into view. A restored strip waits for its
// first measured frame and then puts the active tab in view at once; a later
// activation scrolls on the house spring.
func (s *Strip) watchReveal() {
	c := ui.Current()
	ui.Effect(func() {
		_ = s.tabs.Get()
		_ = s.reveal.Get()
		active := s.activeKey()
		maxX := s.scroll.MaxX()
		// The strip's own viewport is what the reveal lines the tab up in.
		// It is known from the last laid-out frame even when MaxX still
		// belongs to the tabs before an add; the content width read beside
		// it is the new range. Only before the first measured frame is
		// there nothing to reveal against.
		room := s.viewportW
		if room <= 0 {
			room = s.contentWidth() - maxX
		}
		if room <= 0 || (maxX <= 0 && s.viewportW <= 0) {
			s.lastActive = active
			return
		}
		if !s.entered {
			s.entered = true
			s.lastActive = active
			if target, ok := s.revealTarget(active, room); ok {
				s.scroll.ScrollTo(target, s.scroll.Y())
			}
			return
		}
		if active == s.lastActive {
			return
		}
		s.lastActive = active
		target, ok := s.revealTarget(active, room)
		if !ok {
			return
		}
		if c.Preferences().ReduceMotion {
			s.scroll.ScrollTo(target, s.scroll.Y())
			return
		}
		s.scroll.ScrollTo(target, s.scroll.Y(), motion.HouseSpring)
	})
}

// watchClamp keeps the strip's offset inside its content when a tab closes or
// the window narrows.
func (s *Strip) watchClamp() {
	ui.Effect(func() {
		maxX := s.scroll.MaxX()
		x := s.scroll.X()
		if maxX >= 0 && x > maxX+0.01 {
			s.scroll.ScrollTo(maxX, s.scroll.Y())
		}
	})
}

// emit is held on Strip in strip.go.

// tooltip helpers ------------------------------------------------------------

// pillTooltip names a note the two ways the app does: by its title and by its
// file's name.
func pillTooltip(tab StripTab) string {
	name := strings.TrimSuffix(filepath.Base(tab.Path), filepath.Ext(tab.Path))
	if tab.Path == "" || name == "" || name == tab.Title {
		return tab.Title
	}
	return tab.Title + " · " + name
}

// liftedPaper is the paper a lifted pill is cut from.
func liftedPaper(dark bool) sty.Color {
	if dark {
		return theme.SidebarSelected(true).Over(theme.Paper(true))
	}
	return theme.Paper(false)
}

// tabLeadingIcon is the glyph a tab wears until its thumbnail is ready.
func tabLeadingIcon(tab StripTab) *ui.SVG {
	if tab.Image {
		return icons.WikiImage()
	}
	return icons.Note()
}

// closeButton is the tab's close slot. A dirty tab shows a dot in the same box
// and swaps in the × while the pill is hovered. It follows the tab's live
// dirty and active marks, so those do not remake the row.
func closeButton(id string, live func() StripTab, dark bool, pillHover func() bool, owner *Strip) {
	own := ui.NewSignal(false)
	b := ui.ButtonBase().Style(
		sty.Width(tabClose), sty.Height(tabClose), sty.NoShrink(true), sty.Padding(0),
		// Above the transparent body layer, so the slot's own hit area wins
		// wherever the two can meet.
		sty.ZIndex(3),
		sty.Radius(tabClose/2), sty.Hover(sty.Background(sty.Palette.SurfaceHover)),
	).Label(func() string { return closeLabel(live().Title) }).Tooltip(i18n.CommonClose())
	// The slot stays live while the pointer is on the pill or on the slot
	// itself. The slot's own state makes it independent of the body layer's
	// enter/leave order.
	visible := func() bool { return live().Active || pillHover() || own.Get() }
	b.Style(sty.Opacity(func() float32 {
		if visible() {
			return 1
		}
		return 0
	}))
	b.IgnoreInput(func() bool { return !visible() })
	b.OnClick(func() { owner.emit(StripAction{Kind: Close, TabID: id}) })
	b.OnHover(own.Set)
	closeMark := func() {
		tint := func() sty.Color {
			if own.Get() {
				return theme.SidebarIcon(dark)
			}
			return theme.SidebarIconQuiet(dark)
		}
		ui.Icon(icons.CloseMark()).Style(sty.Width(11), sty.Height(11), sty.TextColor(tint))
	}
	dot := func() {
		ui.Box().Style(sty.Width(tabDot), sty.Height(tabDot), sty.Radius(tabDot/2), sty.Background(theme.SidebarIconQuiet(dark)))
	}
	b.Children(func() {
		// The × when the tab is clean or the pointer is on it; the dot for unsaved
		// changes otherwise. One Show, so a dirty mark arriving swaps the mark in
		// place instead of remaking the close slot.
		ui.Show(func() bool { return !live().Dirty || pillHover() }, closeMark, dot)
	})
}

// closeLabel keeps each close button addressable by its tab's title.
func closeLabel(title string) string {
	if title == "" {
		return i18n.CommonClose()
	}
	return i18n.CommonClose() + " " + title
}

// homeButton is the Home location, drawn as one more pill.
func homeButton(active bool, style Style, dark bool, owner *Strip) ui.Element {
	b := ui.ButtonBase().Style(
		sty.Width(tabHeight), sty.Height(tabHeight), sty.NoShrink(true), sty.Padding(0), sty.Radius(tabRadius),
	).Label(homeLabel).Tooltip(homeLabel)
	tint := theme.SidebarIcon(dark)
	switch {
	case active && style == StyleInline:
		b.Style(sty.Background(theme.SidebarSelected(dark).Over(theme.Paper(dark))))
		tint = theme.SidebarText(dark)
	case active:
		b.Style(sty.Background(theme.Paper(dark)))
		tint = theme.SidebarText(dark)
	default:
		b.Style(sty.Hover(sty.Background(sty.Palette.SurfaceHover)))
	}
	b.OnClick(func() { owner.emit(StripAction{Kind: Home}) })
	b.Children(func() { ui.Icon(icons.Home()).Style(sty.Width(14), sty.Height(14), sty.TextColor(tint)) })
	return b
}

func navButton(icon *ui.SVG, label string, enabled bool, owner *Strip, kind StripActionKind) {
	c := ui.Current()
	tint := theme.SidebarIcon(c.Theme().Dark)
	if !enabled {
		tint = tint.Alpha(0.35)
	}
	b := ui.ButtonBase().Style(
		sty.Width(navSize), sty.Height(navSize), sty.NoShrink(true), sty.Padding(0), sty.Radius(7),
	).Label(label).Tooltip(label)
	if enabled {
		b.Style(sty.Hover(sty.Background(sty.Palette.SurfaceHover)))
		b.OnClick(func() { owner.emit(StripAction{Kind: kind}) })
	}
	b.Children(func() {
		ui.Icon(icon).Style(sty.Width(14), sty.Height(14), sty.TextColor(tint))
	})
}

func plusButton(owner *Strip) ui.Element {
	c := ui.Current()
	label := i18n.DocumentNew()
	b := ui.ButtonBase().Style(
		sty.Width(tabHeight), sty.Height(tabHeight), sty.NoShrink(true), sty.Padding(0), sty.Radius(tabRadius),
	).Label(label).Tooltip(label)
	b.Style(sty.Hover(sty.Background(sty.Palette.SurfaceHover)))
	b.OnClick(func() { owner.emit(StripAction{Kind: NewTab}) })
	b.Children(func() {
		ui.Icon(icons.PlusMark()).Style(sty.Width(14), sty.Height(14), sty.TextColor(theme.SidebarIcon(c.Theme().Dark)))
	})
	return b
}

func iconButton(icon *ui.SVG, label string, owner *Strip, kind StripActionKind) {
	c := ui.Current()
	b := ui.ButtonBase().Style(
		sty.Width(controlSize), sty.Height(controlSize), sty.NoShrink(true), sty.Padding(0), sty.Radius(7),
	).Label(label).Tooltip(label)
	b.Style(sty.Hover(sty.Background(sty.Palette.SurfaceHover)))
	b.OnClick(func() { owner.emit(StripAction{Kind: kind}) })
	b.Children(func() {
		ui.Icon(icon).Style(sty.Width(14), sty.Height(14), sty.TextColor(theme.SidebarIcon(c.Theme().Dark)))
	})
}

func moreButton(items []MenuItem, owner *Strip) {
	c := ui.Current()
	label := i18n.DocumentMore()
	b := ui.ButtonBase().Style(
		sty.Width(controlSize), sty.Height(controlSize), sty.NoShrink(true), sty.Padding(0), sty.Radius(7),
	).Label(label).Tooltip(label)
	b.Style(sty.Hover(sty.Background(sty.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Icon(icons.More()).Style(sty.Width(14), sty.Height(14), sty.TextColor(theme.SidebarIcon(c.Theme().Dark)))
	})
	b.Menu(func(menu *ui.Menu) {
		for _, item := range items {
			it := menu.Item(item.Label).ID(item.ID)
			if !item.Enabled {
				it.Disabled(true)
			}
			it.OnClick(func() {
				owner.emit(StripAction{Kind: More, ItemID: item.ID})
			})
		}
	})
}

// tabMenu is the pill's context menu, shared by the pill and the transparent
// interaction layer over it.
func tabMenu(m *ui.Menu, tab StripTab, others bool, s *Strip) {
	m.Item(i18n.CommonClose()).OnClick(func() {
		s.emit(StripAction{Kind: Close, TabID: tab.ID})
	})
	m.Item(i18n.TabsCloseOthers()).Disabled(!others).OnClick(func() {
		s.emit(StripAction{Kind: CloseOthers, TabID: tab.ID})
	})
	m.Item(i18n.CommonRevealInSidebar()).Disabled(tab.Path == "").OnClick(func() {
		s.emit(StripAction{Kind: Reveal, TabID: tab.ID, Path: tab.Path})
	})
	m.Item(i18n.CommonCopyLink()).Disabled(tab.Path == "").OnClick(func() {
		s.emit(StripAction{Kind: CopyLink, TabID: tab.ID, Path: tab.Path, Label: tab.Title})
	})
	m.Item(i18n.DocumentCopyPathMenu()).Disabled(tab.Path == "").OnClick(func() {
		s.emit(StripAction{Kind: CopyPath, TabID: tab.ID, Path: tab.Path})
	})
}

// setDragShown flips the strip between its resting layout and the place a
// held pill would land. The change is structural (a gap appears, the held
// row leaves the flow), so it rebuilds the bar rather than reflowing the
// existing rows.
func (s *Strip) setDragShown(on bool) {
	if s.dragShown.Peek() == on {
		return
	}
	s.dragShown.Set(on)
}
