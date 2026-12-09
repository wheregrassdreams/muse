package inlineui

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	componenticons "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/icons"
	keycapui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/keycap"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/scroll"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/thumbnail"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/motion"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/wheelscope"
	"github.com/wheregrassdreams/tarn/internal/theme"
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
func Render(c *ui.Context, state Frame, dispatch func(Action)) {
	rows := state.RowCount()
	if !state.open || rows == 0 || state.bounds.W <= 0 || state.bounds.H <= 0 {
		return
	}
	t := c.Theme()
	now := c.Now()
	reduce := c.Preferences().ReduceMotion
	alpha := pickerOpacity(now.Sub(state.opened), reduce)
	// A fade needs frames until it lands. Once at 1 it asks for none.
	motion.Frame(c, !reduce && alpha < 1)

	var scroll *ui.ScrollState
	if state.runtime != nil {
		scroll = &state.runtime.scroll
	}
	ui.Overlay(c, func() {
		var inner ui.Rect
		panel := ui.Column(c).Absolute().Left(state.bounds.X).Top(state.bounds.Y).
			Width(state.bounds.W).Height(state.bounds.H).
			Padding(picker.padding).Gap(0).Radius(picker.panelRadius).
			Background(theme.Paper(t.Dark)).Border(picker.border, theme.PaperBorder(t.Dark)).
			Shadow(0, 10, 28, -5, ui.RGBA(0, 0, 0, shadowAlpha(t.Dark))).
			Opacity(alpha).Clip().Label(i18n.EditorWikiLinkSuggestions())
		panel.Children(func() {
			inner = renderRows(c, state, rows, t, dispatch).Bounds()
			if hintVisible(state.bounds.H, rows) {
				ui.Box(c).Height(picker.dividerGap)
				ui.Box(c).Height(picker.dividerH).FillWidth().Background(theme.Divider(t.Dark))
				ui.Box(c).Height(picker.dividerGap)
				renderHints(c, t)
			}
		})
		// A press in the panel's padding or between rows is the panel's, not
		// the document's beneath it. It is deliberately not an accept: empty
		// space means nothing, and Enter still takes the selection. Rows are
		// deeper handlers, so their own presses still win. The wheel is the
		// picker's too: it scrolls the rows, and at either end it is
		// swallowed rather than scrolling the page behind the panel.
		panel.HandleInput(func(ev ui.InputEvent) bool {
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

func renderRows(c *ui.Context, state Frame, rows int, t *ui.Theme, dispatch func(Action)) ui.Element {
	height := listHeight(state.bounds.H, rows)
	if height <= 0 {
		return ui.Element{}
	}
	runtime := state.runtime
	if runtime == nil {
		return ui.Element{}
	}
	scroller := scroll.QuietScroll(c, &runtime.scroll, &runtime.indicator)
	scroller.Height(height).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(0).Children(func() {
			if state.CreateTarget() != "" {
				createRow(c, state, dispatch)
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
				row := suggestionRow(c, state, i, item, t, textWidth, dispatch)
				if runtime.reveal && !fits && i == state.selected {
					// The moved-to row is the only one that asks to be shown;
					// a list that fits never scrolls, so a six-row picker
					// reserves no lane and moves nothing.
					row.ScrollIntoView()
					runtime.reveal = false
				}
			}
		})
	})
	return scroller
}

func suggestionRow(c *ui.Context, state Frame, i int, item Suggestion, t *ui.Theme, textWidth float32, dispatch func(Action)) ui.Element {
	selected := i == state.selected
	row := ui.ButtonBase(c).Height(picker.rowH).FillWidth().Shrink(0).
		Radius(picker.rowRadius).Padding(0, picker.rowPadX).Gap(picker.indicatorGap).
		AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer).
		Label(i18n.EditorLinkSuggestionLabel(item.Target))
	// Selection is the neutral row token, the same value the search pane's
	// selected result uses. Hover moves the selection, so there is one
	// highlight rather than a wash and a hover stacked on it. Accent stays
	// reserved for focus rings.
	if selected {
		row.Background(theme.RowSelected(t.Dark))
	}
	row.Children(func() {
		// The indicator is a tile, not a bare glyph: the same leading slot
		// every row in the app uses. Its 24 DIP square holds a 14 DIP mark
		// with 5 DIP of air around it; the row's explicit gap then separates
		// the tile from the text, rather than the glyph's centring doing it.
		ui.Box(c).Size(picker.indicatorSize, picker.indicatorSize).
			Radius(picker.indicatorRadius).Background(theme.Slot(t.Dark)).Shrink(0).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			if item.Thumbnail != nil {
				// A ready picture takes the same box; a nil one (still
				// loading, undecodable, or a vector) keeps the type glyph.
				thumbnail.Draw(c, thumbnail.Request{
					Bitmap: item.Thumbnail, Size: picker.indicatorSize,
					Radius: picker.indicatorRadius, Edge: theme.PaperBorder(t.Dark),
				})
				return
			}
			// Shape carries the type. Both marks take the quiet icon ink,
			// so an image is not made louder than a note by colour.
			ui.Icon(c, SuggestionIcon(item.Target)).Size(picker.iconSize, picker.iconSize).
				TextColor(theme.SidebarIconQuiet(t.Dark))
		})
		label := suggestionLabel(item)
		ui.Column(c).FillWidth().MinWidth(0).Gap(1).AlignItems(ui.Start).Children(func() {
			ui.Text(c, label).FontSize(picker.titleSize).FontWeight(picker.titleWeight).
				TextColor(t.Text).SingleLine().Ellipsis("…")
			if caption := captionFor(state.items, i); caption != "" {
				shorter := middleEllipsis(caption, textWidth, func(s string) float32 {
					w, _ := c.MeasureText(0, ui.Span{Text: s, Size: picker.captionSize, Weight: 400})
					return w
				})
				ui.Text(c, shorter).FontSize(picker.captionSize).TextColor(t.TextMuted).
					SingleLine().Ellipsis("…").TruncateMiddle()
			}
		})
	})
	row.HandleInput(func(ev ui.InputEvent) bool {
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

func createRow(c *ui.Context, state Frame, dispatch func(Action)) {
	target := state.CreateTarget()
	row := ui.ButtonBase(c).Height(picker.rowH).FillWidth().Shrink(0).
		Radius(picker.rowRadius).Background(theme.RowSelected(c.Theme().Dark)).
		Padding(0, picker.rowPadX, 0, picker.rowPadX+picker.indicatorSize+picker.indicatorGap).
		AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer).
		Label(i18n.EditorLinkSuggestionCreate(target))
	row.Children(func() {
		// An action with no conventional icon is text, and the text says
		// exactly what the press does (§24c).
		ui.Text(c, i18n.EditorLinkSuggestionCreate(target)).
			FontSize(picker.titleSize).FontWeight(picker.titleWeight).TextColor(c.Theme().Text).
			SingleLine().Ellipsis("…")
	})
	row.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
			dispatch(Action{Kind: ActionCreate})
			return true
		}
		return false
	})
}

func renderHints(c *ui.Context, t *ui.Theme) {
	label := func(text string) {
		ui.Text(c, text).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
	}
	group := func(keys func(), text string) {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Gap(3).AlignItems(ui.Center).Children(keys)
			label(text)
		})
	}
	ui.Row(c).Height(picker.hintH).FillWidth().Padding(0, picker.rowPadX).
		AlignItems(ui.Center).Gap(12).Children(func() {
		group(func() {
			keycapui.Draw(c, "↑", t.Surface, t.TextMuted)
			keycapui.Draw(c, "↓", t.Surface, t.TextMuted)
		}, i18n.EditorLinkSuggestionMove())
		group(func() {
			keycapui.Draw(c, "↵", t.Surface, t.TextMuted)
		}, i18n.EditorLinkSuggestionInsert())
		group(func() {
			keycapui.Draw(c, "Esc", t.Surface, t.TextMuted)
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
