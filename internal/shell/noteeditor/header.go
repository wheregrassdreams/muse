package noteeditor

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	icons "github.com/wheregrassdreams/tarn/internal/ui/icons"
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
	// Reads are the live state signals. When set, the state cluster (the
	// dirty dot, the status and mode text) reads them and updates on a write
	// to them, without rebuilding the editor body. The plain Mode/Status/
	// Dirty fields stay as the first frame's fallback and for tests that
	// mount the row without a document.
	Reads *HeaderReads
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
	// The row itself is structural (path, actions, menus); only the state
	// cluster follows the signals. A typing dirty change reruns that cluster
	// alone, never the editor body or the header's controls.
	renderHeaderRow(c, model, dispatch)
}

func renderHeaderRow(c *ui.Context, model HeaderModel, dispatch func(HeaderAction)) {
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
	attrs := []s.Attr{s.Height(height), s.NoShrink(true), s.Padding(0, chromeInset, 0, chromeInset), s.Gap(2), s.Align(s.Center)}
	row := ui.Row().Style(attrs...).DragWindow()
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
		if model.Reads != nil {
			ui.Dynamic(func() {
				headerState(c, model, c.Theme().Dark)
			})
		}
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
				reveal := menu.Item(i18n.FilesInFinder())
				if model.HasFile {
					reveal.OnClick(func() { dispatchHeader(dispatch, HeaderRevealFile) })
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
			// An image document has no editor to save, and an untitled
			// buffer has no path to copy and no folder to become the
			// workspace: each item keeps its place and does nothing until
			// the document can.
			if !model.ImageDocument {
				menu.Item(i18n.MenuSave()).OnClick(func() {
					dispatchHeader(dispatch, HeaderSave)
				})
			}
			copyPath := menu.Item(i18n.DocumentCopyPathMenu())
			if model.HasFile {
				copyPath.OnClick(func() { dispatchHeader(dispatch, HeaderCopyPath) })
			}
			setWorkspace := menu.Item(i18n.FilesSetWorkspace())
			if model.HasFile {
				setWorkspace.OnClick(func() { dispatchHeader(dispatch, HeaderSetWorkspace) })
			}
		})
	})

}

// headerState draws the document header's own information: its mode, the
// transient status line and the unsaved mark. It reads the content's signals,
// so each write swaps only this cluster.
func headerState(c *ui.Context, model HeaderModel, dark bool) {
	reads := model.Reads
	status, mode, dirty := model.Status, model.Mode, model.Dirty
	if reads != nil {
		if reads.Status != nil {
			status = reads.Status.Get()
		}
		if reads.Mode != nil {
			mode = reads.Mode.Get()
		}
		if reads.Dirty != nil {
			dirty = reads.Dirty.Get()
		}
	}
	if status != "" {
		ui.Text(status).Key("document-status").Style(
			s.FontSize(11), s.TextColor(chromeInk(dark)), s.SingleLine(true), s.MaxWidth(260), s.Ellipsis("…"),
		)
	}
	if mode != "" {
		ui.Text(mode).Key("document-mode").Style(
			s.FontSize(11), s.TextColor(actionInk(dark)), s.SingleLine(true),
		)
	}
	if dirty {
		ui.Box().Key("document-dirty-dot").Label(i18n.DocumentUnsaved()).Tooltip(i18n.DocumentUnsaved()).Style(
			s.Width(6), s.Height(6), s.Radius(3), s.Background(theme.SidebarIconQuiet(dark)),
		)
	}
}

func headerIcon(icon *ui.SVG, label string, enabled bool, tint s.Color, dispatch func(HeaderAction), action HeaderActionKind) {
	headerButton(icon, label, enabled, tint, func() { dispatchHeader(dispatch, action) })
}

// headerButton draws one header control. enabled is the only state the row
// has, so it is spent on ink: a dead control keeps its shape and loses its
// brightness, which is the difference the eye reads without a second cue.
func headerButton(icon *ui.SVG, label string, enabled bool, tint s.Color, fn func()) ui.Element {
	attrs := []s.Attr{s.Width(28), s.Height(28), s.Radius(7), s.Padding(0), s.Justify(s.Center), s.Align(s.Center)}
	if enabled {
		// The hover tint is the row's only motion: the button keeps its
		// shape and gains the surface behind it under the pointer.
		attrs = append(attrs, s.Hover(s.Background(s.Palette.SurfaceHover)))
	} else {
		tint = tint.Alpha(0.28)
	}
	b := ui.ButtonBase().Style(attrs...).Label(label).Tooltip(label)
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
		ui.Text(path[:cut+1]).Style(s.FontSize(size), s.TextColor(routeInk(dark)), s.SingleLine(true))
		ui.Text(path[cut+1:]).Style(s.FontSize(size), s.TextColor(nameInk(dark)), s.SingleLine(true))
		return
	}
	ui.Text(path).Style(s.FontSize(size), s.TextColor(nameInk(dark)), s.SingleLine(true))
}

func tailPath(path string, size, width float32) string {
	c := ui.Current()
	measure := func(value string) float32 {
		return c.ShapeText(value, s.FontSize(size), 0).Width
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
