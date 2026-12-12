// Package searchui renders workspace search and translates interaction into
// typed actions. Query execution and navigation remain application concerns.
package workspace

import (
	"strings"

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
	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	enterPressed := c.Shortcut(0, ui.KeyEnter)
	submitted := false
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if count > 0 {
		step := 0
		// TODO(mygo 1.0): this handler changes step, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		ui.Shortcut(0, ui.KeyUp, func() {
			step = -1
		})
		ui.Shortcut(0, ui.KeyDown, func() {
			step = 1
		})
		if step != 0 {
			next := (state.selected + step + count) % count
			action := Action{Kind: MoveSelection, Index: next}
			state.apply(action)
			dispatchAction(dispatch, action)
		}
	}

	visible := state.visible
	var body ui.Element
	// TODO(mygo 1.0): ui.DialogBase takes a signal in 1.0, not a pointer: keep visible in a *ui.Signal and pass it
	dialog := ui.DialogBase(&visible, func(backdrop, panel ui.Element) {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		backdrop.Background(s.RGBA(0, 0, 0, backdropAlpha(t.Dark)*p))
		// TODO(mygo 1.0): a transform's origin is an attribute in 1.0 (s.Origin(x, y), fractions of the box, its center when not set)
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MaxHeightPercent is an attribute now: put s.MaxHeight(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MaxWidthPercent is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Width(surface.paneW).Height(surface.paneH).
			MaxWidthPercent(94).MaxHeightPercent(90).Padding(0).Gap(0).Radius(surface.paneRadius).
			Background(paneFill(t.Dark)).Border(1, paneBorder(t.Dark)).
			Shadow(0, 1, 2, 0, s.RGBA(0, 0, 0, shadowClose(t.Dark))).
			Shadow(0, 8, 20, shadowSpread(t.Dark), s.RGBA(0, 0, 0, shadowFar(t.Dark))).
			Clip().Style(ui.LiveOpacity(alpha)).Scale(scale, scale).TransformOrigin(0.5, 0.5).Children(func() {
			renderHeader(state, view, count, dispatch, func() {
				submitted = true
				dispatchOpenSelection(state, view, items, dispatch)
			})
			divider(t)
			renderFilterStrip(state, view, t)
			divider(t)
			body = renderBody(state, view, items, dispatch, t)
			divider(t)
			renderFooter(t)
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
	motion.Frame(state.visible && !reduce && (state.closing || p < 1))
}

func divider(t *ui.Theme) {
	// TODO(mygo 1.0): .Background(theme.Divider(t.Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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

func renderHeader(state *state, view View, count int, dispatch func(Action), submit func()) {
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

		query := state.query
		ui.Row().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep query in a *ui.Signal and pass it
			input := ui.TextInputBase(&query).
				Placeholder("").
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
				}).Style(s.Grow(1), s.MinWidth(0), s.FontSize(15), s.TextColor(s.Palette.
				Text)).Label(i18n.MenuSearchWorkspace()).AutoFocus()

			input.Ref(&state.inputFocus)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
				ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Align(s.Center), s.Gap(0)).IgnoreInput(true).Children(func() {
					ui.Text(i18n.SearchFieldPlaceholder()).Style(s.FontSize(15), s.TextColor(s.Palette.Text), s.SingleLine(true))
					ui.Text(" · "+i18n.SearchFieldHint()).Style(s.FontSize(15), s.TextColor(theme.SectionLabel(t.Dark)), s.SingleLine(true))
				})
			}
		})
		if query != state.query {
			action := Action{Kind: QueryChanged, Query: query}
			state.apply(action)
			dispatchAction(dispatch, action)
		}
		if state.query != "" {
			renderClear(state, dispatch, t)
		}
		if view.CanChangeMode {
			renderModeChips(state, dispatch, t)
		}
	})
}

func renderVaultChip(state *state, name string, dispatch func(Action), t *ui.Theme) {
	// TODO(mygo 1.0): .Background(t.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	chip := ui.Row().Style(s.Height(surface.vaultH), s.Radius(surface.vaultH/2), s.Background(t.Surface), s.Padding(0, 3), s.Gap(6), s.Align(s.Center), s.NoShrink(true))
	chip.Children(func() {
		// TODO(mygo 1.0): .Background(theme.Slot(t.Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(18), s.Height(18), s.Radius(5), s.Background(theme.Slot(t.Dark)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(componenticons.Library()).Style(s.Width(11), s.Height(11), s.TextColor(t.TextMuted))
		})
		// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(name).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(t.Text), s.SingleLine(true), s.Ellipsis("…"), s.MaxWidth(150))
		// TODO(mygo 1.0): .Background(t.SurfacePressed) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		closeButton := ui.ButtonBase().Style(s.Width(18), s.Height(18), s.Radius(9), s.Background(t.SurfacePressed), s.Justify(s.Center), s.Align(s.Center)).Label(i18n.SearchClose()).Tooltip(i18n.SearchClose())

		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if closeButton.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			closeButton.Background(t.SurfaceHover)
		}
		closeButton.OnClick(func() {
			state.close()
			action := Action{Kind: Dismiss}
			state.apply(action)
			dispatchAction(dispatch, action)
		})
		closeButton.Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(componenticons.Close()).Style(s.Width(10), s.Height(10), s.TextColor(t.TextMuted))
		})
	})
}

func renderClear(state *state, dispatch func(Action), t *ui.Theme) {
	clear := ui.ButtonBase().Style(s.Width(20), s.Height(20), s.Radius(10), s.Justify(s.Center), s.Align(s.Center), s.NoShrink(true)).Label(i18n.SearchClear()).
		Tooltip(i18n.SearchClear())
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if clear.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		clear.Background(t.SurfaceHover)
	}
	clear.OnClick(func() {
		state.setQuery("")
		dispatchAction(dispatch, Action{Kind: QueryChanged, Query: ""})
		state.focusInput()
	})
	clear.Children(func() {
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	chip := ui.ButtonBase().Style(s.Height(surface.modeH), s.Radius(surface.modeRadius), s.Padding(0, 7)).Label(label)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case active:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		chip.Background(theme.RowSelected(t.Dark))
	case chip.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		chip.Background(theme.RowHover(t.SurfaceHover))
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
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
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	chip := ui.ButtonBase().Style(s.Height(surface.chipH), s.Radius(surface.chipRadius), s.Padding(0, 8)).
		Label(i18n.SearchFilterScopeLabel() + ": " + label)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if !active && chip.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		chip.Background(theme.RowHover(t.SurfaceHover))
	}
	chip.OnClick(func() { state.setScope(scope) })
	ink, weight := t.TextMuted, 500
	if active {
		ink, weight = t.Text, 600
	}
	chip.Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
			// TODO(mygo 1.0): .TextColor(t.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
		// TODO(mygo 1.0): .TextColor(theme.SectionLabel(t.Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	sort := ui.ButtonBase().Style(s.Height(24), s.Radius(6), s.Padding(0, 8)).
		Label(i18n.SearchSortTooltip()).Tooltip(i18n.SearchSortTooltip())
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if sort.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		sort.Background(theme.RowHover(t.SurfaceHover))
	}
	sort.OnClick(func() { state.toggleSort() })
	sort.Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("→").Style(s.FontSize(12), s.TextColor(t.Text), s.SingleLine(true))
			// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(s.FontSize(11.5), s.TextColor(t.Text), s.SingleLine(true))
		})
	})
}

func renderList(state *state, view View, items []int, dispatch func(Action), t *ui.Theme, recent bool) ui.Element {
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
	showScrollbar := scrollVisible(state)
	list := ui.List(listState, len(items), func(i int) {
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
		renderResultRow(result, i == state.selected, func() {
			state.selectResult(i, false)
			if recent {
				item := view.Recent[original]
				dispatchAction(dispatch, Action{Kind: OpenRecent, Index: original, Recent: item})
			} else {
				dispatchAction(dispatch, Action{Kind: OpenResult, Index: original, Result: result})
			}
		})
	}).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(0), s.Padding(0, surface.rowInset)).
		TrackScroll(&state.scroll).Scrollbars(showScrollbar).KeepScrollbars(showScrollbar)
	return edgefade.Attach(list, &state.scroll, paneFill(t.Dark), edgefade.SmallReach)
}

func renderResultRow(result Result, selected bool, open func()) {
	c := ui.Current()
	t := c.Theme()
	pathLabel := result.PathLabel
	if pathLabel == "" {
		pathLabel = result.Path
	}
	row := ui.ButtonBase().Label(i18n.WorkspaceSearchResultLabel(pathLabel)).
		Style(s.Width(s.Fill), s.Height(surface.rowH), s.NoShrink(true), s.Radius(surface.rowRadius), s.Padding(0, surface.rowPad), s.Cursor(s.CursorPointer))
	// Selection and hover are two paints: the selected row takes the row token
	// and never the hover wash, so a reader can tell where the next Enter goes.
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case selected:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(theme.RowSelected(t.Dark))
	case row.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(theme.RowHover(s.Palette.SurfaceHover))
	}
	row.OnClick(open).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(surface.rowGap)).Children(func() {
			slot := ui.Box().Style(s.Width(surface.slotSize), s.Height(surface.slotSize), s.Radius(surface.slotRadius), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
			// The reference's tile is #222 on #171717, the same value as its
			// selected-row wash. On an unselected row it is a visible tile; on
			// the selected row it is the row itself and disappears. Painting
			// it only when unselected keeps that one-wash reading instead of
			// stacking the token twice.
			if !selected {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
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
		// TODO(mygo 1.0): .TextColor(theme.SectionLabel(t.Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(componenticons.Search()).Style(s.Width(22), s.Height(22), s.TextColor(theme.SectionLabel(t.Dark)))
		if title != "" {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(t.TextMuted), s.TextAlign(s.Center), s.SingleLine(true), s.Ellipsis("…"))
		}
		if hint != "" {
			// TODO(mygo 1.0): .TextColor(theme.SectionLabel(t.Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	visible := state.indicator.Visible(c.Now(), state.scroll.X, state.scroll.Y)
	if visible {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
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
