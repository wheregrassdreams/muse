package inlineui

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/image/thumbnail"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll/wheelscope"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	keycapui "github.com/wheregrassdreams/tarn/internal/ui/widgets/keycap"
)

// LinkTargetState reports whether a wiki target resolves in the current vault
// snapshot. Unknown means the index has not supplied a result yet.
type LinkTargetState uint8

const (
	LinkTargetUnknown LinkTargetState = iota
	LinkTargetValid
	LinkTargetInvalid
)

// Render paints the popup from immutable view values. Selection and acceptance
// are reported as typed actions to the owning editor host.
//
// The panel is the small member of the picker family: the workspace search
// pane is the large one. It shares the card dress, the row language and the
// neutral selection; it drops the search field, the filter strip and the
// action rows, and keeps a shorter key hint.
func Render(state Frame, dispatch func(Action)) {
	c := ui.Current()
	rows := state.RowCount()
	if !state.open || rows == 0 || state.bounds.W <= 0 || state.bounds.H <= 0 {
		return
	}
	t := c.Theme()
	now := c.Now()
	reduce := c.Preferences().ReduceMotion
	alpha := pickerOpacity(now.Sub(state.opened), reduce)
	// A fade needs frames until it lands. Once at 1 it asks for none.
	motion.Frame(!reduce && alpha < 1)

	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	var scroll *ui.ScrollState
	if state.runtime != nil {
		scroll = &state.runtime.scroll
	}
	ui.Overlay(func() {
		var inner ui.Rect
		// TODO(mygo 1.0): .Left(state.bounds.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(state.bounds.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Width(state.bounds.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(state.bounds.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Shadow(style.RGBA(0, 0, 0, shadowAlpha(t.Dark))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Opacity(alpha) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		panel := ui.Column().Style(style.Position(style.Absolute), style.Left(state.bounds.X), style.Top(state.bounds.Y), style.Width(state.bounds.W), style.Height(state.bounds.H), style.Padding(picker.padding), style.Gap(0), style.Radius(picker.panelRadius), style.Background(theme.Paper(t.Dark)), style.BorderWidth(picker.border), style.BorderColor(theme.PaperBorder(t.Dark)), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: -5, Color: style.RGBA(0, 0, 0, shadowAlpha(t.Dark))}), style.Opacity(alpha), style.Overflow(style.Clip)).Label(i18n.EditorWikiLinkSuggestions())
		panel.Children(func() {
			inner = renderRows(state, rows, t, dispatch).Bounds()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if hintVisible(state.bounds.H, rows) {
				ui.Box().Style(style.Height(picker.dividerGap))
				ui.Box().Style(style.Height(picker.dividerH), style.Width(style.Fill), style.Background(theme.Divider(t.Dark)))
				ui.Box().Style(style.Height(picker.dividerGap))
				renderHints(t)
			}
		})
		// A press in the panel's padding or between rows is the panel's, not
		// the document's beneath it. It is deliberately not an accept: empty
		// space means nothing, and Enter still takes the selection. Rows are
		// deeper handlers, so their own presses still win. The wheel is the
		// picker's too: it scrolls the rows, and at either end it is
		// swallowed rather than scrolling the page behind the panel.
		// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
		panel.HandleInput(func(ev ui.InputEvent) bool {
			// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
			switch ev.Kind {
			case ui.InputPointerDown, ui.InputPointerUp:
				return true
			case ui.InputPointerMove:
				// A move here releases the pointer's claim: anything the
				// pointer does after the keyboard parked it starts with a
				// move, even when that move lands on the padding rather than
				// on a row.
				dispatch(Action{Kind: ActionPointerMoved})
				return true
			}
			return wheelscope.Take(ev, state.bounds, inner, scroll)
		})
	})
}

func renderRows(state Frame, rows int, t *ui.Theme, dispatch func(Action)) ui.Element {
	height := listHeight(state.bounds.H, rows)
	if height <= 0 {
		return ui.Element{}
	}
	runtime := state.runtime
	if runtime == nil {
		return ui.Element{}
	}
	scroller := scroll.MutedScroll(&runtime.scroll, &runtime.indicator)
	scroller.Height(height).FillWidth().Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(0)).Children(func() {
			if state.CreateTarget() != "" {
				createRow(state, dispatch)
				return
			}
			textWidth := state.bounds.W - 2*picker.border - 2*picker.padding -
				2*picker.rowPadX - picker.indicatorSize - picker.indicatorGap
			// A list that fits asks for no reveal: a programmatic scroll with
			// nowhere to go still moves the indicator's clock and would show
			// a lane over two rows that never overflow.
			fits := float32(rows)*picker.rowH <= height+0.5
			for i, item := range state.items {
				i, item := i, item
				row := suggestionRow(state, i, item, t, textWidth, dispatch)
				if runtime.reveal && !fits && i == state.selected {
					// The moved-to row is the only one that asks to be shown;
					// a list that fits never scrolls, so a six-row picker
					// reserves no lane and moves nothing.
					// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
					row.ScrollIntoView()
					runtime.reveal = false
				}
			}
		})
	})
	return scroller
}

func suggestionRow(state Frame, i int, item Suggestion, t *ui.Theme, textWidth float32, dispatch func(Action)) ui.Element {
	c := ui.Current()
	selected := i == state.selected
	row := ui.ButtonBase().Style(style.Height(picker.rowH), style.Width(style.Fill), style.NoShrink(true), style.Radius(picker.rowRadius), style.Padding(0, picker.rowPadX), style.Gap(picker.indicatorGap), style.Align(style.Center), style.Justify(style.Start), style.Cursor(style.CursorPointer)).
		Label(i18n.EditorLinkSuggestionLabel(item.Target))
	// Selection is the neutral row token, the same value the search pane's
	// selected result uses. Hover moves the selection, so there is one
	// highlight rather than a wash and a hover stacked on it. Accent stays
	// reserved for focus rings.
	if selected {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(theme.RowSelected(t.Dark))
	}
	row.Children(func() {
		// The indicator is a tile, not a bare glyph: the same leading slot
		// every row in the app uses. Its 24 DIP square holds a 14 DIP mark
		// with 5 DIP of air around it; the row's explicit gap then separates
		// the tile from the text, rather than the glyph's centring doing it.
		// TODO(mygo 1.0): .Background(theme.Slot(t.Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(picker.indicatorSize), style.Height(picker.indicatorSize), style.Radius(picker.indicatorRadius), style.Background(theme.Slot(t.Dark)), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			if item.Thumbnail != nil {
				// A ready picture takes the same box; a nil one (still
				// loading, undecodable, or a vector) keeps the type glyph.
				thumbnail.Draw(thumbnail.Request{
					Bitmap: item.Thumbnail, Size: picker.indicatorSize,
					Radius: picker.indicatorRadius, Edge: theme.PaperBorder(t.Dark),
				})
				return
			}
			// Shape carries the type. Both marks take the quiet icon ink,
			// so an image is not made louder than a note by colour.
			// TODO(mygo 1.0): .TextColor(theme.SidebarIconQuiet(t.Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(SuggestionIcon(item.Target)).Style(style.Width(picker.iconSize), style.Height(picker.iconSize), style.TextColor(theme.SidebarIconQuiet(t.Dark)))
		})
		label := suggestionLabel(item)
		ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(1), style.Align(style.Start)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.FontSize(picker.titleSize), style.FontWeight(style.Weight(picker.titleWeight)), style.TextColor(t.Text), style.SingleLine(true), style.Ellipsis("…"))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if caption := captionFor(state.items, i); caption != "" {
				shorter := middleEllipsis(caption, textWidth, func(s string) float32 {
					// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
					w, _ := c.MeasureText(0, ui.Span{Text: s, Style: style.Of(style.FontSize(picker.captionSize), style.FontWeight(400))})
					return w
				})
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(shorter).Style(style.FontSize(picker.captionSize), style.TextColor(t.TextMuted), style.SingleLine(true), style.Ellipsis("…")).TruncateMiddle()
			}
		})
	})
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	row.HandleInput(func(ev ui.InputEvent) bool {
		// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
		switch {
		case ev.Kind == ui.InputPointerDown && ev.Button == 0:
			dispatch(Action{Kind: ActionAccept, Index: i})
			return true
		case ev.Kind == ui.InputPointerMove:
			// The pointer's own navigation starts here, not with a hover that
			// is merely where the last move left it.
			dispatch(Action{Kind: ActionPointerMoved})
			return true
		}
		return false
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Hovered() && !selected && state.pointerClaims {
		// One selection, one wash. A move over this row is the pointer's own
		// navigation and takes the selection; a hover the pointer did not move
		// to is inert, so a key press just before it keeps the keyboard's row
		// instead of jumping to wherever the pointer happens to rest.
		// Rule: the last action wins. A key press sets the selection and parks
		// the pointer's claim; the next pointer move sets it back.
		dispatch(Action{Kind: ActionSelectionChanged, Index: i})
	}
	return row
}

func createRow(state Frame, dispatch func(Action)) {
	c := ui.Current()
	target := state.CreateTarget()
	// TODO(mygo 1.0): .Background(theme.RowSelected(c.Theme().Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.ButtonBase().Style(style.Height(picker.rowH), style.Width(style.Fill), style.NoShrink(true), style.Radius(picker.rowRadius), style.Background(theme.RowSelected(c.Theme().Dark)), style.Padding(0, picker.rowPadX, 0, picker.rowPadX+picker.indicatorSize+picker.indicatorGap), style.Align(style.Center), style.Justify(style.Start), style.Cursor(style.CursorPointer)).
		Label(i18n.EditorLinkSuggestionCreate(target))
	row.Children(func() {
		// An action with no conventional icon is text, and the text says
		// exactly what the press does (§24c).
		ui.Text(i18n.EditorLinkSuggestionCreate(target)).
			Style(style.FontSize(picker.titleSize), style.FontWeight(style.Weight(picker.titleWeight)), style.TextColor(style.Palette.Text), style.SingleLine(true), style.Ellipsis("…"))
	})
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	row.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
			dispatch(Action{Kind: ActionCreate})
			return true
		}
		return false
	})
}

func renderHints(t *ui.Theme) {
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
		}, i18n.EditorLinkSuggestionMove())
		group(func() {
			keycapui.Draw("↵", t.Surface, t.TextMuted)
		}, i18n.EditorLinkSuggestionInsert())
		group(func() {
			keycapui.Draw("Esc", t.Surface, t.TextMuted)
		}, i18n.EditorLinkSuggestionClose())
	})
}

// SuggestionIcon selects a file-type glyph. The colour is the surface's, not
// the type's: both marks take the quiet icon ink where they are drawn.
func SuggestionIcon(target string) *ui.SVG {
	if doctypes.IsImagePath(target) {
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

func shadowAlpha(dark bool) float32 {
	if dark {
		return picker.shadowDark
	}
	return picker.shadowLight
}

// pickerOpacity is the fade's curve: zero at the opening frame, one after
// 120 ms, and linear in between. There is no transform in it by design; the
// panel appears where the caret already is, so it must not grow.
func pickerOpacity(elapsed time.Duration, reduce bool) float32 {
	if reduce || elapsed >= pickerFadeIn {
		return 1
	}
	if elapsed <= 0 {
		return 0
	}
	return float32(elapsed) / float32(pickerFadeIn)
}
