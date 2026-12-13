// Package backlinks owns the transient incoming and outgoing links surface.
//
// The whole surface lives here: the host and the typed Action/Ports contract
// it shares with the shell, the note excerpt the preview quotes (snippet
// lines, readable wiki text, and the matched range to wash), and the view
// that maps the model onto the picker family's four regions.
package backlinks

import (
	"path"
	"regexp"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	hosting "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	pickerui "github.com/wheregrassdreams/tarn/internal/ui/widgets/picker"
	"github.com/wheregrassdreams/tarn/vault/links"
)

// The host and its model: the typed requests the surface sends, the data one
// frame renders from, and the surface that owns presentation while it is open.

// ActionKind is one typed request from the surface to the host.
type ActionKind uint8

const (
	Dismiss ActionKind = iota + 1
	OpenSource
	OpenTarget
	Select
)

// Action is a typed request. The preview's 打开 and a row's click both ask
// for OpenSource, because they are the same act on the same note; Select is
// the shared keyboard/pointer selection.
type Action struct {
	Kind   ActionKind
	Path   string
	Offset int
	Target string
	// Index is the incoming row a Select moves the preview to.
	Index int
}

// Model is the immutable data needed to render one backlinks frame.
type Model struct {
	Ready    bool
	Busy     bool
	Incoming []links.BacklinkSource
	Outgoing []links.Link
	// Selected is the incoming row whose preview the shell shows.
	Selected int
	// Context reads the note at path around offset: the lines it shows, which
	// of them holds the link, and the matched range inside that line. A zero
	// Quote leaves the preview's quote empty rather than guessing at the
	// note's text.
	Context func(path string, offset int) Quote
}

// Ports are the narrow application capabilities used by the surface.
type Ports struct {
	Data       func() Model
	Context    func(path string, offset int) Quote
	OpenSource func(path string, offset int)
	OpenTarget func(target string)
	OnClose    func()
}

// state belongs to the surface and survives frames while the overlay is open.
type state struct {
	// Picker is the shell's own state: the two scroll positions and the
	// settle that keeps the preview from flickering under a held arrow.
	Picker pickerui.State
	// selection is the incoming row the preview follows. The list owns it;
	// the host keeps it so it survives the frames the overlay is open.
	selection int
}

// View owns the overlay's presentation and delegates domain actions through
// the small Ports contract.
type View struct {
	ports    Ports
	controls hosting.Controls
	state    state
	closed   bool
}

// Content is kept as a feature-local name for callers that compose the host
// directly with the generic window manager.
type Content = View

func NewView(ports Ports) *View { return &View{ports: ports} }

func NewContent(ports Ports) *View { return NewView(ports) }

func (s *View) Bind(controls hosting.Controls) { s.controls = controls }

func (s *View) Render() {
	if s == nil || s.closed {
		return
	}
	model := Model{}
	if s.ports.Data != nil {
		model = s.ports.Data()
	}
	model.Context = s.ports.Context
	model.Selected = clampIndex(s.state.selection, len(model.Incoming))
	Render(model, &s.state.Picker, func(action Action) {
		switch action.Kind {
		case Select:
			s.state.selection = clampIndex(action.Index, len(model.Incoming))
		case Dismiss:
			if s.controls != nil {
				s.controls.CloseSelf()
			}
		case OpenSource:
			if s.controls != nil {
				s.controls.CloseSelf()
			}
			if s.ports.OpenSource != nil {
				s.ports.OpenSource(action.Path, action.Offset)
			}
		case OpenTarget:
			if s.controls != nil {
				s.controls.CloseSelf()
			}
			if s.ports.OpenTarget != nil {
				s.ports.OpenTarget(action.Target)
			}
		}
	})
}

// clampIndex keeps a row index inside a list, at zero for an empty one.
func clampIndex(index, count int) int {
	if count <= 0 {
		return 0
	}
	return max(0, min(index, count-1))
}

func (s *View) Close() {
	if s == nil || s.closed {
		return
	}
	s.closed = true
	s.state = state{}
	if s.ports.OnClose != nil {
		s.ports.OnClose()
	}
}

func (s *View) Focused() {}
func (s *View) Blurred() {}

var _ hosting.Content = (*View)(nil)
var _ hosting.Bindable = (*View)(nil)
var _ hosting.FocusLifecycle = (*View)(nil)

// The excerpt and its labels: the note lines the preview shows, the words
// wiki syntax reads as, the row's name/folder split and glyph, and the quote
// itself.

const (
	// snippetBefore and snippetAfter are how many lines of the note the
	// preview shows around the link: enough to read why it was made, and no
	// more, so the panel stays a glance rather than a second editor.
	snippetBefore = 2
	snippetAfter  = 3
)

var (
	wikiEmbed = regexp.MustCompile(`!\[\[([^\]|]+)(?:\|([^\]]+))?\]\]`)
	wikiLink  = regexp.MustCompile(`\[\[([^\]|]+)(?:\|([^\]]+))?\]\]`)
)

// Snippet returns the note's lines around the link at offset, and which of
// them holds it. Offset is a byte offset into source, as the link index
// records it; a line is what the note reads as one when it is written.
func Snippet(source string, offset int) (lines []string, focus int) {
	if source == "" {
		return nil, 0
	}
	if offset < 0 {
		offset = 0
	}
	if offset > len(source) {
		offset = len(source)
	}
	all := strings.Split(source, "\n")
	line := strings.Count(source[:offset], "\n")
	if line >= len(all) {
		line = len(all) - 1
	}
	from := max(0, line-snippetBefore)
	to := min(len(all), line+snippetAfter+1)
	lines = make([]string, 0, to-from)
	for _, text := range all[from:to] {
		lines = append(lines, strings.TrimRight(text, "\r"))
	}
	// A trailing run of blank lines reads as the end of the note rather than
	// as context: take it off the preview.
	for len(lines) > 1 && strings.TrimSpace(lines[len(lines)-1]) == "" && len(lines)-1 > line-from {
		lines = lines[:len(lines)-1]
	}
	return lines, line - from
}

// Quote is the excerpt the preview column shows for one link: the note's
// lines around it, the line the link sits in, and the byte range of the
// readable words that match. Start == End means the link's own token could
// not be found, so there is nothing to wash.
type Quote struct {
	Lines []string
	Focus int
	Start int
	End   int
}

// SnippetQuote is Snippet plus the matched range. Wiki syntax is read as the
// words it stands for ("[[Atlas|the atlas]]" reads "the atlas"), so the
// range marks the words the reader sees rather than the brackets; that is
// the fragment the design's quote washes.
func SnippetQuote(source string, offset int) Quote {
	lines, focus := Snippet(source, offset)
	if len(lines) == 0 {
		return Quote{}
	}
	quote := Quote{Lines: make([]string, len(lines)), Focus: focus, Start: -1, End: -1}
	for i, line := range lines {
		quote.Lines[i] = readable(line)
	}
	raw := lines[focus]
	lineStart := strings.LastIndex(source[:min(max(offset, 0), len(source))], "\n") + 1
	column := offset - lineStart
	if column < 0 || column > len(raw) {
		return quote
	}
	closeAt := strings.Index(raw[column:], "]]")
	if closeAt < 0 {
		return quote
	}
	tokenEnd := column + closeAt + 2
	// readable() of the prefix and of the token are independent, because a
	// token never nests: the prefix maps to the same bytes the whole line
	// maps to before the token.
	quote.Start = len(readable(raw[:column]))
	quote.End = quote.Start + len(readable(raw[column:tokenEnd]))
	return quote
}

// readable turns wiki links into the words they read as: "[[Atlas|the atlas]]"
// is "the atlas", and "[[Atlas]]" is "Atlas". The preview is a glance at a
// note, so it shows what the sentence says instead of its source.
func readable(text string) string {
	text = wikiEmbed.ReplaceAllStringFunc(text, func(m string) string {
		parts := wikiEmbed.FindStringSubmatch(m)
		if parts[2] != "" {
			return parts[2]
		}
		return parts[1]
	})
	return wikiLink.ReplaceAllStringFunc(text, func(m string) string {
		parts := wikiLink.FindStringSubmatch(m)
		if parts[2] != "" {
			return parts[2]
		}
		return parts[1]
	})
}

// splitVaultPath cuts a link into the name a row shows first and the folder
// it lives in, which follows it quietly: "Projects/Atlas/Overview" reads as
// "Overview" in "Projects/Atlas".
func splitVaultPath(label string) (name, dir string) {
	if label == "" {
		return "", ""
	}
	name = path.Base(label)
	dir = path.Dir(label)
	switch dir {
	case ".", "/", "", label:
		dir = ""
	}
	return name, dir
}

// glyphFor is the target's own glyph, as the tree draws it: a note for
// Markdown, an image for pictures, a folder for folders, and a plain file for
// everything else. The document registry decides what a path is; this package
// only maps that answer to a glyph.
func glyphFor(target string) *ui.SVG {
	switch {
	// A directory target is "dir/" and has no extension: the registry's
	// extensionless note rule would call it Markdown, so folders are asked
	// first.
	case strings.HasSuffix(target, "/"):
		return componenticons.Folder()
	case doctypes.IsImagePath(target):
		return componenticons.Image()
	case doctypes.IsMarkdownDocumentPath(target):
		return componenticons.Note()
	default:
		return componenticons.File()
	}
}

// typeLabel names the selected note's kind above its path. Markdown is the
// literal the search pane already uses for the corpus it indexes.
func typeLabel(target string) string {
	switch {
	case strings.HasSuffix(target, "/"):
		return i18n.SearchTypeFile()
	case doctypes.IsImagePath(target):
		return i18n.SearchTypeImage()
	case doctypes.IsMarkdownDocumentPath(target):
		return "Markdown"
	default:
		return i18n.SearchTypeFile()
	}
}

// renderQuote draws the note's lines with the matched words washed in the
// neutral row token, never the accent: §picker family reserves accent for
// focus rings, and the old preview's accent band made the match a second
// selection colour.
func renderQuote(quote Quote) {
	c := ui.Current()
	t := c.Theme()
	for i, line := range quote.Lines {
		if strings.TrimSpace(line) == "" {
			// A blank line in the note is the paragraph break the reader
			// expects, not a missing row.
			ui.Box().Style(style.Height(pickerui.QuoteSize*pickerui.QuoteLineHeight*0.6), style.NoShrink(true))
			continue
		}
		if i == quote.Focus {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if spans := quoteSpans(quote, t.Dark, style.Palette.Text); spans != nil {
				ui.Spans(spans).Style(style.LineHeight(pickerui.QuoteLineHeight), style.Wrap(true))
				continue
			}
		}
		ui.Text(line).Style(style.FontSize(pickerui.QuoteSize), style.LineHeight(pickerui.QuoteLineHeight), style.TextColor(style.Palette.
			Text))
	}
}

// quoteSpans is the matched line's runs: what is before the match, the match
// itself in the neutral row token, and what follows. The wash is
// theme.RowSelected and never the accent; the shell's test asserts both.
func quoteSpans(quote Quote, dark bool, ink style.Color) []ui.Span {
	if quote.Focus < 0 || quote.Focus >= len(quote.Lines) {
		return nil
	}
	line := quote.Lines[quote.Focus]
	if quote.Start < 0 || quote.End <= quote.Start || quote.End > len(line) {
		return nil
	}
	spans := make([]ui.Span, 0, 3)
	if quote.Start > 0 {
		spans = append(spans, ui.Span{Text: line[:quote.Start], Style: style.Of(style.FontSize(pickerui.QuoteSize), style.TextColor(ink))})
	}
	spans = append(spans, ui.Span{
		Text: line[quote.Start:quote.End], Style: style.Of(style.FontSize(pickerui.QuoteSize), style.TextColor(ink), style.Background(theme.RowSelected(dark)), style.Radius(pickerui.QuoteRadius), style.Padding(0, pickerui.QuotePadX)),
	})
	if quote.End < len(line) {
		spans = append(spans, ui.Span{Text: line[quote.End:], Style: style.Of(style.FontSize(pickerui.QuoteSize), style.TextColor(ink))})
	}
	return spans
}

// emptyNotice is a group's quiet empty state: the 16 DIP mark and one line of
// muted text, the rank the rest of the app's empty lists use.
func emptyNotice(glyph *ui.SVG, text string) {
	c := ui.Current()
	t := c.Theme()
	ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Padding(10, 8), style.Gap(8), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if glyph != nil {
			ui.Icon(glyph).Style(style.Width(16), style.Height(16), style.TextColor(theme.SectionLabel(t.Dark)))
		}
		ui.Text(text).Style(style.FontSize(12.5), style.TextColor(style.Palette.TextMuted))
	})
}

// The view: the modal scrim, the picker frame's four regions, and the rows
// and preview column built from the model.

// backdropAlpha is the sheet's scrim. There is no backdrop token in the
// visual language; this is the value the surface already used, kept so the
// popup still reads as a modal over the page (see the critique in
// docs/inspector-visual.md).
const backdropAlpha = 0.32

// Render draws the note's links on the picker family's large card: an eyebrow
// header, Links to Here and Links in This Note as two sections, and the
// selected source's quote in the optional preview column.
func Render(model Model, state *pickerui.State, dispatch func(Action)) {
	// The rows' selection is the surface's own signal: a key or a hover asks
	// for the next index, and the card is made again from it, which is what
	// starts the preview's debounce.
	selected := ui.NewSignal(model.Selected)
	selecting := func(action Action) {
		if action.Kind == Select {
			selected.Set(action.Index)
		}
		dispatch(action)
	}
	backdrop := ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center), style.Background(style.RGBA(0, 0, 0, backdropAlpha))).Modal()

	// A press on the scrim dismisses; the card holds its own presses, so a
	// click on the paper does not. PressedOutside would never fire here: the
	// scrim covers the window and every press is inside it.
	backdrop.OnClick(func() { dispatch(Action{Kind: Dismiss}) })
	backdrop.Children(func() {
		ui.Dynamic(func() {
			shown := model
			shown.Selected = selected.Get()
			panel := pickerui.Render(frame(shown, selecting), state)
			panel.Style(style.MaxHeight(style.Percent(90)))
		})
	})
	backdrop.OverlayShortcut(0, ui.KeyEscape, func() {
		dispatch(Action{Kind: Dismiss})
	})
}

// frame maps the surface's data onto the shell's four regions. Nothing here
// decides geometry: the shell takes the card's sizes, drops the preview column
// in a narrow window, and moves the action into the footer there.
func frame(model Model, dispatch func(Action)) pickerui.Frame {
	open := func(index int) {
		if index < 0 || index >= len(model.Incoming) {
			return
		}
		link := model.Incoming[index]
		dispatch(Action{Kind: OpenSource, Path: link.Source, Offset: link.Start})
	}
	frame := pickerui.Frame{
		Header: &pickerui.Header{
			Title:   i18n.VaultBacklinksTitle(),
			OnClose: func() { dispatch(Action{Kind: Dismiss}) },
		},
		Footer: pickerui.Footer{
			Move:  i18n.SearchKeyNavigate(),
			Open:  i18n.SearchKeyOpen(),
			Close: i18n.SearchKeyClose(),
		},
		Height:   pickerui.DefaultHeight,
		Selected: model.Selected,
		OnSelect: func(index int) { dispatch(Action{Kind: Select, Index: index}) },
		OnOpen:   open,
	}
	frame.Sections = append(frame.Sections, incomingSection(model, dispatch))
	if len(model.Outgoing) > 0 {
		frame.Sections = append(frame.Sections, outgoingSection(model, dispatch))
	}
	if model.Ready {
		frame.Preview = &pickerui.Preview{
			For: func(index int) pickerui.PreviewCard {
				return previewCard(model, index, dispatch)
			},
			Empty: i18n.VaultNoBacklinks(),
		}
	}
	if model.Ready && len(model.Incoming) > 0 {
		index := model.Selected
		frame.Action = &pickerui.Action{
			Label: i18n.CommonOpen(),
			Run:   func() { open(index) },
		}
	}
	return frame
}

func incomingSection(model Model, dispatch func(Action)) pickerui.Section {
	section := pickerui.Section{
		SectionLabel: i18n.VaultLinksToHere(),
		Count:        len(model.Incoming),
	}
	if !model.Ready {
		section.Empty = func() {
			emptyNotice(componenticons.Clock(), i18n.VaultIndexBuildingShort())
		}
		return section
	}
	if len(model.Incoming) == 0 {
		text := i18n.VaultNoBacklinks()
		if model.Busy {
			text = i18n.VaultFindingBacklinks()
		}
		section.Empty = func() {
			emptyNotice(componenticons.Link(), text)
		}
		return section
	}
	for _, link := range model.Incoming {
		link := link
		name, dir := splitVaultPath(link.Source)
		section.Rows = append(section.Rows, pickerui.Row{
			Glyph:   glyphFor(link.Source),
			Title:   name,
			Caption: dir,
			Count:   link.Count,
			// The row's heard name stays the full source, which is also how
			// the integration tests find it.
			Label: i18n.VaultBacklinkSourceLabel(link.Source),
			OnClick: func() {
				dispatch(Action{Kind: OpenSource, Path: link.Source, Offset: link.Start})
			},
			Context: func() string { return contextCaption(model, link.Source, link.Start) },
		})
	}
	return section
}

func outgoingSection(model Model, dispatch func(Action)) pickerui.Section {
	section := pickerui.Section{
		SectionLabel: i18n.VaultOutgoingLinks(),
		Count:        len(model.Outgoing),
		// Links in this note are actions, not candidates: the selection and
		// the preview belong to the incoming list.
		Static: true,
	}
	for _, link := range model.Outgoing {
		link := link
		name, dir := splitVaultPath(link.Target)
		section.Rows = append(section.Rows, pickerui.Row{
			Glyph:   glyphFor(link.Target),
			Title:   name,
			Caption: dir,
			Label:   i18n.VaultOpenLinkLabel(link.Target),
			OnClick: func() { dispatch(Action{Kind: OpenTarget, Target: link.Target}) },
		})
	}
	return section
}

// previewCard is the settled row's preview: the document's name, its type and
// path, the quote, and 打开 at the bottom of the column.
func previewCard(model Model, index int, dispatch func(Action)) pickerui.PreviewCard {
	if index < 0 || index >= len(model.Incoming) {
		return pickerui.PreviewCard{}
	}
	link := model.Incoming[index]
	name, _ := splitVaultPath(link.Source)
	card := pickerui.PreviewCard{
		Title:   name,
		Caption: typeLabel(link.Source) + " · " + link.Source,
		Action: &pickerui.Action{
			Label: i18n.CommonOpen(),
			Run: func() {
				dispatch(Action{Kind: OpenSource, Path: link.Source, Offset: link.Start})
			},
		},
	}
	if model.Context != nil {
		quote := model.Context(link.Source, link.Start)
		if len(quote.Lines) > 0 {
			card.Body = func() { renderQuote(quote) }
		}
	}
	return card
}

// contextCaption is the line a row carries when the preview column is gone:
// the matched line itself, so the narrow row still says why it is listed.
func contextCaption(model Model, source string, offset int) string {
	if model.Context == nil {
		return ""
	}
	quote := model.Context(source, offset)
	if len(quote.Lines) == 0 || quote.Focus < 0 || quote.Focus >= len(quote.Lines) {
		return ""
	}
	return quote.Lines[quote.Focus]
}
