package noteeditor

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	icons "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/icons"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/zlayers"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// chromeInset is the chrome grid's horizontal inset: the tab strip's
// barPadding. The header is the same row family, so it takes the same number,
// and a page's own control row (the image page's zoom row) reads the token
// directly so its last control stands on the same line.
const chromeInset float32 = theme.ChromeInset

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
	HeaderToggleInspector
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
	// InspectorToggle is the right-hand pane's control when the app chooses
	// the page-header placement. It is a chrome slot, not a header feature: the
	// shell owns the 36 DIP geometry, ink and action, and this row only gives
	// it the rank of the right cluster. Nil keeps the placement out.
	InspectorToggle func(*ui.Context)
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
	// The header shares the tab strip's chrome grid — the same 12 as
	// barPadding, so the first control and the first pill stand on one line
	// and the row clears the card's corner. The window's caption reserve is
	// deliberately not kept: the controls this row owns are the document's,
	// and the window's buttons are the shell's business.
	row := ui.Row(c).Height(height).Shrink(0).
		Padding(0, chromeInset, 0, chromeInset).Gap(2).DragWindow().AlignItems(ui.Center)
	if model.Flat {
		row.Absolute().Top(0).Left(0).Right(0).ZIndex(zlayers.PageChrome.Stack())
	}
	row.Children(func() {
		dark := c.Theme().Dark
		tint := chromeInk(dark)
		headerIcon(c, icons.ChevronLeft(), i18n.ToolbarBack(), model.HasPrevious, tint, dispatch, HeaderBack)
		headerIcon(c, icons.Chevron(), i18n.ToolbarForward(), model.HasNext, tint, dispatch, HeaderForward)
		// The location is a tooltip and the tab's job now: the row keeps only
		// the controls, so the middle stays empty and the two clusters sit at
		// the ends where the eye already looks for them.
		ui.Box(c).Grow(1).Shrink(0)
		// Four controls and the location: the simplest row that still does
		// everything the document header is for. The mode, the word count and
		// the dirty mark are the page's own information, not chrome.
		ui.Box(c).Width(6).Shrink(0)
		// The inspector toggle keeps its 36 DIP mirrored box beside the 28 DIP
		// rank; the row centres both on the same 22 DIP axis, so it joins the
		// cluster without being scaled down to it.
		if model.InspectorToggle != nil {
			model.InspectorToggle(c)
		}
		if model.Properties {
			headerIcon(c, icons.Info(), i18n.DocumentInfo(), true, actionInk(dark), dispatch, HeaderOpenProperties)
		} else {
			info := headerButton(c, icons.Info(), i18n.DocumentInfo(), true, actionInk(dark), nil)
			info.Menu(func(menu *ui.Menu) {
				for _, item := range model.InfoItems {
					menu.Item(item)
				}
				menu.Separator()
				if menu.Item(i18n.FilesInFinder()).Chosen() && model.HasFile {
					dispatchHeader(dispatch, HeaderRevealFile)
				}
			})
		}
		more := headerButton(c, icons.More(), i18n.DocumentMore(), true, actionInk(dark), nil)
		more.Menu(func(menu *ui.Menu) {
			// An image document has no editor to write or export and no saved
			// versions or drafts. Its menu keeps only the actions that do
			// work for a picture, rather than offering note commands that can
			// only fail.
			if !model.ImageDocument {
				if model.CanExport {
					menu.Submenu(i18n.DocumentExport(), func(export *ui.Menu) {
						if export.Item(i18n.DocumentExportMarkdown()).Chosen() {
							dispatchHeader(dispatch, HeaderExportMarkdown)
						}
						if export.Item(i18n.DocumentExportHTML()).Chosen() {
							dispatchHeader(dispatch, HeaderExportHTML)
						}
						if export.Item(i18n.DocumentExportPDF()).Chosen() {
							dispatchHeader(dispatch, HeaderExportPDF)
						}
					})
					menu.Separator()
				}
				if menu.Item(i18n.DocumentHistoryMenu()).Chosen() {
					dispatchHeader(dispatch, HeaderOpenHistory)
				}
				if menu.Item(i18n.DocumentRecoveryMenu()).Chosen() {
					dispatchHeader(dispatch, HeaderOpenRecovery)
				}
			}
			if menu.Item(i18n.DocumentLinksMenu()).Chosen() {
				dispatchHeader(dispatch, HeaderOpenBacklinks)
			}
			if !model.ImageDocument && menu.Item(i18n.MenuSave()).Chosen() {
				dispatchHeader(dispatch, HeaderSave)
			}
			if menu.Item(i18n.DocumentCopyPathMenu()).Chosen() && model.HasFile {
				dispatchHeader(dispatch, HeaderCopyPath)
			}
			if menu.Item(i18n.FilesSetWorkspace()).Chosen() && model.HasFile {
				dispatchHeader(dispatch, HeaderSetWorkspace)
			}
		})
	})

}

func headerIcon(c *ui.Context, icon *ui.SVG, label string, enabled bool, tint ui.Color, dispatch func(HeaderAction), action HeaderActionKind) {
	headerButton(c, icon, label, enabled, tint, func() { dispatchHeader(dispatch, action) })
}

// headerButton draws one header control. enabled is the only state the row
// has, so it is spent on ink: a dead control keeps its shape and loses its
// brightness, which is the difference the eye reads without a second cue.
func headerButton(c *ui.Context, icon *ui.SVG, label string, enabled bool, tint ui.Color, fn func()) ui.Element {
	b := ui.ButtonBase(c).Width(28).Height(28).Radius(7).Padding(0).
		Justify(ui.Center).AlignItems(ui.Center).Label(label).Tooltip(label)
	if !enabled {
		tint = tint.Alpha(0.28)
	}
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

// actionInk is the right cluster's ink. A circle and three dots carry more
// pixels than a chevron's stroke, so the same alpha reads heavier there: at
// 0.46 the two groups look equally quiet, and the row keeps one weight.
func actionInk(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.46)
	}
	return ui.RGBA(0, 0, 0, 0.44)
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
