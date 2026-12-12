package noteeditor

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	icons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/zlayers"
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
	InspectorToggle func()
}

// RenderHeader is the editor feature's document header. It emits typed user
// intents; the application router performs navigation, save and export.
func RenderHeader(model HeaderModel, dispatch func(HeaderAction)) {
	c := ui.Current()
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
	// TODO(mygo 1.0): .Height(height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Style(s.Height(height), s.NoShrink(true), s.Padding(0, chromeInset, 0, chromeInset), s.Gap(2), s.Align(s.Center)).DragWindow()
	if model.Flat {
		// TODO(mygo 1.0): .ZIndex is an attribute now: put s.ZIndex(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Absolute is an attribute now: put s.Position(s.Absolute) in the element's Style, given a signal or a function of the state
		row.Absolute().Top(0).Left(0).Right(0).ZIndex(zlayers.PageChrome.Stack())
	}
	row.Children(func() {
		dark := c.Theme().Dark
		tint := chromeInk(dark)
		headerIcon(icons.ChevronLeft(), i18n.ToolbarBack(), model.HasPrevious, tint, dispatch, HeaderBack)
		headerIcon(icons.Chevron(), i18n.ToolbarForward(), model.HasNext, tint, dispatch, HeaderForward)
		// The location is a tooltip and the tab's job now: the row keeps only
		// the controls, so the middle stays empty and the two clusters sit at
		// the ends where the eye already looks for them.
		ui.Box().Style(s.Grow(1), s.NoShrink(true))
		// Four controls and the location: the simplest row that still does
		// everything the document header is for. The mode, the word count and
		// the dirty mark are the page's own information, not chrome.
		ui.Box().Style(s.Width(6), s.NoShrink(true))
		// The inspector toggle keeps its 36 DIP mirrored box beside the 28 DIP
		// rank; the row centres both on the same 22 DIP axis, so it joins the
		// cluster without being scaled down to it.
		if model.InspectorToggle != nil {
			model.InspectorToggle()
		}
		if model.Properties {
			headerIcon(icons.Info(), i18n.DocumentInfo(), true, actionInk(dark), dispatch, HeaderOpenProperties)
		} else {
			info := headerButton(icons.Info(), i18n.DocumentInfo(), true, actionInk(dark), nil)
			info.Menu(func(menu *ui.Menu) {
				for _, item := range model.InfoItems {
					menu.Item(item)
				}
				menu.Separator()
				// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
				if menu.Item(i18n.FilesInFinder()).Chosen() && model.HasFile {
					dispatchHeader(dispatch, HeaderRevealFile)
				}
			})
		}
		more := headerButton(icons.More(), i18n.DocumentMore(), true, actionInk(dark), nil)
		more.Menu(func(menu *ui.Menu) {
			// An image document has no editor to write or export and no saved
			// versions or drafts. Its menu keeps only the actions that do
			// work for a picture, rather than offering note commands that can
			// only fail.
			if !model.ImageDocument {
				if model.CanExport {
					menu.Submenu(i18n.DocumentExport(), func(export *ui.Menu) {
						export.Item(i18n.DocumentExportMarkdown()).OnClick(func() {
							dispatchHeader(dispatch, HeaderExportMarkdown)
						})
						export.Item(i18n.DocumentExportHTML()).OnClick(func() {
							dispatchHeader(dispatch, HeaderExportHTML)
						})
						export.Item(i18n.DocumentExportPDF()).OnClick(func() {
							dispatchHeader(dispatch, HeaderExportPDF)
						})
					})
					menu.Separator()
				}
				menu.Item(i18n.DocumentHistoryMenu()).OnClick(func() {
					dispatchHeader(dispatch, HeaderOpenHistory)
				})
				menu.Item(i18n.DocumentRecoveryMenu()).OnClick(func() {
					dispatchHeader(dispatch, HeaderOpenRecovery)
				})
			}
			menu.Item(i18n.DocumentLinksMenu()).OnClick(func() {
				dispatchHeader(dispatch, HeaderOpenBacklinks)
			})
			// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
			if !model.ImageDocument && menu.Item(i18n.MenuSave()).Chosen() {
				dispatchHeader(dispatch, HeaderSave)
			}
			// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
			if menu.Item(i18n.DocumentCopyPathMenu()).Chosen() && model.HasFile {
				dispatchHeader(dispatch, HeaderCopyPath)
			}
			// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
			if menu.Item(i18n.FilesSetWorkspace()).Chosen() && model.HasFile {
				dispatchHeader(dispatch, HeaderSetWorkspace)
			}
		})
	})

}

func headerIcon(icon *ui.SVG, label string, enabled bool, tint s.Color, dispatch func(HeaderAction), action HeaderActionKind) {
	headerButton(icon, label, enabled, tint, func() { dispatchHeader(dispatch, action) })
}

// headerButton draws one header control. enabled is the only state the row
// has, so it is spent on ink: a dead control keeps its shape and loses its
// brightness, which is the difference the eye reads without a second cue.
func headerButton(icon *ui.SVG, label string, enabled bool, tint s.Color, fn func()) ui.Element {
	b := ui.ButtonBase().Style(s.Width(28), s.Height(28), s.Radius(7), s.Padding(0), s.Justify(s.Center), s.Align(s.Center)).Label(label).Tooltip(label)
	if !enabled {
		tint = tint.Alpha(0.28)
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() && enabled {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(s.Palette.SurfaceHover)
	}
	if enabled && fn != nil {
		b.OnClick(fn)
	}
	b.Children(func() { ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(tint)) })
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
func chromeInk(dark bool) s.Color {
	if dark {
		return s.RGBA(255, 255, 255, 0.58)
	}
	return s.RGBA(0, 0, 0, 0.55)
}

// actionInk is the right cluster's ink. A circle and three dots carry more
// pixels than a chevron's stroke, so the same alpha reads heavier there: at
// 0.46 the two groups look equally quiet, and the row keeps one weight.
func actionInk(dark bool) s.Color {
	if dark {
		return s.RGBA(255, 255, 255, 0.46)
	}
	return s.RGBA(0, 0, 0, 0.44)
}

// routeInk and nameInk split a location. The folders are the way there and
// the file name is the destination, so only the last segment carries the
// stronger ink; a single dark string reads as a path only because it is one.
func routeInk(dark bool) s.Color {
	if dark {
		return s.RGBA(255, 255, 255, 0.40)
	}
	return s.RGBA(0, 0, 0, 0.42)
}

func nameInk(dark bool) s.Color {
	if dark {
		return s.RGBA(255, 255, 255, 0.76)
	}
	return s.RGBA(0, 0, 0, 0.70)
}

// pathLabel draws an already measured path as two inks. It keeps the trailing
// separator in the quiet half so the segments do not run together.
func pathLabel(path string, size float32, dark bool) {
	if cut := strings.LastIndex(path, "/"); cut >= 0 {
		// TODO(mygo 1.0): .TextColor(routeInk(dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(path[:cut+1]).Style(s.FontSize(size), s.TextColor(routeInk(dark)), s.SingleLine(true))
		// TODO(mygo 1.0): .TextColor(nameInk(dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(path[cut+1:]).Style(s.FontSize(size), s.TextColor(nameInk(dark)), s.SingleLine(true))
		return
	}
	// TODO(mygo 1.0): .TextColor(nameInk(dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(path).Style(s.FontSize(size), s.TextColor(nameInk(dark)), s.SingleLine(true))
}

func tailPath(path string, size, width float32) string {
	c := ui.Current()
	measure := func(value string) float32 {
		// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
		w, _ := c.MeasureText(0, ui.Span{Text: value, Style: s.FontSize(size)})
		return w
	}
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
