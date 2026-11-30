package backlinks

import (
	"path"
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui"
	"muse/locales"
	notepreview "muse/nativeui/workbench/features/notepreview"
	componenticons "muse/nativeui/workbench/framework/components/icons"
	scrollui "muse/nativeui/workbench/framework/components/scroll"
	mdoc "muse/nativeui/workbench/framework/markdown"
	"muse/nativeui/workbench/framework/overflowfade"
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

const (
	// panelWidth matches the command palette's sheet: the two are the same
	// kind of thing, a list over the note, and read as one family.
	panelWidth = 760
	// listWidth is the links' column: names and their folders, before the
	// preview beside them.
	listWidth = 280
	// panelBodyHeight bounds the lists, which scroll on their own.
	panelBodyHeight = 380
	// rowHeight is a link's row, at the tree's own scale.
	rowHeight = 30
	rowRadius = 6
	// eyebrowHeight is a section's label: quieter and shorter than a row, so
	// the groups read as groups rather than as links of their own.
	eyebrowHeight = 26
	// closeSize is the header's close control, a quiet glyph in the corner.
	closeSize = 26
	// excerptScale sets the excerpt below the list's own type: it is a
	// glance at the source, not the note opened.
	excerptScale = 0.8
	// contextContentWidth is the preview column's content box: the panel
	// less the list, its divider and the column's own side padding. The
	// excerpt's blocks fit here, so a wide table or formula cannot run
	// under the divider.
	contextContentWidth = panelWidth - listWidth - 1 - 12 - 14
	// contextBandAlpha is how much of the accent the linked line takes: the
	// dark surface needs more of it to read as a mark at all.
	contextBandLightAlpha = 0.14
	contextBandDarkAlpha  = 0.20
)

// Render draws the note's links: where it is linked from, and what it links
// to, as a list of the rows the tree and the palette draw, with the selected
// source's own lines beside it — the reason a note is listed, read in place
// rather than guessed at from its name.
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
		Background(ui.RGBA(0, 0, 0, 0.32))
	backdrop.Children(func() {
		ui.Column(c).Width(panelWidth).MaxHeight(640).
			Background(t.Background).Radius(12).Border(1, t.Border).
			Shadow(0, 12, 32, -6, ui.RGBA(0, 0, 0, 0.28)).Children(func() {
			header(c, dark, dispatch)
			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(theme.Divider(dark))
			if !model.Ready {
				hint(c, dark, locales.VaultIndexBuildingShort())
				return
			}
			ui.Row(c).FillWidth().Height(panelBodyHeight).Children(func() {
				ui.Column(c).Width(listWidth).FillHeight().MinWidth(0).Children(func() {
					list := scrollui.QuietScroll(c, scroll, indicator).Fill().Children(func() {
						ui.Column(c).FillWidth().Padding(6, 8, 10, 8).Children(func() {
							eyebrow(c, dark, locales.VaultLinksToHere())
							if model.Busy {
								hint(c, dark, locales.VaultFindingBacklinks())
							}
							if len(model.Incoming) == 0 {
								hint(c, dark, locales.VaultNoBacklinks())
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
								ui.Box(c).FillWidth().Height(1).Shrink(0).Background(theme.Divider(dark)).
									Margin(8, 0, 8, 0)
								eyebrow(c, dark, locales.VaultOutgoingLinks())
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
					list = overflowfade.Attach(list, scroll, t.Background, overflowfade.SmallReach)
				})
				ui.Box(c).Width(1).FillHeight().Shrink(0).Background(theme.Divider(dark))
				context(c, dark, model, dispatch)
			})
		})
	})
	if backdrop.OverlayShortcut(0, ui.KeyEscape) || backdrop.PressedOutside() {
		dispatch(Action{Kind: Dismiss})
	}
}

// context is the preview beside the list: the source note's own lines around
// the link, with the line holding it marked, and a way into the note there.
func context(c *ui.Context, dark bool, model Model, dispatch func(Action)) {
	t := c.Theme()
	ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
		if model.Context == nil || model.Selected >= len(model.Incoming) {
			ui.Column(c).Fill().Center().Children(func() {
				ui.Text(c, locales.VaultNoBacklinks()).FontSize(12).TextColor(t.TextMuted)
			})
			return
		}
		link := model.Incoming[model.Selected]
		lines, focus := model.Context(link.Source, link.Start)
		ui.Column(c).Fill().Padding(12, 14, 10, 12).Children(func() {
			ui.Row(c).FillWidth().Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, glyphFor(link.Source)).Size(12, 12).Shrink(0).
					TextColor(theme.SidebarIconQuiet(dark))
				ui.Text(c, link.Source).FontSize(10.5).FontWeight(650).
					TextColor(theme.Eyebrow(dark)).SingleLine().Ellipsis("…").Grow(1)
			})
			ui.Box(c).Height(8).Shrink(0)
			ui.Column(c).FillWidth().Shrink(0).Children(func() {
				// The excerpt is Markdown, and reads as the note does: the
				// lines before the link, the line holding it in the accent
				// band, and the lines after it.
				if focus > 0 {
					if doc := mdoc.Parse(readable(strings.Join(lines[:focus], "\n"))); doc != nil {
						notepreview.Render(c, notepreview.Model{Doc: doc, Options: model.Preview, Dark: dark, Width: contextContentWidth - 8, Scale: excerptScale})
					}
					ui.Box(c).Height(6).Shrink(0)
				}
				if focus < len(lines) {
					band := ui.Column(c).FillWidth().Shrink(0).Radius(4).Padding(2, 4)
					// The band marks the line the link sits on. It is an accent
					// mark, not a second selection colour: the same 14 % / 20 %
					// weight it had, in the accent the rest of the app selects
					// with.
					if dark {
						band.Background(t.Accent.Alpha(contextBandDarkAlpha))
					} else {
						band.Background(t.Accent.Alpha(contextBandLightAlpha))
					}
					band.Children(func() {
						if doc := mdoc.Parse(readable(lines[focus])); doc != nil {
							notepreview.Render(c, notepreview.Model{Doc: doc, Options: model.Preview, Dark: dark, Width: contextContentWidth - 8, Scale: excerptScale})
						}
					})
				}
				if focus+1 < len(lines) {
					ui.Box(c).Height(6).Shrink(0)
					if doc := mdoc.Parse(readable(strings.Join(lines[focus+1:], "\n"))); doc != nil {
						notepreview.Render(c, notepreview.Model{Doc: doc, Options: model.Preview, Dark: dark, Width: contextContentWidth - 8, Scale: excerptScale})
					}
				}
			})
			ui.Spacer(c)
			ui.Row(c).FillWidth().Shrink(0).Height(34).AlignItems(ui.Center).Children(func() {
				open := ui.ButtonBase(c).Shrink(0).Height(26).Radius(6).Padding(0, 10).
					Label(locales.CommonOpen())
				open.Background(t.Accent.Alpha(0.12))
				if open.Hovered() {
					open.Background(t.Accent.Alpha(0.20))
				}
				open.OnClick(func() {
					dispatch(Action{Kind: OpenSource, Path: link.Source, Offset: link.Start})
				})
				open.Children(func() {
					ui.Text(c, locales.CommonOpen()).FontSize(11.5).FontWeight(550).
						TextColor(t.Accent)
				})
			})
		})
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

// header draws the sheet's title and its close control, which is a quiet
// glyph rather than a button: the dialog is dismissed, not confirmed.
func header(c *ui.Context, dark bool, dispatch func(Action)) {
	t := c.Theme()
	ui.Row(c).FillWidth().Shrink(0).Height(44).Padding(0, 10, 0, 14).Gap(8).
		AlignItems(ui.Center).Children(func() {
		ui.Text(c, locales.VaultBacklinksTitle()).FontSize(14).FontWeight(650).Grow(1)
		close := ui.ButtonBase(c).Size(closeSize, closeSize).Shrink(0).Radius(6).Padding(0).
			Label(locales.CommonClose()).Tooltip(locales.CommonClose())
		if close.Hovered() {
			close.Background(t.SurfaceHover)
		}
		close.OnClick(func() { dispatch(Action{Kind: Dismiss}) })
		close.Children(func() {
			ui.Icon(c, componenticons.Close()).Size(13, 13).
				TextColor(theme.SidebarIconQuiet(dark))
		})
	})
}

// eyebrow is a section's label: small, quiet, and indented to the rows' own
// text, so the list reads as one column.
func eyebrow(c *ui.Context, dark bool, label string) {
	ui.Row(c).FillWidth().Shrink(0).Height(eyebrowHeight).Padding(0, 10).
		AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(10.5).FontWeight(650).
			TextColor(theme.Eyebrow(dark)).SingleLine().Ellipsis("…")
	})
}

// row is one link: the file's glyph, its name, and the folder it lives in,
// quiet beside the name. The selected row takes the app's row token and the
// hover wash is never painted on it, as in the palette and the tree.
func row(c *ui.Context, dark bool, link linkRow) {
	t := c.Theme()
	name, dir := splitVaultPath(link.target)
	line := ui.ButtonBase(c).FillWidth().Height(rowHeight).Shrink(0).
		Radius(rowRadius).Padding(0, 10).Gap(8).AlignItems(ui.Center).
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
		ui.Icon(c, glyphFor(link.target)).Size(14, 14).Shrink(0).
			TextColor(theme.SidebarIconQuiet(dark))
		ui.Text(c, name).FontSize(12.5).TextColor(t.Text).
			SingleLine().Ellipsis("…").Shrink(0)
		if dir != "" {
			ui.Text(c, dir).FontSize(11).TextColor(t.TextMuted).
				SingleLine().Ellipsis("…").Grow(1)
		} else {
			ui.Spacer(c)
		}
		if link.count > 1 {
			ui.Text(c, locales.VaultBacklinkCountSuffix(link.count)).FontSize(10.5).
				TextColor(t.TextMuted).Shrink(0)
		}
	})
}

// hint is a quiet line where a list would be: still loading, or nothing to
// show.
func hint(c *ui.Context, dark bool, text string) {
	ui.Row(c).FillWidth().Shrink(0).Padding(10, 10, 10, 10).Children(func() {
		ui.Text(c, text).FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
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
