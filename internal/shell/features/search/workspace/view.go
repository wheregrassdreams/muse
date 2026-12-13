// Package searchui renders workspace search and translates interaction into
// typed actions. Query execution and navigation remain application concerns.
package workspace

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/image/thumbnail"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll/wheelscope"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

type Mode uint8

const (
	FullText Mode = iota
	Literal
)

type Availability uint8

const (
	Ready Availability = iota
	VaultRequired
	IndexBuilding
)

// SortMode is the order the surface shows its rows in. The engine's own
// order is relevance (or recency, for recent notes); Title is the surface's
// one alternative, and it never changes what the engine returned.
type SortMode uint8

const (
	SortNatural SortMode = iota
	SortTitle
)

type RecentItem struct {
	Path, Title, PathLabel string
	// Thumbnail is the row's picture when the host has one. A nil picture
	// draws the row's type glyph, so a loading or failed thumbnail does not
	// flicker the slot.
	Thumbnail *ui.Bitmap
}

type Result struct {
	Path, Title, PathLabel, Snippet string
	Offset                          int
	Revision                        string
	// Thumbnail is the row's picture when the host has one; nil keeps the
	// type glyph. The host fills it only for image paths and only while the
	// pane is visible.
	Thumbnail *ui.Bitmap
}

// View is a current, immutable snapshot supplied by the application. Results
// are already queried and ranked; this panel never scans or copies a vault.
type View struct {
	Availability  Availability
	Error         string
	Busy          bool
	CanChangeMode bool
	VaultName     string
	Recent        []RecentItem
	Results       []Result
	SearchIcon    *ui.SVG
	FileIcon      *ui.SVG
	IconTint      s.Color
}

type ActionKind uint8

const (
	QueryChanged ActionKind = iota + 1
	ModeChanged
	MoveSelection
	OpenRecent
	OpenResult
	Dismiss
)

type Action struct {
	Kind   ActionKind
	Query  string
	Mode   Mode
	Index  int
	Recent RecentItem
	Result Result
}

func render(state *state, view View, dispatch func(Action)) {
	c := ui.Current()
	if state == nil {
		return
	}
	state.syncSignals()
	t := c.Theme()
	reduce := c.Preferences().ReduceMotion
	now := c.Now()
	p, closing, done := state.motion(now, reduce)
	if done {
		state.visible = false
		state.visibleSig.Set(false)
		return
	}
	state.visible = true
	state.visibleSig.Set(true)
	scale, alpha := surfacePose(p, closing)
	if reduce {
		scale, alpha, p = 1, 1, 1
	}
	state.scaleSig.Set(scale)
	state.alphaSig.Set(alpha)
	if !reduce && !done {
		state.animate(c)
	}

	// The dialog sets its signal false on Escape or a press outside. The
	// app's close runs then, and the layer is held back open for the exit
	// motion, which clears the signal when it lands.
	ui.Watch(state.visibleSig.Get, func(visible, was bool) {
		if visible || !was || !state.open || state.closing {
			return
		}
		state.close()
		state.visibleSig.Set(true)
		action := Action{Kind: Dismiss}
		state.apply(action)
		dispatchAction(dispatch, action)
	})

	submit := func() { dispatchOpenSelection(state, view, state.items(view), dispatch) }
	ui.Shortcut(0, ui.KeyEnter, submit)
	ui.Shortcut(0, ui.KeyUp, func() {
		state.moveSelection(-1, len(state.items(view)), dispatch)
	})
	ui.Shortcut(0, ui.KeyDown, func() {
		state.moveSelection(1, len(state.items(view)), dispatch)
	})

	var body ui.Element
	ui.DialogBase(state.visibleSig, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(func() s.Color {
			return s.RGBA(0, 0, 0, backdropAlpha(t.Dark)*state.alphaSig.Get())
		}))
		panel.Style(s.Width(surface.paneW), s.Height(surface.paneH),
			s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(90)), s.Padding(0), s.Gap(0), s.Radius(surface.paneRadius),
			s.Background(paneFill(t.Dark)), s.BorderWidth(1), s.BorderColor(paneBorder(t.Dark)),
			s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: s.RGBA(0, 0, 0, shadowClose(t.Dark))}),
			s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 20, Spread: shadowSpread(t.Dark), Color: s.RGBA(0, 0, 0, shadowFar(t.Dark))}),
			s.Overflow(s.Clip),
			s.Opacity(func() float32 { return state.alphaSig.Get() }),
			s.Scale(func() float32 { return state.scaleSig.Get() }),
			s.Origin(0.5, 0.5))
		panel.Children(func() {
			renderHeader(state, view, dispatch, submit)
			// Every structural change bumps revSig: the strip, the rows
			// and the footer are made again from the new state.
			ui.Dynamic(func() {
				state.revSig.Get()
				items := state.items(view)
				state.visibleCount = len(items)
				state.selected = clampSelection(state.selectedNow(), len(items))
				if state.selSig != nil {
					state.selSig.Set(state.selected)
				}
				divider(t)
				renderFilterStrip(state, view, t)
				divider(t)
				body = renderBody(state, view, items, dispatch, t)
				divider(t)
				renderFooter(t)
			})
		})
		// The pane owns the wheel, dim included: the list scrolls, and at
		// its end the wheel stops instead of moving the page behind the
		// dialog.
		wheelscope.Claim(backdrop, body, state.scroll)
	})
	motion.Frame(state.visible && !reduce && (state.closing || p < 1))
}

// surfaceFrame paces the surface's own open/close motion.
const surfaceFrame = 16 * time.Millisecond

// animate advances the surface's open/close pose while it still moves. The
// motion's own clock stays the one source of the endpoints.
func (s *state) animate(c *ui.Context) {
	if s == nil || c == nil {
		return
	}
	c.After(surfaceFrame, func() {
		p, closing, _ := s.motion(c.Now(), false)
		scale, alpha := surfacePose(p, closing)
		s.scaleSig.Set(scale)
		s.alphaSig.Set(alpha)
		if closing && p <= 0 {
			s.visible = false
			s.closing = false
			s.visibleSig.Set(false)
			return
		}
		if !closing && p >= 1 {
			return
		}
		s.animate(c)
	})
}

// moveSelection moves the row selection by step, wrapping at either end,
// and reports it through the same typed action the host sees.
func (s *state) moveSelection(step, count int, dispatch func(Action)) {
	if s == nil || count <= 0 {
		return
	}
	next := (s.selectedNow() + step + count) % count
	action := Action{Kind: MoveSelection, Index: next}
	s.apply(action)
	dispatchAction(dispatch, action)
}

func divider(t *ui.Theme) {
	ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(theme.Divider(t.Dark)))
}

func backdropAlpha(dark bool) float32 {
	if dark {
		return surfaceBackdropDark
	}
	return surfaceBackdropLight
}

func shadowClose(dark bool) float32 {
	if dark {
		return 0.24
	}
	return 0.05
}

func shadowFar(dark bool) float32 {
	if dark {
		return 0.42
	}
	return 0.11
}

func shadowSpread(dark bool) float32 {
	if dark {
		return -8
	}
	return -6
}

func renderHeader(state *state, view View, dispatch func(Action), submit func()) {
	c := ui.Current()
	t := c.Theme()
	ui.Row().Style(s.Height(surface.fieldH), s.Padding(0, 24), s.Gap(12), s.Align(s.Center)).Children(func() {
		icon := view.SearchIcon
		if icon == nil {
			icon = componenticons.Search()
		}
		ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
		if strings.TrimSpace(view.VaultName) != "" {
			renderVaultChip(state, view.VaultName, dispatch, t)
		}

		ui.Row().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			input := ui.TextInputBase(state.querySig).
				Placeholder("").
				OnSubmit(submit).
				OnTextKey(func(k ui.TextKey) bool {
					count := len(state.items(view))
					if count == 0 {
						return false
					}
					// A single-line input claims the arrows for its caret, so
					// the list takes them here, before that default, and the
					// footer's ↑↓ keeps working while the field has focus.
					if k.Mods == 0 && (k.Key == ui.KeyUp || k.Key == ui.KeyDown) {
						step := 1
						if k.Key == ui.KeyUp {
							step = -1
						}
						state.moveSelection(step, count, dispatch)
						return true
					}
					if k.Mods != ui.Ctrl || (k.Key != ui.KeyN && k.Key != ui.KeyP) {
						return false
					}
					step := 1
					if k.Key == ui.KeyP {
						step = -1
					}
					state.moveSelection(step, count, dispatch)
					return true
				}).Style(s.Grow(1), s.MinWidth(0), s.FontSize(15), s.TextColor(s.Palette.
				Text)).Label(i18n.MenuSearchWorkspace()).AutoFocus()

			input.Ref(&state.inputFocus)
			// The field is the view's own signal: an edit reports the new
			// query once, and the state owns filtering from there.
			ui.Watch(state.querySig.Get, func(query, _ string) {
				if query == state.query {
					return
				}
				state.setQuery(query)
				dispatchAction(dispatch, Action{Kind: QueryChanged, Query: query})
			})
			ui.Show(func() bool {
				return state.querySig.Get() == "" && !state.inputFocus.Focused()
			}, func() {
				// The reference's field has two inks: the word Search and the
				// quieter "/ to filter" affordance. A text input has one
				// placeholder colour, so the hint is a paint layer, ignoring
				// the pointer, and the input stays the click target.
				//
				// It is drawn only while the field is empty and unfocused.
				// Focused() is already true in this build on the pane's
				// first frame: AutoFocus asks for the field as it is made.
				// The layer is a later sibling of the input, so it paints
				// over it: while the field has focus, its caret and an input
				// method's composition would be hidden beneath the hint and
				// the field would read as unfocused. A focused empty field
				// shows its caret alone, as one being typed into.
				ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Align(s.Center), s.Gap(0)).IgnoreInput(true).Children(func() {
					ui.Text(i18n.SearchFieldPlaceholder()).Style(s.FontSize(15), s.TextColor(s.Palette.Text), s.SingleLine(true))
					ui.Text(" · "+i18n.SearchFieldHint()).Style(s.FontSize(15), s.TextColor(theme.SectionLabel(t.Dark)), s.SingleLine(true))
				})
			})
		})
		ui.Show(func() bool { return state.querySig.Get() != "" }, func() {
			renderClear(state, dispatch, t)
		})
		if view.CanChangeMode {
			ui.Dynamic(func() {
				state.modeSig.Get()
				renderModeChips(state, dispatch, t)
			})
		}
	})
}

func renderVaultChip(state *state, name string, dispatch func(Action), t *ui.Theme) {
	chip := ui.Row().Style(s.Height(surface.vaultH), s.Radius(surface.vaultH/2), s.Background(t.Surface), s.Padding(0, 3), s.Gap(6), s.Align(s.Center), s.NoShrink(true))
	chip.Children(func() {
		ui.Box().Style(s.Width(18), s.Height(18), s.Radius(5), s.Background(theme.Slot(t.Dark)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(componenticons.Library()).Style(s.Width(11), s.Height(11), s.TextColor(t.TextMuted))
		})
		ui.Text(name).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(t.Text), s.SingleLine(true), s.Ellipsis("…"), s.MaxWidth(150))
		closeButton := ui.ButtonBase().Style(s.Width(18), s.Height(18), s.Radius(9), s.Background(t.SurfacePressed), s.Hover(s.Background(t.SurfaceHover)), s.Justify(s.Center), s.Align(s.Center)).Label(i18n.SearchClose()).Tooltip(i18n.SearchClose())
		closeButton.OnClick(func() {
			state.close()
			action := Action{Kind: Dismiss}
			state.apply(action)
			dispatchAction(dispatch, action)
		})
		closeButton.Children(func() {
			ui.Icon(componenticons.Close()).Style(s.Width(10), s.Height(10), s.TextColor(t.TextMuted))
		})
	})
}

func renderClear(state *state, dispatch func(Action), t *ui.Theme) {
	clear := ui.ButtonBase().Style(s.Width(20), s.Height(20), s.Radius(10), s.Hover(s.Background(t.SurfaceHover)), s.Justify(s.Center), s.Align(s.Center), s.NoShrink(true)).Label(i18n.SearchClear()).
		Tooltip(i18n.SearchClear())
	clear.OnClick(func() {
		state.setQuery("")
		dispatchAction(dispatch, Action{Kind: QueryChanged, Query: ""})
		state.focusInput()
	})
	clear.Children(func() {
		ui.Icon(componenticons.Close()).Style(s.Width(11), s.Height(11), s.TextColor(t.TextMuted))
	})
}

func renderModeChips(state *state, dispatch func(Action), t *ui.Theme) {
	ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		modeChip(state, dispatch, t, FullText, i18n.WorkspaceSearchFullText())
		modeChip(state, dispatch, t, Literal, i18n.WorkspaceSearchLiteral())
	})
}

func modeChip(state *state, dispatch func(Action), t *ui.Theme, mode Mode, label string) {
	active := state.mode == mode
	style := []s.Attr{s.Height(surface.modeH), s.Radius(surface.modeRadius), s.Padding(0, 7)}
	if active {
		style = append(style, s.Background(theme.RowSelected(t.Dark)))
	} else {
		style = append(style, s.Hover(s.Background(theme.RowHover(t.SurfaceHover))))
	}
	chip := ui.ButtonBase().Style(style...).Label(label)
	chip.OnClick(func() {
		if active {
			return
		}
		action := Action{Kind: ModeChanged, Mode: mode}
		state.apply(action)
		dispatchAction(dispatch, action)
	})
	ink, weight := t.TextMuted, 500
	if active {
		ink, weight = t.Text, 600
	}
	chip.Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Weight(weight)), s.TextColor(ink), s.SingleLine(true))
	})
}

func renderFilterStrip(state *state, view View, t *ui.Theme) {
	ui.Row().Style(s.Height(surface.stripH), s.Padding(0, 24), s.Align(s.Center), s.Gap(18)).Children(func() {
		filterChip(state, t, "", i18n.SearchFilterAll())
		for _, scope := range state.scopes(view) {
			filterChip(state, t, scope, scopeLabel(scope))
		}
	})
}

func filterChip(state *state, t *ui.Theme, scope, label string) {
	active := state.scope == scope
	style := []s.Attr{s.Height(surface.chipH), s.Radius(surface.chipRadius), s.Padding(0, 8)}
	if !active {
		style = append(style, s.Hover(s.Background(theme.RowHover(t.SurfaceHover))))
	}
	chip := ui.ButtonBase().Style(style...).
		Label(i18n.SearchFilterScopeLabel() + ": " + label)
	chip.OnClick(func() { state.setScope(scope) })
	ink, weight := t.TextMuted, 500
	if active {
		ink, weight = t.Text, 600
	}
	chip.Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Weight(weight)), s.TextColor(ink), s.SingleLine(true))
	})
}

func renderBody(state *state, view View, items []int, dispatch func(Action), t *ui.Theme) ui.Element {
	body := ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(0))
	var list ui.Element
	body.Children(func() {
		querying := strings.TrimSpace(state.query) != ""
		if !querying {
			renderSectionHeader(state, view, len(items), true, t)
			if len(view.Recent) == 0 {
				renderNotice(t, i18n.WorkspaceRecentEmpty(), i18n.SearchRecentEmptyHint())
				return
			}
			list = renderList(state, view, items, dispatch, t, true)
			return
		}
		switch view.Availability {
		case VaultRequired:
			renderNotice(t, "", i18n.WorkspaceSearchHint())
			return
		case IndexBuilding:
			title := i18n.VaultIndexBuilding()
			hint := ""
			if view.Error != "" {
				hint = i18n.WorkspaceSearchIndexUnavailable(view.Error)
			}
			renderNotice(t, title, hint)
			return
		}
		renderSectionHeader(state, view, len(items), false, t)
		if view.Error != "" {
			ui.Text(i18n.WorkspaceSearchFailed(view.Error)).Style(s.FontSize(11), s.TextColor(t.Danger), s.Padding(4, 24))
		}
		switch {
		case view.Busy && len(items) == 0:
			// The section header already says the search is running; a second
			// copy in the middle of the sheet would read as two states.
			return
		case len(items) == 0:
			renderNotice(t, i18n.SearchEmptyTitle(), i18n.SearchEmptyHint())
		default:
			list = renderList(state, view, items, dispatch, t, false)
		}
	})
	return list
}

func renderSectionHeader(state *state, view View, count int, recent bool, t *ui.Theme) {
	ui.Row().Style(s.Height(surface.sectionH), s.Padding(0, surface.rowInset+surface.rowPad), s.Align(s.Center)).Children(func() {
		left := i18n.SearchSectionResults(count)
		switch {
		case recent:
			left = i18n.SearchSectionRecent()
		case view.Busy:
			left = i18n.VaultSearching()
		}
		ui.Text(left).Style(s.FontSize(10.5), s.FontWeight(650), s.TextColor(theme.SectionLabel(t.Dark)), s.SingleLine(true), s.Ellipsis("…"))
		ui.Spacer()
		renderSort(state, recent, t)
	})
}

func renderSort(state *state, recent bool, t *ui.Theme) {
	label := i18n.SearchSortRelevance()
	if recent {
		label = i18n.SearchSortNatural()
	}
	if state.sort == SortTitle {
		label = i18n.SearchSortTitle()
	}
	sort := ui.ButtonBase().Style(s.Height(24), s.Radius(6), s.Padding(0, 8), s.Hover(s.Background(theme.RowHover(t.SurfaceHover)))).
		Label(i18n.SearchSortTooltip()).Tooltip(i18n.SearchSortTooltip())
	sort.OnClick(func() { state.toggleSort() })
	sort.Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text("→").Style(s.FontSize(12), s.TextColor(t.Text), s.SingleLine(true))
			ui.Text(label).Style(s.FontSize(11.5), s.TextColor(t.Text), s.SingleLine(true))
		})
	})
}

func renderList(state *state, view View, items []int, dispatch func(Action), t *ui.Theme, recent bool) ui.Element {
	type listRow struct {
		index int
		key   string
	}
	rows := make([]listRow, 0, len(items))
	for i := range items {
		original := items[i]
		key := fmt.Sprintf("stale-%d", i)
		if recent {
			if original >= 0 && original < len(view.Recent) {
				key = view.Recent[original].Path
			}
		} else if original >= 0 && original < len(view.Results) {
			key = view.Results[original].Path
		}
		rows = append(rows, listRow{index: i, key: key})
	}
	showScrollbar := scrollVisible(state)
	list := ui.List(rows, func(row listRow) string { return row.key }, func(row listRow, _ ui.ListRow) {
		i := row.index
		if i < 0 || i >= len(items) {
			return
		}
		original := items[i]
		var result Result
		if recent {
			if original < 0 || original >= len(view.Recent) {
				return
			}
			item := view.Recent[original]
			// The row draws the item's picture when the host supplied one;
			// dropping it here made a recent image ask for a thumbnail and
			// then show only its type glyph.
			result = Result{Path: item.Path, Title: item.Title, PathLabel: item.PathLabel, Thumbnail: item.Thumbnail}
		} else {
			if original < 0 || original >= len(view.Results) {
				return
			}
			result = view.Results[original]
		}
		renderResultRow(result, i, state.selSig, func() {
			state.selectResult(i, false)
			if recent {
				item := view.Recent[original]
				dispatchAction(dispatch, Action{Kind: OpenRecent, Index: original, Recent: item})
			} else {
				dispatchAction(dispatch, Action{Kind: OpenResult, Index: original, Result: result})
			}
		})
	}).RowHeight(surface.rowH)
	list.Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(0), s.Padding(0, surface.rowInset))
	list.TrackScroll(state.scroll)
	list.Scrollbars(showScrollbar).KeepScrollbars(showScrollbar)
	if state.revealSelection && state.selected >= 0 && state.selected < len(items) {
		list.ScrollTo(state.selected, 0)
		state.revealSelection = false
	}
	return edgefade.Attach(list.Element, state.scroll, paneFill(t.Dark), edgefade.SmallReach)
}

func renderResultRow(result Result, index int, selected *ui.Signal[int], open func()) {
	c := ui.Current()
	t := c.Theme()
	pathLabel := result.PathLabel
	if pathLabel == "" {
		pathLabel = result.Path
	}
	// Selection and hover are two paints: the selected row takes the row token
	// and never the hover wash, so a reader can tell where the next Enter goes.
	// A hover is a state of the row element, and a style state's attributes
	// are constants: the row keeps the hover in its own signal instead.
	hovered := ui.NewSignal(false)
	row := ui.ButtonBase().Label(i18n.WorkspaceSearchResultLabel(pathLabel)).
		Style(s.Width(s.Fill), s.Height(surface.rowH), s.NoShrink(true), s.Radius(surface.rowRadius), s.Padding(0, surface.rowPad), s.Cursor(s.CursorPointer),
			s.Background(func() s.Color {
				switch {
				case selected.Get() == index:
					return theme.RowSelected(t.Dark)
				case hovered.Get():
					return theme.RowHover(s.Palette.SurfaceHover)
				}
				return s.Color{}
			}))
	row.OnHover(func(in bool) { hovered.Set(in) })
	row.OnClick(open).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(surface.rowGap)).Children(func() {
			slot := ui.Box().Style(s.Width(surface.slotSize), s.Height(surface.slotSize), s.Radius(surface.slotRadius), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				s.Background(func() s.Color {
					// The reference's tile is #222 on #171717, the same value
					// as its selected-row wash. On the selected row it is the
					// row itself and disappears, so only an unselected row
					// paints it.
					if selected.Get() == index {
						return s.Color{}
					}
					return theme.RowSelected(t.Dark)
				}))
			slot.Children(func() {
				// An image row shows its own picture in the slot once the
				// shared store has it. The picture covers the same 40 DIP
				// rounded square as the glyph's tile, cropped square by the
				// store, and takes the sidebar's half-pixel edge so a dark
				// photograph still has a boundary against the pane. Until it
				// is ready, the type glyph is exactly what the row drew
				// before; a Markdown or other file row never has a bitmap.
				if result.Thumbnail != nil {
					thumbnail.Draw(thumbnail.Request{
						Bitmap: result.Thumbnail, Size: surface.slotSize,
						Radius: surface.slotRadius, Edge: theme.PaperBorder(t.Dark),
					})
					return
				}
				ui.Icon(typeGlyph(result.Path)).Style(s.Width(surface.glyphSize), s.Height(surface.glyphSize), s.TextColor(theme.SidebarIconQuiet(t.Dark)))
			})
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Start), s.Gap(2)).Children(func() {
				ui.Text(result.Title).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("…"))
				ui.Text(typeCaption(result.Path)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
			})
		})
	})
}

func renderNotice(t *ui.Theme, title, hint string) {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(0, 24)).Children(func() {
		ui.Icon(componenticons.Search()).Style(s.Width(22), s.Height(22), s.TextColor(theme.SectionLabel(t.Dark)))
		if title != "" {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(t.TextMuted), s.TextAlign(s.Center), s.SingleLine(true), s.Ellipsis("…"))
		}
		if hint != "" {
			ui.Text(hint).Style(s.FontSize(11), s.TextColor(theme.SectionLabel(t.Dark)), s.TextAlign(s.Center), s.MaxWidth(380))
		}
	})
}

func renderFooter(t *ui.Theme) {
	ui.Row().Style(s.Height(surface.footerH), s.Padding(0, 24), s.Align(s.Center), s.Gap(18)).Children(func() {
		footerKeys(t)
	})
}

func scrollVisible(state *state) bool {
	c := ui.Current()
	return state.indicator.Visible(c.Now(), state.scroll.X(), state.scroll.Y())
}

func clampSelection(selected, count int) int {
	if count == 0 {
		return 0
	}
	return max(0, min(selected, count-1))
}

func dispatchOpenSelection(state *state, view View, items []int, dispatch func(Action)) {
	if len(items) == 0 || state.selected < 0 || state.selected >= len(items) {
		return
	}
	original := items[state.selected]
	if strings.TrimSpace(state.query) == "" {
		if original < 0 || original >= len(view.Recent) {
			return
		}
		dispatchAction(dispatch, Action{Kind: OpenRecent, Index: original, Recent: view.Recent[original]})
		return
	}
	if view.Availability == Ready && original >= 0 && original < len(view.Results) {
		dispatchAction(dispatch, Action{Kind: OpenResult, Index: original, Result: view.Results[original]})
	}
}

func dispatchAction(dispatch func(Action), action Action) {
	if dispatch != nil {
		dispatch(action)
	}
}
