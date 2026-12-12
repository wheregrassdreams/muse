package findreplace

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/text/findreplace"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
)

func Render(handle *Handle, dispatch func(Action)) {
	c := ui.Current()
	state := handle.ensureState()
	if state == nil {
		return
	}
	t := c.Theme()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(10), s.Gap(8)).Children(func() {
		query := state.query
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep query in a *ui.Signal and pass it
		ui.TextInput(&query).Placeholder(i18n.DocumentFindPlaceholder()).Label(i18n.DocumentFind())
		if query != state.query {
			action := Action{Kind: QueryChanged, Query: query}
			state.apply(action)
			dispatch(action)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if state.query == "" {
			ui.Text(i18n.DocumentFindHint()).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(state.matches) == 0 {
			ui.Text(i18n.SearchNoMatches()).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
			replacement := state.replacement
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep replacement in a *ui.Signal and pass it
			ui.TextInput(&replacement).Placeholder(i18n.DocumentReplace()).Label(i18n.DocumentReplace()).Style(s.Grow(1), s.MinWidth(0))
			if replacement != state.replacement {
				action := Action{Kind: ReplacementChanged, Text: replacement}
				state.apply(action)
				dispatch(action)
			}
			ui.Button(i18n.DocumentReplaceOne()).OnClick(func() {
				dispatch(Action{Kind: ReplaceOne})
			})
			ui.Button(i18n.CommonAll()).Tooltip(i18n.DocumentReplaceAll()).OnClick(func() {
				dispatch(Action{Kind: ReplaceAll})
			})
		})
		ui.Text(i18n.SearchMatchCount(len(state.matches))).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		showScrollbar := state.indicator.Visible(c.Now(), state.scroll.X, state.scroll.Y)
		if showScrollbar {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(state.indicator.Remaining(c.Now()))
		}
		// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
		list := ui.List(&state.list, len(state.matches), func(i int) {
			row := ui.Row().Style(s.Height(28), s.Radius(6), s.Padding(0, 8), s.Cursor(s.CursorPointer))
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case i == state.selected:
				if t.Dark {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					row.Background(s.RGBA(255, 255, 255, 0.08))
				} else {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					row.Background(s.Palette.Background)
					// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
					row.Shadow(0, 0.5, 2, 0, s.RGBA(0, 0, 0, 0.06))
				}
			case row.Hovered():
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				row.Background(s.Palette.SurfaceHover)
			}
			row.Children(func() {
				before, hit, after := findreplace.SnippetParts(state.matches[i].Snippet, state.query)
				ui.Text(before).Style(s.FontSize(11.5), s.TextColor(s.Palette.Text))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if hit != "" {
					ui.Text(hit).Style(s.FontSize(11.5), s.FontWeight(620), s.TextColor(s.Palette.Accent))
				}
				ui.Text(after).Style(s.FontSize(11.5), s.TextColor(s.Palette.Text))
			})
			row.OnClick(func() { dispatch(Action{Kind: OpenMatch, Index: i}) })
		}).Style(s.Grow(1), s.Gap(1)).TrackScroll(&state.scroll).Scrollbars(showScrollbar)
		// The list is a sidebar surface: the panel behind it is the window
		// material when the shell is translucent, so the matches dissolve.
		list = edgefade.AttachEdge(list, &state.scroll, edgefade.ScrollEdge{
			Treatment: edgefade.Dissolve,
			Reach:     edgefade.SmallReach,
		})
	})
}
