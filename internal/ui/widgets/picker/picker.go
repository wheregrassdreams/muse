// Package picker draws the picker family's card: an eyebrow header, one or
// more groups of candidates, a keycap footer, and an optional preview column.
//
// It is the shell docs/picker-preview-design.md asks for: the large member
// (workspace search, backlinks) shares the card, the rows and the selection
// language, and a surface that needs a preview gets a second column separated
// by one hairline. The small member (`[[` completion) keeps its own placement
// because it sits beside the caret, but its rows are the same numbers.
//
// A surface supplies content, not geometry: the four regions are Frame's
// Header, Sections, Footer and Preview. The shell owns the card, the 40 DIP
// row, the 24/r6 indicator tile, the neutral selection, the keycap footer,
// the column hairline, the preview column's own scroll, and the 60 ms settle
// that keeps the preview from flickering while the arrows repeat.
package picker

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/image/thumbnail"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	keycapui "github.com/wheregrassdreams/tarn/internal/ui/widgets/keycap"
)

// Header is the card's eyebrow band: the surface's name and, when the surface
// is dismissable, one quiet close control.
type Header struct {
	Title   string
	OnClose func()
}

// Row is one candidate. Glyph and Thumbnail are alternatives: a ready picture
// takes the indicator tile and a nil one keeps the glyph, so a loading or
// failed thumbnail never shifts the row.
type Row struct {
	Glyph     *ui.SVG
	Thumbnail *ui.Bitmap
	Title     string
	// Caption is the row's second line while the preview column shows. It is
	// usually a path.
	Caption string
	// Context is the caption narrow mode shows instead: the line the match
	// sits in. It is a function because a wide frame must not read every
	// note just to build captions it will not draw.
	Context func() string
	// Count is the trailing number, drawn only above one so a single link
	// does not decorate its row with "1".
	Count int
	// Label is what assistive technology hears and what the row is found by.
	// Empty falls back to Title.
	Label   string
	OnClick func()
}

// Section is one group of candidates: an eyebrow, its count, and its rows.
type Section struct {
	SectionLabel string
	Count        int
	Rows         []Row
	// Static marks rows that are actions, not candidates (backlinks' Links
	// In This Note). They are drawn in the same language but are outside the
	// selection: arrows and the preview never land on them.
	Static bool
	// Empty draws the group's empty state when it has no rows.
	Empty func()
}

// Action is a text action: §24c's scene verb, so it is words and no icon.
type Action struct {
	Label string
	Run   func()
}

// PreviewCard is what the preview column shows for one settled row.
type PreviewCard struct {
	Title   string
	Caption string
	// Body draws the quote: the note's own lines around the match, with the
	// matched words washed. Only the surface knows how to read its note, so
	// the shell leaves the block to it.
	Body func()
	// Action sits at the bottom of the preview column and applies to this
	// card, not to the raw selection: while the settle is in flight the
	// column still shows this row, and so does its action.
	Action *Action
}

// Preview is the optional right column. For is asked for the settled row;
// returning a card with an empty Title draws Empty instead.
type Preview struct {
	For   func(index int) PreviewCard
	Empty string
}

// Footer is the keycap row's verbs. The keys themselves are the family's:
// ↑↓ move, ↵ open, Esc close. A verb left empty drops its group.
type Footer struct {
	Move  string
	Open  string
	Close string
}

// Frame is what a surface supplies. Header, Sections, Footer and Preview are
// the four regions of the design's structure; the rest is the selection the
// surface shares between the keyboard and the pointer.
type Frame struct {
	Header   *Header
	Sections []Section
	Footer   Footer
	Preview  *Preview

	// Height is the card's height. Zero takes DefaultHeight.
	Height float32
	// Selected is the row the surface has selected, counted over the
	// non-static rows in order. Keyboard and pointer both move it.
	Selected int
	// OnSelect is called when the arrows or the pointer move the selection.
	OnSelect func(index int)
	// OnOpen is called when ↵ accepts the selected row.
	OnOpen func(index int)
	// Action is the selected row's action while there is no preview column:
	// narrow mode keeps 打开 reachable in the footer.
	Action *Action
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// State is the shell's own presentation state across frames: the two scroll
// positions and the settle between the selection and the preview.
type State struct {
	List    ui.ScrollState
	ListBar scrollbar.Indicator
	Preview ui.ScrollState
	// PreviewBar is the preview column's scroll-only indicator.
	PreviewBar scrollbar.Indicator

	// settled is the row whose preview is drawn; pending is the selection
	// waiting for the debounce; ready keeps the first frame from animating
	// in from an empty column.
	settled int
	pending int
	armed   bool
	since   time.Time
	ready   bool
	reveal  bool
}

// Render draws the card and returns it, so the caller can place it (centre it
// in a dialog, pin it in an overlay). A nil state still draws a frame; it just
// cannot keep scroll or settle across frames.
func Render(frame Frame, state *State) ui.Element {
	c := ui.Current()
	t := c.Theme()
	dark := t.Dark
	if state == nil {
		state = &State{}
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	windowW, _ := c.Size()
	layout := Geometry(windowW, frame.Preview != nil)
	height := frame.Height
	if height <= 0 {
		height = DefaultHeight
	}
	count := frame.selectable()
	selected := clamp(frame.Selected, count)
	settled := state.settle(selected, count)

	// The keyboard and the pointer are one selection: the arrows ask the
	// surface for the next index, and the rows ask for theirs when hovered.
	if count > 0 && frame.OnSelect != nil {
		next := selected
		// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
		switch {
		case c.Shortcut(0, ui.KeyUp):
			next = max(0, selected-1)
		case c.Shortcut(0, ui.KeyDown):
			next = min(count-1, selected+1)
		}
		if next != selected {
			state.reveal = true
			frame.OnSelect(next)
		}
	}
	if count > 0 && frame.OnOpen != nil && c.Shortcut(0, ui.KeyEnter) {
		frame.OnOpen(selected)
	}

	// TODO(mygo 1.0): .Width(layout.Width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Shadow(style.RGBA(0, 0, 0, shadowAlpha(dark))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	panel := ui.Column().Style(style.Width(layout.Width), style.Height(height), style.Radius(PanelRadius), style.Background(theme.Paper(dark)), style.BorderWidth(PanelBorder), style.BorderColor(theme.PaperBorder(dark)), style.Shadow(style.BoxShadow{X: 0, Y: ShadowOffsetY, Blur: ShadowBlur, Spread: ShadowSpread, Color: style.RGBA(0, 0, 0, shadowAlpha(dark))}), style.Overflow(style.Clip))
	if frame.Header != nil && frame.Header.Title != "" {
		panel.Label(frame.Header.Title)
	}
	// The card holds its own presses: a click on its paper is not a click on
	// the scrim behind it. Rows and buttons are deeper targets and still win.
	panel.OnClick(func() {})
	panel.Children(func() {
		if frame.Header != nil {
			renderHeader(*frame.Header, dark)
			divider(dark)
		}
		ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
			listColumn(frame, state, layout, selected, dark)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if layout.Preview {
				ui.Box().Style(style.Width(Hairline), style.Height(style.Fill), style.NoShrink(true), style.Background(theme.PaperBorder(dark)))
				var card PreviewCard
				if frame.Preview != nil && frame.Preview.For != nil {
					card = frame.Preview.For(settled)
				}
				empty := ""
				if frame.Preview != nil {
					empty = frame.Preview.Empty
				}
				previewColumn(card, empty, state, dark)
			}
		})
		renderFooter(frame, layout, dark)
	})
	return panel
}

// selectable counts the rows the selection can land on: static rows are
// actions, not candidates.
func (f Frame) selectable() int {
	n := 0
	for _, section := range f.Sections {
		if !section.Static {
			n += len(section.Rows)
		}
	}
	return n
}

func clamp(index, count int) int {
	if count <= 0 {
		return 0
	}
	return max(0, min(index, count-1))
}

// settle resolves the row the preview draws. The first frame lands on the
// selection at once, so opening the popup shows the first row's preview
// instead of an empty column sliding in; later moves wait Debounce so a held
// arrow paints one preview rather than one per repeat.
func (s *State) settle(selected, count int) int {
	c := ui.Current()
	if count <= 0 {
		s.settled, s.pending, s.armed, s.ready = 0, 0, false, true
		return 0
	}
	if !s.ready {
		s.ready = true
		s.settled, s.pending, s.armed = selected, selected, false
		return s.settled
	}
	if selected != s.pending {
		s.pending = selected
		s.since = c.Now()
		s.armed = true
	}
	if s.armed {
		if elapsed := c.Now().Sub(s.since); elapsed >= Debounce {
			if s.settled != s.pending {
				s.settled = s.pending
				// A new quote starts at its first line, not wherever the
				// previous one was scrolled to.
				s.Preview.Y = 0
			}
			s.armed = false
		} else {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(Debounce - elapsed)
		}
	}
	s.settled = clamp(s.settled, count)
	return s.settled
}

func renderHeader(header Header, dark bool) {
	ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Height(HeaderHeight), style.Padding(0, HeaderPadding), style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Text(header.Title).Style(style.FontSize(SectionLabelSize), style.FontWeight(style.Weight(SectionLabelWeight)), style.TextColor(theme.SectionLabel(dark)), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1))
		if header.OnClose == nil {
			return
		}
		closeButton := ui.ButtonBase().Style(style.Width(CloseSize), style.Height(CloseSize), style.NoShrink(true), style.Radius(CloseRadius), style.Padding(0)).
			Label(i18n.CommonClose()).Tooltip(i18n.CommonClose())
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if closeButton.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			closeButton.Background(style.Palette.SurfaceHover)
		}
		closeButton.OnClick(header.OnClose)
		closeButton.Children(func() {
			ui.Icon(componenticons.Close()).Style(style.Width(CloseIcon), style.Height(CloseIcon), style.TextColor(theme.SidebarIconQuiet(dark)))
		})
	})
}

// listColumn is the candidates' column: its own scroll, one padding for the
// first and last row, and the overflow fade that says the list continues.
func listColumn(frame Frame, state *State, layout Layout, selected int, dark bool) {
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.MinHeight(0)).Children(func() {
		list := scroll.MutedScroll(&state.List, &state.ListBar).
			FillWidth().Grow(1).MinHeight(0)
		list.Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(PanelPadding)).Children(func() {
				index := 0
				for si := range frame.Sections {
					section := frame.Sections[si]
					if si > 0 {
						ui.Box().Style(style.Height(SectionGap), style.NoShrink(true))
					}
					sectionHeader(section, dark)
					if len(section.Rows) == 0 {
						if section.Empty != nil {
							section.Empty()
						}
						continue
					}
					for ri := range section.Rows {
						row := section.Rows[ri]
						selectedHere := false
						global := -1
						if !section.Static {
							global = index
							selectedHere = index == selected
							index++
						}
						drawRow(frame, row, selectedHere, global, !layout.Preview, state, dark)
					}
				}
			})
		})
		edgefade.Attach(list, &state.List, theme.Paper(dark), edgefade.SmallReach)
	})
}

func sectionHeader(section Section, dark bool) {
	ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Height(SectionHeight), style.Padding(0, RowPadX), style.Align(style.Center)).Children(func() {
		ui.Text(section.SectionLabel).Style(style.FontSize(SectionLabelSize), style.FontWeight(style.Weight(SectionLabelWeight)), style.TextColor(theme.SectionLabel(dark)), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1))
		if section.Count > 0 {
			ui.Text(strconv.Itoa(section.Count)).Style(style.FontSize(CaptionSize), style.FontWeight(style.Weight(
				CountWeight)), style.TextColor(style.Palette.
				TextMuted), style.NoShrink(true))
		}
	})
}

// drawRow is one candidate: the 24/r6 tile, the 13/500 title, the 11 muted
// caption, and the neutral row token for the selection. Hover moves the
// selection instead of painting a second highlight, as the family says.
func drawRow(frame Frame, row Row, selected bool, index int, narrow bool, state *State, dark bool) {
	label := row.Label
	if label == "" {
		label = row.Title
	}
	line := ui.ButtonBase().Style(style.Width(style.Fill), style.Height(RowHeight), style.NoShrink(true), style.Radius(RowRadius), style.Padding(0, RowPadX), style.Gap(IndicatorGap), style.Align(style.Center), style.Cursor(style.CursorPointer)).Label(label)
	if selected {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		line.Background(theme.RowSelected(dark))
	}
	line.OnClick(func() {
		if row.OnClick != nil {
			row.OnClick()
		}
	})
	line.Children(func() {
		ui.Box().Style(style.Width(IndicatorSize), style.Height(IndicatorSize), style.Radius(IndicatorRadius), style.Background(theme.Slot(dark)), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			if row.Thumbnail != nil {
				thumbnail.Draw(thumbnail.Request{
					Bitmap: row.Thumbnail, Size: IndicatorSize,
					Radius: IndicatorRadius, Edge: theme.PaperBorder(dark),
				})
				return
			}
			if row.Glyph != nil {
				ui.Icon(row.Glyph).Style(style.Width(IconSize), style.Height(IconSize), style.TextColor(theme.SidebarIconQuiet(dark)))
			}
		})
		caption := row.Caption
		middle := true
		if narrow && row.Context != nil {
			caption = row.Context()
			middle = false
		}
		ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(1), style.Align(style.Start)).Children(func() {
			ui.Text(row.Title).Style(style.FontSize(TitleSize), style.FontWeight(style.Weight(TitleWeight)), style.TextColor(style.Palette.
				Text), style.SingleLine(true), style.Ellipsis("…"))
			if caption != "" {
				text := ui.Text(caption).Style(style.FontSize(CaptionSize), style.TextColor(style.Palette.
					TextMuted), style.SingleLine(true), style.Ellipsis("…"))
				if middle {
					text.TruncateMiddle()
				}
			}
		})
		if row.Count > 1 {
			ui.Text(strconv.Itoa(row.Count)).Style(style.FontSize(CaptionSize), style.FontWeight(style.Weight(
				CountWeight)), style.TextColor(style.Palette.
				TextMuted), style.NoShrink(true))
		}
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if index >= 0 && line.Hovered() && !selected && frame.OnSelect != nil {
		// The pointer's row and the keyboard's row are one state (§picker
		// family): hovering asks the surface for that index.
		frame.OnSelect(index)
	}
	if state.reveal && selected {
		// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
		line.ScrollIntoView()
		state.reveal = false
	}
}

// previewColumn is the optional second column: the settled row's name and
// path, its quote, and its action at the bottom. The quote scrolls on its own
// and never offers its wheel to the list beside it (the two are siblings).
func previewColumn(card PreviewCard, empty string, state *State, dark bool) {
	c := ui.Current()
	t := c.Theme()
	ui.Column().Style(style.Width(PreviewWidth), style.Height(style.Fill), style.MinWidth(0)).Children(func() {
		if card.Title == "" {
			if empty == "" {
				return
			}
			ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Align(style.Center), style.Justify(style.Center), style.Padding(24)).Children(func() {
				ui.Text(empty).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(style.Palette.
					TextMuted), style.TextAlign(style.Center))
			})
			return
		}
		body := scroll.MutedScroll(&state.Preview, &state.PreviewBar).
			FillWidth().Grow(1).MinHeight(0)
		body.Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(PreviewPadding)).Children(func() {
				ui.Text(card.Title).Style(style.FontSize(PreviewTitleSize), style.FontWeight(style.Weight(
					PreviewTitleWeight)), style.TextColor(style.Palette.
					Text), style.SingleLine(true), style.Ellipsis("…"))
				if card.Caption != "" {
					ui.Text(card.Caption).Style(style.FontSize(PreviewCaptionSize), style.TextColor(style.Palette.
						TextMuted), style.SingleLine(true), style.Ellipsis("…")).
						TruncateMiddle()
				}
				if card.Body != nil {
					ui.Box().Style(style.Height(PreviewTitleGap), style.NoShrink(true))
					card.Body()
				}
			})
		})
		if card.Action != nil {
			divider(dark)
			ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Height(ActionRowHeight), style.Padding(0, PreviewPadding), style.Align(style.Center)).Children(func() {
				textAction(*card.Action, t)
			})
		}
	})
}

func renderFooter(frame Frame, layout Layout, dark bool) {
	c := ui.Current()
	t := c.Theme()
	hints := frame.Footer.Move != "" || frame.Footer.Open != "" || frame.Footer.Close != ""
	action := frame.Action
	if action == nil || layout.Preview {
		action = nil
	}
	if !hints && action == nil {
		return
	}
	divider(dark)
	ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Height(FooterHeight), style.Padding(0, FooterPadding), style.Align(style.Center), style.Gap(12)).Children(func() {
		hint := func(keys func(), verb string) {
			if verb == "" {
				return
			}
			ui.Row().Style(style.Gap(HintGap), style.Align(style.Center)).Children(func() {
				ui.Row().Style(style.Gap(3), style.Align(style.Center)).Children(keys)
				ui.Text(verb).Style(style.FontSize(HintSize), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			})
		}
		hint(func() {
			keycapui.Draw("↑", style.Palette.Surface, style.Palette.TextMuted)
			keycapui.Draw("↓", style.Palette.Surface, style.Palette.TextMuted)
		}, frame.Footer.Move)
		hint(func() { keycapui.Draw("↵", style.Palette.Surface, style.Palette.TextMuted) }, frame.Footer.Open)
		hint(func() { keycapui.Draw("Esc", style.Palette.Surface, style.Palette.TextMuted) }, frame.Footer.Close)
		if action != nil {
			ui.Spacer()
			textAction(*action, t)
		}
	})
}

// textAction is §24c's scene verb: words, no icon, no fill at rest. It is a
// quiet control, not the accent pill the old preview used.
func textAction(action Action, t *ui.Theme) {
	button := ui.ButtonBase().Style(style.Height(ActionHeight), style.Radius(ActionRadius), style.Padding(0, ActionPadX), style.NoShrink(true), style.Cursor(style.CursorPointer)).Label(action.Label)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(theme.RowHover(t.SurfaceHover))
	}
	button.OnClick(func() {
		if action.Run != nil {
			action.Run()
		}
	})
	button.Children(func() {
		// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(action.Label).Style(style.FontSize(ActionSize), style.FontWeight(style.Weight(ActionWeight)), style.TextColor(t.Text), style.SingleLine(true))
	})
}

func divider(dark bool) {
	ui.Box().Style(style.Height(Hairline), style.Width(style.Fill), style.NoShrink(true), style.Background(theme.Divider(dark)))
}

func shadowAlpha(dark bool) float32 {
	if dark {
		return ShadowAlphaDark
	}
	return ShadowAlphaLight
}
