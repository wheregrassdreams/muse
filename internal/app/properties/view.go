// Package properties renders caller-projected document properties and turns
// edits into typed actions. Frontmatter parsing, metadata policy, persistence,
// and backlink lookup stay with the caller.
package properties

import (
	"path"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/internal/i18n"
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
	// heading: 10.5 DIP at 650 in theme.Eyebrow.
	eyebrowTextSize float32 = 10.5
	eyebrowWeight   int     = 650
)

func renderPanel(c *ui.Context, handle *state, model ViewModel, dispatch func(Action)) ui.Element {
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
	ui.Column(c).Key("properties-panel").Fill().Children(func() {
		renderHeader(c, model, title, dispatch)
		panelDivider(c, t.Dark)
		if model.Error != "" {
			ui.Text(c, model.Error).FillWidth().Padding(8, panelPad).FontSize(captionSize).
				TextColor(t.Danger).Wrap()
		}
		if model.SourceMode {
			renderSourceEditor(c, model, dispatch)
			return
		}
		body = renderContent(c, model, dispatch)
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

func renderMetadataHeader(c *ui.Context, handle *state, model ViewModel, dispatch func(Action)) {
	if handle != nil {
		model = handle.project(model)
	}
	RenderMetadataLine(c, model, dispatch)
}

// MetadataInk is the quiet ink of the page's metadata line: the type, its
// separators and the backlink count, and the readouts beside them (the image
// page's zoom percentage). It is a text token, not a glyph one.
func MetadataInk(dark bool) ui.Color {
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
func RenderMetadataLine(c *ui.Context, model ViewModel, dispatch func(Action)) {
	t := c.Theme()
	quiet := MetadataInk(t.Dark)
	ui.Row(c).Height(MetadataRowHeight).Shrink(0).FillWidth().Gap(8).AlignItems(ui.Center).ObserveInput(func(event ui.InputEvent) {
		if model.EditingLocation == "summary" && event.Kind == ui.InputKeyDown && event.Key == ui.KeyEscape {
			dispatchAction(dispatch, Action{Kind: CancelEdit, FieldKey: model.EditingKey})
		}
	}).Children(func() {
		if model.DocumentType != "" {
			ui.Text(c, model.DocumentType).FontSize(metadataTextSize).TextColor(quiet)
		}
		separator := func() { ui.Text(c, "·").FontSize(metadataTextSize).TextColor(quiet) }
		if model.BacklinkCount > 0 {
			if model.DocumentType != "" {
				separator()
			}
			b := ui.ButtonBase(c).Height(metadataHitHeight).Padding(0).Label(i18n.PropertyViewBacklinks())
			b.OnClick(func() { dispatchAction(dispatch, Action{Kind: OpenBacklinks}) })
			b.Children(func() {
				ui.Text(c, i18n.PropertyBacklinkCount(model.BacklinkCount)).FontSize(metadataTextSize).TextColor(quiet)
			})
		}
		for i, field := range model.Summary {
			separator()
			if i >= 4 {
				b := ui.ButtonBase(c).Height(metadataHitHeight).Padding(0, 5).Label(i18n.PropertyMoreCount(model.MoreCount))
				b.OnClick(func() { dispatchAction(dispatch, Action{Kind: OpenPanel}) })
				b.Children(func() {
					ui.Text(c, i18n.PropertyMoreCount(model.MoreCount)).FontSize(metadataTextSize).TextColor(quiet)
				})
				break
			}
			field := field
			if field.Editable {
				if model.EditingKey == field.Key && model.EditingLocation == "summary" {
					draft := model.Draft
					input := ui.TextInput(c.Key("property-summary-edit-"+field.Key), &draft).MinWidth(150).MaxWidth(260).
						Placeholder(i18n.PropertyListPlaceholder()).Label(field.Label).AutoFocus().
						OnSubmit(func() { dispatchAction(dispatch, Action{Kind: SaveEdit, FieldKey: field.Key, Value: draft}) })
					_ = input
					if draft != model.Draft {
						dispatchAction(dispatch, Action{Kind: DraftChanged, FieldKey: field.Key, Value: draft})
					}
				} else {
					b := ui.ButtonBase(c).Height(metadataHitHeight).MinWidth(0).MaxWidth(260).Padding(0, 1).Radius(5).Label(i18n.PropertyEditLabel(field.Key))
					if b.Hovered() {
						b.Background(t.SurfaceHover)
					}
					b.OnClick(func() { dispatchAction(dispatch, Action{Kind: BeginEdit, FieldKey: field.Key, Location: "summary"}) })
					b.Children(func() { renderMetadataSummaryValue(c, field) })
				}
			} else {
				renderMetadataSummaryValue(c, field)
			}
		}
	})
}

// renderHeader is the pane's own 44 DIP band: the inspector's identity at the
// sidebar's rank, the type control, and the overflow menu. It is not a card
// header and it keeps the tab strip's band height, so the sheets start level.
func renderHeader(c *ui.Context, model ViewModel, title string, dispatch func(Action)) {
	t := c.Theme()
	ui.Row(c).Key("properties-header").Height(panelHeaderHeight).Shrink(0).
		Padding(0, panelPad).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(13).FontWeight(500).
			TextColor(appearance.SidebarText(t.Dark)).SingleLine().Ellipsis("…").Grow(1)
		if model.SourceMode {
			propertyButton(c, i18n.PropertyBackToProperties(), func() {
				dispatchAction(dispatch, Action{Kind: ReturnToProperties})
			})
		} else if !model.Media {
			typeButton := ui.ButtonBase(c).Height(28).Padding(0, 8).Gap(4).Radius(7).
				Background(t.Surface).Label(i18n.PropertyEditType())
			if typeButton.Hovered() {
				typeButton.Background(t.SurfaceHover)
			}
			typeButton.OnClick(func() { dispatchAction(dispatch, Action{Kind: BeginEdit, FieldKey: "type"}) })
			typeButton.Children(func() {
				ui.Icon(c, componenticons.Type()).Size(rowIconSize, rowIconSize).TextColor(t.TextMuted)
				ui.Text(c, i18n.PropertyEditType()).FontSize(rowTextSize).FontWeight(500).TextColor(t.Text)
			})
		}
		menu := ui.ButtonBase(c).Size(28, 28).Radius(7).Padding(0).
			Label(i18n.PropertyMenu()).Tooltip(i18n.PropertyMenu())
		if menu.Hovered() {
			menu.Background(t.SurfaceHover)
		}
		menu.Menu(func(m *ui.Menu) {
			// A media document has no frontmatter to add to, migrate or edit as
			// YAML. The projection says so; the header does not inspect a path.
			if !model.Media {
				if m.Item(i18n.PropertyAdd()).Chosen() {
					dispatchAction(dispatch, Action{Kind: OpenAddForm})
				}
				if m.Item(i18n.PropertyMigrationPreviewMenu()).Chosen() {
					dispatchAction(dispatch, Action{Kind: OpenMigrationPreview})
				}
				if m.Item(i18n.PropertyYAMLSource()).Chosen() {
					dispatchAction(dispatch, Action{Kind: OpenSource})
				}
				m.Separator()
			}
			if m.Item(i18n.PropertyCloseSidebar()).Chosen() {
				dispatchAction(dispatch, Action{Kind: ClosePanel})
			}
		})
		menu.Children(func() {
			ui.Icon(c, componenticons.More()).Size(16, 16).TextColor(t.TextMuted)
		})
	})
}

func panelDivider(c *ui.Context, dark bool) {
	ui.Row(c).FillWidth().Shrink(0).Padding(0, panelDividerInset).Children(func() {
		ui.Box(c).FillWidth().Height(1).Background(appearance.Divider(dark))
	})
}

func renderContent(c *ui.Context, model ViewModel, dispatch func(Action)) ui.Element {
	t := c.Theme()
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
	panel := scrollui.QuietScroll(c, scroll, indicator).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(panelPadTop, panelPad, panelPadBottom, panelPad).
			Gap(sectionGap).Children(func() {
			empty := len(model.Fields) == 0 && len(model.HiddenFields) == 0 &&
				len(model.SystemFields) == 0 && len(model.Backlinks) == 0 && !model.AddOpen
			if empty {
				message := model.EmptyMessage
				if message == "" {
					message = i18n.PropertyNoValue()
				}
				renderEmpty(c, t, message)
			}
			if len(model.Fields) > 0 {
				// The pane's 44 DIP band already names this group. A second
				// eyebrow here would either repeat "Properties" or read as
				// another property ("Note 5"), so the rows begin under the
				// divider; the named sections below are the ones that need a
				// label of their own.
				ui.Column(c).FillWidth().Gap(0).Children(func() {
					for _, field := range model.Fields {
						renderField(c, field, model, dispatch)
					}
				})
			}
			renderBacklinks(c, model.Backlinks, dispatch)
			if len(model.HiddenFields) > 0 || len(model.SystemFields) > 0 {
				renderHiddenFields(c, model, dispatch)
			}
			if model.AddOpen {
				renderAddForm(c, model.AddDraft, dispatch)
			}
		})
	})
	return edgefade.Attach(panel, scroll, appearance.Paper(t.Dark), edgefade.SmallReach)
}

// sectionHeader is the eyebrow row that names a group: 10.5/650 quiet ink in
// a 28 DIP row, with the group's count in the number rank at the far end.
func sectionHeader(c *ui.Context, t *ui.Theme, label string, count int) {
	ui.Row(c).FillWidth().Shrink(0).Height(eyebrowRowHeight).Padding(0, rowPad).
		AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(eyebrowTextSize).FontWeight(eyebrowWeight).TextColor(appearance.Eyebrow(t.Dark)).
			SingleLine().Ellipsis("…").Grow(1)
		if count > 0 {
			ui.Text(c, strconv.Itoa(count)).FontSize(captionSize).FontWeight(400).
				TextColor(t.TextMuted).Shrink(0)
		}
	})
}

// renderField is one 32 DIP property row: its leading mark, its quiet label,
// its value, and its controls revealed on hover with their space kept.
func renderField(c *ui.Context, field Field, model ViewModel, dispatch func(Action)) {
	t := c.Theme()
	editing := model.EditingKey == field.Key && field.Editable
	row := ui.Row(c).Key("property-row-"+field.Key).FillWidth().Height(rowHeight).Shrink(0).
		Radius(rowRadius).Padding(0, rowPad).Gap(rowGap).AlignItems(ui.Center)
	hovered := row.Hovered()
	if hovered {
		row.Background(appearance.RowHover(t.SurfaceHover))
	}
	row.Children(func() {
		ui.Icon(c, fieldGlyph(field)).Size(rowIconSize, rowIconSize).Shrink(0).
			TextColor(appearance.SidebarIconQuiet(t.Dark))
		ui.Text(c, field.Label).FontSize(rowTextSize).FontWeight(450).
			TextColor(appearance.SidebarTextQuiet(t.Dark)).SingleLine().Ellipsis("…").
			Width(labelColumnWidth).Shrink(0)
		if editing {
			renderEditor(c, field, model.Draft, dispatch)
			return
		}
		if field.Editable {
			value := ui.ButtonBase(c).Key("property-value-" + field.Key).
				Label(field.Label + " " + fieldDisplay(field)).
				Grow(1).MinWidth(0).Height(rowHeight).Padding(0).Justify(ui.Start).Clip()
			value.OnClick(func() { dispatchAction(dispatch, Action{Kind: BeginEdit, FieldKey: field.Key}) })
			value.Children(func() { renderPanelValue(c, field) })
		} else {
			ui.Row(c).Grow(1).MinWidth(0).Height(rowHeight).AlignItems(ui.Center).Clip().
				Children(func() { renderPanelValue(c, field) })
		}
		renderFieldActions(c, field, dispatch, hovered, row.FocusWithin())
	})
}

// renderPanelValue is a property's value at the row's own type rank: tags as
// mode-height chips, an empty value in the quiet ink, everything else on one
// line so the row keeps its 32 DIP height.
func renderPanelValue(c *ui.Context, field Field) {
	t := c.Theme()
	value := fieldDisplay(field)
	if field.Kind == doctypes.KindList && len(field.Tags) > 0 {
		ui.Row(c).Grow(1).MinWidth(0).Gap(4).AlignItems(ui.Center).Children(func() {
			for _, tag := range field.Tags {
				chip := ui.Row(c).Height(chipHeight).Radius(chipRadius).Padding(0, 8).
					AlignItems(ui.Center).Shrink(0).Background(t.Surface)
				chip.Children(func() {
					ui.Text(c, tag).FontSize(captionSize).FontWeight(500).TextColor(t.Text).
						SingleLine()
				})
			}
		})
		return
	}
	if value == "" {
		ui.Text(c, i18n.PropertyNoValue()).FontSize(rowTextSize).FontWeight(400).
			TextColor(t.TextMuted).SingleLine().Ellipsis("…")
		return
	}
	ui.Text(c, value).FontSize(rowTextSize).FontWeight(500).TextColor(t.Text).
		SingleLine().Ellipsis("…")
}

func renderEditor(c *ui.Context, field Field, value string, dispatch func(Action)) {
	t := c.Theme()
	if field.Kind == doctypes.KindCheckbox {
		ui.Row(c).Grow(1).MinWidth(0).Gap(4).AlignItems(ui.Center).Children(func() {
			propertyChip(c, "true", func() {
				dispatchAction(dispatch, Action{Kind: SaveEdit, FieldKey: field.Key, Value: "true"})
			})
			propertyChip(c, "false", func() {
				dispatchAction(dispatch, Action{Kind: SaveEdit, FieldKey: field.Key, Value: "false"})
			})
			rowAction(c, t, componenticons.Close(), i18n.CommonCancel(), false, func() {
				dispatchAction(dispatch, Action{Kind: CancelEdit, FieldKey: field.Key})
			})
		})
		return
	}
	draft := value
	ui.Row(c).Grow(1).MinWidth(0).Gap(4).AlignItems(ui.Center).Children(func() {
		input := ui.TextInput(c.Key("property-edit-"+field.Key), &draft).Grow(1).MinWidth(0).
			Height(28).FontSize(rowTextSize).Padding(0, 4).BorderWidth(0).
			Placeholder(i18n.PropertyListPlaceholder()).Label(field.Label).AutoFocus().
			OnSubmit(func() { dispatchAction(dispatch, Action{Kind: SaveEdit, FieldKey: field.Key, Value: draft}) })
		_ = input
		if draft != value {
			dispatchAction(dispatch, Action{Kind: DraftChanged, FieldKey: field.Key, Value: draft})
		}
		rowAction(c, t, componenticons.Check(), i18n.CommonSave(), false, func() {
			dispatchAction(dispatch, Action{Kind: SaveEdit, FieldKey: field.Key, Value: draft})
		})
		rowAction(c, t, componenticons.Close(), i18n.CommonCancel(), false, func() {
			dispatchAction(dispatch, Action{Kind: CancelEdit, FieldKey: field.Key})
		})
	})
}

// renderFieldActions is the row's trailing cluster. It always occupies its
// width; it only paints and takes input when the row is hovered (or the field
// is being edited), so a value never shifts as the pointer crosses it.
func renderFieldActions(c *ui.Context, field Field, dispatch func(Action), pointerInside, focusInside bool) {
	count := fieldActionCount(field)
	if count == 0 {
		return
	}
	t := c.Theme()
	bandWidth := float32(count)*actionSize + float32(count-1)*4
	band := ui.Row(c).Shrink(0).Width(bandWidth).Height(actionSize).Gap(4).
		AlignItems(ui.Center).Justify(ui.End)
	shown := reveal.Shown(pointerInside, focusInside)
	permanentPin := field.Pinned && field.CanPin
	band.Children(func() {
		if permanentPin {
			// The pin is state, not an affordance: it keeps one quiet mark at
			// the trailing edge whether or not the row is shown. The rest of
			// the cluster still waits for the pointer or focus.
			if rest := fieldActionCount(field) - 1; rest > 0 {
				restBand := ui.Row(c).Shrink(0).Gap(4).AlignItems(ui.Center)
				restBand.Children(func() {
					fieldActionButtons(c, t, field, dispatch, false)
				})
				reveal.Control(restBand, shown)
			}
			pinnedControl(c, t, field, dispatch)
			return
		}
		fieldActionButtons(c, t, field, dispatch, true)
	})
	if !permanentPin {
		reveal.Control(band, shown)
	}
}

// fieldActionButtons adds the row's action buttons in reading order. Pin is
// omitted for a pinned field, whose permanent quiet mark is its own control.
func fieldActionButtons(c *ui.Context, t *ui.Theme, field Field, dispatch func(Action), includePin bool) {
	if includePin && field.CanPin {
		label := i18n.PropertyPin()
		rowAction(c, t, componenticons.Pin(), label, false, func() {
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
		rowAction(c, t, glyph, label, false, func() {
			dispatchAction(dispatch, Action{Kind: ToggleHidden, FieldKey: field.Key})
		})
	}
	if field.CanReorder && field.CanMoveUp {
		rowAction(c, t, componenticons.ArrowUp(), i18n.PropertyMoveUp(), false, func() {
			dispatchAction(dispatch, Action{Kind: MoveFieldUp, FieldKey: field.Key})
		})
	}
	if field.CanReorder && field.CanMoveDown {
		rowAction(c, t, componenticons.ArrowDown(), i18n.PropertyMoveDown(), false, func() {
			dispatchAction(dispatch, Action{Kind: MoveFieldDown, FieldKey: field.Key})
		})
	}
	if field.Removable {
		rowAction(c, t, componenticons.Trash(), i18n.PropertyDelete(), false, func() {
			dispatchAction(dispatch, Action{Kind: DeleteField, FieldKey: field.Key})
		})
	}
}

// pinnedControl is the permanent pin mark: one quiet glyph at the row's
// trailing edge, clickable to unpin, never a badge and never the accent.
func pinnedControl(c *ui.Context, t *ui.Theme, field Field, dispatch func(Action)) {
	pin := ui.ButtonBase(c).Size(actionSize, actionSize).Shrink(0).Padding(0).
		Radius(actionRadius).Label(i18n.PropertyUnpin()).Tooltip(i18n.PropertyUnpin()).
		Cursor(ui.CursorPointer)
	if pin.Hovered() {
		pin.Background(t.SurfaceHover)
	}
	pin.OnClick(func() {
		dispatchAction(dispatch, Action{Kind: TogglePinned, FieldKey: field.Key})
	})
	pin.Children(func() {
		ui.Icon(c, componenticons.Pin()).Size(rowIconSize, rowIconSize).
			TextColor(pinnedMarkInk(t.Dark))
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
func pinnedMarkInk(dark bool) ui.Color {
	return appearance.SidebarIconQuiet(dark)
}

// rowAction is one 24 DIP icon control inside a row: a 14 DIP glyph at the
// quiet rank, a square hover wash, and its words in the tooltip and the
// accessible name (§24c).
func rowAction(c *ui.Context, t *ui.Theme, glyph *ui.SVG, label string, active bool, fn func()) {
	b := ui.ButtonBase(c).Size(actionSize, actionSize).Shrink(0).Padding(0).
		Radius(actionRadius).Label(label).Tooltip(label)
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.OnClick(fn)
	b.Children(func() {
		ink := appearance.SidebarIconQuiet(t.Dark)
		if active {
			ink = t.Accent
		}
		ui.Icon(c, glyph).Size(rowIconSize, rowIconSize).TextColor(ink)
	})
}

// propertyChip is a short scene verb as a control: 22 DIP high, the mode
// chip's corner and type, with the quiet hover wash.
func propertyChip(c *ui.Context, label string, fn func()) {
	t := c.Theme()
	b := ui.ButtonBase(c).Height(chipHeight).Shrink(0).Radius(chipRadius).Padding(0, 8).
		Background(t.Surface).Label(label)
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.OnClick(fn)
	b.Children(func() {
		ui.Text(c, label).FontSize(captionSize).FontWeight(500).TextColor(t.Text).SingleLine()
	})
}

// propertyButton is a text-only control for a scene verb (§24c): 28 DIP high
// at the control radius, never a card and never an input's twin.
func propertyButton(c *ui.Context, label string, fn func()) {
	b := ui.ButtonBase(c).Height(28).Padding(0, 8).Radius(7).Label(label).OnClick(fn)
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(rowTextSize).FontWeight(500).TextColor(c.Theme().Text).SingleLine()
	})
}

func renderFieldValueSized(c *ui.Context, field Field, fontSize float32, valueColor ui.Color) {
	t := c.Theme()
	value := fieldDisplay(field)
	if field.Kind == doctypes.KindList && len(field.Tags) > 0 {
		ui.Row(c).FillWidth().MinWidth(0).Gap(5).Wrap().Children(func() {
			for _, tag := range field.Tags {
				ui.Text(c, tag).Key("property-tag-"+field.Key+"-"+tag).MaxWidth(150).
					FontSize(fontSize).TextColor(valueColor).Padding(5, 9).Radius(16).Background(t.SurfaceHover).SingleLine().Ellipsis("…")
			}
		})
		return
	}
	if value == "" {
		value = i18n.PropertyNoValue()
	}
	ui.Text(c, value).FillWidth().FontSize(fontSize).TextColor(valueColor).Wrap()
}

func renderMetadataSummaryValue(c *ui.Context, field Field) {
	renderFieldValueSized(c, field, metadataTextSize, editorMutedColor(c.Theme().Dark))
}

func editorMutedColor(dark bool) ui.Color {
	muted := appearance.EditorColors(dark).Muted
	return ui.RGBA(muted.R, muted.G, muted.B, float32(muted.A)/255)
}

// renderEmpty is the panel's empty state: the app's 20 DIP glyph and two
// quiet lines, not a card that exists only to hold a sentence.
func renderEmpty(c *ui.Context, t *ui.Theme, message string) {
	ui.Column(c).FillWidth().MinHeight(160).AlignItems(ui.Center).Justify(ui.Center).
		Gap(6).Padding(24).Children(func() {
		ui.Icon(c, componenticons.Note()).Size(20, 20).TextColor(appearance.Eyebrow(t.Dark))
		ui.Text(c, message).FontSize(13).FontWeight(600).TextColor(t.TextMuted).
			TextAlign(ui.Center).Wrap()
		ui.Text(c, i18n.PropertyNoValue()).FontSize(captionSize).
			TextColor(appearance.Eyebrow(t.Dark)).TextAlign(ui.Center).Wrap()
	})
}

// renderBacklinks is the Linked Notes section: an eyebrow with the count and
// a list of 32 DIP rows (mark, name, folder, count), never a second card.
func renderBacklinks(c *ui.Context, backlinks []Backlink, dispatch func(Action)) {
	t := c.Theme()
	sectionHeader(c, t, i18n.VaultBacklinksTitle(), len(backlinks))
	if len(backlinks) == 0 {
		ui.Row(c).FillWidth().Height(rowHeight).Padding(0, rowPad).Gap(rowGap).
			AlignItems(ui.Center).Children(func() {
			ui.Icon(c, componenticons.Link()).Size(rowIconSize, rowIconSize).Shrink(0).
				TextColor(appearance.SidebarIconQuiet(t.Dark))
			ui.Text(c, i18n.PropertyNoValue()).FontSize(rowTextSize).FontWeight(400).
				TextColor(t.TextMuted).SingleLine()
		})
		return
	}
	ui.Column(c).Key("property-backlinks").FillWidth().Gap(0).Children(func() {
		for _, backlink := range backlinks {
			backlink := backlink
			label := backlink.Label
			if label == "" {
				label = path.Base(backlink.Path)
			}
			row := ui.ButtonBase(c).Key("property-backlink-"+backlink.Path).FillWidth().
				Height(rowHeight).Shrink(0).Radius(rowRadius).Padding(0, rowPad).
				Gap(rowGap).AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Label(i18n.CorePropertyBacklinkLabel(backlink.Path))
			if row.Hovered() {
				row.Background(appearance.RowHover(t.SurfaceHover))
			}
			row.OnClick(func() { dispatchAction(dispatch, Action{Kind: OpenBacklink, Backlink: backlink}) })
			row.Children(func() {
				ui.Icon(c, backlinkGlyph(backlink.Path)).Size(rowIconSize, rowIconSize).Shrink(0).
					TextColor(appearance.SidebarIconQuiet(t.Dark))
				ui.Text(c, label).FontSize(rowTextSize).FontWeight(450).TextColor(t.Text).
					SingleLine().Ellipsis("…").Shrink(0)
				if dir := backlinkDir(label, backlink.Path); dir != "" {
					ui.Text(c, dir).FontSize(captionSize).TextColor(t.TextMuted).
						SingleLine().Ellipsis("…").Grow(1)
				} else {
					ui.Spacer(c)
				}
				if backlink.Count > 1 {
					ui.Text(c, i18n.VaultBacklinkCountSuffix(backlink.Count)).FontSize(captionSize).
						FontWeight(400).TextColor(t.TextMuted).Shrink(0).SingleLine()
				}
			})
		}
	})
}

func renderHiddenFields(c *ui.Context, model ViewModel, dispatch func(Action)) {
	t := c.Theme()
	label := i18n.PropertyHidden()
	if model.HiddenOpen {
		label = i18n.PropertyShow()
	}
	count := len(model.HiddenFields) + len(model.SystemFields)
	header := ui.ButtonBase(c).Key("property-hidden-toggle").FillWidth().Height(eyebrowRowHeight).
		Shrink(0).Radius(6).Padding(0, rowPad).Gap(8).AlignItems(ui.Center).Label(label)
	if header.Hovered() {
		header.Background(appearance.RowHover(t.SurfaceHover))
	}
	header.OnClick(func() { dispatchAction(dispatch, Action{Kind: ToggleHiddenSection}) })
	header.Children(func() {
		glyph := componenticons.Chevron()
		if model.HiddenOpen {
			glyph = componenticons.ChevronDown()
		}
		ui.Icon(c, glyph).Size(rowIconSize, rowIconSize).Shrink(0).
			TextColor(appearance.SidebarIconQuiet(t.Dark))
		ui.Text(c, label).FontSize(eyebrowTextSize).FontWeight(eyebrowWeight).TextColor(appearance.Eyebrow(t.Dark)).
			SingleLine().Grow(1)
		if count > 0 {
			ui.Text(c, strconv.Itoa(count)).FontSize(captionSize).FontWeight(400).
				TextColor(t.TextMuted).Shrink(0)
		}
	})
	if !model.HiddenOpen {
		return
	}
	ui.Column(c).FillWidth().Gap(0).Children(func() {
		for _, field := range model.HiddenFields {
			renderField(c, field, model, dispatch)
		}
		for _, field := range model.SystemFields {
			renderField(c, field, model, dispatch)
		}
	})
}

func renderAddForm(c *ui.Context, draft AddDraft, dispatch func(Action)) {
	t := c.Theme()
	sectionHeader(c, t, i18n.PropertyAdd(), 0)
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		key, value := draft.Key, draft.Value
		ui.TextInput(c.Key("property-add-key"), &key).FillWidth().Height(32).
			Placeholder(i18n.PropertyName()).Label(i18n.PropertyName())
		kindLabel := fieldKindLabel(draft.Kind)
		kind := ui.ButtonBase(c).Label(kindLabel).Height(28).Radius(7).Padding(0, 8)
		if kind.Hovered() {
			kind.Background(t.SurfaceHover)
		}
		kind.Menu(func(m *ui.Menu) {
			for _, option := range []doctypes.PropertyKind{doctypes.KindText, doctypes.KindList, doctypes.KindCheckbox, doctypes.KindNumber, doctypes.KindDate} {
				if m.Item(fieldKindLabel(option)).Chosen() {
					dispatchAction(dispatch, Action{Kind: AddDraftChanged, AddDraft: AddDraft{Key: key, Value: value, Kind: option}})
				}
			}
		})
		kind.Children(func() { ui.Text(c, kindLabel).FontSize(captionSize).TextColor(t.Text) })
		if draft.Kind == doctypes.KindCheckbox {
			ui.Row(c).Gap(4).Children(func() {
				propertyButton(c, i18n.PropertyAddFalse(), func() {
					dispatchAction(dispatch, Action{Kind: AddField, AddDraft: AddDraft{Key: key, Value: "false", Kind: draft.Kind}})
				})
				propertyButton(c, i18n.PropertyAddTrue(), func() {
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
			ui.TextInput(c.Key("property-add-value"), &value).FillWidth().Height(32).
				Placeholder(placeholder).Label(i18n.PropertyValue()).OnSubmit(func() {
				dispatchAction(dispatch, Action{Kind: AddField, AddDraft: AddDraft{Key: key, Value: value, Kind: draft.Kind}})
			})
			ui.Row(c).Gap(4).Children(func() {
				propertyButton(c, i18n.CommonAdd(), func() {
					dispatchAction(dispatch, Action{Kind: AddField, AddDraft: AddDraft{Key: key, Value: value, Kind: draft.Kind}})
				})
				propertyButton(c, i18n.CommonCancel(), func() {
					dispatchAction(dispatch, Action{Kind: CloseAddForm})
				})
			})
		}
		if key != draft.Key || value != draft.Value {
			dispatchAction(dispatch, Action{Kind: AddDraftChanged, AddDraft: AddDraft{Key: key, Value: value, Kind: draft.Kind}})
		}
	})
}

func renderSourceEditor(c *ui.Context, model ViewModel, dispatch func(Action)) {
	t := c.Theme()
	draft := model.SourceDraft
	ui.Column(c).Fill().MinHeight(0).Padding(panelPad).Gap(8).Children(func() {
		ui.Text(c, i18n.PropertyYAMLDetail()).FillWidth().FontSize(captionSize).
			TextColor(appearance.Eyebrow(t.Dark))
		ui.TextArea(c.Key("properties-yaml-source"), &draft).Grow(1).MinHeight(120).FillWidth().
			Font("monospace").Label(i18n.PropertyYAMLSource())
		if draft != model.SourceDraft {
			dispatchAction(dispatch, Action{Kind: SourceDraftChanged, Value: draft})
		}
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			propertyButton(c, i18n.PropertyApplySource(), func() {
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
