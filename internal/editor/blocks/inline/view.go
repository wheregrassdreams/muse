package inlineui

import (
	"path/filepath"
	"strings"

	inlineblock "github.com/wheregrassdreams/tarn/editor/core/markdown/inline"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/editor/ports"
	"github.com/wheregrassdreams/tarn/internal/editor/provider"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/image/thumbnail"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll/wheelscope"
	keycapui "github.com/wheregrassdreams/tarn/internal/ui/widgets/keycap"
)

// LinkTargetState is the public link-target status contract, re-exported for
// the editor's presentation packages.
type LinkTargetState = ports.LinkTargetState

const (
	LinkTargetUnknown = ports.LinkTargetUnknown
	LinkTargetValid   = ports.LinkTargetValid
	LinkTargetInvalid = ports.LinkTargetInvalid
)

// Render paints the popup from immutable view values. Selection and acceptance
// are reported as typed actions to the owning editor host.
//
// The panel is the small member of the picker family: the workspace search
// pane is the large one. It shares the card dress, the row language and the
// neutral selection; it drops the search field, the filter strip and the
// action rows, and keeps a shorter key hint.
func Render(state Frame, dispatch func(Action)) {
	RenderWith(state, dispatch, provider.Theme{}, provider.Text{})
}

// RenderWith paints the popup using the host's Theme and Text providers.
func RenderWith(state Frame, dispatch func(Action), th provider.Theme, tx provider.Text) {
	m := pickerMetricsFor(th)
	c := ui.Current()
	rows := state.RowCount()
	if !state.open || rows == 0 || state.bounds.W <= 0 || state.bounds.H <= 0 {
		return
	}
	t := c.Theme()

	// The scroll offset lives in the popup's runtime, so a replaced frame
	// keeps the list where the wheel left it.
	scroll := ui.NewScrollState()
	if state.runtime != nil && state.runtime.scroll != nil {
		scroll = state.runtime.scroll
	}
	// The panel's entrance is the runtime's animated value, made when the
	// panel opened; a build only binds it, and must never make a new one.
	fade := state.runtime.ensureFade(c.Now().Sub(state.opened))
	ui.Overlay(func() {
		var inner ui.Rect
		// TODO(mygo 1.0): .Left(state.bounds.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(state.bounds.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Width(state.bounds.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(state.bounds.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Shadow(style.RGBA(0, 0, 0, shadowAlpha(t.Dark))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Opacity(alpha) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		panel := ui.Column().Style(style.Position(style.Absolute), style.Left(state.bounds.X), style.Top(state.bounds.Y), style.Width(state.bounds.W), style.Height(state.bounds.H), style.Padding(m.padding), style.Gap(0), style.Radius(m.panelRadius), style.Background(th.Paper(t.Dark)), style.BorderWidth(m.border), style.BorderColor(th.PaperBorder(t.Dark)), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: -5, Color: style.RGBA(0, 0, 0, shadowAlphaM(m, t.Dark))}), fadeOpacity(fade), style.Overflow(style.Clip)).Label(tx.EditorWikiLinkSuggestions())
		panel.Children(func() {
			inner = renderRows(state, rows, t, m, th, tx, dispatch).Bounds()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if hintVisibleM(m, state.bounds.H, rows) {
				ui.Box().Style(style.Height(m.dividerGap))
				ui.Box().Style(style.Height(m.dividerH), style.Width(style.Fill), style.Background(th.Divider(t.Dark)))
				ui.Box().Style(style.Height(m.dividerGap))
				renderHints(t, tx)
			}
		})
		// A press in the panel's padding or between rows is the panel's, not
		// the document's beneath it. It is deliberately not an accept: empty
		// space means nothing, and Enter still takes the selection. Rows are
		// deeper handlers, so their own presses still win. The wheel is the
		// picker's too: it scrolls the rows, and at either end it is
		// swallowed rather than scrolling the page behind the panel.
		// OnPointer makes the panel take the press itself, so a click on its
		// padding never reaches the document; a drag move in it releases the
		// pointer's claim, as a row's move does. OnPointerMove covers a pointer
		// moving over the padding without pressing. OnScroll keeps the wheel:
		// it moves the rows, and at either end is swallowed rather than
		// scrolling the page behind the panel.
		panel = panel.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerMove {
				dispatch(Action{Kind: ActionPointerMoved})
			}
		}).OnPointerMove(func(x, y float32) {
			dispatch(Action{Kind: ActionPointerMoved})
		}).OnScroll(func(ev ui.ScrollEvent) bool {
			return wheelscope.Take(ev, state.bounds, inner, scroll)
		})
	})
}

func renderRows(state Frame, rows int, t *ui.Theme, m pickerMetrics, th provider.Theme, tx provider.Text, dispatch func(Action)) ui.Element {
	height := listHeightM(m, state.bounds.H, rows)
	if height <= 0 {
		return ui.Element{}
	}
	runtime := state.runtime
	if runtime == nil {
		return ui.Element{}
	}
	// A list that fits asks for no reveal: a programmatic scroll with
	// nowhere to go still moves the indicator's clock and would show a lane
	// over two rows that never overflow.
	fits := float32(rows)*m.rowH <= height+0.5
	if runtime.reveal && !fits {
		// The reveal scrolls the container after this build, so the
		// indicator's window opens now rather than a frame late.
		runtime.indicator.Hold(ui.Current().Now())
	}
	scroller := scroll.MutedScroll(runtime.scroll, &runtime.indicator)
	scroller.Style(style.Height(height), style.Width(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(0)).Children(func() {
			if state.CreateTarget() != "" {
				createRow(state, dispatch, th, tx)
				return
			}
			textWidth := state.bounds.W - 2*m.border - 2*m.padding -
				2*m.rowPadX - m.indicatorSize - m.indicatorGap
			for i, item := range state.items {
				i, item := i, item
				row := suggestionRow(state, i, item, t, m, th, tx, textWidth, dispatch)
				if runtime.reveal && !fits && i == state.selected {
					// The moved-to row is the only one that asks to be shown;
					// a list that fits never scrolls, so a six-row picker
					// reserves no lane and moves nothing.
					// A zero Align scrolls as little as shows the row whole,
					// which is the old no-argument behaviour.
					row.ScrollIntoView(ui.ScrollIntoViewOptions{})
					runtime.reveal = false
				}
			}
		})
	})
	return scroller
}

func suggestionRow(state Frame, i int, item Suggestion, t *ui.Theme, m pickerMetrics, th provider.Theme, tx provider.Text, textWidth float32, dispatch func(Action)) ui.Element {
	c := ui.Current()
	selected := i == state.selected
	// Selection is the neutral row token, the same value the search pane's
	// selected result uses. Hover moves the selection, so there is one
	// highlight rather than a wash and a hover stacked on it. Accent stays
	// reserved for focus rings. A frame is built from its state, so the row's
	// background is its state at construction.
	rowStyle := []style.Attr{style.Height(m.rowH), style.Width(style.Fill), style.NoShrink(true), style.Radius(m.rowRadius), style.Padding(0, m.rowPadX), style.Gap(m.indicatorGap), style.Align(style.Center), style.Justify(style.Start), style.Cursor(style.CursorPointer)}
	if selected {
		rowStyle = append(rowStyle, style.Background(th.RowSelected(t.Dark)))
	}
	row := ui.ButtonBase().Style(rowStyle...).Label(tx.EditorLinkSuggestionLabel(item.Target))
	row.Children(func() {
		// The indicator is a tile, not a bare glyph: the same leading slot
		// every row in the app uses. Its 24 DIP square holds a 14 DIP mark
		// with 5 DIP of air around it; the row's explicit gap then separates
		// the tile from the text, rather than the glyph's centring doing it.
		// TODO(mygo 1.0): .Background(th.Slot(t.Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(m.indicatorSize), style.Height(m.indicatorSize), style.Radius(m.indicatorRadius), style.Background(th.Slot(t.Dark)), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			if item.Thumbnail != nil {
				// A ready picture takes the same box; a nil one (still
				// loading, undecodable, or a vector) keeps the type glyph.
				thumbnail.Draw(thumbnail.Request{
					Bitmap: item.Thumbnail, Size: m.indicatorSize,
					Radius: m.indicatorRadius, Edge: th.PaperBorder(t.Dark),
				})
				return
			}
			// Shape carries the type. Both marks take the quiet icon ink,
			// so an image is not made louder than a note by colour.
			// TODO(mygo 1.0): .TextColor(th.SidebarIconQuiet(t.Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(SuggestionIcon(item.Target)).Style(style.Width(m.iconSize), style.Height(m.iconSize), style.TextColor(th.SidebarIconQuiet(t.Dark)))
		})
		label := suggestionLabel(item)
		ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(1), style.Align(style.Start)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.FontSize(m.titleSize), style.FontWeight(style.Weight(m.titleWeight)), style.TextColor(t.Text), style.SingleLine(true), style.Ellipsis("…"))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if caption := captionFor(state.items, i); caption != "" {
				shorter := middleEllipsis(caption, textWidth, func(s string) float32 {
					return c.ShapeText(s, style.Of(style.FontSize(m.captionSize), style.FontWeight(400)), 0).Width
				})
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(shorter).Style(style.FontSize(m.captionSize), style.TextColor(t.TextMuted), style.SingleLine(true), style.Ellipsis("…")).TruncateMiddle()
			}
		})
	})
	row = row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 {
			dispatch(Action{Kind: ActionAccept, Index: i})
		}
	}).OnHover(func(in bool) {
		if !in {
			return
		}
		// The pointer's own navigation starts here, not with a hover that is
		// merely where the last move left it.
		dispatch(Action{Kind: ActionPointerMoved})
		if selected || !state.pointerClaims {
			return
		}
		// One selection, one wash. A move over this row is the pointer's own
		// navigation and takes the selection; a hover the pointer did not move
		// to is inert, so a key press just before it keeps the keyboard's row
		// instead of jumping to wherever the pointer happens to rest.
		// Rule: the last action wins. A key press sets the selection and parks
		// the pointer's claim; the next pointer move sets it back.
		dispatch(Action{Kind: ActionSelectionChanged, Index: i})
	})
	return row
}

func createRow(state Frame, dispatch func(Action), th provider.Theme, tx provider.Text) {
	c := ui.Current()
	m := pickerMetricsFor(th)
	target := state.CreateTarget()
	// TODO(mygo 1.0): .Background(th.RowSelected(c.Theme().Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.ButtonBase().Style(style.Height(m.rowH), style.Width(style.Fill), style.NoShrink(true), style.Radius(m.rowRadius), style.Background(th.RowSelected(c.Theme().Dark)), style.Padding(0, m.rowPadX, 0, m.rowPadX+m.indicatorSize+m.indicatorGap), style.Align(style.Center), style.Justify(style.Start), style.Cursor(style.CursorPointer)).
		Label(tx.EditorLinkSuggestionCreate(target))
	row.Children(func() {
		// An action with no conventional icon is text, and the text says
		// exactly what the press does (§24c).
		ui.Text(tx.EditorLinkSuggestionCreate(target)).
			Style(style.FontSize(m.titleSize), style.FontWeight(style.Weight(m.titleWeight)), style.TextColor(style.Palette.Text), style.SingleLine(true), style.Ellipsis("…"))
	})
	row = row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 {
			dispatch(Action{Kind: ActionCreate})
		}
	})
}

func renderHints(t *ui.Theme, tx provider.Text) {
	label := func(text string) {
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Style(style.FontSize(10.5), style.TextColor(t.TextMuted), style.SingleLine(true))
	}
	group := func(keys func(), text string) {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Gap(3), style.Align(style.Center)).Children(keys)
			label(text)
		})
	}
	ui.Row().Style(style.Height(picker.hintH), style.Width(style.Fill), style.Padding(0, picker.rowPadX), style.Align(style.Center), style.Gap(12)).Children(func() {
		group(func() {
			keycapui.Draw("↑", t.Surface, t.TextMuted)
			keycapui.Draw("↓", t.Surface, t.TextMuted)
		}, tx.EditorLinkSuggestionMove())
		group(func() {
			keycapui.Draw("↵", t.Surface, t.TextMuted)
		}, tx.EditorLinkSuggestionInsert())
		group(func() {
			keycapui.Draw("Esc", t.Surface, t.TextMuted)
		}, tx.EditorLinkSuggestionClose())
	})
}

// SuggestionIcon selects a file-type glyph. The colour is the surface's, not
// the type's: both marks take the quiet icon ink where they are drawn.
func SuggestionIcon(target string) *ui.SVG {
	if inlineblock.IsImageName(target) {
		return componenticons.WikiImage()
	}
	return componenticons.WikiNote()
}

// suggestionLabel is the row's title, or the target's basename when the vault
// supplied no title.
func suggestionLabel(item Suggestion) string {
	if item.Title != "" {
		return item.Title
	}
	return stem(filepath.Base(item.Target))
}

// captionFor returns the path only where it disambiguates: the candidates
// share a basename, or the title differs from the basename. "Home" over
// Home.md says nothing new and loses its caption.
func captionFor(items []Suggestion, i int) string {
	if i < 0 || i >= len(items) {
		return ""
	}
	item := items[i]
	if item.Target == "" {
		return ""
	}
	base := filepath.Base(item.Target)
	same := 0
	for _, other := range items {
		if filepath.Base(other.Target) == base {
			same++
		}
	}
	if same > 1 {
		return item.Target
	}
	if item.Title == "" {
		return ""
	}
	if item.Title != base && item.Title != stem(base) {
		return item.Target
	}
	return ""
}

func stem(base string) string {
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// middleEllipsis cuts a path in its middle, keeping its start and more of its
// end: the tail carries the file name. The toolkit's TruncateMiddle does the
// final layout cut; this pre-cut keeps the ellipsis in the middle even when a
// path would otherwise lose everything after its first folders.
func middleEllipsis(text string, max float32, measure func(string) float32) string {
	if max <= 0 {
		return "…"
	}
	if measure(text) <= max {
		return text
	}
	runes := []rune(text)
	if len(runes) < 3 {
		return "…"
	}
	cut := func(keep int) string {
		head := keep * 2 / 5
		if head < 1 {
			head = 1
		}
		tail := keep - head
		if tail < 1 {
			tail = 1
		}
		if head+tail >= len(runes) {
			return text
		}
		return string(runes[:head]) + "…" + string(runes[len(runes)-tail:])
	}
	low, high, best := 1, len(runes)-1, ""
	for low <= high {
		mid := (low + high) / 2
		candidate := cut(mid)
		if measure(candidate) <= max {
			best = candidate
			low = mid + 1
		} else {
			high = mid - 1
		}
	}
	if best == "" {
		return "…"
	}
	return best
}

func shadowAlpha(dark bool) float32 { return shadowAlphaM(picker, dark) }

func shadowAlphaM(m pickerMetrics, dark bool) float32 {
	if dark {
		return m.shadowDark
	}
	return m.shadowLight
}

// fadeOpacity is the panel's opacity: the animated entrance at paint, so a
// frame that draws the panel runs no binding and no value is copied. A panel
// with no window (a package test) shows whole. There is no transform in the
// entrance by design; the panel appears where the caret already is, so it
// must not grow.
func fadeOpacity(fade *ui.Animated) style.Attr {
	if fade == nil {
		return ui.LiveOpacity(float32(1))
	}
	return ui.LiveOpacity(fade)
}
