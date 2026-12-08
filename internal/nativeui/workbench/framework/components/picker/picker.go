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

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	componenticons "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/icons"
	keycapui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/keycap"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/scroll"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/thumbnail"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/overflowfade"
	"github.com/wheregrassdreams/tarn/internal/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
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
	Eyebrow string
	Count   int
	Rows    []Row
	// Static marks rows that are actions, not candidates (backlinks' Links
	// In This Note). They are drawn in the same language but are outside the
	// selection: arrows and the preview never land on them.
	Static bool
	// Empty draws the group's empty state when it has no rows.
	Empty func(c *ui.Context)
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
	Body func(c *ui.Context)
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
func Render(c *ui.Context, frame Frame, state *State) ui.Element {
	t := c.Theme()
	dark := t.Dark
	if state == nil {
		state = &State{}
	}
	windowW, _ := c.Size()
	layout := Geometry(windowW, frame.Preview != nil)
	height := frame.Height
	if height <= 0 {
		height = DefaultHeight
	}
	count := frame.selectable()
	selected := clamp(frame.Selected, count)
	settled := state.settle(c, selected, count)

	// The keyboard and the pointer are one selection: the arrows ask the
	// surface for the next index, and the rows ask for theirs when hovered.
	if count > 0 && frame.OnSelect != nil {
		next := selected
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

	panel := ui.Column(c).Width(layout.Width).Height(height).
		Radius(PanelRadius).Background(theme.Paper(dark)).
		Border(PanelBorder, theme.PaperBorder(dark)).
		Shadow(0, ShadowOffsetY, ShadowBlur, ShadowSpread, ui.RGBA(0, 0, 0, shadowAlpha(dark))).
		Clip()
	if frame.Header != nil && frame.Header.Title != "" {
		panel.Label(frame.Header.Title)
	}
	// The card holds its own presses: a click on its paper is not a click on
	// the scrim behind it. Rows and buttons are deeper targets and still win.
	panel.OnClick(func() {})
	panel.Children(func() {
		if frame.Header != nil {
			renderHeader(c, *frame.Header, dark)
			divider(c, dark)
		}
		ui.Row(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			listColumn(c, frame, state, layout, selected, dark)
			if layout.Preview {
				ui.Box(c).Width(Hairline).FillHeight().Shrink(0).
					Background(theme.PaperBorder(dark))
				var card PreviewCard
				if frame.Preview != nil && frame.Preview.For != nil {
					card = frame.Preview.For(settled)
				}
				empty := ""
				if frame.Preview != nil {
					empty = frame.Preview.Empty
				}
				previewColumn(c, card, empty, state, dark)
			}
		})
		renderFooter(c, frame, layout, dark)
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
func (s *State) settle(c *ui.Context, selected, count int) int {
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
			c.After(Debounce - elapsed)
		}
	}
	s.settled = clamp(s.settled, count)
	return s.settled
}

func renderHeader(c *ui.Context, header Header, dark bool) {
	t := c.Theme()
	ui.Row(c).FillWidth().Shrink(0).Height(HeaderHeight).
		Padding(0, HeaderPadding).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, header.Title).FontSize(EyebrowSize).FontWeight(EyebrowWeight).
			TextColor(theme.Eyebrow(dark)).SingleLine().Ellipsis("…").Grow(1)
		if header.OnClose == nil {
			return
		}
		closeButton := ui.ButtonBase(c).Size(CloseSize, CloseSize).Shrink(0).
			Radius(CloseRadius).Padding(0).
			Label(i18n.CommonClose()).Tooltip(i18n.CommonClose())
		if closeButton.Hovered() {
			closeButton.Background(t.SurfaceHover)
		}
		closeButton.OnClick(header.OnClose)
		closeButton.Children(func() {
			ui.Icon(c, componenticons.Close()).Size(CloseIcon, CloseIcon).
				TextColor(theme.SidebarIconQuiet(dark))
		})
	})
}

// listColumn is the candidates' column: its own scroll, one padding for the
// first and last row, and the overflow fade that says the list continues.
func listColumn(c *ui.Context, frame Frame, state *State, layout Layout, selected int, dark bool) {
	ui.Column(c).Grow(1).MinWidth(0).FillHeight().MinHeight(0).Children(func() {
		list := scroll.QuietScroll(c, &state.List, &state.ListBar).
			FillWidth().Grow(1).MinHeight(0)
		list.Children(func() {
			ui.Column(c).FillWidth().Padding(PanelPadding).Children(func() {
				index := 0
				for si := range frame.Sections {
					section := frame.Sections[si]
					if si > 0 {
						ui.Box(c).Height(SectionGap).Shrink(0)
					}
					sectionHeader(c, section, dark)
					if len(section.Rows) == 0 {
						if section.Empty != nil {
							section.Empty(c)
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
						drawRow(c, frame, row, selectedHere, global, !layout.Preview, state, dark)
					}
				}
			})
		})
		overflowfade.Attach(list, &state.List, theme.Paper(dark), overflowfade.SmallReach)
	})
}

func sectionHeader(c *ui.Context, section Section, dark bool) {
	ui.Row(c).FillWidth().Shrink(0).Height(SectionHeight).
		Padding(0, RowPadX).AlignItems(ui.Center).Children(func() {
		ui.Text(c, section.Eyebrow).FontSize(EyebrowSize).FontWeight(EyebrowWeight).
			TextColor(theme.Eyebrow(dark)).SingleLine().Ellipsis("…").Grow(1)
		if section.Count > 0 {
			ui.Text(c, strconv.Itoa(section.Count)).FontSize(CaptionSize).
				FontWeight(CountWeight).TextColor(c.Theme().TextMuted).Shrink(0)
		}
	})
}

// drawRow is one candidate: the 24/r6 tile, the 13/500 title, the 11 muted
// caption, and the neutral row token for the selection. Hover moves the
// selection instead of painting a second highlight, as the family says.
func drawRow(c *ui.Context, frame Frame, row Row, selected bool, index int, narrow bool, state *State, dark bool) {
	t := c.Theme()
	label := row.Label
	if label == "" {
		label = row.Title
	}
	line := ui.ButtonBase(c).FillWidth().Height(RowHeight).Shrink(0).
		Radius(RowRadius).Padding(0, RowPadX).Gap(IndicatorGap).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(label)
	if selected {
		line.Background(theme.RowSelected(dark))
	}
	line.OnClick(func() {
		if row.OnClick != nil {
			row.OnClick()
		}
	})
	line.Children(func() {
		ui.Box(c).Size(IndicatorSize, IndicatorSize).Radius(IndicatorRadius).
			Background(theme.Slot(dark)).Shrink(0).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			if row.Thumbnail != nil {
				thumbnail.Draw(c, thumbnail.Request{
					Bitmap: row.Thumbnail, Size: IndicatorSize,
					Radius: IndicatorRadius, Edge: theme.PaperBorder(dark),
				})
				return
			}
			if row.Glyph != nil {
				ui.Icon(c, row.Glyph).Size(IconSize, IconSize).
					TextColor(theme.SidebarIconQuiet(dark))
			}
		})
		caption := row.Caption
		middle := true
		if narrow && row.Context != nil {
			caption = row.Context()
			middle = false
		}
		ui.Column(c).FillWidth().MinWidth(0).Gap(1).AlignItems(ui.Start).Children(func() {
			ui.Text(c, row.Title).FontSize(TitleSize).FontWeight(TitleWeight).
				TextColor(t.Text).SingleLine().Ellipsis("…")
			if caption != "" {
				text := ui.Text(c, caption).FontSize(CaptionSize).
					TextColor(t.TextMuted).SingleLine().Ellipsis("…")
				if middle {
					text.TruncateMiddle()
				}
			}
		})
		if row.Count > 1 {
			ui.Text(c, strconv.Itoa(row.Count)).FontSize(CaptionSize).
				FontWeight(CountWeight).TextColor(t.TextMuted).Shrink(0)
		}
	})
	if index >= 0 && line.Hovered() && !selected && frame.OnSelect != nil {
		// The pointer's row and the keyboard's row are one state (§picker
		// family): hovering asks the surface for that index.
		frame.OnSelect(index)
	}
	if state.reveal && selected {
		line.ScrollIntoView()
		state.reveal = false
	}
}

// previewColumn is the optional second column: the settled row's name and
// path, its quote, and its action at the bottom. The quote scrolls on its own
// and never offers its wheel to the list beside it (the two are siblings).
func previewColumn(c *ui.Context, card PreviewCard, empty string, state *State, dark bool) {
	t := c.Theme()
	ui.Column(c).Width(PreviewWidth).FillHeight().MinWidth(0).Children(func() {
		if card.Title == "" {
			if empty == "" {
				return
			}
			ui.Column(c).FillWidth().Grow(1).MinHeight(0).
				AlignItems(ui.Center).Justify(ui.Center).Padding(24).Children(func() {
				ui.Text(c, empty).FontSize(12.5).FontWeight(600).
					TextColor(t.TextMuted).TextAlign(ui.Center).Wrap()
			})
			return
		}
		body := scroll.QuietScroll(c, &state.Preview, &state.PreviewBar).
			FillWidth().Grow(1).MinHeight(0)
		body.Children(func() {
			ui.Column(c).FillWidth().Padding(PreviewPadding).Children(func() {
				ui.Text(c, card.Title).FontSize(PreviewTitleSize).
					FontWeight(PreviewTitleWeight).TextColor(t.Text).
					SingleLine().Ellipsis("…")
				if card.Caption != "" {
					ui.Text(c, card.Caption).FontSize(PreviewCaptionSize).
						TextColor(t.TextMuted).SingleLine().Ellipsis("…").
						TruncateMiddle()
				}
				if card.Body != nil {
					ui.Box(c).Height(PreviewTitleGap).Shrink(0)
					card.Body(c)
				}
			})
		})
		if card.Action != nil {
			divider(c, dark)
			ui.Row(c).FillWidth().Shrink(0).Height(ActionRowHeight).
				Padding(0, PreviewPadding).AlignItems(ui.Center).Children(func() {
				textAction(c, *card.Action, t)
			})
		}
	})
}

func renderFooter(c *ui.Context, frame Frame, layout Layout, dark bool) {
	t := c.Theme()
	hints := frame.Footer.Move != "" || frame.Footer.Open != "" || frame.Footer.Close != ""
	action := frame.Action
	if action == nil || layout.Preview {
		action = nil
	}
	if !hints && action == nil {
		return
	}
	divider(c, dark)
	ui.Row(c).FillWidth().Shrink(0).Height(FooterHeight).
		Padding(0, FooterPadding).AlignItems(ui.Center).Gap(12).Children(func() {
		hint := func(keys func(), verb string) {
			if verb == "" {
				return
			}
			ui.Row(c).Gap(HintGap).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Gap(3).AlignItems(ui.Center).Children(keys)
				ui.Text(c, verb).FontSize(HintSize).TextColor(t.TextMuted).SingleLine()
			})
		}
		hint(func() {
			keycapui.Draw(c, "↑", t.Surface, t.TextMuted)
			keycapui.Draw(c, "↓", t.Surface, t.TextMuted)
		}, frame.Footer.Move)
		hint(func() { keycapui.Draw(c, "↵", t.Surface, t.TextMuted) }, frame.Footer.Open)
		hint(func() { keycapui.Draw(c, "Esc", t.Surface, t.TextMuted) }, frame.Footer.Close)
		if action != nil {
			ui.Spacer(c)
			textAction(c, *action, t)
		}
	})
}

// textAction is §24c's scene verb: words, no icon, no fill at rest. It is a
// quiet control, not the accent pill the old preview used.
func textAction(c *ui.Context, action Action, t *ui.Theme) {
	button := ui.ButtonBase(c).Height(ActionHeight).Radius(ActionRadius).
		Padding(0, ActionPadX).Shrink(0).Label(action.Label).Cursor(ui.CursorPointer)
	if button.Hovered() {
		button.Background(theme.RowHover(t.SurfaceHover))
	}
	button.OnClick(func() {
		if action.Run != nil {
			action.Run()
		}
	})
	button.Children(func() {
		ui.Text(c, action.Label).FontSize(ActionSize).FontWeight(ActionWeight).
			TextColor(t.Text).SingleLine()
	})
}

func divider(c *ui.Context, dark bool) {
	ui.Box(c).Height(Hairline).FillWidth().Shrink(0).Background(theme.Divider(dark))
}

func shadowAlpha(dark bool) float32 {
	if dark {
		return ShadowAlphaDark
	}
	return ShadowAlphaLight
}
