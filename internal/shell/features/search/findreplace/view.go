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
	emit := func(action Action) {
		if dispatch != nil {
			dispatch(action)
		}
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(10), s.Gap(8)).Children(func() {
		// The field writes its own signal; the feature state stays the one
		// source the host reads, so an edit is copied into it once and
		// reported once, as the per-frame comparison did before 1.0.
		ui.TextInput(state.querySig).Placeholder(i18n.DocumentFindPlaceholder()).Label(i18n.DocumentFind())
		ui.Watch(state.querySig.Get, func(query, _ string) {
			if query == state.query {
				return
			}
			action := Action{Kind: QueryChanged, Query: query}
			state.apply(action)
			emit(action)
		})
		ui.Watch(state.replacementSig.Get, func(text, _ string) {
			if text == state.replacement {
				return
			}
			action := Action{Kind: ReplacementChanged, Text: text}
			state.apply(action)
			emit(action)
		})

		// The bar shows while the offset moves and through the indicator's
		// decay window, then the timer hides it again.
		showScrollbar := ui.NewSignal(false)
		var scrollTimer uint64
		ui.Watch(func() ui.Point {
			return ui.Point{X: state.scroll.X(), Y: state.scroll.Y()}
		}, func(p, _ ui.Point) {
			now := c.Now()
			visible := state.indicator.Visible(now, p.X, p.Y)
			showScrollbar.Set(visible)
			if visible {
				scrollTimer++
				timer := scrollTimer
				c.After(state.indicator.Remaining(now), func() {
					if timer == scrollTimer {
						showScrollbar.Set(false)
					}
				})
			}
		})

		ui.Show(func() bool { return state.querySig.Get() == "" }, func() {
			ui.Text(i18n.DocumentFindHint()).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
		})
		ui.Show(func() bool {
			return state.querySig.Get() != "" && len(state.matchesSig.Get()) == 0
		}, func() {
			ui.Text(i18n.SearchNoMatches()).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
		})
		ui.Show(func() bool {
			return state.querySig.Get() != "" && len(state.matchesSig.Get()) != 0
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.TextInput(state.replacementSig).Placeholder(i18n.DocumentReplace()).Label(i18n.DocumentReplace()).Style(s.Grow(1), s.MinWidth(0))
				ui.Button(i18n.DocumentReplaceOne()).OnClick(func() {
					emit(Action{Kind: ReplaceOne})
				})
				ui.Button(i18n.CommonAll()).Tooltip(i18n.DocumentReplaceAll()).OnClick(func() {
					emit(Action{Kind: ReplaceAll})
				})
			})
			ui.Text(func() string {
				return i18n.SearchMatchCount(len(state.matchesSig.Get()))
			}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))

			selected := state.selectedSig
			list := ui.List(state.matchesSig, func(row matchRow) matchKey {
				return matchKey{start: row.match.Start, query: row.query}
			}, func(row matchRow, r ui.ListRow) {
				// A hover is a state of the row, and a style state's attributes
				// are constants: the row keeps the hover in its own signal, as
				// the search pane does, so the chosen row never takes it.
				hovered := ui.NewSignal(false)
				line := ui.Row().Style(
					s.Height(28), s.Radius(6), s.Padding(0, 8), s.Cursor(s.CursorPointer),
					s.Dynamic(func() s.Attr {
						switch {
						case selected.Get() == r.Index():
							if c.Theme().Dark {
								return s.Background(s.RGBA(255, 255, 255, 0.08))
							}
							return s.Of(
								s.Background(s.Palette.Background),
								s.Shadow(s.BoxShadow{Y: 0.5, Blur: 2, Color: s.RGBA(0, 0, 0, 0.06)}),
							)
						case hovered.Get():
							return s.Background(s.Palette.SurfaceHover)
						}
						return s.Attr{}
					}),
				)
				line.OnHover(func(in bool) { hovered.Set(in) })
				line.Children(func() {
					before, hit, after := findreplace.SnippetParts(row.match.Snippet, row.query)
					ui.Text(before).Style(s.FontSize(11.5), s.TextColor(s.Palette.Text))
					// The hit is fixed for the row's life: a new query gives
					// the row a new key, and so a new snippet.
					if hit != "" {
						ui.Text(hit).Style(s.FontSize(11.5), s.FontWeight(620), s.TextColor(s.Palette.Accent))
					}
					ui.Text(after).Style(s.FontSize(11.5), s.TextColor(s.Palette.Text))
				})
				line.OnClick(func() { emit(Action{Kind: OpenMatch, Index: r.Index()}) })
			}).Style(s.Grow(1), s.Gap(1)).TrackScroll(state.scroll)
			ui.Effect(func() { list.Scrollbars(showScrollbar.Get()) })
			// The list is a sidebar surface: the panel behind it is the window
			// material when the shell is translucent, so the matches dissolve.
			edgefade.AttachEdge(list, state.scroll, edgefade.ScrollEdge{
				Treatment: edgefade.Dissolve,
				Reach:     edgefade.SmallReach,
			})
		})
	})
}
