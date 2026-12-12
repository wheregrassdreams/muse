package properties

import (
	"path"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	scrollui "github.com/wheregrassdreams/tarn/internal/ui/scroll"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/reveal"
)

// Field is display-ready metadata. The caller provides Labels, DisplayValue,
// and tag tokens; this package does not parse frontmatter or infer semantics.
// Kind is the document model's own property kind, so the panel never keeps a
// parallel enum that can drift from it.
type Field struct {
	Key, Label, Value, DisplayValue string
	Tags                            []string
	Kind                            doctypes.PropertyKind
	// Icon is the registered icon id the row wears. A caller that knows the
	// document kind supplies the mark; an empty Icon keeps the field-key
	// fallback, so a note projection is unchanged.
	Icon        string
	Editable    bool
	Removable   bool
	System      bool
	Pinned      bool
	Hidden      bool
	CanPin      bool
	CanHide     bool
	CanReorder  bool
	CanMoveUp   bool
	CanMoveDown bool
}

type Backlink struct {
	Path, Label string
	Offset      int
	Count       int
}

type AddDraft struct {
	Key, Value string
	Kind       doctypes.PropertyKind
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
type ScrollPort struct {
	state     *ui.ScrollState
	Indicator *scrollbar.Indicator
}

// ViewModel is a complete presentation projection. HiddenFields and
// SystemFields are already selected by the caller; the panel only lays them
// out and reports user intent.
type ViewModel struct {
	Title, Error, EmptyMessage string
	DocumentType               string
	// Media marks a media projection: the pane is named by its type, there is
	// no frontmatter type to edit, and the overflow menu keeps only the
	// actions a read-only document can honour.
	Media                              bool
	Fields, HiddenFields               []Field
	SystemFields                       []Field
	Summary                            []Field
	Backlinks                          []Backlink
	EditingKey, EditingLocation, Draft string
	AddOpen                            bool
	AddDraft                           AddDraft
	HiddenOpen                         bool
	SourceMode                         bool
	SourceDraft                        string
	BacklinkCount                      int
	MoreCount                          int
	Scroll                             ScrollPort
}

type ActionKind uint8

const (
	BeginEdit ActionKind = iota + 1
	DraftChanged
	SaveEdit
	CancelEdit
	OpenAddForm
	CloseAddForm
	AddDraftChanged
	AddField
	DeleteField
	TogglePinned
	ToggleHidden
	MoveFieldUp
	MoveFieldDown
	ToggleHiddenSection
	OpenBacklink
	OpenBacklinks
	OpenPanel
	OpenMigrationPreview
	OpenSource
	ReturnToProperties
	SourceDraftChanged
	ApplySource
	ClosePanel
)

type Action struct {
	Kind     ActionKind
	FieldKey string
	Location string
	Value    string
	AddDraft AddDraft
	Backlink Backlink
}

// The panel's geometry. Every gap, inset and height is a multiple of 4; the
// type sizes, the hairline and the radii are the documented exceptions (they
// are optical or shape, not spacing). The row, chip and eyebrow ranks are the
// ones docs/inspector-visual.md measures.
const (
	// SheetWidth is the inspector sheet's card width. It is exported because
	// it is not only the card's own: the shell animates the sheet's span from
	// it (Frame.InspectorWidth), so the value has this one owner and the frame
	// carries it rather than a second 340.
	SheetWidth        float32 = 340
	panelHeaderHeight float32 = appearance.ChromeBand
	panelDividerInset float32 = 12
	panelPad          float32 = 12
	panelPadTop       float32 = 8
	panelPadBottom    float32 = 16
	sectionGap        float32 = 12
	eyebrowRowHeight  float32 = 28
	rowHeight         float32 = 32
	rowRadius         float32 = 7
	rowPad            float32 = 8
	rowGap            float32 = 8
	actionSize        float32 = 24
	actionRadius      float32 = 6
	chipHeight        float32 = 22
	chipRadius        float32 = 6
	rowTextSize       float32 = 12.5
	captionSize       float32 = 11
	rowIconSize       float32 = 14
	// labelColumnWidth is the row's label column. Values start on this line
	// for every field, so an English label and a four-character CJK one do
	// not push the value to two different columns.
	labelColumnWidth float32 = 72
	// eyebrowTextSize and eyebrowWeight are §11's eyebrow, not a local
	// heading: 10.5 DIP at 650 in theme.SectionLabel.
	eyebrowTextSize float32 = 10.5
	eyebrowWeight   int     = 650
)

func renderPanel(handle *state, model ViewModel, dispatch func(Action)) ui.Element {
	c := ui.Current()
	if handle == nil {
		return ui.Element{}
	}
	model = handle.project(model)
	t := c.Theme()
	title := model.Title
	if title == "" {
		title = i18n.PropertyTitle()
	}
	var body ui.Element
	ui.Column().Key("properties-panel").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		renderHeader(model, title, dispatch)
		panelDivider(t.Dark)
		if model.Error != "" {
			ui.Text(model.Error).Style(s.Width(s.Fill), s.Padding(8, panelPad), s.FontSize(captionSize), s.TextColor(s.Palette.
				Danger))
		}
		if model.SourceMode {
			renderSourceEditor(model, dispatch)
			return
		}
		body = renderContent(model, dispatch)
	})
	return body
}

// metadataHitHeight is the clickable height of the row's controls. The row
// itself stays MetadataRowHeight; the hit area grows past it so a control
// stays easy to click without making the row tall again.
const metadataHitHeight = 30

// metadataTextSize is the quiet type of the whole row: its fields and the
// separators between them.
const metadataTextSize = 13

// renderMetadataHeader draws the compact document metadata row above the
// editor. It is the page's own line, not the inspector pane; it keeps the
// page's type size and only reports navigation and editing intent.

// MetadataTextSize is metadataTextSize for a page that shares the line without
// mounting the summary fields: the image page's backlink count and the quiet
// readouts beside it.
const MetadataTextSize float32 = metadataTextSize

func renderMetadataHeader(handle *state, model ViewModel, dispatch func(Action)) {
	if handle != nil {
		model = handle.project(model)
	}
	RenderMetadataLine(model, dispatch)
}

// MetadataInk is the quiet ink of the page's metadata line: the type, its
// separators and the backlink count, and the readouts beside them (the image
// page's zoom percentage). It is a text token, not a glyph one.
func MetadataInk(dark bool) s.Color {
	return editorMutedColor(dark)
}

// RenderMetadataLine draws the compact document metadata row above a page:
// the type, the separator and the backlink count, then the summary fields. It
// emits navigation and editing intent without looking up document state.
//
// It is the one component that line has. A note page mounts it through
// Host.RenderSummary; a page that is not a note (the image document) mounts it
// directly with only BacklinkCount set. The count therefore keeps the note's
// type size, ink and order instead of a second, hand-drawn line drifting from
// them.
func RenderMetadataLine(model ViewModel, dispatch func(Action)) {
	c := ui.Current()
	t := c.Theme()
	quiet := MetadataInk(t.Dark)
	ui.Row().Style(s.Height(MetadataRowHeight), s.NoShrink(true), s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).ObserveInput(func(event ui.InputEvent) {
		if model.EditingLocation == "summary" && event.Kind == ui.InputKeyDown && event.Key == ui.KeyEscape {
			dispatchAction(dispatch, Action{Kind: CancelEdit, FieldKey: model.EditingKey})
		}
	}).Children(func() {
		if model.DocumentType != "" {
			// TODO(mygo 1.0): .TextColor(quiet) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(model.DocumentType).Style(s.FontSize(metadataTextSize), s.TextColor(quiet))
		}
		separator := func() {
			// TODO(mygo 1.0): .TextColor(quiet) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("·").Style(s.FontSize(metadataTextSize), s.TextColor(quiet))
		}
		if model.BacklinkCount > 0 {
			if model.DocumentType != "" {
				separator()
			}
			b := ui.ButtonBase().Style(s.Height(metadataHitHeight), s.Padding(0)).Label(i18n.PropertyViewBacklinks())
			b.OnClick(func() { dispatchAction(dispatch, Action{Kind: OpenBacklinks}) })
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(quiet) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.PropertyBacklinkCount(model.BacklinkCount)).Style(s.FontSize(metadataTextSize), s.TextColor(quiet))
			})
		}
		for i, field := range model.Summary {
			separator()
			if i >= 4 {
				b := ui.ButtonBase().Style(s.Height(metadataHitHeight), s.Padding(0, 5)).Label(i18n.PropertyMoreCount(model.MoreCount))
				b.OnClick(func() { dispatchAction(dispatch, Action{Kind: OpenPanel}) })
				b.Children(func() {
					// TODO(mygo 1.0): .TextColor(quiet) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(i18n.PropertyMoreCount(model.MoreCount)).Style(s.FontSize(metadataTextSize), s.TextColor(quiet))
				})
				break
			}
			field := field
			if field.Editable {
				if model.EditingKey == field.Key && model.EditingLocation == "summary" {
					draft := model.Draft
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep draft in a *ui.Signal and pass it
					input := ui.TextInput(&draft).
						Placeholder(i18n.PropertyListPlaceholder()).
						OnSubmit(func() { dispatchAction(dispatch, Action{Kind: SaveEdit, FieldKey: field.Key, Value: draft}) }).Key("property-summary-edit-"+field.Key).Style(s.MinWidth(150), s.MaxWidth(260)).
						Label(field.Label).AutoFocus()

					_ = input
					if draft != model.Draft {
						dispatchAction(dispatch, Action{Kind: DraftChanged, FieldKey: field.Key, Value: draft})
					}
				} else {
					b := ui.ButtonBase().Style(s.Height(metadataHitHeight), s.MinWidth(0), s.MaxWidth(260), s.Padding(0, 1), s.Radius(5)).Label(i18n.PropertyEditLabel(field.Key))
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if b.Hovered() {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						b.Background(s.Palette.SurfaceHover)
					}
					b.OnClick(func() { dispatchAction(dispatch, Action{Kind: BeginEdit, FieldKey: field.Key, Location: "summary"}) })
					b.Children(func() { renderMetadataSummaryValue(field) })
				}
			} else {
				renderMetadataSummaryValue(field)
			}
		}
	})
}

// renderHeader is the pane's own 44 DIP band: the inspector's identity at the
// sidebar's rank, the type control, and the overflow menu. It is not a card
// header and it keeps the tab strip's band height, so the sheets start level.
func renderHeader(model ViewModel, title string, dispatch func(Action)) {
	c := ui.Current()
	t := c.Theme()
	ui.Row().Key("properties-header").Style(s.Height(panelHeaderHeight), s.NoShrink(true), s.Padding(0, panelPad), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text(title).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(appearance.SidebarText(t.Dark)), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1))
		if model.SourceMode {
			propertyButton(i18n.PropertyBackToProperties(), func() {
				dispatchAction(dispatch, Action{Kind: ReturnToProperties})
			})
		} else if !model.Media {
			typeButton := ui.ButtonBase().Style(s.Height(28), s.Padding(0, 8), s.Gap(4), s.Radius(7), s.Background(s.Palette.
				Surface)).Label(i18n.PropertyEditType())
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if typeButton.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				typeButton.Background(s.Palette.SurfaceHover)
			}
			typeButton.OnClick(func() { dispatchAction(dispatch, Action{Kind: BeginEdit, FieldKey: "type"}) })
			typeButton.Children(func() {
				ui.Icon(componenticons.Type()).Style(s.Width(rowIconSize), s.Height(rowIconSize), s.TextColor(s.Palette.TextMuted))
				ui.Text(i18n.PropertyEditType()).Style(s.FontSize(rowTextSize), s.FontWeight(500), s.TextColor(s.Palette.Text))
			})
		}
		menu := ui.ButtonBase().Style(s.Width(28), s.Height(28), s.Radius(7), s.Padding(0)).
			Label(i18n.PropertyMenu()).Tooltip(i18n.PropertyMenu())
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if menu.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			menu.Background(s.Palette.SurfaceHover)
		}
		menu.Menu(func(m *ui.Menu) {
			// A media document has no frontmatter to add to, migrate or edit as
			// YAML. The projection says so; the header does not inspect a path.
			if !model.Media {
				m.Item(i18n.PropertyAdd()).OnClick(func() {
					dispatchAction(dispatch, Action{Kind: OpenAddForm})
				})
				m.Item(i18n.PropertyMigrationPreviewMenu()).OnClick(func() {
					dispatchAction(dispatch, Action{Kind: OpenMigrationPreview})
				})
				m.Item(i18n.PropertyYAMLSource()).OnClick(func() {
					dispatchAction(dispatch, Action{Kind: OpenSource})
				})
				m.Separator()
			}
			m.Item(i18n.PropertyCloseSidebar()).OnClick(func() {
				dispatchAction(dispatch, Action{Kind: ClosePanel})
			})
		})
		menu.Children(func() {
			ui.Icon(componenticons.More()).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
		})
	})
}

func panelDivider(dark bool) {
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(0, panelDividerInset)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(appearance.Divider(dark)))
	})
}

func renderContent(model ViewModel, dispatch func(Action)) ui.Element {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	var fallback ui.ScrollState
	scroll := model.Scroll.state
	if scroll == nil {
		scroll = &fallback
	}
	var fallbackIndicator scrollbar.Indicator
	indicator := model.Scroll.Indicator
	if indicator == nil {
		indicator = &fallbackIndicator
	}
	panel := scrollui.MutedScroll(scroll, indicator).Fill().Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(panelPadTop, panelPad, panelPadBottom, panelPad), s.Gap(sectionGap)).Children(func() {
			empty := len(model.Fields) == 0 && len(model.HiddenFields) == 0 &&
				len(model.SystemFields) == 0 && len(model.Backlinks) == 0 && !model.AddOpen
			if empty {
				message := model.EmptyMessage
				if message == "" {
					message = i18n.PropertyNoValue()
				}
				renderEmpty(t, message)
			}
			if len(model.Fields) > 0 {
				// The pane's 44 DIP band already names this group. A second
				// eyebrow here would either repeat "Properties" or read as
				// another property ("Note 5"), so the rows begin under the
				// divider; the named sections below are the ones that need a
				// label of their own.
				ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
					for _, field := range model.Fields {
						renderField(field, model, dispatch)
					}
				})
			}
			renderBacklinks(model.Backlinks, dispatch)
			if len(model.HiddenFields) > 0 || len(model.SystemFields) > 0 {
				renderHiddenFields(model, dispatch)
			}
			if model.AddOpen {
				renderAddForm(model.AddDraft, dispatch)
			}
		})
	})
	return edgefade.Attach(panel, scroll, appearance.Paper(t.Dark), edgefade.SmallReach)
}

// sectionHeader is the eyebrow row that names a group: 10.5/650 quiet ink in
// a 28 DIP row, with the group's count in the number rank at the far end.
func sectionHeader(t *ui.Theme, label string, count int) {
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Height(eyebrowRowHeight), s.Padding(0, rowPad), s.Align(s.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(appearance.SectionLabel(t.Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(s.FontSize(eyebrowTextSize), s.FontWeight(s.Weight(eyebrowWeight)), s.TextColor(appearance.SectionLabel(t.Dark)), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1))
		if count > 0 {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(strconv.Itoa(count)).Style(s.FontSize(captionSize), s.FontWeight(400), s.TextColor(t.TextMuted), s.NoShrink(true))
		}
	})
}

// renderField is one 32 DIP property row: its leading mark, its quiet label,
// its value, and its controls revealed on hover with their space kept.
func renderField(field Field, model ViewModel, dispatch func(Action)) {
	c := ui.Current()
	t := c.Theme()
	editing := model.EditingKey == field.Key && field.Editable
	row := ui.Row().Key("property-row-"+field.Key).Style(s.Width(s.Fill), s.Height(rowHeight), s.NoShrink(true), s.Radius(rowRadius), s.Padding(0, rowPad), s.Gap(rowGap), s.Align(s.Center))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := row.Hovered()
	if hovered {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(appearance.RowHover(s.Palette.SurfaceHover))
	}
	row.Children(func() {
		ui.Icon(fieldGlyph(field)).Style(s.Width(rowIconSize), s.Height(rowIconSize), s.NoShrink(true), s.TextColor(appearance.SidebarIconQuiet(t.Dark)))
		ui.Text(field.Label).Style(s.FontSize(rowTextSize), s.FontWeight(450), s.TextColor(appearance.SidebarTextQuiet(t.Dark)), s.SingleLine(true), s.Ellipsis("…"), s.Width(labelColumnWidth), s.NoShrink(true))
		if editing {
			renderEditor(field, model.Draft, dispatch)
			return
		}
		if field.Editable {
			value := ui.ButtonBase().Key("property-value-"+field.Key).
				Label(field.Label+" "+fieldDisplay(field)).
				Style(s.Grow(1), s.MinWidth(0), s.Height(rowHeight), s.Padding(0), s.Justify(s.Start), s.Overflow(s.Clip))
			value.OnClick(func() { dispatchAction(dispatch, Action{Kind: BeginEdit, FieldKey: field.Key}) })
			value.Children(func() { renderPanelValue(field) })
		} else {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Height(rowHeight), s.Align(s.Center), s.Overflow(s.Clip)).
				Children(func() { renderPanelValue(field) })
		}
		renderFieldActions(field, dispatch, hovered, row.FocusWithin())
	})
}

// renderPanelValue is a property's value at the row's own type rank: tags as
// mode-height chips, an empty value in the quiet ink, everything else on one
// line so the row keeps its 32 DIP height.
func renderPanelValue(field Field) {
	value := fieldDisplay(field)
	if field.Kind == doctypes.KindList && len(field.Tags) > 0 {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(4), s.Align(s.Center)).Children(func() {
			for _, tag := range field.Tags {
				chip := ui.Row().Style(s.Height(chipHeight), s.Radius(chipRadius), s.Padding(0, 8), s.Align(s.Center), s.NoShrink(true), s.Background(s.Palette.
					Surface))
				chip.Children(func() {
					ui.Text(tag).Style(s.FontSize(captionSize), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true))
				})
			}
		})
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if value == "" {
		ui.Text(i18n.PropertyNoValue()).Style(s.FontSize(rowTextSize), s.FontWeight(400), s.TextColor(s.Palette.
			TextMuted), s.SingleLine(true), s.Ellipsis("…"))
		return
	}
	ui.Text(value).Style(s.FontSize(rowTextSize), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("…"))
}

func renderEditor(field Field, value string, dispatch func(Action)) {
	c := ui.Current()
	t := c.Theme()
	if field.Kind == doctypes.KindCheckbox {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(4), s.Align(s.Center)).Children(func() {
			propertyChip("true", func() {
				dispatchAction(dispatch, Action{Kind: SaveEdit, FieldKey: field.Key, Value: "true"})
			})
			propertyChip("false", func() {
				dispatchAction(dispatch, Action{Kind: SaveEdit, FieldKey: field.Key, Value: "false"})
			})
			rowAction(t, componenticons.Close(), i18n.CommonCancel(), false, func() {
				dispatchAction(dispatch, Action{Kind: CancelEdit, FieldKey: field.Key})
			})
		})
		return
	}
	draft := value
	ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(4), s.Align(s.Center)).Children(func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep draft in a *ui.Signal and pass it
		input := ui.TextInput(&draft).
			Placeholder(i18n.PropertyListPlaceholder()).
			OnSubmit(func() { dispatchAction(dispatch, Action{Kind: SaveEdit, FieldKey: field.Key, Value: draft}) }).Key("property-edit-"+field.Key).Style(s.Grow(1), s.MinWidth(0), s.Height(28), s.FontSize(rowTextSize), s.Padding(0, 4), s.BorderWidth(0)).
			Label(field.Label).AutoFocus()

		_ = input
		if draft != value {
			dispatchAction(dispatch, Action{Kind: DraftChanged, FieldKey: field.Key, Value: draft})
		}
		rowAction(t, componenticons.Check(), i18n.CommonSave(), false, func() {
			dispatchAction(dispatch, Action{Kind: SaveEdit, FieldKey: field.Key, Value: draft})
		})
		rowAction(t, componenticons.Close(), i18n.CommonCancel(), false, func() {
			dispatchAction(dispatch, Action{Kind: CancelEdit, FieldKey: field.Key})
		})
	})
}

// renderFieldActions is the row's trailing cluster. It always occupies its
// width; it only paints and takes input when the row is hovered (or the field
// is being edited), so a value never shifts as the pointer crosses it.
func renderFieldActions(field Field, dispatch func(Action), pointerInside, focusInside bool) {
	c := ui.Current()
	count := fieldActionCount(field)
	if count == 0 {
		return
	}
	t := c.Theme()
	bandWidth := float32(count)*actionSize + float32(count-1)*4
	// TODO(mygo 1.0): .Width(bandWidth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	band := ui.Row().Style(s.NoShrink(true), s.Width(bandWidth), s.Height(actionSize), s.Gap(4), s.Align(s.Center), s.Justify(s.End))
	shown := reveal.Shown(pointerInside, focusInside)
	permanentPin := field.Pinned && field.CanPin
	band.Children(func() {
		if permanentPin {
			// The pin is state, not an affordance: it keeps one quiet mark at
			// the trailing edge whether or not the row is shown. The rest of
			// the cluster still waits for the pointer or focus.
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if rest := fieldActionCount(field) - 1; rest > 0 {
				restBand := ui.Row().Style(s.NoShrink(true), s.Gap(4), s.Align(s.Center))
				restBand.Children(func() {
					fieldActionButtons(t, field, dispatch, false)
				})
				reveal.Control(restBand, shown)
			}
			pinnedControl(t, field, dispatch)
			return
		}
		fieldActionButtons(t, field, dispatch, true)
	})
	if !permanentPin {
		reveal.Control(band, shown)
	}
}

// fieldActionButtons adds the row's action buttons in reading order. Pin is
// omitted for a pinned field, whose permanent quiet mark is its own control.
func fieldActionButtons(t *ui.Theme, field Field, dispatch func(Action), includePin bool) {
	if includePin && field.CanPin {
		label := i18n.PropertyPin()
		rowAction(t, componenticons.Pin(), label, false, func() {
			dispatchAction(dispatch, Action{Kind: TogglePinned, FieldKey: field.Key})
		})
	}
	if field.CanHide {
		label := i18n.PropertyHideFromSummary()
		glyph := componenticons.EyeOff()
		if field.Hidden {
			label = i18n.PropertyShow()
			glyph = componenticons.Eye()
		}
		rowAction(t, glyph, label, false, func() {
			dispatchAction(dispatch, Action{Kind: ToggleHidden, FieldKey: field.Key})
		})
	}
	if field.CanReorder && field.CanMoveUp {
		rowAction(t, componenticons.ArrowUp(), i18n.PropertyMoveUp(), false, func() {
			dispatchAction(dispatch, Action{Kind: MoveFieldUp, FieldKey: field.Key})
		})
	}
	if field.CanReorder && field.CanMoveDown {
		rowAction(t, componenticons.ArrowDown(), i18n.PropertyMoveDown(), false, func() {
			dispatchAction(dispatch, Action{Kind: MoveFieldDown, FieldKey: field.Key})
		})
	}
	if field.Removable {
		rowAction(t, componenticons.Trash(), i18n.PropertyDelete(), false, func() {
			dispatchAction(dispatch, Action{Kind: DeleteField, FieldKey: field.Key})
		})
	}
}

// pinnedControl is the permanent pin mark: one quiet glyph at the row's
// trailing edge, clickable to unpin, never a badge and never the accent.
func pinnedControl(t *ui.Theme, field Field, dispatch func(Action)) {
	pin := ui.ButtonBase().Style(s.Width(actionSize), s.Height(actionSize), s.NoShrink(true), s.Padding(0), s.Radius(actionRadius), s.Cursor(s.CursorPointer)).Label(i18n.PropertyUnpin()).Tooltip(i18n.PropertyUnpin())

	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if pin.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		pin.Background(t.SurfaceHover)
	}
	pin.OnClick(func() {
		dispatchAction(dispatch, Action{Kind: TogglePinned, FieldKey: field.Key})
	})
	pin.Children(func() {
		// TODO(mygo 1.0): .TextColor(pinnedMarkInk(t.Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(componenticons.Pin()).Style(s.Width(rowIconSize), s.Height(rowIconSize), s.TextColor(pinnedMarkInk(t.Dark)))
	})
}

// fieldActionCount is how many 24 DIP controls the row's band reserves. The
// width is the count, not the contents, so the pinned mark and the revealed
// cluster occupy exactly the same box.
func fieldActionCount(field Field) int {
	count := 0
	if field.CanPin {
		count++
	}
	if field.CanHide {
		count++
	}
	if field.CanReorder && field.CanMoveUp {
		count++
	}
	if field.CanReorder && field.CanMoveDown {
		count++
	}
	if field.Removable {
		count++
	}
	return count
}

// pinnedMarkInk is state ink, not action ink: the quiet glyph rank a folder's
// count and a row's secondary caption use. A pinned field stays legible at
// rest without borrowing the accent or a badge.
func pinnedMarkInk(dark bool) s.Color {
	return appearance.SidebarIconQuiet(dark)
}

// rowAction is one 24 DIP icon control inside a row: a 14 DIP glyph at the
// quiet rank, a square hover wash, and its words in the tooltip and the
// accessible name (§24c).
func rowAction(t *ui.Theme, glyph *ui.SVG, label string, active bool, fn func()) {
	b := ui.ButtonBase().Style(s.Width(actionSize), s.Height(actionSize), s.NoShrink(true), s.Padding(0), s.Radius(actionRadius)).Label(label).Tooltip(label)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(t.SurfaceHover)
	}
	b.OnClick(fn)
	b.Children(func() {
		ink := appearance.SidebarIconQuiet(t.Dark)
		if active {
			ink = t.Accent
		}
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(glyph).Style(s.Width(rowIconSize), s.Height(rowIconSize), s.TextColor(ink))
	})
}

// propertyChip is a short scene verb as a control: 22 DIP high, the mode
// chip's corner and type, with the quiet hover wash.
func propertyChip(label string, fn func()) {
	b := ui.ButtonBase().Style(s.Height(chipHeight), s.NoShrink(true), s.Radius(chipRadius), s.Padding(0, 8), s.Background(s.Palette.
		Surface)).Label(label)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(s.Palette.SurfaceHover)
	}
	b.OnClick(fn)
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(captionSize), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true))
	})
}

// propertyButton is a text-only control for a scene verb (§24c): 28 DIP high
// at the control radius, never a card and never an input's twin.
func propertyButton(label string, fn func()) {
	b := ui.ButtonBase().Style(s.Height(28), s.Padding(0, 8), s.Radius(7)).Label(label).OnClick(fn)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(s.Palette.SurfaceHover)
	}
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(rowTextSize), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true))
	})
}

func renderFieldValueSized(field Field, fontSize float32, valueColor s.Color) {
	value := fieldDisplay(field)
	if field.Kind == doctypes.KindList && len(field.Tags) > 0 {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(5), s.Wrap(true)).Children(func() {
			for _, tag := range field.Tags {
				ui.Text(tag).Key("property-tag-"+field.Key+"-"+tag).Style(s.MaxWidth(150), s.FontSize(fontSize), s.TextColor(valueColor), s.Padding(5, 9), s.Radius(16), s.Background(s.Palette.
					SurfaceHover), s.SingleLine(true), s.Ellipsis("…"))
			}
		})
		return
	}
	if value == "" {
		value = i18n.PropertyNoValue()
	}
	ui.Text(value).Style(s.Width(s.Fill), s.FontSize(fontSize), s.TextColor(valueColor))
}

func renderMetadataSummaryValue(field Field) {
	c := ui.Current()
	renderFieldValueSized(field, metadataTextSize, editorMutedColor(c.Theme().Dark))
}

func editorMutedColor(dark bool) s.Color {
	muted := appearance.EditorColors(dark).Muted
	return s.RGBA(muted.R, muted.G, muted.B, float32(muted.A)/255)
}

// renderEmpty is the panel's empty state: the app's 20 DIP glyph and two
// quiet lines, not a card that exists only to hold a sentence.
func renderEmpty(t *ui.Theme, message string) {
	ui.Column().Style(s.Width(s.Fill), s.MinHeight(160), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(24)).Children(func() {
		// TODO(mygo 1.0): .TextColor(appearance.SectionLabel(t.Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(componenticons.Note()).Style(s.Width(20), s.Height(20), s.TextColor(appearance.SectionLabel(t.Dark)))
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(message).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(t.TextMuted), s.TextAlign(s.Center))
		// TODO(mygo 1.0): .TextColor(appearance.SectionLabel(t.Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.PropertyNoValue()).Style(s.FontSize(captionSize), s.TextColor(appearance.SectionLabel(t.Dark)), s.TextAlign(s.Center))
	})
}

// renderBacklinks is the Linked Notes section: an eyebrow with the count and
// a list of 32 DIP rows (mark, name, folder, count), never a second card.
func renderBacklinks(backlinks []Backlink, dispatch func(Action)) {
	c := ui.Current()
	t := c.Theme()
	sectionHeader(t, i18n.VaultBacklinksTitle(), len(backlinks))
	if len(backlinks) == 0 {
		ui.Row().Style(s.Width(s.Fill), s.Height(rowHeight), s.Padding(0, rowPad), s.Gap(rowGap), s.Align(s.Center)).Children(func() {
			ui.Icon(componenticons.Link()).Style(s.Width(rowIconSize), s.Height(rowIconSize), s.NoShrink(true), s.TextColor(appearance.SidebarIconQuiet(t.Dark)))
			ui.Text(i18n.PropertyNoValue()).Style(s.FontSize(rowTextSize), s.FontWeight(400), s.TextColor(s.Palette.
				TextMuted), s.SingleLine(true))
		})
		return
	}
	ui.Column().Key("property-backlinks").Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		for _, backlink := range backlinks {
			backlink := backlink
			label := backlink.Label
			if label == "" {
				label = path.Base(backlink.Path)
			}
			row := ui.ButtonBase().Key("property-backlink-"+backlink.Path).Style(s.Width(s.Fill), s.Height(rowHeight), s.NoShrink(true), s.Radius(rowRadius), s.Padding(0, rowPad), s.Gap(rowGap), s.Align(s.Center), s.Cursor(s.CursorPointer)).
				Label(i18n.CorePropertyBacklinkLabel(backlink.Path))
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if row.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				row.Background(appearance.RowHover(s.Palette.SurfaceHover))
			}
			row.OnClick(func() { dispatchAction(dispatch, Action{Kind: OpenBacklink, Backlink: backlink}) })
			row.Children(func() {
				ui.Icon(backlinkGlyph(backlink.Path)).Style(s.Width(rowIconSize), s.Height(rowIconSize), s.NoShrink(true), s.TextColor(appearance.SidebarIconQuiet(t.Dark)))
				ui.Text(label).Style(s.FontSize(rowTextSize), s.FontWeight(450), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("…"), s.NoShrink(true))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if dir := backlinkDir(label, backlink.Path); dir != "" {
					ui.Text(dir).Style(s.FontSize(captionSize), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1))
				} else {
					ui.Spacer()
				}
				if backlink.Count > 1 {
					ui.Text(i18n.VaultBacklinkCountSuffix(backlink.Count)).Style(s.FontSize(captionSize), s.FontWeight(400), s.TextColor(s.Palette.
						TextMuted), s.NoShrink(true), s.SingleLine(true))
				}
			})
		}
	})
}

func renderHiddenFields(model ViewModel, dispatch func(Action)) {
	c := ui.Current()
	t := c.Theme()
	label := i18n.PropertyHidden()
	if model.HiddenOpen {
		label = i18n.PropertyShow()
	}
	count := len(model.HiddenFields) + len(model.SystemFields)
	header := ui.ButtonBase().Key("property-hidden-toggle").Style(s.Width(s.Fill), s.Height(eyebrowRowHeight), s.NoShrink(true), s.Radius(6), s.Padding(0, rowPad), s.Gap(8), s.Align(s.Center)).Label(label)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if header.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		header.Background(appearance.RowHover(s.Palette.SurfaceHover))
	}
	header.OnClick(func() { dispatchAction(dispatch, Action{Kind: ToggleHiddenSection}) })
	header.Children(func() {
		glyph := componenticons.Chevron()
		if model.HiddenOpen {
			glyph = componenticons.ChevronDown()
		}
		ui.Icon(glyph).Style(s.Width(rowIconSize), s.Height(rowIconSize), s.NoShrink(true), s.TextColor(appearance.SidebarIconQuiet(t.Dark)))
		ui.Text(label).Style(s.FontSize(eyebrowTextSize), s.FontWeight(s.Weight(eyebrowWeight)), s.TextColor(appearance.SectionLabel(t.Dark)), s.SingleLine(true), s.Grow(1))
		if count > 0 {
			ui.Text(strconv.Itoa(count)).Style(s.FontSize(captionSize), s.FontWeight(400), s.TextColor(s.Palette.
				TextMuted), s.NoShrink(true))
		}
	})
	if !model.HiddenOpen {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		for _, field := range model.HiddenFields {
			renderField(field, model, dispatch)
		}
		for _, field := range model.SystemFields {
			renderField(field, model, dispatch)
		}
	})
}

func renderAddForm(draft AddDraft, dispatch func(Action)) {
	c := ui.Current()
	t := c.Theme()
	sectionHeader(t, i18n.PropertyAdd(), 0)
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		key, value := draft.Key, draft.Value
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep key in a *ui.Signal and pass it
		ui.TextInput(&key).
			Placeholder(i18n.PropertyName()).Key("property-add-key").Style(s.Width(s.Fill), s.Height(32)).
			Label(i18n.PropertyName())
		kindLabel := fieldKindLabel(draft.Kind)
		kind := ui.ButtonBase().Label(kindLabel).Style(s.Height(28), s.Radius(7), s.Padding(0, 8))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if kind.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			kind.Background(s.Palette.SurfaceHover)
		}
		kind.Menu(func(m *ui.Menu) {
			for _, option := range []doctypes.PropertyKind{doctypes.KindText, doctypes.KindList, doctypes.KindCheckbox, doctypes.KindNumber, doctypes.KindDate} {
				m.Item(fieldKindLabel(option)).OnClick(func() {
					dispatchAction(dispatch, Action{Kind: AddDraftChanged, AddDraft: AddDraft{Key: key, Value: value, Kind: option}})
				})
			}
		})
		kind.Children(func() { ui.Text(kindLabel).Style(s.FontSize(captionSize), s.TextColor(s.Palette.Text)) })
		if draft.Kind == doctypes.KindCheckbox {
			ui.Row().Style(s.Gap(4)).Children(func() {
				propertyButton(i18n.PropertyAddFalse(), func() {
					dispatchAction(dispatch, Action{Kind: AddField, AddDraft: AddDraft{Key: key, Value: "false", Kind: draft.Kind}})
				})
				propertyButton(i18n.PropertyAddTrue(), func() {
					dispatchAction(dispatch, Action{Kind: AddField, AddDraft: AddDraft{Key: key, Value: "true", Kind: draft.Kind}})
				})
			})
		} else {
			placeholder := i18n.PropertyValuePlaceholder()
			if draft.Kind == doctypes.KindList {
				placeholder = i18n.PropertyListValuePlaceholder()
			} else if draft.Kind == doctypes.KindDate {
				placeholder = i18n.PropertyDateValuePlaceholder()
			}
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep value in a *ui.Signal and pass it
			ui.TextInput(&value).
				Placeholder(placeholder).OnSubmit(func() {
				dispatchAction(dispatch, Action{Kind: AddField, AddDraft: AddDraft{Key: key, Value: value, Kind: draft.Kind}})
			}).Key("property-add-value").Style(s.Width(s.Fill), s.Height(32)).
				Label(i18n.PropertyValue())

			ui.Row().Style(s.Gap(4)).Children(func() {
				propertyButton(i18n.CommonAdd(), func() {
					dispatchAction(dispatch, Action{Kind: AddField, AddDraft: AddDraft{Key: key, Value: value, Kind: draft.Kind}})
				})
				propertyButton(i18n.CommonCancel(), func() {
					dispatchAction(dispatch, Action{Kind: CloseAddForm})
				})
			})
		}
		if key != draft.Key || value != draft.Value {
			dispatchAction(dispatch, Action{Kind: AddDraftChanged, AddDraft: AddDraft{Key: key, Value: value, Kind: draft.Kind}})
		}
	})
}

func renderSourceEditor(model ViewModel, dispatch func(Action)) {
	c := ui.Current()
	t := c.Theme()
	draft := model.SourceDraft
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Padding(panelPad), s.Gap(8)).Children(func() {
		ui.Text(i18n.PropertyYAMLDetail()).Style(s.Width(s.Fill), s.FontSize(captionSize), s.TextColor(appearance.SectionLabel(t.Dark)))
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep draft in a *ui.Signal and pass it
		ui.TextArea(&draft).Key("properties-yaml-source").Style(s.Grow(1), s.MinHeight(120), s.Width(s.Fill), s.Font("monospace")).Label(i18n.PropertyYAMLSource())
		if draft != model.SourceDraft {
			dispatchAction(dispatch, Action{Kind: SourceDraftChanged, Value: draft})
		}
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			propertyButton(i18n.PropertyApplySource(), func() {
				dispatchAction(dispatch, Action{Kind: ApplySource, Value: draft})
			})
		})
	})
}

// fieldGlyph is the row's leading mark: the kind of value a reader is looking
// at, from the app's one icon set and at the row ladder's size.
func fieldGlyph(field Field) *ui.SVG {
	if field.Icon != "" {
		if icon, ok := componenticons.Lookup(field.Icon); ok {
			return icon
		}
	}
	switch {
	case field.Key == "type":
		return componenticons.Type()
	case field.Key == "tags":
		return componenticons.Tag()
	case field.Key == "aliases":
		return componenticons.Link()
	case field.Kind == doctypes.KindDate, field.Key == "created_at", field.Key == "updated_at":
		return componenticons.Calendar()
	case field.System && strings.Contains(field.Key, "path"):
		return componenticons.Folder()
	case field.System:
		return componenticons.File()
	default:
		return componenticons.Note()
	}
}

// backlinkGlyph is a backlink's leading mark. The document registry owns the
// classification; a backlink is a file, so no folder case is asked here.
func backlinkGlyph(target string) *ui.SVG {
	switch {
	case doctypes.IsImagePath(target):
		return componenticons.Image()
	case doctypes.IsMarkdownDocumentPath(target):
		return componenticons.Note()
	default:
		return componenticons.File()
	}
}

func backlinkDir(label, target string) string {
	dir := path.Dir(path.Clean(target))
	if dir == "." || dir == "/" || dir == "" || dir == target || label == target {
		return ""
	}
	return dir
}

func fieldDisplay(field Field) string {
	if field.DisplayValue != "" {
		return field.DisplayValue
	}
	return strings.TrimSpace(field.Value)
}

func fieldKindLabel(kind doctypes.PropertyKind) string {
	switch kind {
	case doctypes.KindList:
		return i18n.PropertyTypeList()
	case doctypes.KindCheckbox:
		return i18n.PropertyTypeBoolean()
	case doctypes.KindNumber:
		return i18n.PropertyTypeNumber()
	case doctypes.KindDate:
		return i18n.PropertyTypeDate()
	case doctypes.KindUnknown:
		return i18n.PropertyTypeStructure()
	default:
		return i18n.PropertyTypeText()
	}
}

func dispatchAction(dispatch func(Action), action Action) {
	if dispatch != nil {
		dispatch(action)
	}
}
