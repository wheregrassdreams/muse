package backlinks

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	componenticons "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/icons"
	pickerui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/picker"
)

// backdropAlpha is the sheet's scrim. There is no backdrop token in the
// visual language; this is the value the surface already used, kept so the
// popup still reads as a modal over the page (see the critique in
// docs/inspector-visual.md).
const backdropAlpha = 0.32

// Render draws the note's links on the picker family's large card: an eyebrow
// header, Links to Here and Links in This Note as two sections, and the
// selected source's quote in the optional preview column.
func Render(c *ui.Context, model Model, state *pickerui.State, dispatch func(Action)) {
	backdrop := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().Modal().
		Background(ui.RGBA(0, 0, 0, backdropAlpha))
	// A press on the scrim dismisses; the card holds its own presses, so a
	// click on the paper does not. PressedOutside would never fire here: the
	// scrim covers the window and every press is inside it.
	backdrop.OnClick(func() { dispatch(Action{Kind: Dismiss}) })
	backdrop.Children(func() {
		panel := pickerui.Render(c, frame(c, model, dispatch), state)
		panel.MaxHeightPercent(90)
	})
	if backdrop.OverlayShortcut(0, ui.KeyEscape) {
		dispatch(Action{Kind: Dismiss})
	}
}

// frame maps the surface's data onto the shell's four regions. Nothing here
// decides geometry: the shell takes the card's sizes, drops the preview column
// in a narrow window, and moves the action into the footer there.
func frame(c *ui.Context, model Model, dispatch func(Action)) pickerui.Frame {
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
		Eyebrow: i18n.VaultLinksToHere(),
		Count:   len(model.Incoming),
	}
	if !model.Ready {
		section.Empty = func(c *ui.Context) {
			emptyNotice(c, componenticons.Clock(), i18n.VaultIndexBuildingShort())
		}
		return section
	}
	if len(model.Incoming) == 0 {
		text := i18n.VaultNoBacklinks()
		if model.Busy {
			text = i18n.VaultFindingBacklinks()
		}
		section.Empty = func(c *ui.Context) {
			emptyNotice(c, componenticons.Link(), text)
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
		Eyebrow: i18n.VaultOutgoingLinks(),
		Count:   len(model.Outgoing),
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
			card.Body = func(c *ui.Context) { renderQuote(c, quote) }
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
