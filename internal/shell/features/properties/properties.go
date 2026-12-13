// Package properties renders caller-projected document properties and turns
// edits into typed actions. Frontmatter parsing, metadata policy, persistence,
// and backlink lookup stay with the caller.
package properties

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/config"
	"github.com/wheregrassdreams/tarn/document"
	notedate "github.com/wheregrassdreams/tarn/document/date"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll/wheelscope"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// ---- display: authored values to display strings ----

// displayPropertyValue formats a presentable value derived from a property.
// The authored spelling is kept for text, date, and list values; type and
// status get their localized labels, and a structure keeps the source-only
// marker because it has no lossless flat representation.
func displayPropertyValue(property document.Property) string {
	if property.IsStructure() {
		return i18n.PropertyStructureSourceOnly()
	}
	value := strings.TrimSpace(displayPropertyText(property))
	switch document.CanonicalPropertyKey(property.Key) {
	case "type":
		if strings.EqualFold(value, "note") {
			return i18n.PropertyDefaultNoteType()
		}
	case "status":
		switch strings.ToLower(value) {
		case "draft":
			return i18n.PropertyStatusDraft()
		case "done":
			return i18n.PropertyStatusDone()
		case "in_progress":
			return i18n.PropertyStatusInProgress()
		}
	}
	if property.Kind == document.KindDate || isDateProperty(property.Key) {
		return formatDateValue(value)
	}
	return value
}

// isDateProperty reports the semantic keys whose values are dates and are
// rendered with the shared date formatter.
func isDateProperty(key string) bool {
	switch document.CanonicalPropertyKey(key) {
	case "date", "created_at", "updated_at", "last_opened":
		return true
	default:
		return false
	}
}

// formatDateValue renders a date or date-time literal with the shared date
// format. An unparsable value is returned trimmed, unchanged.
func formatDateValue(value string) string {
	parsed, precision, err := notedate.Parse(value)
	if err != nil {
		return strings.TrimSpace(value)
	}
	if precision == notedate.Date {
		year, month, day := parsed.Date()
		return i18n.PropertyDate(time.Date(year, month, day, 0, 0, 0, 0, time.Local))
	}
	return i18n.PropertyDateTime(parsed.In(time.Local))
}

// displayPropertyText returns the authored text the display layer formats.
// Lists keep their joined spelling, matching the parsed field's Value.
func displayPropertyText(property document.Property) string {
	if property.Kind == document.KindList || (property.Kind == document.KindSelect && len(property.List) > 0) {
		return strings.Join(property.List, ", ")
	}
	if property.Kind == document.KindNumber || property.Kind == document.KindCheckbox {
		if strings.TrimSpace(property.Text) != "" {
			return property.Text
		}
		return property.DisplayValue()
	}
	return property.Text
}

// ---- state: transient inspector and editing state ----

// state owns transient inspector presentation and editing state. The host
// supplies document projections and performs metadata operations.
//
// The drafts are signals: the retained view makes each field once, and typing
// must update what the field shows and what Save reads without rebuilding it.
type state struct {
	open         bool
	scroll       *ui.ScrollState
	indicator    scrollbar.Indicator
	editingKey   string
	draft        *ui.Signal[string]
	editLocation string
	addOpen      bool
	addDraft     AddDraft
	addKey       *ui.Signal[string]
	addValue     *ui.Signal[string]
	addKind      *ui.Signal[doctypes.PropertyKind]
	hiddenOpen   bool
	sourceMode   bool
	sourceDraft  *ui.Signal[string]
	errorMessage string
	// revision changes when the panel's structure does (an edit, the add
	// form, the source view): the retained panel is made again from it.
	revision        *ui.Signal[uint64]
	preferencesPath string
	preferences     map[string]FieldPreference
}

// ensure makes a zero state usable, as NewController makes one.
func (s *state) ensure() {
	if s.draft == nil {
		s.draft = ui.NewSignal("")
	}
	if s.addKey == nil {
		s.addKey = ui.NewSignal("")
	}
	if s.addValue == nil {
		s.addValue = ui.NewSignal("")
	}
	if s.addKind == nil {
		s.addKind = ui.NewSignal(doctypes.KindUnknown)
	}
	if s.sourceDraft == nil {
		s.sourceDraft = ui.NewSignal("")
	}
	if s.scroll == nil {
		s.scroll = ui.NewScrollState()
	}
	if s.revision == nil {
		s.revision = ui.NewSignal(uint64(0))
	}
}

// bump tells the retained panel that its structure changed.
func (s *state) bump() {
	if s != nil && s.revision != nil {
		s.revision.Set(s.revision.Peek() + 1)
	}
}

func (s *state) IsOpen() bool       { return s.open }
func (s *state) Open()              { s.open = true; s.sourceMode = false; s.errorMessage = "" }
func (s *state) Close()             { s.open = false }
func (s *state) IsSourceMode() bool { return s.sourceMode }
func (s *state) EditingKey() string { return s.editingKey }
func (s *state) AddDraft() AddDraft {
	s.ensure()
	draft := s.addDraft
	draft.Key, draft.Value, draft.Kind = s.addKey.Peek(), s.addValue.Peek(), s.addKind.Peek()
	return draft
}
func (s *state) HasTransientUI() bool {
	return s.editingKey != "" || s.sourceMode || s.hiddenOpen || s.addOpen
}

func (s *state) BeginEdit(key, location, draft string) {
	s.ensure()
	s.editingKey, s.editLocation = key, location
	s.draft.Set(draft)
	s.bump()
}

func (s *state) CancelEdit() {
	s.ensure()
	s.editingKey, s.editLocation = "", ""
	s.draft.Set("")
	s.bump()
}
func (s *state) SetError(message string) { s.errorMessage = message }
func (s *state) Error() string {
	if s == nil {
		return ""
	}
	return s.errorMessage
}
func (s *state) OpenSource(draft string) {
	s.ensure()
	s.sourceMode = true
	s.sourceDraft.Set(draft)
	s.bump()
}
func (s *state) ReturnToProperties() { s.sourceMode = false; s.bump() }

func (s *state) Apply(action Action) {
	s.ensure()
	switch action.Kind {
	case DraftChanged:
		s.draft.Set(action.Value)
	case CancelEdit:
		s.CancelEdit()
	case OpenAddForm:
		s.addOpen = true
		// A new row starts as text. KindUnknown is the document model's zero
		// value and means a read-only structure, which the add menu never
		// offers, so the draft has to opt into text explicitly.
		if s.addDraft.Kind == doctypes.KindUnknown {
			s.addDraft.Kind = doctypes.KindText
			s.addKind.Set(doctypes.KindText)
		}
	case CloseAddForm:
		s.addOpen = false
	case AddDraftChanged:
		s.setAddDraft(action.AddDraft)
	case AddField:
		s.setAddDraft(action.AddDraft)
	case TogglePinned:
		preference := s.Preference(action.FieldKey)
		preference.Pinned = !preference.Pinned
		s.SetPreference(action.FieldKey, preference)
	case ToggleHidden:
		preference := s.Preference(action.FieldKey)
		preference.Hidden = !preference.Hidden
		s.SetPreference(action.FieldKey, preference)
	case ToggleHiddenSection:
		s.hiddenOpen = !s.hiddenOpen
	case ReturnToProperties:
		s.sourceMode = false
	case SourceDraftChanged:
		s.sourceDraft.Set(action.Value)
	case ClosePanel:
		s.Close()
	}
	// A draft's change is what the field's own signal carries; every other
	// action can change what the panel shows.
	if action.Kind != DraftChanged && action.Kind != AddDraftChanged && action.Kind != SourceDraftChanged {
		s.bump()
	}
}

func (s *state) ClearAddedField() {
	s.ensure()
	defer s.bump()
	s.addDraft = AddDraft{}
	s.addKey.Set("")
	s.addValue.Set("")
	s.addKind.Set(doctypes.KindUnknown)
	s.addOpen = false
	s.errorMessage = ""
}

func (s *state) setAddDraft(draft AddDraft) {
	s.ensure()
	s.addDraft = draft
	s.addKey.Set(draft.Key)
	s.addValue.Set(draft.Value)
	s.addKind.Set(draft.Kind)
}
func (s *state) ClearEdit()  { s.CancelEdit(); s.errorMessage = "" }
func (s *state) ClearError() { s.errorMessage = "" }

func (s *state) PreferencesPath() string {
	if s == nil {
		return ""
	}
	return s.preferencesPath
}

func (s *state) SetPreferences(path string, preferences map[string]FieldPreference) {
	if s == nil {
		return
	}
	s.preferencesPath = path
	s.preferences = clonePreferences(preferences)
}

func (s *state) Preferences() map[string]FieldPreference {
	if s == nil {
		return nil
	}
	return clonePreferences(s.preferences)
}

func (s *state) Preference(key string) FieldPreference {
	if s == nil {
		return FieldPreference{}
	}
	return s.preferences[key]
}

func (s *state) SetPreference(key string, preference FieldPreference) {
	if s == nil || key == "" {
		return
	}
	if s.preferences == nil {
		s.preferences = make(map[string]FieldPreference)
	}
	s.preferences[key] = preference
}

// MoveField reorders a display field within its current pinned/hidden group.
// Field editability and ordering semantics are supplied by the projection.
// moveToFront gives key the first explicit display order, making room by
// shifting the orders already taken.
func (s *state) moveToFront(key string) bool {
	if s == nil || key == "" {
		return false
	}
	if s.preferences == nil {
		s.preferences = make(map[string]FieldPreference)
	}
	lowest := 0
	for _, preference := range s.preferences {
		if preference.Order > 0 && (lowest == 0 || preference.Order < lowest) {
			lowest = preference.Order
		}
	}
	if lowest == 1 {
		for field, preference := range s.preferences {
			if preference.Order > 0 {
				preference.Order++
				s.preferences[field] = preference
			}
		}
	}
	preference := s.preferences[key]
	preference.Order = 1
	s.preferences[key] = preference
	return true
}

func (s *state) MoveField(key string, delta int, fields []Field) bool {
	if s == nil || key == "" || delta == 0 {
		return false
	}
	index := -1
	for i, field := range fields {
		if field.Key == key {
			index = i
			if !field.CanReorder {
				return false
			}
			break
		}
	}
	target := index + delta
	if index < 0 || target < 0 || target >= len(fields) {
		return false
	}
	if fields[index].Pinned != fields[target].Pinned || fields[index].Hidden != fields[target].Hidden {
		return false
	}
	if !fields[target].CanReorder {
		// A fixed field (a core key or a system fact) cannot swap places, but
		// the field below it can still move above it by taking the next display
		// order. Moving down past a fixed field has no such representation.
		return delta < 0 && s.moveToFront(key)
	}
	ordered := append([]Field(nil), fields...)
	ordered[index], ordered[target] = ordered[target], ordered[index]
	if s.preferences == nil {
		s.preferences = make(map[string]FieldPreference)
	}
	movedPinned, movedHidden := fields[index].Pinned, fields[index].Hidden
	for i, field := range ordered {
		preference := s.preferences[field.Key]
		if field.Pinned == movedPinned && field.Hidden == movedHidden {
			preference.Order = i + 1
			s.preferences[field.Key] = preference
		}
	}
	return true
}

func clonePreferences(source map[string]FieldPreference) map[string]FieldPreference {
	if len(source) == 0 {
		return nil
	}
	clone := make(map[string]FieldPreference, len(source))
	for key, preference := range source {
		clone[key] = preference
	}
	return clone
}

func (s *state) project(model ViewModel) ViewModel {
	s.ensure()
	model.EditingKey = s.editingKey
	model.EditingLocation = s.editLocation
	model.Draft = s.draft.Peek()
	model.AddOpen = s.addOpen
	model.AddDraft = s.AddDraft()
	model.HiddenOpen = s.hiddenOpen
	model.SourceMode = s.sourceMode
	model.SourceDraft = s.sourceDraft.Peek()
	model.draftSignal = s.draft
	model.addKeySignal, model.addValueSignal, model.addKindSignal = s.addKey, s.addValue, s.addKind
	model.sourceDraftSignal = s.sourceDraft
	if s.errorMessage != "" {
		model.Error = s.errorMessage
	}
	model.Scroll = ScrollPort{state: s.scroll, Indicator: &s.indicator}
	return model
}

// ---- projection: document snapshots to view models ----

// DocumentKind is what a projection describes. The panel renders the model it
// receives; the host picks the projector from the registered document type, so
// the view never branches on a path or an extension.
type DocumentKind uint8

const (
	NoDocument DocumentKind = iota
	NoteDocument
	MediaDocument
)

// FieldPreference is the presentation-relevant subset of persisted property
// preferences. The host loads and saves the complete preference record.
type FieldPreference struct {
	Pinned bool
	Hidden bool
	Order  int
}

// SystemProperty is a host-collected system value. The panel supplies its
// localized label and turns it into a display field.
type SystemProperty struct {
	Key, Value string
}

const (
	SystemPropertyFileName  = "file-name"
	SystemPropertyPath      = "path"
	SystemPropertyWordCount = "word-count"
	SystemPropertyCreatedAt = "created-at"
	SystemPropertyFileSize  = "file-size"
	SystemPropertyUpdatedAt = "updated-at"
)

// BacklinkSource is a host-collected reverse-link result. Label formatting is
// presentation policy and is applied by ProjectViewModel.
type BacklinkSource struct {
	Path   string
	Offset int
	Count  int
}

// ProjectionInput contains the document projection and system snapshots
// needed to build a complete properties-panel view model. It performs no I/O
// and does not retain caller-owned mutable state.
type ProjectionInput struct {
	Title        string
	Error        string
	DocumentType string
	Projection   PropertyProjection
	Preferences  map[string]FieldPreference
	System       []SystemProperty
	LastOpened   string
	Backlinks    []BacklinkSource
}

// ProjectViewModel converts a domain projection into display-ready panel
// fields. Property parsing and grouping policy remain owned by the document
// package; this package owns labels, value formatting, field capabilities,
// summary sizing, and the final presentation shape.
func ProjectViewModel(input ProjectionInput) ViewModel {
	model := ViewModel{Title: input.Title, Error: input.Error, DocumentType: input.DocumentType}
	if input.Error != "" {
		return model
	}

	moveUp, moveDown := moveCapabilities(input.Projection.Ordered, input.Preferences)
	for _, field := range input.Projection.Visible {
		model.Fields = append(model.Fields, projectField(field, input.Preferences[field.Key]))
	}
	for _, field := range input.Projection.Hidden {
		model.HiddenFields = append(model.HiddenFields, projectField(field, input.Preferences[field.Key]))
	}
	for i := range model.Fields {
		field := &model.Fields[i]
		if field.CanReorder {
			field.CanMoveUp, field.CanMoveDown = moveUp[field.Key], moveDown[field.Key]
		}
	}
	for i := range model.HiddenFields {
		field := &model.HiddenFields[i]
		if field.CanReorder {
			field.CanMoveUp, field.CanMoveDown = moveUp[field.Key], moveDown[field.Key]
		}
	}
	for i, field := range input.Projection.Summary {
		if i >= 5 {
			break
		}
		model.Summary = append(model.Summary, projectField(field, input.Preferences[field.Key]))
	}
	if len(input.Projection.Summary) > 4 {
		model.MoreCount = len(input.Projection.Summary) - 4
	}
	for _, system := range input.System {
		if system.Key == SystemPropertyCreatedAt || system.Key == SystemPropertyUpdatedAt {
			continue
		}
		model.SystemFields = append(model.SystemFields, Field{
			Key: "system-" + system.Key, Label: systemPropertyLabel(system.Key),
			Value: system.Value, DisplayValue: system.Value, Kind: doctypes.KindText, System: true,
		})
	}
	if input.LastOpened != "" {
		model.HiddenFields = append(model.HiddenFields, Field{
			Key: "system-last-opened", Label: i18n.PropertyLastOpenedDate(), Value: input.LastOpened,
			DisplayValue: input.LastOpened, Kind: doctypes.KindDate, System: true,
		})
	}
	for _, source := range input.Backlinks {
		model.Backlinks = append(model.Backlinks, Backlink{
			Path: source.Path, Label: backlinkLabel(source.Path), Offset: source.Offset, Count: source.Count,
		})
	}
	model.BacklinkCount = len(model.Backlinks)
	return model
}

// MediaFacts are the file facts a media document shows instead of frontmatter.
// Collection stays with the host; the projector owns labels, value formatting
// and row order.
type MediaFacts struct {
	Path          string
	Width, Height int
	Format        string
	Size          int64
	CreatedAt     time.Time
	ModifiedAt    time.Time
}

// MediaProjectionInput is a complete media projection: the document facts and
// its backlinks. A picture has no authored properties, so there is no
// Projection, no YAML source and no hidden field set.
type MediaProjectionInput struct {
	Title        string
	DocumentType string
	Facts        MediaFacts
	Backlinks    []BacklinkSource
}

// ProjectMediaViewModel builds the panel's media model. Every row is
// read-only: there is no frontmatter to reorder, pin or hide. The rows are the
// same 32 DIP row language as a note's, with the registered mark carried per
// field so the view never picks an icon from the document kind.
func ProjectMediaViewModel(input MediaProjectionInput) ViewModel {
	model := ViewModel{
		Title:        input.Title,
		DocumentType: input.DocumentType,
		Media:        true,
	}
	add := func(key, label, value, icon string, kind doctypes.PropertyKind) {
		if strings.TrimSpace(value) == "" {
			return
		}
		model.Fields = append(model.Fields, Field{
			Key: key, Label: label, Value: value, DisplayValue: value,
			Kind: kind, Icon: icon, System: true,
		})
	}
	facts := input.Facts
	add("media-name", i18n.PropertyFileName(), filepath.Base(facts.Path), "file-text", doctypes.KindText)
	if facts.Width > 0 && facts.Height > 0 {
		add("media-dimensions", i18n.PropertyDimensions(),
			fmt.Sprintf("%d × %d", facts.Width, facts.Height), "image", doctypes.KindText)
	}
	add("media-format", i18n.PropertyFormat(), strings.ToUpper(facts.Format), "file", doctypes.KindText)
	if facts.Size > 0 {
		add("media-size", i18n.PropertyFileSize(), formatSize(facts.Size), "file", doctypes.KindText)
	}
	if !facts.CreatedAt.IsZero() {
		add("media-created", i18n.PropertyCreationDate(),
			i18n.PropertyDateTime(facts.CreatedAt.Local()), "calendar", doctypes.KindDate)
	}
	add("media-path", i18n.PropertyPath(), facts.Path, "folder", doctypes.KindText)
	for _, source := range input.Backlinks {
		model.Backlinks = append(model.Backlinks, Backlink{
			Path: source.Path, Label: backlinkLabel(source.Path), Offset: source.Offset, Count: source.Count,
		})
	}
	model.BacklinkCount = len(model.Backlinks)
	return model
}

func projectField(property document.Property, preference FieldPreference) Field {
	caps := property.Caps(nil)
	projected := Field{
		Key: property.Key, Label: propertyLabel(property.Key), Value: authoredValue(property),
		DisplayValue: displayPropertyValue(property), Kind: property.Kind,
		Editable: caps.Edit, Removable: caps.Remove,
		Pinned: preference.Pinned, Hidden: preference.Hidden,
		CanPin: caps.Pin, CanHide: caps.Hide,
		CanReorder: caps.Reorder,
	}
	if property.Kind == document.KindList {
		projected.Tags = append(projected.Tags, property.List...)
	}
	return projected
}

// authoredValue keeps the value the author wrote rather than its localized
// display form: a list is joined for the single-line row, and a numeric or
// boolean scalar keeps its authored spelling when the source carried one.
func authoredValue(property document.Property) string {
	switch property.Kind {
	case document.KindList:
		return strings.Join(property.List, ", ")
	case document.KindNumber, document.KindCheckbox:
		if strings.TrimSpace(property.Text) != "" {
			return property.Text
		}
		return property.DisplayValue()
	default:
		return property.Text
	}
}

func moveCapabilities(fields []document.Property, preferences map[string]FieldPreference) (map[string]bool, map[string]bool) {
	moveUp := make(map[string]bool, len(fields))
	moveDown := make(map[string]bool, len(fields))
	for i, field := range fields {
		if i > 0 && preferences[fields[i-1].Key].Pinned == preferences[field.Key].Pinned {
			moveUp[field.Key] = true
		}
		if i+1 < len(fields) && preferences[fields[i+1].Key].Pinned == preferences[field.Key].Pinned {
			moveDown[field.Key] = true
		}
	}
	return moveUp, moveDown
}

func propertyLabel(key string) string {
	switch document.CanonicalPropertyKey(key) {
	case "type":
		return i18n.PropertyTypeFieldLabel()
	case "tags":
		return i18n.PropertyTagsFieldLabel()
	case "created_at":
		return i18n.PropertyCreationDate()
	case "updated_at":
		return i18n.PropertyModifiedDate()
	case "last_opened":
		return i18n.PropertyLastOpenedDate()
	case "status":
		return i18n.PropertyStatusFieldLabel()
	case "aliases":
		return i18n.PropertyAliasesFieldLabel()
	case "date":
		return i18n.PropertyDateFieldLabel()
	default:
		return key
	}
}

func systemPropertyLabel(key string) string {
	switch key {
	case SystemPropertyFileName:
		return i18n.PropertyFileName()
	case SystemPropertyPath:
		return i18n.PropertyPath()
	case SystemPropertyWordCount:
		return i18n.PropertyWordCountLabel()
	case SystemPropertyCreatedAt:
		return i18n.PropertyCreationDate()
	case SystemPropertyFileSize:
		return i18n.PropertyFileSize()
	case SystemPropertyUpdatedAt:
		return i18n.PropertyModifiedDate()
	default:
		return key
	}
}

func backlinkLabel(source string) string {
	return strings.TrimSuffix(filepath.Base(source), filepath.Ext(source))
}

// ---- host: ports, workflows, and rendering entry points ----

// MetadataRowHeight is the compact metadata row above the document: 13 DIP
// quiet text in a 24 DIP row. Its controls keep a larger hit area than the
// row itself, so they stay clickable without adding whitespace.
const MetadataRowHeight = 24

var ErrUnavailable = errors.New("properties: host capability is unavailable")

// PreferenceStore persists only per-field presentation preferences. It does
// not read or write frontmatter.
type PreferenceStore interface {
	Load(path string) (map[string]FieldPreference, error)
	Save(path string, preferences map[string]FieldPreference) error
}

// Projection is a host-provided snapshot prepared from document property and
// application/document APIs. The properties feature only presents it. Kind is
// which projector produced the model; the view never re-derives it.
type Projection struct {
	Model            ViewModel
	YAMLSource       string
	Markdown         bool
	Kind             DocumentKind
	FrontmatterValid bool
}

type ProjectionPort func(preferences map[string]FieldPreference) Projection

type WorkflowKind uint8

const (
	SetValue WorkflowKind = iota + 1
	AddValue
	DeleteValue
	ReplaceSource
	NavigateBacklink
	NavigateBacklinks
	OpenInspector
	OpenMigration
)

// WorkflowRequest is the narrow set of document/application operations the
// inspector can request. Presentation-only actions never cross this port.
type WorkflowRequest struct {
	Kind     WorkflowKind
	FieldKey string
	Value    string
	Add      AddDraft
	Backlink Backlink
}

type ActionPort func(WorkflowRequest) error

// Ports provide the active document projection, UI preference persistence,
// and typed workflow routing. None expose application or editor objects.
type Ports struct {
	CurrentPath func() string
	Project     ProjectionPort
	Preferences PreferenceStore
	Route       ActionPort
	Invalidate  func()
}

// Controller owns inspector drafts, source-mode and per-field display preferences.
// Frontmatter parsing, inspection and metadata workflows are supplied by its
// ports as snapshots and typed action outcomes.
type Controller struct {
	state *state
	ports Ports
}

func NewController(ports Ports) *Controller { return &Controller{state: &state{}, ports: ports} }

func (h *Controller) IsOpen() bool { return h != nil && h.state != nil && h.state.IsOpen() }
func (h *Controller) IsSourceMode() bool {
	return h != nil && h.state != nil && h.state.IsSourceMode()
}
func (h *Controller) EditingKey() string {
	if h == nil || h.state == nil {
		return ""
	}
	return h.state.EditingKey()
}
func (h *Controller) HasTransientUI() bool {
	return h != nil && h.state != nil && h.state.HasTransientUI()
}
func (h *Controller) CancelEdit() {
	if h != nil && h.state != nil {
		h.state.CancelEdit()
		h.invalidate()
	}
}
func (h *Controller) ReturnToProperties() {
	if h != nil && h.state != nil {
		h.state.ReturnToProperties()
		h.invalidate()
	}
}
func (h *Controller) Preference(key string) FieldPreference {
	if h == nil || h.state == nil {
		return FieldPreference{}
	}
	h.loadPreferences(h.currentPath())
	return h.state.Preference(key)
}
func (h *Controller) Preferences() map[string]FieldPreference {
	if h == nil || h.state == nil {
		return nil
	}
	h.loadPreferences(h.currentPath())
	return h.state.Preferences()
}

func (h *Controller) Enabled() bool {
	if h == nil {
		return false
	}
	projection := h.projection()
	return projection.Kind != NoDocument || projection.Markdown
}

func (h *Controller) FrontmatterValid() bool {
	return h != nil && h.projection().FrontmatterValid
}

// MainFacts are what the note surface decides before it draws: whether the
// document is Markdown, whether the metadata row has anything to show, and
// whether its frontmatter is valid enough to hide. One projection answers all
// three, so asking costs one parse of the document.
type MainFacts struct {
	Markdown         bool
	Media            bool
	SummaryRow       bool
	FrontmatterValid bool
}

// MainFacts reports the page's chrome for the active document. SummaryRow
// matches what RenderSummary draws: the editor reserves its height before the
// row has drawn once, so a row that never arrives would lift the page by its
// height on the frame after.
func (h *Controller) MainFacts() MainFacts {
	if h == nil {
		return MainFacts{}
	}
	projection := h.projection()
	model := h.state.project(projection.Model)
	projected := projection.Kind != NoDocument || projection.Markdown
	return MainFacts{
		Markdown:         projection.Markdown,
		Media:            projection.Kind == MediaDocument,
		SummaryRow:       projected && (model.DocumentType != "" || model.BacklinkCount > 0 || len(model.Summary) > 0),
		FrontmatterValid: projection.FrontmatterValid,
	}
}

func (h *Controller) Open() {
	if h == nil {
		return
	}
	h.ensureState().Open()
	h.ViewModel()
	h.invalidate()
}

func (h *Controller) Close() {
	if h != nil {
		h.ensureState().Close()
		h.invalidate()
	}
}

func (h *Controller) ViewModel() ViewModel {
	if h == nil {
		return ViewModel{}
	}
	projection := h.projection()
	model := h.state.project(projection.Model)
	if err := h.state.Error(); err != "" {
		model.Error = err
	}
	return model
}

// RenderSidebar draws the inspector's card for the shell's sheet. The shell
// owns the pane's lifetime: it composes this only while the sheet has a width
// to show, through the whole of a close as through the whole of an open, so
// the card travels with the sheet instead of vanishing the moment the state
// says closed. IsOpen remains the feature's own state, which the toggle and
// the shell's InspectorOpen read; it is not a second condition on drawing, or
// the slide and its content would be two animations that end at different
// times.
func (h *Controller) RenderSidebar() {
	ctx := ui.Current()
	if h == nil {
		return
	}
	t := ctx.Theme()
	// The shell places this pane beside the page and owns the seam and the
	// window's insets. The card is the feature's own: the same paper, hairline,
	// radius and two shadows as the editor's sheet (§1), so the inspector reads
	// as a second sheet rather than a wall against the window's edge.
	card := appearance.DressCard(ui.Column().Key("properties-card").
		Style(style.Width(SheetWidth), style.Height(style.Fill), style.Radius(appearance.CardRadius)), t.Dark)
	model := h.ViewModel()
	var body ui.Element
	card.Style(style.Overflow(style.Clip)).Children(func() {
		body = renderPanel(h.state, model, h.Dispatch)
	})
	// The sheet is a surface of its own: its fields scroll, and a wheel it
	// cannot take stops at its edge rather than moving the page beside it.
	wheelscope.Claim(card, body, model.Scroll.state)
}

func (h *Controller) RenderSummary() {
	if h == nil || !h.Enabled() {
		return
	}
	model := h.ViewModel()
	// A note with no type, backlinks or summary has no row: the page rises
	// to its inset instead of reserving an empty line.
	if model.DocumentType == "" && model.BacklinkCount == 0 && len(model.Summary) == 0 {
		return
	}
	renderMetadataHeader(h.state, model, h.Dispatch)
}

// Dispatch handles local drafts/navigation and sends document workflows to
// the root as typed actions. Preference changes remain feature-owned UI state
// and persist through PreferenceStore.
func (h *Controller) Dispatch(action Action) {
	if h == nil {
		return
	}
	s := h.ensureState()
	h.loadPreferences(h.currentPath())
	switch action.Kind {
	case BeginEdit:
		field, ok := h.field(action.FieldKey)
		// field.Editable is the projected document.Property.Caps().Edit bit;
		// the field model intentionally carries no Caps struct, so the edit
		// gate stays on the one capability it needs. Pin is not a substitute:
		// a read-only managed value may be pinned but never rewritten.
		if !ok || !field.Editable {
			return
		}
		location := action.Location
		if location == "" {
			location = "sidebar"
		}
		s.BeginEdit(field.Key, location, field.Value)
	case DraftChanged, CancelEdit, OpenAddForm, CloseAddForm, AddDraftChanged:
		s.Apply(action)
	case AddField:
		s.Apply(action)
		if err := h.route(WorkflowRequest{Kind: AddValue, Add: action.AddDraft}); err != nil {
			s.SetError(err.Error())
		} else {
			s.ClearAddedField()
		}
	case TogglePinned, ToggleHidden:
		s.Apply(action)
		h.savePreferences()
	case MoveFieldUp:
		h.moveField(action.FieldKey, -1)
	case MoveFieldDown:
		h.moveField(action.FieldKey, 1)
	case ToggleHiddenSection:
		s.Apply(action)
	case OpenSource:
		s.OpenSource(h.projection().YAMLSource)
	case ReturnToProperties:
		s.Apply(action)
	case ClosePanel:
		s.Apply(action)
	case SaveEdit, DeleteField, ApplySource, OpenBacklink, OpenBacklinks, OpenPanel, OpenMigrationPreview:
		if err := h.route(workflowRequest(action)); err != nil {
			s.SetError(err.Error())
		} else {
			switch action.Kind {
			case SaveEdit:
				s.ClearEdit()
			case ApplySource:
				s.ReturnToProperties()
				s.ClearError()
			case OpenPanel:
				s.Open()
			}
		}
	default:
		s.Apply(action)
	}
	h.invalidate()
}

func (h *Controller) SetProperty(key, value string) error {
	return h.route(WorkflowRequest{Kind: SetValue, FieldKey: key, Value: value})
}

func (h *Controller) DeleteProperty(key string) error {
	return h.route(WorkflowRequest{Kind: DeleteValue, FieldKey: key})
}

func (h *Controller) MoveProperty(key string, delta int) {
	switch {
	case delta < 0:
		h.moveField(key, -1)
	case delta > 0:
		h.moveField(key, 1)
	}
	h.invalidate()
}

func (h *Controller) ApplyYAMLSource(source string) error {
	return h.route(WorkflowRequest{Kind: ReplaceSource, Value: source})
}

func (h *Controller) route(request WorkflowRequest) error {
	if h == nil || h.ports.Route == nil {
		return ErrUnavailable
	}
	return h.ports.Route(request)
}

func workflowRequest(action Action) WorkflowRequest {
	switch action.Kind {
	case SaveEdit:
		return WorkflowRequest{Kind: SetValue, FieldKey: action.FieldKey, Value: action.Value}
	case AddField:
		return WorkflowRequest{Kind: AddValue, Add: action.AddDraft}
	case DeleteField:
		return WorkflowRequest{Kind: DeleteValue, FieldKey: action.FieldKey}
	case ApplySource:
		return WorkflowRequest{Kind: ReplaceSource, Value: action.Value}
	case OpenBacklink:
		return WorkflowRequest{Kind: NavigateBacklink, Backlink: action.Backlink}
	case OpenBacklinks:
		return WorkflowRequest{Kind: NavigateBacklinks}
	case OpenPanel:
		return WorkflowRequest{Kind: OpenInspector}
	case OpenMigrationPreview:
		return WorkflowRequest{Kind: OpenMigration}
	default:
		return WorkflowRequest{}
	}
}

func (h *Controller) projection() Projection {
	if h == nil {
		return Projection{}
	}
	path := ""
	if h.ports.CurrentPath != nil {
		path = h.ports.CurrentPath()
	}
	h.loadPreferences(path)
	if h.ports.Project == nil {
		return Projection{}
	}
	return h.ports.Project(h.state.Preferences())
}

func (h *Controller) currentPath() string {
	if h == nil || h.ports.CurrentPath == nil {
		return ""
	}
	return h.ports.CurrentPath()
}

func (h *Controller) loadPreferences(path string) {
	if h == nil || h.state == nil || h.state.PreferencesPath() == path {
		return
	}
	var preferences map[string]FieldPreference
	if h.ports.Preferences != nil && path != "" {
		loaded, err := h.ports.Preferences.Load(path)
		if err != nil {
			h.state.SetError(err.Error())
		} else {
			preferences = loaded
		}
	}
	h.state.SetPreferences(path, preferences)
}

func (h *Controller) field(key string) (Field, bool) {
	model := h.ViewModel()
	for _, group := range [][]Field{model.Fields, model.HiddenFields, model.Summary} {
		for _, field := range group {
			if field.Key == key {
				return field, true
			}
		}
	}
	return Field{}, false
}

func (h *Controller) moveField(key string, delta int) {
	model := h.ViewModel()
	fields := append(append([]Field(nil), model.Fields...), model.HiddenFields...)
	if h.state.MoveField(key, delta, fields) {
		h.savePreferences()
	}
}

func (h *Controller) savePreferences() {
	if h.ports.Preferences == nil {
		return
	}
	path := h.state.PreferencesPath()
	if path == "" {
		path = h.currentPath()
	}
	if err := h.ports.Preferences.Save(path, h.state.Preferences()); err != nil {
		h.state.SetError(err.Error())
	}
}

func (h *Controller) ensureState() *state {
	if h.state == nil {
		h.state = &state{}
	}
	return h.state
}

func (h *Controller) invalidate() {
	if h != nil && h.ports.Invalidate != nil {
		h.ports.Invalidate()
	}
}

// ---- native adapter: desktop ports and document projection ----

// NativePorts supplies the desktop-specific facts and typed workflow route
// needed to compose the properties feature. The feature owns projection and
// preference adaptation; document mutations remain application use cases.
type NativePorts struct {
	Configuration config.Repository
	CurrentPath   func() string
	Document      func() (path, source string)
	Metadata      document.MetadataReader
	// MediaDimensions reads a media file's intrinsic size from its header. A
	// picture's dimensions are a document fact, not a decode: the host may
	// cache the answer.
	MediaDimensions func(path string) (width, height int, ok bool)
	Backlinks       func(path string) []BacklinkSource
	Route           ActionPort
	Invalidate      func()
}

type NativeAdapter struct{ ports NativePorts }

func NewNativeHost(ports NativePorts) *Controller {
	adapter := &NativeAdapter{ports: ports}
	return NewController(Ports{
		CurrentPath: ports.CurrentPath,
		Project:     adapter.Project,
		Preferences: adapter,
		Route:       ports.Route,
		Invalidate:  ports.Invalidate,
	})
}

func (a *NativeAdapter) Project(preferences map[string]FieldPreference) Projection {
	if a == nil || a.ports.Document == nil {
		return Projection{}
	}
	path, source := a.ports.Document()
	if path == "" {
		return Projection{}
	}
	// The registered type decides the projector. A picture is not “a note that
	// failed the Markdown test”; it is the media surface, and its facts are
	// filesystem facts rather than frontmatter.
	if tp := doctypes.TypeOfPath(path); tp.IsMedia() {
		return a.projectMedia(path)
	}
	markdown := doctypes.IsMarkdownPath(path)
	projection := Projection{Markdown: markdown, FrontmatterValid: true}
	if !markdown {
		projection.Model = ProjectViewModel(ProjectionInput{Title: i18n.PropertyTitle()})
		return projection
	}
	projection.Kind = NoteDocument

	// InspectDocument owns the UI-facing property snapshot. One parse supplies
	// the authored properties, the detached body, and the file facts the
	// system rows show; none of them leak the YAML representation into this
	// feature.
	snapshot := document.InspectDocument(source, path, a.ports.Metadata)
	projection.YAMLSource = snapshot.YAMLSource
	// FrontmatterValid stays for surfaces that only ask whether the source
	// parsed; the error is the single answer for why it did not.
	projection.FrontmatterValid = snapshot.Valid
	input := ProjectionInput{Title: i18n.PropertyTitle(), Preferences: preferences}
	if err := snapshot.ParseErr(); err != nil {
		input.Error = err.Error()
		projection.Model = ProjectViewModel(input)
		return projection
	}
	storedPreferences := make(map[string]PropertyPreference, len(preferences))
	for key, preference := range preferences {
		storedPreferences[key] = PropertyPreference{Pinned: preference.Pinned, Hidden: preference.Hidden, Order: preference.Order}
	}
	input.DocumentType = documentType(snapshot.Properties)
	input.Projection = ProjectProperties(snapshot.Properties, storedPreferences)
	input.Projection.Summary = metadataHeaderFields(input.Projection.Summary, storedPreferences)
	input.System = systemProperties(path, snapshot.Facts)
	if !hasProperty(snapshot.Properties, "last_opened") {
		input.LastOpened = i18n.PropertyDateTime(time.Now())
	}
	if a.ports.Backlinks != nil {
		input.Backlinks = a.ports.Backlinks(path)
	}
	projection.Model = ProjectViewModel(input)
	return projection
}

func (a *NativeAdapter) projectMedia(path string) Projection {
	facts := MediaFacts{
		Path:   path,
		Format: strings.TrimPrefix(strings.ToUpper(filepath.Ext(path)), "."),
	}
	if a.ports.Metadata != nil {
		if metadata, err := a.ports.Metadata.ReadMetadata(path); err == nil {
			facts.Size = metadata.Size
			facts.CreatedAt = metadata.CreatedAt
			facts.ModifiedAt = metadata.ModifiedAt
		}
	} else if info, err := os.Stat(path); err == nil {
		// A fixture, or a host that wired its metadata reader after this port
		// was built, still gets the two facts a stat can answer. The modified
		// time stands in for creation rather than showing an empty row.
		facts.Size = info.Size()
		facts.CreatedAt = info.ModTime()
		facts.ModifiedAt = info.ModTime()
	}
	if a.ports.MediaDimensions != nil {
		if width, height, ok := a.ports.MediaDimensions(path); ok {
			facts.Width, facts.Height = width, height
		}
	}
	input := MediaProjectionInput{
		Title:        i18n.MediaDocumentType(),
		DocumentType: i18n.MediaDocumentType(),
		Facts:        facts,
	}
	if a.ports.Backlinks != nil {
		input.Backlinks = a.ports.Backlinks(path)
	}
	return Projection{
		Kind:             MediaDocument,
		FrontmatterValid: true,
		Model:            ProjectMediaViewModel(input),
	}
}

func metadataHeaderFields(fields []document.Property, preferences map[string]PropertyPreference) []document.Property {
	selected := make([]document.Property, 0, len(fields))
	for _, field := range fields {
		if document.CanonicalPropertyKey(field.Key) == "tags" || preferences[field.Key].Pinned {
			selected = append(selected, field)
		}
	}
	return selected
}

// documentType returns the localized display value of the authored type, or
// the default note type when the document does not carry a flat value.
func documentType(properties document.PropertySet) string {
	for _, property := range properties.All() {
		if document.CanonicalPropertyKey(property.Key) != "type" || property.IsStructure() {
			continue
		}
		if value := displayPropertyValue(property); strings.TrimSpace(value) != "" {
			return value
		}
	}
	return i18n.PropertyDefaultNoteType()
}

// hasProperty tests semantic identity so legacy key spellings answer the same
// question as the canonical spelling.
func hasProperty(properties document.PropertySet, key string) bool {
	canonical := document.CanonicalPropertyKey(key)
	for _, property := range properties.All() {
		if document.CanonicalPropertyKey(property.Key) == canonical {
			return true
		}
	}
	return false
}

func (a *NativeAdapter) Load(path string) (map[string]FieldPreference, error) {
	if a == nil || a.ports.Configuration == nil {
		return nil, ErrUnavailable
	}
	stored, err := a.ports.Configuration.LoadDocumentPropertyPreferences(path)
	if err != nil {
		return nil, err
	}
	fields := make(map[string]FieldPreference, len(stored.Fields))
	for key, preference := range stored.Fields {
		fields[key] = FieldPreference{Pinned: preference.Pinned, Hidden: preference.Hidden, Order: preference.Order}
	}
	return fields, nil
}

func (a *NativeAdapter) Save(path string, fields map[string]FieldPreference) error {
	if a == nil || a.ports.Configuration == nil {
		return ErrUnavailable
	}
	stored := config.DocumentPropertyPreferences{Fields: make(map[string]config.FieldDisplayPreference, len(fields))}
	for key, preference := range fields {
		stored.Fields[key] = config.FieldDisplayPreference{Pinned: preference.Pinned, Hidden: preference.Hidden, Order: preference.Order}
	}
	return a.ports.Configuration.SaveDocumentPropertyPreferences(path, stored)
}

func systemProperties(path string, snapshot document.InspectorSnapshot) []SystemProperty {
	properties := []SystemProperty{
		{Key: SystemPropertyFileName, Value: filepath.Base(path)},
		{Key: SystemPropertyPath, Value: path},
		{Key: SystemPropertyWordCount, Value: i18n.PropertyWordCount(snapshot.Text.Characters, snapshot.BodyWords)},
	}
	if snapshot.HasMetadata {
		metadata := snapshot.Metadata
		if !metadata.CreatedAt.IsZero() {
			properties = append(properties, SystemProperty{Key: SystemPropertyCreatedAt, Value: i18n.PropertyDateTime(metadata.CreatedAt.Local())})
		}
		properties = append(properties,
			SystemProperty{Key: SystemPropertyFileSize, Value: formatSize(metadata.Size)},
			SystemProperty{Key: SystemPropertyUpdatedAt, Value: i18n.PropertyDateTime(metadata.ModifiedAt.Local())},
		)
	}
	return properties
}

func formatSize(size int64) string {
	switch {
	case size < 1024:
		return fmt.Sprintf("%d B", size)
	case size < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(size)/1024)
	case size < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))
	default:
		return fmt.Sprintf("%.1f GB", float64(size)/(1024*1024*1024))
	}
}
