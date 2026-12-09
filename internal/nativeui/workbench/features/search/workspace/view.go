// Package searchui renders workspace search and translates interaction into
// typed actions. Query execution and navigation remain application concerns.
package workspace

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	componenticons "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/icons"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/thumbnail"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/motion"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/overflowfade"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/wheelscope"
	"github.com/wheregrassdreams/tarn/internal/theme"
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
	IconTint      ui.Color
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

func render(c *ui.Context, state *state, view View, dispatch func(Action)) {
	if state == nil || !state.visible {
		return
	}
	now := c.Now()
	t := c.Theme()
	reduce := c.Preferences().ReduceMotion
	p, closing, done := state.motion(now, reduce)
	if done {
		state.visible = false
		return
	}
	scale, alpha := surfacePose(p, closing)
	if reduce {
		scale, alpha, p = 1, 1, 1
	}

	state.reconcileScope(view)
	items := state.items(view)
	count := len(items)
	state.selected = clampSelection(state.selected, count)
	enterPressed := c.Shortcut(0, ui.KeyEnter)
	submitted := false
	if count > 0 {
		step := 0
		if c.Shortcut(0, ui.KeyUp) {
			step = -1
		}
		if c.Shortcut(0, ui.KeyDown) {
			step = 1
		}
		if step != 0 {
			next := (state.selected + step + count) % count
			action := Action{Kind: MoveSelection, Index: next}
			state.apply(action)
			dispatchAction(dispatch, action)
		}
	}

	visible := state.visible
	var body ui.Element
	dialog := ui.DialogBase(c, &visible, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, backdropAlpha(t.Dark)*p))
		panel.Width(surface.paneW).Height(surface.paneH).
			MaxWidthPercent(94).MaxHeightPercent(90).Padding(0).Gap(0).Radius(surface.paneRadius).
			Background(paneFill(t.Dark)).Border(1, paneBorder(t.Dark)).
			Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, shadowClose(t.Dark))).
			Shadow(0, 8, 20, shadowSpread(t.Dark), ui.RGBA(0, 0, 0, shadowFar(t.Dark))).
			Clip().Opacity(alpha).Scale(scale, scale).TransformOrigin(0.5, 0.5).Children(func() {
			renderHeader(c, state, view, count, dispatch, func() {
				submitted = true
				dispatchOpenSelection(state, view, items, dispatch)
			})
			divider(c, t)
			renderFilterStrip(c, state, view, t)
			divider(c, t)
			body = renderBody(c, state, view, items, dispatch, t)
			divider(c, t)
			renderFooter(c, t)
		})
		// The pane owns the wheel, dim included: the list scrolls, and at
		// its end the wheel stops instead of moving the page behind the
		// dialog.
		wheelscope.Claim(backdrop, body, &state.scroll)
	})
	if dialog.Dismissed() {
		state.close()
		action := Action{Kind: Dismiss}
		state.apply(action)
		dispatchAction(dispatch, action)
	}
	state.visible = visible || state.closing
	if state.closing && reduce {
		state.visible = false
		state.closing = false
	}
	if enterPressed && !submitted {
		dispatchOpenSelection(state, view, items, dispatch)
	}
	motion.Frame(c, state.visible && !reduce && (state.closing || p < 1))
}

func divider(c *ui.Context, t *ui.Theme) {
	ui.Box(c).Height(1).FillWidth().Background(theme.Divider(t.Dark))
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

func renderHeader(c *ui.Context, state *state, view View, count int, dispatch func(Action), submit func()) {
	t := c.Theme()
	ui.Row(c).Height(surface.fieldH).Padding(0, 24).Gap(12).AlignItems(ui.Center).Children(func() {
		icon := view.SearchIcon
		if icon == nil {
			icon = componenticons.Search()
		}
		ui.Icon(c, icon).Size(16, 16).TextColor(t.TextMuted)
		if strings.TrimSpace(view.VaultName) != "" {
			renderVaultChip(c, state, view.VaultName, dispatch, t)
		}

		query := state.query
		ui.Row(c).Grow(1).MinWidth(0).Children(func() {
			input := ui.TextInputBase(c, &query).Grow(1).MinWidth(0).
				Placeholder("").Label(i18n.MenuSearchWorkspace()).AutoFocus().
				FontSize(15).TextColor(t.Text).
				OnSubmit(submit).
				OnTextKey(func(k ui.TextKey) bool {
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
						next := (state.selected + step + count) % count
						action := Action{Kind: MoveSelection, Index: next}
						state.apply(action)
						dispatchAction(dispatch, action)
						return true
					}
					if k.Mods != ui.Ctrl || (k.Key != ui.KeyN && k.Key != ui.KeyP) {
						return false
					}
					step := 1
					if k.Key == ui.KeyP {
						step = -1
					}
					next := (state.selected + step + count) % count
					action := Action{Kind: MoveSelection, Index: next}
					state.apply(action)
					dispatchAction(dispatch, action)
					return true
				})
			input.Ref(&state.inputFocus)
			if state.query == "" && !input.Focused() {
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
				ui.Row(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).
					AlignItems(ui.Center).Gap(0).IgnoreInput(true).Children(func() {
					ui.Text(c, i18n.SearchFieldPlaceholder()).FontSize(15).TextColor(t.Text).SingleLine()
					ui.Text(c, " · "+i18n.SearchFieldHint()).FontSize(15).TextColor(theme.Eyebrow(t.Dark)).SingleLine()
				})
			}
		})
		if query != state.query {
			action := Action{Kind: QueryChanged, Query: query}
			state.apply(action)
			dispatchAction(dispatch, action)
		}
		if state.query != "" {
			renderClear(c, state, dispatch, t)
		}
		if view.CanChangeMode {
			renderModeChips(c, state, dispatch, t)
		}
	})
}

func renderVaultChip(c *ui.Context, state *state, name string, dispatch func(Action), t *ui.Theme) {
	chip := ui.Row(c).Height(surface.vaultH).Radius(surface.vaultH/2).Background(t.Surface).
		Padding(0, 3).Gap(6).AlignItems(ui.Center).Shrink(0)
	chip.Children(func() {
		ui.Box(c).Size(18, 18).Radius(5).Background(theme.Slot(t.Dark)).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, componenticons.Library()).Size(11, 11).TextColor(t.TextMuted)
		})
		ui.Text(c, name).FontSize(12.5).FontWeight(600).TextColor(t.Text).
			SingleLine().Ellipsis("…").MaxWidth(150)
		closeButton := ui.ButtonBase(c).Size(18, 18).Radius(9).Background(t.SurfacePressed).
			Label(i18n.SearchClose()).Tooltip(i18n.SearchClose()).
			Justify(ui.Center).AlignItems(ui.Center)
		if closeButton.Hovered() {
			closeButton.Background(t.SurfaceHover)
		}
		closeButton.OnClick(func() {
			state.close()
			action := Action{Kind: Dismiss}
			state.apply(action)
			dispatchAction(dispatch, action)
		})
		closeButton.Children(func() {
			ui.Icon(c, componenticons.Close()).Size(10, 10).TextColor(t.TextMuted)
		})
	})
}

func renderClear(c *ui.Context, state *state, dispatch func(Action), t *ui.Theme) {
	clear := ui.ButtonBase(c).Size(20, 20).Radius(10).Label(i18n.SearchClear()).
		Tooltip(i18n.SearchClear()).Justify(ui.Center).AlignItems(ui.Center).Shrink(0)
	if clear.Hovered() {
		clear.Background(t.SurfaceHover)
	}
	clear.OnClick(func() {
		state.setQuery("")
		dispatchAction(dispatch, Action{Kind: QueryChanged, Query: ""})
		state.focusInput(c)
	})
	clear.Children(func() {
		ui.Icon(c, componenticons.Close()).Size(11, 11).TextColor(t.TextMuted)
	})
}

func renderModeChips(c *ui.Context, state *state, dispatch func(Action), t *ui.Theme) {
	ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
		modeChip(c, state, dispatch, t, FullText, i18n.WorkspaceSearchFullText())
		modeChip(c, state, dispatch, t, Literal, i18n.WorkspaceSearchLiteral())
	})
}

func modeChip(c *ui.Context, state *state, dispatch func(Action), t *ui.Theme, mode Mode, label string) {
	active := state.mode == mode
	chip := ui.ButtonBase(c).Height(surface.modeH).Radius(surface.modeRadius).Padding(0, 7).Label(label)
	switch {
	case active:
		chip.Background(theme.RowSelected(t.Dark))
	case chip.Hovered():
		chip.Background(theme.RowHover(t.SurfaceHover))
	}
	if chip.Clicked() && !active {
		action := Action{Kind: ModeChanged, Mode: mode}
		state.apply(action)
		dispatchAction(dispatch, action)
	}
	ink, weight := t.TextMuted, 500
	if active {
		ink, weight = t.Text, 600
	}
	chip.Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(weight).TextColor(ink).SingleLine()
	})
}

func renderFilterStrip(c *ui.Context, state *state, view View, t *ui.Theme) {
	ui.Row(c).Height(surface.stripH).Padding(0, 24).AlignItems(ui.Center).Gap(18).Children(func() {
		filterChip(c, state, t, "", i18n.SearchFilterAll())
		for _, scope := range state.scopes(view) {
			filterChip(c, state, t, scope, scopeLabel(scope))
		}
	})
}

func filterChip(c *ui.Context, state *state, t *ui.Theme, scope, label string) {
	active := state.scope == scope
	chip := ui.ButtonBase(c).Height(surface.chipH).Radius(surface.chipRadius).Padding(0, 8).
		Label(i18n.SearchFilterScopeLabel() + ": " + label)
	if !active && chip.Hovered() {
		chip.Background(theme.RowHover(t.SurfaceHover))
	}
	chip.OnClick(func() { state.setScope(scope) })
	ink, weight := t.TextMuted, 500
	if active {
		ink, weight = t.Text, 600
	}
	chip.Children(func() {
		ui.Text(c, label).FontSize(13).FontWeight(weight).TextColor(ink).SingleLine()
	})
}

func renderBody(c *ui.Context, state *state, view View, items []int, dispatch func(Action), t *ui.Theme) ui.Element {
	body := ui.Column(c).FillWidth().Grow(1).MinHeight(0).Gap(0)
	var list ui.Element
	body.Children(func() {
		querying := strings.TrimSpace(state.query) != ""
		if !querying {
			renderSectionHeader(c, state, view, len(items), true, t)
			if len(view.Recent) == 0 {
				renderNotice(c, t, i18n.WorkspaceRecentEmpty(), i18n.SearchRecentEmptyHint())
				return
			}
			list = renderList(c, state, view, items, dispatch, t, true)
			return
		}
		switch view.Availability {
		case VaultRequired:
			renderNotice(c, t, "", i18n.WorkspaceSearchHint())
			return
		case IndexBuilding:
			title := i18n.VaultIndexBuilding()
			hint := ""
			if view.Error != "" {
				hint = i18n.WorkspaceSearchIndexUnavailable(view.Error)
			}
			renderNotice(c, t, title, hint)
			return
		}
		renderSectionHeader(c, state, view, len(items), false, t)
		if view.Error != "" {
			ui.Text(c, i18n.WorkspaceSearchFailed(view.Error)).FontSize(11).TextColor(t.Danger).
				Wrap().Padding(4, 24)
		}
		switch {
		case view.Busy && len(items) == 0:
			// The section header already says the search is running; a second
			// copy in the middle of the sheet would read as two states.
			return
		case len(items) == 0:
			renderNotice(c, t, i18n.SearchEmptyTitle(), i18n.SearchEmptyHint())
		default:
			list = renderList(c, state, view, items, dispatch, t, false)
		}
	})
	return list
}

func renderSectionHeader(c *ui.Context, state *state, view View, count int, recent bool, t *ui.Theme) {
	ui.Row(c).Height(surface.sectionH).Padding(0, surface.rowInset+surface.rowPad).AlignItems(ui.Center).Children(func() {
		left := i18n.SearchSectionResults(count)
		switch {
		case recent:
			left = i18n.SearchSectionRecent()
		case view.Busy:
			left = i18n.VaultSearching()
		}
		ui.Text(c, left).FontSize(10.5).FontWeight(650).TextColor(theme.Eyebrow(t.Dark)).
			SingleLine().Ellipsis("…")
		ui.Spacer(c)
		renderSort(c, state, recent, t)
	})
}

func renderSort(c *ui.Context, state *state, recent bool, t *ui.Theme) {
	label := i18n.SearchSortRelevance()
	if recent {
		label = i18n.SearchSortNatural()
	}
	if state.sort == SortTitle {
		label = i18n.SearchSortTitle()
	}
	sort := ui.ButtonBase(c).Height(24).Radius(6).Padding(0, 8).
		Label(i18n.SearchSortTooltip()).Tooltip(i18n.SearchSortTooltip())
	if sort.Hovered() {
		sort.Background(theme.RowHover(t.SurfaceHover))
	}
	sort.OnClick(func() { state.toggleSort() })
	sort.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "→").FontSize(12).TextColor(t.Text).SingleLine()
			ui.Text(c, label).FontSize(11.5).TextColor(t.Text).SingleLine()
		})
	})
}

func renderList(c *ui.Context, state *state, view View, items []int, dispatch func(Action), t *ui.Theme, recent bool) ui.Element {
	listState := &state.results
	// The list may still hold a row the previous frame showed while the new
	// source has none (a query typed between frames). Those rows leave
	// through their transition; the projection gives them a key that cannot
	// collide with a path, and the row body skips them.
	listState.Key = func(i int) any {
		if i < 0 || i >= len(items) {
			return struct{ stale int }{i}
		}
		original := items[i]
		if recent {
			if original < 0 || original >= len(view.Recent) {
				return struct{ stale int }{i}
			}
			return view.Recent[original].Path
		}
		if original < 0 || original >= len(view.Results) {
			return struct{ stale int }{i}
		}
		return view.Results[original].Path
	}
	if state.revealSelection && state.selected >= 0 && state.selected < len(items) {
		listState.ScrollIntoView(state.selected)
		state.revealSelection = false
	}
	showScrollbar := scrollVisible(c, state)
	list := ui.List(c, listState, len(items), func(i int) {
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
		renderResultRow(c, result, i == state.selected, func() {
			state.selectResult(i, false)
			if recent {
				item := view.Recent[original]
				dispatchAction(dispatch, Action{Kind: OpenRecent, Index: original, Recent: item})
			} else {
				dispatchAction(dispatch, Action{Kind: OpenResult, Index: original, Result: result})
			}
		})
	}).FillWidth().Grow(1).MinHeight(0).Gap(0).Padding(0, surface.rowInset).
		TrackScroll(&state.scroll).Scrollbars(showScrollbar).KeepScrollbars(showScrollbar)
	return overflowfade.Attach(list, &state.scroll, paneFill(t.Dark), overflowfade.SmallReach)
}

func renderResultRow(c *ui.Context, result Result, selected bool, open func()) {
	t := c.Theme()
	pathLabel := result.PathLabel
	if pathLabel == "" {
		pathLabel = result.Path
	}
	row := ui.ButtonBase(c).Label(i18n.WorkspaceSearchResultLabel(pathLabel)).
		FillWidth().Height(surface.rowH).Shrink(0).Radius(surface.rowRadius).
		Padding(0, surface.rowPad).Cursor(ui.CursorPointer)
	// Selection and hover are two paints: the selected row takes the row token
	// and never the hover wash, so a reader can tell where the next Enter goes.
	switch {
	case selected:
		row.Background(theme.RowSelected(t.Dark))
	case row.Hovered():
		row.Background(theme.RowHover(t.SurfaceHover))
	}
	row.OnClick(open).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(surface.rowGap).Children(func() {
			slot := ui.Box(c).Size(surface.slotSize, surface.slotSize).Radius(surface.slotRadius).
				AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
			// The reference's tile is #222 on #171717, the same value as its
			// selected-row wash. On an unselected row it is a visible tile; on
			// the selected row it is the row itself and disappears. Painting
			// it only when unselected keeps that one-wash reading instead of
			// stacking the token twice.
			if !selected {
				slot.Background(theme.RowSelected(t.Dark))
			}
			slot.Children(func() {
				// An image row shows its own picture in the slot once the
				// shared store has it. The picture covers the same 40 DIP
				// rounded square as the glyph's tile, cropped square by the
				// store, and takes the sidebar's half-pixel edge so a dark
				// photograph still has a boundary against the pane. Until it
				// is ready, the type glyph is exactly what the row drew
				// before; a Markdown or other file row never has a bitmap.
				if result.Thumbnail != nil {
					thumbnail.Draw(c, thumbnail.Request{
						Bitmap: result.Thumbnail, Size: surface.slotSize,
						Radius: surface.slotRadius, Edge: theme.PaperBorder(t.Dark),
					})
					return
				}
				ui.Icon(c, typeGlyph(result.Path)).Size(surface.glyphSize, surface.glyphSize).
					TextColor(theme.SidebarIconQuiet(t.Dark))
			})
			ui.Column(c).FillWidth().MinWidth(0).AlignItems(ui.Start).Gap(2).Children(func() {
				ui.Text(c, result.Title).FontSize(14).FontWeight(600).TextColor(t.Text).
					SingleLine().Ellipsis("…")
				ui.Text(c, typeCaption(result.Path)).FontSize(11).TextColor(t.TextMuted).
					SingleLine().Ellipsis("…")
			})
		})
	})
}

func renderNotice(c *ui.Context, t *ui.Theme, title, hint string) {
	ui.Column(c).FillWidth().Grow(1).MinHeight(0).AlignItems(ui.Center).Justify(ui.Center).
		Gap(6).Padding(0, 24).Children(func() {
		ui.Icon(c, componenticons.Search()).Size(22, 22).TextColor(theme.Eyebrow(t.Dark))
		if title != "" {
			ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(t.TextMuted).
				TextAlign(ui.Center).SingleLine().Ellipsis("…")
		}
		if hint != "" {
			ui.Text(c, hint).FontSize(11).TextColor(theme.Eyebrow(t.Dark)).TextAlign(ui.Center).
				Wrap().MaxWidth(380)
		}
	})
}

func renderFooter(c *ui.Context, t *ui.Theme) {
	ui.Row(c).Height(surface.footerH).Padding(0, 24).AlignItems(ui.Center).Gap(18).Children(func() {
		footerKeys(c, t)
	})
}

func scrollVisible(c *ui.Context, state *state) bool {
	visible := state.indicator.Visible(c.Now(), state.scroll.X, state.scroll.Y)
	if visible {
		c.After(state.indicator.Remaining(c.Now()))
	}
	return visible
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
