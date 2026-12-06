package backlinks

import (
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"muse/locales"
	notepreview "muse/nativeui/workbench/features/notepreview"
	componenticons "muse/nativeui/workbench/framework/components/icons"
	scrollui "muse/nativeui/workbench/framework/components/scroll"
	mdoc "muse/nativeui/workbench/framework/markdown"
	"muse/nativeui/workbench/framework/overflowfade"
	"muse/nativeui/workbench/framework/wheelscope"
	"muse/theme"
	"muse/ui/scrollbar"
)

type ActionKind uint8

const (
	Dismiss ActionKind = iota + 1
	OpenSource
	OpenTarget
	Select
)

type Action struct {
	Kind   ActionKind
	Path   string
	Offset int
	Target string
	// Index is the incoming row a Select moves the preview to.
	Index int
}

// The panel's frame, in DIP. The card is the same paper as the editor's sheet
// (§1); the header is the window's 44 DIP band, the rows are the list's 32,
// and the two columns are separated by one hairline. Every gap and height is a
// multiple of 4; the row/chip/eyebrow type sizes are the documented optical
// exceptions.
const (
	panelWidth  float32 = 760
	panelHeight float32 = 480
	// listWidth is the links' column: names and their folders, before the
	// preview beside them.
	listWidth float32 = 280
	// headerHeight keeps the popup's title band on the window's own band, so
	// the two panels read as one family of surfaces.
	headerHeight  float32 = theme.ChromeBand
	rowHeight     float32 = 32
	rowRadius     float32 = 7
	rowPad        float32 = 8
	rowGap        float32 = 8
	listPad       float32 = 8
	eyebrowHeight float32 = 28
	rowIconSize   float32 = 14
	chromeIcon    float32 = 16
	rowTextSize   float32 = 12.5
	captionSize   float32 = 11
	titleSize     float32 = 10.5
	actionHeight  float32 = 44
	// excerptScale sets the excerpt below the list's own type: it is a glance
	// at the source, not the note opened.
	excerptScale = 0.8
	// contextContentWidth is the preview column's content box: the panel less
	// the list, its divider and the column's own side padding. The excerpt's
	// blocks fit here, so a wide table or formula cannot run under the divider.
	contextContentWidth = panelWidth - listWidth - 1 - 2*12
	// contextBandAlpha is §3's block-selection fill: one accent weight for a
	// marked line, not a second selection strength of its own.
	contextBandAlpha = 0.11
	// backdropAlpha is the sheet's scrim. There is no backdrop token in the
	// visual language; this is the value the surface already used, kept so the
	// popup still reads as a modal over the page (see the critique in
	// docs/inspector-visual.md).
	backdropAlpha = 0.32
)

// Render draws the note's links: where it is linked from, and what it links
// to, as a card of the app's family — an eyebrow title, two columns divided by
// a hairline, 32 DIP rows with their leading marks and quiet counts, and the
// selected source's own lines beside them.
func Render(c *ui.Context, model Model, scroll *ui.ScrollState, indicator *scrollbar.Indicator, dispatch func(Action)) {
	t := c.Theme()
	dark := t.Dark
	if model.Selected > 0 && c.Shortcut(0, ui.KeyUp) {
		dispatch(Action{Kind: Select, Index: model.Selected - 1})
	}
	if model.Selected < len(model.Incoming)-1 && c.Shortcut(0, ui.KeyDown) {
		dispatch(Action{Kind: Select, Index: model.Selected + 1})
	}
	if len(model.Incoming) > 0 && c.Shortcut(0, ui.KeyEnter) {
		link := model.Incoming[model.Selected]
		dispatch(Action{Kind: OpenSource, Path: link.Source, Offset: link.Start})
	}
	backdrop := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().Modal().
		Background(ui.RGBA(0, 0, 0, backdropAlpha))
	var list ui.Element
	backdrop.Children(func() {
		card := theme.DressCard(ui.Column(c).Width(panelWidth).Height(panelHeight).
			MaxHeightPercent(90).Radius(theme.CardRadius), dark)
		card.Clip().Children(func() {
			header(c, dark, dispatch)
			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(theme.Divider(dark))
			if !model.Ready {
				notice(c, dark, componenticons.Clock(), locales.VaultIndexBuildingShort(), "")
				return
			}
			ui.Row(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
				list = listColumn(c, dark, model, scroll, indicator, dispatch)
				ui.Box(c).Width(1).FillHeight().Shrink(0).Background(theme.Divider(dark))
				context(c, dark, model, dispatch)
			})
		})
		// The card owns the wheel: its list scrolls, and a wheel it cannot
		// take is swallowed there rather than scrolling the page behind it.
		wheelscope.Claim(card, list, scroll)
	})
	// The dim is part of the sheet too.
	wheelscope.Claim(backdrop, ui.Element{}, nil)
	if backdrop.OverlayShortcut(0, ui.KeyEscape) || backdrop.PressedOutside() {
		dispatch(Action{Kind: Dismiss})
	}
}

// header is the card's 44 DIP band: the eyebrow names the sheet, the close
// control is a quiet 16 DIP glyph in a 28 DIP square, and there is no title
// size competing with the page behind it.
func header(c *ui.Context, dark bool, dispatch func(Action)) {
	ui.Row(c).FillWidth().Shrink(0).Height(headerHeight).Padding(0, 12).Gap(8).
		AlignItems(ui.Center).Children(func() {
		ui.Text(c, locales.VaultBacklinksTitle()).FontSize(titleSize).FontWeight(650).
			TextColor(theme.Eyebrow(dark)).SingleLine().Ellipsis("…").Grow(1)
		close := ui.ButtonBase(c).Size(28, 28).Shrink(0).Radius(7).Padding(0).
			Label(locales.CommonClose()).Tooltip(locales.CommonClose())
		if close.Hovered() {
			close.Background(c.Theme().SurfaceHover)
		}
		close.OnClick(func() { dispatch(Action{Kind: Dismiss}) })
		close.Children(func() {
			ui.Icon(c, componenticons.Close()).Size(chromeIcon, chromeIcon).
				TextColor(theme.SidebarIconQuiet(dark))
		})
	})
}

// listColumn is the left column: its own scroll, one pad for both lists, and
// the leading marks and counts that make the rows read as the app's rows.
func listColumn(c *ui.Context, dark bool, model Model, scroll *ui.ScrollState, indicator *scrollbar.Indicator, dispatch func(Action)) ui.Element {
	t := c.Theme()
	var body ui.Element
	ui.Column(c).Width(listWidth).FillHeight().MinWidth(0).Children(func() {
		list := scrollui.QuietScroll(c, scroll, indicator).Fill().Children(func() {
			ui.Column(c).FillWidth().Padding(listPad).Children(func() {
				section(c, dark, locales.VaultLinksToHere(), len(model.Incoming))
				if model.Busy {
					hint(c, dark, locales.VaultFindingBacklinks())
				}
				if len(model.Incoming) == 0 {
					notice(c, dark, componenticons.Link(), locales.VaultNoBacklinks(), "")
				}
				for i, link := range model.Incoming {
					link, index := link, i
					row(c, dark, linkRow{
						target:   link.Source,
						label:    locales.VaultBacklinkSourceLabel(link.Source),
						count:    link.Count,
						selected: index == model.Selected,
						onHover: func() {
							if index != model.Selected {
								dispatch(Action{Kind: Select, Index: index})
							}
						},
						onClick: func() {
							dispatch(Action{Kind: OpenSource, Path: link.Source, Offset: link.Start})
						},
					})
				}
				if len(model.Outgoing) > 0 {
					ui.Row(c).FillWidth().Shrink(0).Padding(8, 0).Children(func() {
						ui.Box(c).FillWidth().Height(1).Background(theme.Divider(dark))
					})
					section(c, dark, locales.VaultOutgoingLinks(), len(model.Outgoing))
					for _, link := range model.Outgoing {
						link := link
						row(c, dark, linkRow{
							target: link.Target,
							label:  locales.VaultOpenLinkLabel(link.Target),
							onClick: func() {
								dispatch(Action{Kind: OpenTarget, Target: link.Target})
							},
						})
					}
				}
			})
		})
		body = overflowfade.Attach(list, scroll, theme.Paper(t.Dark), overflowfade.SmallReach)
	})
	return body
}

// context is the preview beside the list: the source note's own lines around
// the link, the line holding it in §3's block fill, and a way into the note
// there as the preview's action row.
func context(c *ui.Context, dark bool, model Model, dispatch func(Action)) {
	t := c.Theme()
	ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
		if model.Context == nil || model.Selected >= len(model.Incoming) {
			notice(c, dark, componenticons.Note(), locales.VaultNoBacklinks(), "")
			return
		}
		link := model.Incoming[model.Selected]
		lines, focus := model.Context(link.Source, link.Start)
		ui.Column(c).Fill().Padding(12).Children(func() {
			ui.Row(c).FillWidth().Shrink(0).Height(eyebrowHeight).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, glyphFor(link.Source)).Size(rowIconSize, rowIconSize).Shrink(0).
					TextColor(theme.SidebarIconQuiet(dark))
				ui.Text(c, link.Source).FontSize(titleSize).FontWeight(650).
					TextColor(theme.Eyebrow(dark)).SingleLine().Ellipsis("…").Grow(1)
			})
			ui.Column(c).FillWidth().Shrink(0).Children(func() {
				// The excerpt is Markdown, and reads as the note does: the
				// lines before the link, the line holding it in the selection
				// wash, and the lines after it.
				if focus > 0 {
					if doc := mdoc.Parse(readable(strings.Join(lines[:focus], "\n"))); doc != nil {
						notepreview.Render(c, notepreview.Model{Doc: doc, Options: model.Preview, Dark: dark, Width: contextContentWidth - 2*4, Scale: excerptScale})
					}
					ui.Box(c).Height(8).Shrink(0)
				}
				if focus < len(lines) {
					band := ui.Column(c).FillWidth().Shrink(0).Radius(4).Padding(4, 4)
					// The band is §3's block fill: one accent at 11 %, not a
					// mode-dependent 14/20 % of its own. It marks the line the
					// link sits on without becoming a second selection colour.
					band.Background(t.Accent.Alpha(contextBandAlpha))
					band.Children(func() {
						if doc := mdoc.Parse(readable(lines[focus])); doc != nil {
							notepreview.Render(c, notepreview.Model{Doc: doc, Options: model.Preview, Dark: dark, Width: contextContentWidth - 2*4, Scale: excerptScale})
						}
					})
				}
				if focus+1 < len(lines) {
					ui.Box(c).Height(8).Shrink(0)
					if doc := mdoc.Parse(readable(strings.Join(lines[focus+1:], "\n"))); doc != nil {
						notepreview.Render(c, notepreview.Model{Doc: doc, Options: model.Preview, Dark: dark, Width: contextContentWidth - 2*4, Scale: excerptScale})
					}
				}
			})
			ui.Spacer(c)
			ui.Row(c).FillWidth().Shrink(0).Height(actionHeight).AlignItems(ui.Center).Children(func() {
				open := ui.ButtonBase(c).Shrink(0).Height(28).Radius(7).Padding(0, 8).
					Label(locales.CommonOpen())
				open.Background(t.Accent.Alpha(0.12))
				if open.Hovered() {
					open.Background(t.Accent.Alpha(0.20))
				}
				open.OnClick(func() {
					dispatch(Action{Kind: OpenSource, Path: link.Source, Offset: link.Start})
				})
				open.Children(func() {
					ui.Text(c, locales.CommonOpen()).FontSize(rowTextSize).FontWeight(500).
						TextColor(t.Accent)
				})
			})
		})
	})
}

// section is a group's eyebrow: 10.5/650 quiet ink in a 28 DIP row, with the
// group's count in the number rank at the far end.
func section(c *ui.Context, dark bool, label string, count int) {
	ui.Row(c).FillWidth().Shrink(0).Height(eyebrowHeight).Padding(0, rowPad).
		AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(titleSize).FontWeight(650).
			TextColor(theme.Eyebrow(dark)).SingleLine().Ellipsis("…").Grow(1)
		if count > 0 {
			ui.Text(c, strconv.Itoa(count)).FontSize(captionSize).FontWeight(400).
				TextColor(c.Theme().TextMuted).Shrink(0)
		}
	})
}

// linkRow is what one link draws: the path it points at, the name the caller
// chose for it (which is also what a screen reader hears), how many times it
// is linked, and where a click goes.
type linkRow struct {
	target   string
	label    string
	count    int
	selected bool
	onHover  func()
	onClick  func()
}

// row is one link: the file's 14 DIP mark, its 12.5 name, the 11 DIP folder
// and count beside it. The selected row takes the app's one row token and the
// hover wash is never painted on it, as in the palette and the tree.
func row(c *ui.Context, dark bool, link linkRow) {
	t := c.Theme()
	name, dir := splitVaultPath(link.target)
	line := ui.ButtonBase(c).FillWidth().Height(rowHeight).Shrink(0).
		Radius(rowRadius).Padding(0, rowPad).Gap(rowGap).AlignItems(ui.Center).
		Label(link.label).Cursor(ui.CursorPointer)
	if line.Hovered() && link.onHover != nil {
		link.onHover()
	}
	switch {
	case link.selected:
		line.Background(theme.RowSelected(dark))
	case line.Hovered():
		line.Background(theme.RowHover(t.SurfaceHover))
	}
	line.OnClick(link.onClick)
	line.Children(func() {
		ui.Icon(c, glyphFor(link.target)).Size(rowIconSize, rowIconSize).Shrink(0).
			TextColor(theme.SidebarIconQuiet(dark))
		ui.Text(c, name).FontSize(rowTextSize).FontWeight(450).TextColor(t.Text).
			SingleLine().Ellipsis("…").Shrink(0)
		if dir != "" {
			ui.Text(c, dir).FontSize(captionSize).TextColor(t.TextMuted).
				SingleLine().Ellipsis("…").Grow(1)
		} else {
			ui.Spacer(c)
		}
		if link.count > 1 {
			ui.Text(c, strconv.Itoa(link.count)).FontSize(captionSize).FontWeight(400).
				TextColor(t.TextMuted).Shrink(0)
		}
	})
}

// hint is a quiet line where a list would be: still loading.
func hint(c *ui.Context, dark bool, text string) {
	ui.Row(c).FillWidth().Shrink(0).Height(rowHeight).Padding(0, rowPad).Children(func() {
		ui.Text(c, text).FontSize(rowTextSize).TextColor(c.Theme().TextMuted).Wrap()
	})
}

// notice is an empty state: the 20 DIP glyph and two quiet lines the rest of
// the app's empty lists use, not a sentence floating in the card.
func notice(c *ui.Context, dark bool, glyph *ui.SVG, title, hintText string) {
	ui.Column(c).FillWidth().Grow(1).MinHeight(0).AlignItems(ui.Center).Justify(ui.Center).
		Gap(6).Padding(24).Children(func() {
		ui.Icon(c, glyph).Size(20, 20).TextColor(theme.Eyebrow(dark))
		if title != "" {
			ui.Text(c, title).FontSize(12.5).FontWeight(600).TextColor(c.Theme().TextMuted).
				TextAlign(ui.Center).Wrap()
		}
		if hintText != "" {
			ui.Text(c, hintText).FontSize(captionSize).TextColor(theme.Eyebrow(dark)).
				TextAlign(ui.Center).Wrap()
		}
	})
}

var (
	wikiEmbed = regexp.MustCompile(`!\[\[([^\]|]+)(?:\|([^\]]+))?\]\]`)
	wikiLink  = regexp.MustCompile(`\[\[([^\]|]+)(?:\|([^\]]+))?\]\]`)
)

// readable turns wiki links into the words they read as: "[[Atlas|the atlas]]"
// is "the atlas", and "[[Atlas]]" is "Atlas". The excerpt is a glance at a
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
// everything else.
func glyphFor(target string) *ui.SVG {
	lower := strings.ToLower(target)
	switch {
	case strings.HasSuffix(lower, ".md"), strings.HasSuffix(lower, ".markdown"):
		return componenticons.Note()
	case strings.HasSuffix(lower, ".png"), strings.HasSuffix(lower, ".jpg"),
		strings.HasSuffix(lower, ".jpeg"), strings.HasSuffix(lower, ".webp"),
		strings.HasSuffix(lower, ".gif"), strings.HasSuffix(lower, ".svg"):
		return componenticons.Image()
	case strings.HasSuffix(target, "/"):
		return componenticons.Folder()
	default:
		return componenticons.File()
	}
}
