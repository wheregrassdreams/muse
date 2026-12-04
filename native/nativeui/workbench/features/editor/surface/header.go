package noteeditor

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"muse/locales"
	icons "muse/nativeui/workbench/framework/components/icons"
)

type HeaderActionKind uint8

const (
	HeaderBack HeaderActionKind = iota + 1
	HeaderForward
	HeaderOpenImagePreview
	HeaderSave
	HeaderOpenProperties
	HeaderRevealFile
	HeaderExportMarkdown
	HeaderExportHTML
	HeaderExportPDF
	HeaderOpenHistory
	HeaderOpenRecovery
	HeaderOpenBacklinks
	HeaderCopyPath
	HeaderSetWorkspace
)

type HeaderAction struct {
	Kind HeaderActionKind
}

type HeaderModel struct {
	Flat          bool
	PanelWidth    float32
	HeaderHeight  float32
	Path          string
	HasPrevious   bool
	HasNext       bool
	ImageDocument bool
	Mode          string
	Status        string
	Dirty         bool
	Properties    bool
	CanExport     bool
	InfoItems     []string
	HasFile       bool
}

// RenderHeader is the editor feature's document header. It emits typed user
// intents; the application router performs navigation, save and export.
func RenderHeader(c *ui.Context, model HeaderModel, dispatch func(HeaderAction)) {
	if c == nil {
		return
	}
	height := model.HeaderHeight
	if height <= 0 {
		// The app's title band, not the native title bar: the traffic lights
		// are placed inside that band, so their offset does not size the
		// document header.
		height = 44
	}
	bar := c.TitleBar()
	right := float32(18) + bar.Right
	row := ui.Row(c).Height(height).Shrink(0).Padding(0, right, 0, 6).Gap(2).DragWindow().AlignItems(ui.Center)
	if model.Flat {
		row.Absolute().Top(0).Left(0).Right(0).ZIndex(2)
	}
	row.Children(func() {
		ui.Box(c).Width(max(float32(30), bar.Left+38-model.PanelWidth)).Shrink(0)
		dark := c.Theme().Dark
		tint := chromeInk(dark)
		headerIcon(c, icons.ChevronLeft(), locales.ToolbarBack(), model.HasPrevious, tint, dispatch, HeaderBack)
		headerIcon(c, icons.Chevron(), locales.ToolbarForward(), model.HasNext, tint, dispatch, HeaderForward)
		// The location is the header's only text, so it is the anchor: the
		// route stays quiet and the file name carries the ink, which is what
		// makes a long path read as a place instead of a truncated string.
		ui.Row(c).Grow(1).MinWidth(0).Justify(ui.Center).Padding(8, 0).Children(func() {
			vw, _ := c.Size()
			avail := vw - 56 - model.PanelWidth - 220
			pathLabel(c, tailPath(c, model.Path, 12.5, avail), 12.5, dark)
		})
		if model.ImageDocument {
			headerIcon(c, icons.Image(), locales.ToolbarGlobalPreview(), true, tint, dispatch, HeaderOpenImagePreview)
		}
		// The keymap is a state of the editor, not a document action: it wears
		// a quiet chip so it reads as a mode beside the note's own controls
		// instead of as another line of text.
		if model.Mode != "" {
			ui.Row(c).Height(20).Padding(0, 8, 0, 8).Radius(10).
				Background(c.Theme().SurfaceHover.Alpha(0.55)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, model.Mode).FontSize(11).TextColor(chromeInk(dark)).SingleLine()
			})
		}
		if model.Status != "" {
			ui.Text(c, model.Status).FontSize(11).TextColor(chromeInk(dark)).SingleLine().Ellipsis("…")
		}
		if model.Dirty && !model.ImageDocument {
			headerIcon(c, icons.Save(), locales.MenuSave(), true, tint, dispatch, HeaderSave)
		}
		ui.Box(c).Width(4).Shrink(0)
		if model.Properties {
			headerIcon(c, icons.Info(), locales.DocumentInfo(), true, tint, dispatch, HeaderOpenProperties)
		} else {
			info := headerButton(c, icons.Info(), locales.DocumentInfo(), false, tint, nil)
			info.Menu(func(menu *ui.Menu) {
				for _, item := range model.InfoItems {
					menu.Item(item)
				}
				menu.Separator()
				if menu.Item(locales.FilesInFinder()).Chosen() && model.HasFile {
					dispatchHeader(dispatch, HeaderRevealFile)
				}
			})
		}
		more := headerButton(c, icons.More(), locales.DocumentMore(), false, tint, nil)
		more.Menu(func(menu *ui.Menu) {
			if model.CanExport {
				menu.Submenu(locales.DocumentExport(), func(export *ui.Menu) {
					if export.Item(locales.DocumentExportMarkdown()).Chosen() {
						dispatchHeader(dispatch, HeaderExportMarkdown)
					}
					if export.Item(locales.DocumentExportHTML()).Chosen() {
						dispatchHeader(dispatch, HeaderExportHTML)
					}
					if export.Item(locales.DocumentExportPDF()).Chosen() {
						dispatchHeader(dispatch, HeaderExportPDF)
					}
				})
				menu.Separator()
			}
			if menu.Item(locales.DocumentHistoryMenu()).Chosen() {
				dispatchHeader(dispatch, HeaderOpenHistory)
			}
			if menu.Item(locales.DocumentRecoveryMenu()).Chosen() {
				dispatchHeader(dispatch, HeaderOpenRecovery)
			}
			if menu.Item(locales.DocumentLinksMenu()).Chosen() {
				dispatchHeader(dispatch, HeaderOpenBacklinks)
			}
			if menu.Item(locales.MenuSave()).Chosen() {
				dispatchHeader(dispatch, HeaderSave)
			}
			if menu.Item(locales.DocumentCopyPathMenu()).Chosen() && model.HasFile {
				dispatchHeader(dispatch, HeaderCopyPath)
			}
			if menu.Item(locales.FilesSetWorkspace()).Chosen() && model.HasFile {
				dispatchHeader(dispatch, HeaderSetWorkspace)
			}
		})
	})

}

func headerIcon(c *ui.Context, icon *ui.SVG, label string, enabled bool, tint ui.Color, dispatch func(HeaderAction), action HeaderActionKind) {
	fn := func() { dispatchHeader(dispatch, action) }
	if !enabled {
		tint = tint.Alpha(0.30)
	}
	headerButton(c, icon, label, enabled, tint, fn)
}

func headerButton(c *ui.Context, icon *ui.SVG, label string, enabled bool, tint ui.Color, fn func()) ui.Element {
	b := ui.ButtonBase(c).Width(26).Height(26).Radius(6).Padding(0).
		Justify(ui.Center).AlignItems(ui.Center).Label(label).Tooltip(label)
	if b.Hovered() && enabled {
		b.Background(c.Theme().SurfaceHover)
	}
	if enabled && fn != nil {
		b.OnClick(fn)
	}
	b.Children(func() { ui.Icon(c, icon).Size(16, 16).TextColor(tint) })
	return b
}

func dispatchHeader(dispatch func(HeaderAction), kind HeaderActionKind) {
	if dispatch != nil {
		dispatch(HeaderAction{Kind: kind})
	}
}

// The header sits on the page's graded blur, not on a fill of its own, so its
// ink has to stay a step under the document's: a control that is legible
// enough to use and quiet enough not to compete with the note under it.
func chromeInk(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.58)
	}
	return ui.RGBA(0, 0, 0, 0.55)
}

// routeInk and nameInk split a location. The folders are the way there and
// the file name is the destination, so only the last segment carries the
// stronger ink; a single dark string reads as a path only because it is one.
func routeInk(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.40)
	}
	return ui.RGBA(0, 0, 0, 0.42)
}

func nameInk(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.76)
	}
	return ui.RGBA(0, 0, 0, 0.70)
}

// pathLabel draws an already measured path as two inks. It keeps the trailing
// separator in the quiet half so the segments do not run together.
func pathLabel(c *ui.Context, path string, size float32, dark bool) {
	if cut := strings.LastIndex(path, "/"); cut >= 0 {
		ui.Text(c, path[:cut+1]).FontSize(size).TextColor(routeInk(dark)).SingleLine()
		ui.Text(c, path[cut+1:]).FontSize(size).TextColor(nameInk(dark)).SingleLine()
		return
	}
	ui.Text(c, path).FontSize(size).TextColor(nameInk(dark)).SingleLine()
}

func tailPath(c *ui.Context, path string, size, width float32) string {
	measure := func(value string) float32 { w, _ := c.MeasureText(0, ui.Span{Text: value, Size: size}); return w }
	if width <= 0 || measure(path) <= width {
		return path
	}
	parts := strings.Split(path, "/")
	for i := 1; i < len(parts); i++ {
		if value := "…/" + strings.Join(parts[i:], "/"); measure(value) <= width {
			return value
		}
	}
	last := []rune(parts[len(parts)-1])
	for i := 1; i < len(last); i++ {
		if value := "…" + string(last[i:]); measure(value) <= width {
			return value
		}
	}
	return "…"
}
