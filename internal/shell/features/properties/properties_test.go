package properties

import (
	"errors"
	"image"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/document"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/platform"
)

// ---- display_test.go ----

func TestDisplayPropertyValueMatchesLegacyFormatting(t *testing.T) {
	cases := []struct {
		name     string
		property document.Property
		want     string
	}{
		{"default note type", document.Property{Key: "type", Kind: document.KindText, Text: "note"}, i18n.PropertyDefaultNoteType()},
		{"custom type", document.Property{Key: "type", Kind: document.KindText, Text: "journal"}, "journal"},
		{"draft status", document.Property{Key: "status", Kind: document.KindText, Text: "draft"}, i18n.PropertyStatusDraft()},
		{"done status", document.Property{Key: "status", Kind: document.KindText, Text: "done"}, i18n.PropertyStatusDone()},
		{"in progress status", document.Property{Key: "status", Kind: document.KindText, Text: "in_progress"}, i18n.PropertyStatusInProgress()},
		{"other status", document.Property{Key: "status", Kind: document.KindText, Text: "blocked"}, "blocked"},
		{"date key", document.Property{Key: "created_at", Kind: document.KindText, Text: "2026-01-02"}, formatDateValue("2026-01-02")},
		{"date kind", document.Property{Key: "due", Kind: document.KindDate, Text: "2026-01-02"}, formatDateValue("2026-01-02")},
		{"structure", document.Property{Key: "config", Kind: document.KindUnknown}, i18n.PropertyStructureSourceOnly()},
		{"plain text", document.Property{Key: "custom", Kind: document.KindText, Text: "  hello  "}, "hello"},
		{"list", document.Property{Key: "tags", Kind: document.KindList, List: []string{"one", "two"}}, "one, two"},
		{"authored number", document.Property{Key: "amount", Kind: document.KindNumber, Text: "1.50", Number: 1.5}, "1.50"},
		{"normalized number fallback", document.Property{Key: "amount", Kind: document.KindNumber, Number: 1.5}, "1.5"},
		{"authored checkbox", document.Property{Key: "enabled", Kind: document.KindCheckbox, Text: "TRUE", Bool: true}, "TRUE"},
		{"normalized checkbox fallback", document.Property{Key: "enabled", Kind: document.KindCheckbox, Bool: true}, "true"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := displayPropertyValue(tc.property); got != tc.want {
				t.Errorf("displayPropertyValue(%+v) = %q, want %q", tc.property, got, tc.want)
			}
		})
	}
}

func TestIsDatePropertyUsesCanonicalKeys(t *testing.T) {
	for _, key := range []string{"date", "created", "created_at", "updated", "last opened date", " due "} {
		want := key != " due "
		if got := isDateProperty(key); got != want {
			t.Errorf("isDateProperty(%q) = %v, want %v", key, got, want)
		}
	}
	if got := formatDateValue("  not a date "); got != "not a date" {
		t.Errorf("formatDateValue(invalid) = %q, want the trimmed source", got)
	}
}

// ---- host_test.go ----

type testPreferences struct {
	values map[string]FieldPreference
	path   string
	saved  map[string]FieldPreference
}

func (p *testPreferences) Load(path string) (map[string]FieldPreference, error) {
	p.path = path
	return clonePreferences(p.values), nil
}

func (p *testPreferences) Save(path string, preferences map[string]FieldPreference) error {
	p.path = path
	p.saved = clonePreferences(preferences)
	return nil
}

func TestHostOwnsPresentationPreferencesAndLocalDrafts(t *testing.T) {
	preferences := &testPreferences{values: map[string]FieldPreference{"status": {Pinned: true}}}
	var gotWorkflow WorkflowRequest
	invalidations := 0
	host := NewController(Ports{
		CurrentPath: func() string { return "/vault/note.md" },
		Preferences: preferences,
		Project: func(prefs map[string]FieldPreference) Projection {
			return Projection{Model: ViewModel{Fields: []Field{{Key: "status", Value: "draft", Editable: true, Pinned: prefs["status"].Pinned}}}, Markdown: true, FrontmatterValid: true}
		},
		Route:      func(request WorkflowRequest) error { gotWorkflow = request; return nil },
		Invalidate: func() { invalidations++ },
	})

	model := host.ViewModel()
	if preferences.path != "/vault/note.md" || len(model.Fields) != 1 || !model.Fields[0].Pinned {
		t.Fatalf("projection/preferences = %+v, loaded path %q", model, preferences.path)
	}
	host.Dispatch(Action{Kind: ToggleHidden, FieldKey: "status"})
	if !preferences.saved["status"].Hidden || preferences.path != "/vault/note.md" {
		t.Fatalf("presentation preference not persisted: path=%q saved=%+v", preferences.path, preferences.saved)
	}
	host.Dispatch(Action{Kind: BeginEdit, FieldKey: "status"})
	host.Dispatch(Action{Kind: DraftChanged, Value: "ready"})
	if model = host.ViewModel(); model.EditingKey != "status" || model.Draft != "ready" {
		t.Fatalf("edit draft not retained locally: %+v", model)
	}
	host.Dispatch(Action{Kind: SaveEdit, FieldKey: "status", Value: "ready"})
	if gotWorkflow.Kind != SetValue || gotWorkflow.FieldKey != "status" || gotWorkflow.Value != "ready" {
		t.Fatalf("workflow request = %+v", gotWorkflow)
	}
	if model = host.ViewModel(); model.EditingKey != "" || model.Draft != "" {
		t.Fatalf("successful workflow did not clear local draft: %+v", model)
	}
	if invalidations == 0 {
		t.Fatal("host did not invalidate after local actions")
	}
}

func TestHostRetainsDraftOnWorkflowErrorAndKeepsSourceModeLocal(t *testing.T) {
	wantErr := errors.New("invalid frontmatter")
	host := NewController(Ports{
		CurrentPath: func() string { return "/vault/note.md" },
		Project: func(map[string]FieldPreference) Projection {
			return Projection{Model: ViewModel{Fields: []Field{{Key: "status", Value: "draft", Editable: true}}}, YAMLSource: "status: draft", Markdown: true, FrontmatterValid: false}
		},
		Route: func(WorkflowRequest) error { return wantErr },
	})
	host.Dispatch(Action{Kind: BeginEdit, FieldKey: "status"})
	host.Dispatch(Action{Kind: DraftChanged, Value: "bad: ["})
	host.Dispatch(Action{Kind: SaveEdit, FieldKey: "status", Value: "bad: ["})
	model := host.ViewModel()
	if model.Error != wantErr.Error() || model.EditingKey != "status" || model.Draft != "bad: [" {
		t.Fatalf("failed workflow state = %+v", model)
	}
	host.Dispatch(Action{Kind: OpenSource})
	if !host.IsSourceMode() || host.ViewModel().SourceDraft != "status: draft" {
		t.Fatal("source draft/mode did not remain local to the host")
	}
	if host.Enabled() != true || host.FrontmatterValid() {
		t.Fatal("document capabilities were not read from the host projection")
	}
}

func TestHostRoutesOnlyTypedWorkflowRequests(t *testing.T) {
	var got WorkflowRequest
	host := NewController(Ports{Route: func(request WorkflowRequest) error { got = request; return nil }})
	host.Dispatch(Action{Kind: OpenBacklink, Backlink: Backlink{Path: "source.md", Offset: 12}})
	if got.Kind != NavigateBacklink || got.Backlink.Path != "source.md" || got.Backlink.Offset != 12 {
		t.Fatalf("backlink route = %+v", got)
	}
	host.Dispatch(Action{Kind: ToggleHiddenSection})
	if got.Kind != NavigateBacklink {
		t.Fatalf("presentation action unexpectedly crossed workflow port: %+v", got)
	}
}

// ---- metadata_line_test.go ----

// TestMetadataLineKeepsTheNotesOrder: the line's facts are drawn in the order a
// note reads them — the type, its separator, then the backlink count. The image
// page mounts the same line, so it inherits the order with the ink and the type
// size.
func TestMetadataLineKeepsTheNotesOrder(t *testing.T) {
	model := ViewModel{DocumentType: "Project", BacklinkCount: 2}
	tester := ui.NewTester(func() {
		RenderMetadataLine(model, func(Action) {})
	}, 420, 60)
	tester.Frame()
	texts := tester.Texts()
	want := []string{"Project", "·", i18n.PropertyBacklinkCount(2)}
	at := 0
	for _, text := range texts {
		if at < len(want) && text == want[at] {
			at++
		}
	}
	if at != len(want) {
		t.Fatalf("the line reads %v, want %v in that order", texts, want)
	}
}

// ---- native_adapter_test.go ----

func TestNativeHostProjectsDocumentAndPersistsFieldPreferences(t *testing.T) {
	path := filepath.Join(t.TempDir(), "note.md")
	source := "---\ntags: [design]\n---\nBody text.\n"
	host := NewNativeHost(NativePorts{
		Configuration: platform.NewConfigStoreAt(t.TempDir()),
		CurrentPath:   func() string { return path },
		Document:      func() (string, string) { return path, source },
	})
	host.Open()
	model := host.ViewModel()
	if !host.Enabled() || model.DocumentType == "" || len(model.Fields) == 0 {
		t.Fatalf("projected properties: enabled=%t model=%+v", host.Enabled(), model)
	}
	var tags string
	for _, field := range model.Fields {
		if field.Key == "tags" {
			tags = field.Value
		}
	}
	if tags != "design" {
		t.Fatalf("tags field=%q; fields=%+v", tags, model.Fields)
	}
	host.Dispatch(Action{Kind: TogglePinned, FieldKey: "tags"})
	if !host.Preference("tags").Pinned {
		t.Fatal("native host did not retain the pinned-field preference")
	}
}

func TestNativeHostKeepsTheSnapshotParseErrorText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.md")
	source := "---\nfoo: [unclosed\n---\nbody\n"
	host := NewNativeHost(NativePorts{
		Configuration: platform.NewConfigStoreAt(t.TempDir()),
		CurrentPath:   func() string { return path },
		Document:      func() (string, string) { return path, source },
	})
	host.Open()
	model := host.ViewModel()

	want := document.InspectProperties(source).ParseErr()
	if want == nil {
		t.Fatal("fixture should fail frontmatter parsing")
	}
	if model.Error != want.Error() {
		t.Fatalf("model error = %q, want the snapshot error %q", model.Error, want.Error())
	}
	if len(model.Fields) != 0 {
		t.Errorf("failed projection produced fields: %+v", model.Fields)
	}
}

// ---- projection_test.go ----

func TestProjectViewModelOwnsDisplayProjection(t *testing.T) {
	input := ProjectionInput{
		Title:        "Properties",
		DocumentType: "note",
		Projection: PropertyProjection{
			Ordered: []document.Property{
				{Key: "tags", Kind: document.KindList, List: []string{"one", "two"}, Editable: true},
				{Key: "status", Kind: document.KindText, Text: "draft", Editable: true},
			},
			Visible: []document.Property{
				{Key: "tags", Kind: document.KindList, List: []string{"one", "two"}, Editable: true},
				{Key: "status", Kind: document.KindText, Text: "draft", Editable: true},
			},
			Summary: []document.Property{
				{Key: "tags", Kind: document.KindList, List: []string{"one", "two"}, Editable: true},
				{Key: "status", Kind: document.KindText, Text: "draft", Editable: true},
				{Key: "date", Kind: document.KindDate, Text: "2026-11-16", Editable: true},
				{Key: "aliases", Kind: document.KindList, List: []string{"a"}, Editable: true},
				{Key: "updated_at", Kind: document.KindDate, Text: "today", Editable: false},
				{Key: "custom", Kind: document.KindText, Text: "x", Editable: true},
			},
		},
		Preferences: map[string]FieldPreference{
			"tags":   {Pinned: true},
			"status": {Pinned: true},
		},
		System: []SystemProperty{
			{Key: "created-at", Value: "2026-01-01"},
			{Key: "path", Value: "/vault/Plan.md"},
		},
		LastOpened: "2026-11-16 12:00",
		Backlinks:  []BacklinkSource{{Path: "Projects/Plan.md", Offset: 42, Count: 2}},
	}

	model := ProjectViewModel(input)
	if model.Title != "Properties" || model.DocumentType != "note" || len(model.Fields) != 2 {
		t.Fatalf("base projection = %+v", model)
	}
	if model.Fields[0].Kind != document.KindList || len(model.Fields[0].Tags) != 2 || !model.Fields[1].CanMoveUp {
		t.Fatalf("field projection = %+v", model.Fields)
	}
	if model.MoreCount != 2 || len(model.Summary) != 5 {
		t.Fatalf("summary projection = %d fields, MoreCount=%d", len(model.Summary), model.MoreCount)
	}
	if len(model.SystemFields) != 1 || model.SystemFields[0].Key != "system-path" {
		t.Fatalf("system fields = %+v", model.SystemFields)
	}
	if len(model.HiddenFields) != 1 || model.HiddenFields[0].Key != "system-last-opened" {
		t.Fatalf("last-opened field = %+v", model.HiddenFields)
	}
	if model.BacklinkCount != 1 || model.Backlinks[0].Label != "Plan" || model.Backlinks[0].Offset != 42 {
		t.Fatalf("backlinks = %+v count=%d", model.Backlinks, model.BacklinkCount)
	}
}

func TestProjectViewModelStopsAtProjectionError(t *testing.T) {
	model := ProjectViewModel(ProjectionInput{Title: "Properties", Error: "invalid frontmatter"})
	if model.Error != "invalid frontmatter" || len(model.Fields) != 0 || len(model.Backlinks) != 0 {
		t.Fatalf("error projection = %+v", model)
	}
}

func TestProjectFieldKeepsAuthoredNumberAndCheckboxSpelling(t *testing.T) {
	model := ProjectViewModel(ProjectionInput{
		Title: "Properties",
		Projection: PropertyProjection{Visible: []document.Property{
			{Key: "amount", Kind: document.KindNumber, Text: "1.50", Number: 1.5, Editable: true},
			{Key: "enabled", Kind: document.KindCheckbox, Text: "TRUE", Bool: true, Editable: true},
			{Key: "count", Kind: document.KindNumber, Number: 2, Editable: true},
		}},
	})
	fields := make(map[string]Field, len(model.Fields))
	for _, field := range model.Fields {
		fields[field.Key] = field
	}
	for _, tc := range []struct{ key, value, displayValue string }{
		{"amount", "1.50", "1.50"},
		{"enabled", "TRUE", "TRUE"},
		{"count", "2", "2"},
	} {
		field, ok := fields[tc.key]
		if !ok {
			t.Fatalf("%s missing from the projection: %+v", tc.key, model.Fields)
		}
		if field.Value != tc.value || field.DisplayValue != tc.displayValue {
			t.Errorf("%s = value %q display %q, want %q/%q", tc.key, field.Value, field.DisplayValue, tc.value, tc.displayValue)
		}
	}
}

// TestProjectFieldKeepsSelectAndUnknownKinds: the field carries the document
// model's kind unchanged. A select used to collapse to text here, which hid
// the difference from the writer; an unknown kind stays the read-only
// structure signal instead.
func TestProjectFieldKeepsSelectAndUnknownKinds(t *testing.T) {
	model := ProjectViewModel(ProjectionInput{
		Title: "Properties",
		Projection: PropertyProjection{Visible: []document.Property{
			{Key: "status", Kind: document.KindSelect, Text: "draft", Editable: true},
			{Key: "config", Kind: document.KindUnknown},
		}},
	})
	if len(model.Fields) != 2 {
		t.Fatalf("fields = %+v", model.Fields)
	}
	if got := model.Fields[0].Kind; got != document.KindSelect {
		t.Errorf("select field kind = %v, want %v", got, document.KindSelect)
	}
	if got := model.Fields[1].Kind; got != document.KindUnknown {
		t.Errorf("unknown field kind = %v, want %v", got, document.KindUnknown)
	}
}

// TestProjectMediaViewModelOwnsTheMediaRows: the media projection is its own
// per-type model. It carries the file facts, no frontmatter fields and no
// editable rows, and marks itself so the header does not offer note commands.
func TestProjectMediaViewModelOwnsTheMediaRows(t *testing.T) {
	created := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)
	model := ProjectMediaViewModel(MediaProjectionInput{
		Title:        "Media",
		DocumentType: "Media",
		Facts: MediaFacts{
			Path: "/vault/Attachments/landscape.webp", Width: 1600, Height: 900,
			Format: "webp", Size: 2 * 1024 * 1024, CreatedAt: created,
		},
		Backlinks: []BacklinkSource{{Path: "Home.md", Offset: 4, Count: 1}},
	})
	if !model.Media || model.Title != "Media" || model.DocumentType != "Media" {
		t.Fatalf("media model = %+v", model)
	}
	keys := make(map[string]Field, len(model.Fields))
	for _, field := range model.Fields {
		keys[field.Key] = field
		if field.Editable || field.CanPin || field.CanHide || field.CanReorder {
			t.Errorf("row %q is editable; a media document has no frontmatter", field.Key)
		}
		if field.Icon == "" {
			t.Errorf("row %q has no registered mark", field.Key)
		}
	}
	for _, key := range []string{"media-name", "media-dimensions", "media-format", "media-size", "media-created", "media-path"} {
		if _, ok := keys[key]; !ok {
			t.Errorf("media projection is missing %q: %+v", key, model.Fields)
		}
	}
	for _, noteKey := range []string{"type", "tags", "aliases", "status"} {
		if _, ok := keys[noteKey]; ok {
			t.Errorf("media projection leaked note field %q", noteKey)
		}
	}
	if got := keys["media-dimensions"].DisplayValue; got != "1600 × 900" {
		t.Errorf("dimensions = %q, want 1600 × 900", got)
	}
	if got := keys["media-format"].DisplayValue; got != "WEBP" {
		t.Errorf("format = %q, want WEBP", got)
	}
	if got := keys["media-size"].DisplayValue; got != "2.0 MB" {
		t.Errorf("size = %q, want 2.0 MB", got)
	}
	if model.BacklinkCount != 1 || model.Backlinks[0].Label != "Home" {
		t.Errorf("media backlinks = %+v count=%d", model.Backlinks, model.BacklinkCount)
	}
	if len(model.HiddenFields) != 0 || len(model.SystemFields) != 0 || len(model.Summary) != 0 {
		t.Errorf("media projection gained note groups: hidden=%v system=%v summary=%v",
			model.HiddenFields, model.SystemFields, model.Summary)
	}
}

// ---- state_test.go ----

func TestOpenAddFormDefaultsToTextKind(t *testing.T) {
	state := &state{}
	state.Apply(Action{Kind: OpenAddForm})
	if got := state.AddDraft().Kind; got != doctypes.KindText {
		t.Fatalf("new add draft kind = %v, want %v", got, doctypes.KindText)
	}
	state.Apply(Action{Kind: AddDraftChanged, AddDraft: AddDraft{Kind: doctypes.KindNumber}})
	state.Apply(Action{Kind: OpenAddForm})
	if got := state.AddDraft().Kind; got != doctypes.KindNumber {
		t.Fatalf("reopened add draft kind = %v, want the caller's %v", got, doctypes.KindNumber)
	}
}

func TestStateOwnsPreferenceSnapshots(t *testing.T) {
	state := &state{}
	preferences := map[string]FieldPreference{"tags": {Pinned: true, Order: 2}}
	state.SetPreferences("/vault/note.md", preferences)
	preferences["tags"] = FieldPreference{}
	if got := state.Preference("tags"); !got.Pinned || got.Order != 2 {
		t.Fatalf("preference aliased caller map: %+v", got)
	}
	snapshot := state.Preferences()
	snapshot["tags"] = FieldPreference{}
	if got := state.Preference("tags"); !got.Pinned || got.Order != 2 {
		t.Fatalf("preference snapshot aliased panel state: %+v", got)
	}
}

func TestMoveFieldStaysWithinEditablePinnedGroup(t *testing.T) {
	state := &state{}
	state.SetPreferences("note.md", map[string]FieldPreference{
		"status":   {Pinned: true},
		"custom-a": {Order: 1},
		"custom-b": {Order: 2},
	})
	fields := []Field{
		{Key: "status", Editable: true, Pinned: true, CanReorder: false},
		{Key: "custom-a", Editable: true, CanReorder: true},
		{Key: "custom-b", Editable: true, CanReorder: true},
		{Key: "tags", Editable: true, CanReorder: false},
	}
	if !state.MoveField("custom-b", -1, fields) {
		t.Fatal("expected a move within the unpinned group")
	}
	if state.Preference("custom-b").Order >= state.Preference("custom-a").Order {
		t.Fatalf("custom order was not updated: a=%+v b=%+v", state.Preference("custom-a"), state.Preference("custom-b"))
	}
	if state.MoveField("status", 1, fields) {
		t.Fatal("a pinned field crossed into the unpinned group")
	}
	if state.MoveField("tags", 1, fields) {
		t.Fatal("a core field was reordered")
	}
}

func TestApplyTogglesPreferencesInsidePanelState(t *testing.T) {
	state := &state{}
	state.SetPreferences("note.md", nil)
	state.Apply(Action{Kind: ToggleHidden, FieldKey: "tags"})
	if !state.Preference("tags").Hidden {
		t.Fatal("ToggleHidden did not update panel-owned preference")
	}
	state.Apply(Action{Kind: TogglePinned, FieldKey: "tags"})
	if !state.Preference("tags").Pinned || !state.Preference("tags").Hidden {
		t.Fatalf("toggle actions did not preserve independent preference values: %+v", state.Preference("tags"))
	}
}

// ---- summary_row_test.go ----

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// summaryRow runs the metadata row inset from the window's own edge, as it
// sits under the chrome, and returns its box.
func summaryRow(t *testing.T, model ViewModel, dispatch func(Action)) (*ui.Tester, ui.Handle, *ui.Rect) {
	t.Helper()
	var row ui.Handle
	var rect ui.Rect
	tester := ui.NewTester(func() {
		rect = row.Bounds()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20, 0)).Children(func() {
			// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
			ui.Column().Bind(&row).Children(func() {
				renderMetadataHeader(&state{}, model, dispatch)
			})
		})
	}, 760, 120)
	tester.Frame()
	tester.Frame()
	return tester, row, &rect
}

// TestMetadataRowIsCompactWithClickableControls: the row is 24 DIP of quiet
// 13 DIP text, while its controls keep a 30 DIP hit area so they stay easy
// to click.
func TestMetadataRowIsCompactWithClickableControls(t *testing.T) {
	model := ViewModel{
		DocumentType:  "Project",
		BacklinkCount: 2,
		Summary:       []Field{{Key: "status", Label: "Status", DisplayValue: "Active", Editable: true}},
	}
	tester, _, rect := summaryRow(t, model, func(Action) {})
	if rect.H != MetadataRowHeight {
		t.Fatalf("metadata row is %.1f high, want %v", rect.H, MetadataRowHeight)
	}
	for _, label := range []string{i18n.PropertyViewBacklinks(), i18n.PropertyEditLabel("status")} {
		box, ok := tester.Find(label)
		if !ok {
			t.Fatalf("%q is missing; texts=%v", label, tester.Texts())
		}
		if box.H < metadataHitHeight {
			t.Fatalf("%q hit area is %.1f high, want at least %v", label, box.H, metadataHitHeight)
		}
	}
}

// TestMetadataRowHitAreaGrowsPastTheRow: clicking just above or below the
// 24 DIP row still reaches the backlink button, because the hit area, not the
// row's whitespace, is what grew.
func TestMetadataRowHitAreaGrowsPastTheRow(t *testing.T) {
	var actions []Action
	model := ViewModel{DocumentType: "Project", BacklinkCount: 2}
	tester, _, rect := summaryRow(t, model, func(action Action) { actions = append(actions, action) })
	back, ok := tester.Find(i18n.PropertyViewBacklinks())
	if !ok {
		t.Fatalf("the backlink button is missing; texts=%v", tester.Texts())
	}
	x := back.X + back.W/2
	center := rect.Y + rect.H/2
	for _, y := range []float32{center - 14, center, center + 14} {
		actions = nil
		tester.ClickAt(x, y)
		if len(actions) != 1 || actions[0].Kind != OpenBacklinks {
			t.Fatalf("click at %.1f (row %.1f..%.1f) = %+v, want OpenBacklinks", y, rect.Y, rect.Y+rect.H, actions)
		}
	}
}

// TestNoMetadataDrawsNoRow: a note with no type, backlinks or summary has no
// row, so the page rises to its inset rather than reserving an empty line.
func TestNoMetadataDrawsNoRow(t *testing.T) {
	host := NewController(Ports{
		Project: func(map[string]FieldPreference) Projection {
			return Projection{Markdown: true}
		},
	})
	// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
	var row ui.Handle
	var rect ui.Rect
	tester := ui.NewTester(func() {
		rect = row.Bounds()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20, 0)).Children(func() {
			// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
			ui.Column().Bind(&row).Children(func() { host.RenderSummary() })
		})
	}, 760, 120)
	tester.Frame()
	tester.Frame()
	if rect.H != 0 {
		t.Fatalf("an empty projection drew a %.1f high row", rect.H)
	}
	if len(tester.Texts()) != 0 {
		t.Fatalf("an empty projection drew text: %v", tester.Texts())
	}
}

// ---- view_test.go ----

func TestRenderShowsFieldsTagsAndReadOnlySystemValues(t *testing.T) {
	model := ViewModel{
		Fields: []Field{
			{Key: "tags", Label: "Tags", Kind: doctypes.KindList, Tags: []string{"design", "notes"}, Value: "design, notes", Editable: true},
			{Key: "status", Label: "Status", Value: "draft", DisplayValue: "Draft", Editable: true},
		},
		SystemFields: []Field{{Key: "path", Label: "Path", Value: "/vault/Plan.md", System: true}},
		Backlinks:    []Backlink{{Path: "Index.md", Label: "Index", Count: 2}},
	}
	state := &state{}
	state.Apply(Action{Kind: ToggleHiddenSection})
	tester := ui.NewTester(func() { renderPanel(state, model, nil) }, 360, 460)
	tester.Frame()
	for _, text := range []string{"Tags", "design", "notes", "Status", "Draft", "/vault/Plan.md", "Index"} {
		if !tester.HasText(text) {
			t.Errorf("missing projected text %q: %q", text, tester.Texts())
		}
	}
}

func TestEditableValueStartsEditAndSaveEmitsSourceValue(t *testing.T) {
	var actions []Action
	state := &state{}
	model := ViewModel{Fields: []Field{{Key: "status", Label: "Status", Value: "draft", Editable: true, Kind: doctypes.KindText}}}
	tester := ui.NewTester(func() { renderPanel(state, model, func(a Action) { actions = append(actions, a) }) }, 360, 220)
	tester.Frame()
	if err := tester.Click("Status draft"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != BeginEdit || actions[0].FieldKey != "status" {
		t.Fatalf("begin-edit actions = %+v", actions)
	}
	actions = nil
	state.BeginEdit("status", "sidebar", "in progress")
	tester.Frame()
	if err := tester.Click(i18n.CommonSave()); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != SaveEdit || actions[0].FieldKey != "status" || actions[0].Value != "in progress" {
		t.Fatalf("save actions = %+v", actions)
	}
}

func TestDeleteFieldEmitsTypedAction(t *testing.T) {
	var actions []Action
	state := &state{}
	model := ViewModel{Fields: []Field{{Key: "custom", Label: "Custom", Value: "value", Removable: true}}}
	tester := ui.NewTester(func() { renderPanel(state, model, func(a Action) { actions = append(actions, a) }) }, 360, 220)
	tester.Frame()
	// The row's controls reveal on hover and keep their space; a pointer has
	// to be on the row before the delete control is a target (§24c).
	value, ok := tester.Find("Custom")
	if !ok {
		t.Fatalf("the custom row is missing; texts=%q", tester.Texts())
	}
	tester.Move(value.X+value.W/2, value.Y+value.H/2)
	tester.Frame()
	if err := tester.Click(i18n.PropertyDelete()); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != DeleteField || actions[0].FieldKey != "custom" {
		t.Fatalf("delete actions = %+v", actions)
	}
}

func TestAddFieldEmitsCallerDraftAndKind(t *testing.T) {
	var actions []Action
	state := &state{}
	state.Apply(Action{Kind: OpenAddForm})
	state.Apply(Action{Kind: AddDraftChanged, AddDraft: AddDraft{Key: "priority", Value: "2", Kind: doctypes.KindNumber}})
	model := ViewModel{}
	tester := ui.NewTester(func() { renderPanel(state, model, func(a Action) { actions = append(actions, a) }) }, 360, 420)
	tester.Frame()
	if err := tester.Click(i18n.CommonAdd()); err != nil {
		t.Fatal(err)
	}
	want := AddDraft{Key: "priority", Value: "2", Kind: doctypes.KindNumber}
	if len(actions) != 1 || actions[0].Kind != AddField || actions[0].AddDraft != want {
		t.Fatalf("add actions = %+v", actions)
	}
}

func TestBooleanAddDraftReportsKeyChanges(t *testing.T) {
	var actions []Action
	state := &state{}
	state.Apply(Action{Kind: OpenAddForm})
	state.Apply(Action{Kind: AddDraftChanged, AddDraft: AddDraft{Kind: doctypes.KindCheckbox}})
	model := ViewModel{}
	tester := ui.NewTester(func() { renderPanel(state, model, func(a Action) { actions = append(actions, a) }) }, 360, 420)
	tester.Frame()
	if err := tester.Click(i18n.PropertyName()); err != nil {
		t.Fatal(err)
	}
	tester.Type("flag")
	tester.Frame()
	for _, action := range actions {
		if action.Kind == AddDraftChanged && action.AddDraft.Key == "flag" && action.AddDraft.Kind == doctypes.KindCheckbox {
			return
		}
	}
	t.Fatalf("actions = %+v, want Boolean AddDraftChanged preserving key", actions)
}

func TestEmptyPropertiesStateUsesCallerMessage(t *testing.T) {
	model := ViewModel{EmptyMessage: "No metadata yet"}
	state := &state{}
	tester := ui.NewTester(func() { renderPanel(state, model, nil) }, 320, 180)
	tester.Frame()
	if !tester.HasText("No metadata yet") {
		t.Fatalf("empty message missing: %q", tester.Texts())
	}
}

func TestEmptyBacklinksCardRemainsVisible(t *testing.T) {
	tester := ui.NewTester(func() {
		renderBacklinks(nil, nil)
	}, 360, 120)
	tester.Frame()
	for _, text := range []string{i18n.VaultBacklinksTitle(), i18n.PropertyNoValue()} {
		if !tester.HasText(text) {
			t.Errorf("missing empty backlinks text %q: %q", text, tester.Texts())
		}
	}
}

func TestPropertiesHeaderRoutesOverflowActions(t *testing.T) {
	var actions []Action
	tester := ui.NewTester(func() {
		renderHeader(ViewModel{DocumentType: "note"}, i18n.PropertyTitle(), func(action Action) {
			actions = append(actions, action)
		})
	}, 360, 100)
	tester.Frame()
	if tester.HasText(i18n.PropertyAdd()) || tester.HasText(i18n.PropertyYAMLSource()) {
		t.Fatal("Add and YAML source should remain in the overflow menu")
	}
	for _, item := range []struct {
		label string
		kind  ActionKind
	}{
		{i18n.PropertyAdd(), OpenAddForm},
		{i18n.PropertyMigrationPreviewMenu(), OpenMigrationPreview},
		{i18n.PropertyYAMLSource(), OpenSource},
		{i18n.PropertyCloseSidebar(), ClosePanel},
	} {
		if err := tester.Click(i18n.PropertyMenu()); err != nil {
			t.Fatalf("open overflow menu: %v", err)
		}
		if err := tester.ChooseMenuItem(item.label); err != nil {
			t.Fatalf("choose %q: %v; menu=%v", item.label, err, tester.Menu())
		}
		if got := actions[len(actions)-1].Kind; got != item.kind {
			t.Fatalf("%q action kind = %v, want %v", item.label, got, item.kind)
		}
	}
}

func TestReadOnlySystemFieldDoesNotOfferDeleteAction(t *testing.T) {
	var actions []Action
	state := &state{}
	model := ViewModel{SystemFields: []Field{{Key: "path", Label: "Path", Value: "/vault/Plan.md", System: true, Removable: true}}}
	tester := ui.NewTester(func() { renderPanel(state, model, func(a Action) { actions = append(actions, a) }) }, 360, 220)
	tester.Frame()
	if _, ok := tester.Find(i18n.PropertyDelete()); ok {
		t.Fatalf("system field rendered a delete action: %q", tester.Texts())
	}
	if len(actions) != 0 {
		t.Fatalf("unexpected actions: %+v", actions)
	}
}

func TestSummaryBacklinkAndMoreButtonsDispatchNavigationActions(t *testing.T) {
	var actions []Action
	state := &state{}
	model := ViewModel{
		DocumentType:  "Project",
		BacklinkCount: 2,
		MoreCount:     3,
		Summary: []Field{
			{Key: "status", Label: "Status", DisplayValue: "Active", Editable: true},
			{Key: "date", Label: "Date", DisplayValue: "Today", Editable: true},
			{Key: "tags", Label: "Tags", DisplayValue: "alpha", Editable: true},
			{Key: "aliases", Label: "Aliases", DisplayValue: "Main", Editable: true},
			{Key: "owner", Label: "Owner", DisplayValue: "Ari", Editable: true},
		},
	}
	tester := ui.NewTester(func() {
		renderMetadataHeader(state, model, func(action Action) { actions = append(actions, action) })
	}, 760, 80)
	tester.Frame()
	if err := tester.Click(i18n.PropertyViewBacklinks()); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != OpenBacklinks {
		t.Fatalf("backlink action = %+v", actions)
	}
	actions = nil
	if err := tester.Click(i18n.PropertyMoreCount(3)); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != OpenPanel {
		t.Fatalf("more action = %+v", actions)
	}
}

func TestSummaryPropertyDispatchesEditAction(t *testing.T) {
	var actions []Action
	state := &state{}
	tester := ui.NewTester(func() {
		renderMetadataHeader(state, ViewModel{Summary: []Field{{Key: "status", DisplayValue: "Draft", Editable: true}}}, func(action Action) {
			actions = append(actions, action)
		})
	}, 420, 80)
	tester.Frame()
	if err := tester.Click("Draft"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != BeginEdit || actions[0].FieldKey != "status" {
		t.Fatalf("summary action = %+v", actions)
	}
}

// TestPropertyRowsAreThirtyTwo pins the row language: a property row is 32
// DIP high and consecutive rows sit on that pitch, so a later pass cannot grow
// the row back into a card.
func TestPropertyRowsAreThirtyTwo(t *testing.T) {
	state := &state{}
	model := ViewModel{
		DocumentType: "Note",
		Fields: []Field{
			{Key: "type", Label: "Type", Value: "note", DisplayValue: "Note", Editable: true, Kind: doctypes.KindText},
			{Key: "created_at", Label: "Created", Value: "2026-12-01", DisplayValue: "2026-12-01", Editable: true, Kind: doctypes.KindDate},
		},
	}
	tester := ui.NewTester(func() { renderPanel(state, model, nil) }, 360, 400)
	tester.Frame()
	first, ok := tester.Find("Type Note")
	if !ok {
		t.Fatalf("the first row is missing: %q", tester.Texts())
	}
	second, ok := tester.Find("Created 2026-12-01")
	if !ok {
		t.Fatalf("the second row is missing: %q", tester.Texts())
	}
	if first.H != 32 || second.H != 32 {
		t.Fatalf("row heights = %.1f, %.1f; want 32", first.H, second.H)
	}
	if got := second.Y - first.Y; got != 32 {
		t.Fatalf("row pitch = %.1f; want 32", got)
	}
	// Two labels of different widths still put their values on one column:
	// content pad 12 + row pad 8 + icon 14 + gap 8 + label column 72 + gap 8.
	if first.X != second.X {
		t.Fatalf("value column = %.1f and %.1f; want one column", first.X, second.X)
	}
	if first.X != 122 {
		t.Fatalf("value column starts at %.1f, want 122", first.X)
	}
}

// TestPanelWearsTheCardAndRowTokens pins the surface numbers: the pane is the
// card family's 12 DIP paper, its first row is the window's 44 DIP band, and
// the chips are the mode-chip rank rather than the reference's 16 DIP pills.
func TestPanelWearsTheCardAndRowTokens(t *testing.T) {
	if SheetWidth != 340 {
		t.Fatalf("sheet width = %v, want 340", SheetWidth)
	}
	if panelHeaderHeight != appearance.ChromeBand {
		t.Fatalf("header = %v, want the 44 DIP chrome band", panelHeaderHeight)
	}
	if appearance.CardRadius != 12 {
		t.Fatalf("card radius = %v, want 12", appearance.CardRadius)
	}
	if rowHeight != 32 || rowRadius != 7 || rowPad != 8 {
		t.Fatalf("row = %v/%v/%v, want 32/7/8", rowHeight, rowRadius, rowPad)
	}
	if labelColumnWidth != 72 {
		t.Fatalf("label column = %v, want 72", labelColumnWidth)
	}
	if chipHeight != 22 || chipRadius != 6 {
		t.Fatalf("chip = %v/%v, want the 22/6 mode-chip rank", chipHeight, chipRadius)
	}
	if actionSize != 24 || actionRadius != 6 {
		t.Fatalf("row action = %v/%v, want 24/6", actionSize, actionRadius)
	}
}

// TestSectionLabelsUseTheSectionLabel pins the section rank: 10.5 DIP at 650 in
// theme.SectionLabel, not the 14 DIP muted body text the old cards used.
func TestSectionLabelsUseTheSectionLabel(t *testing.T) {
	if eyebrowTextSize != 10.5 || eyebrowWeight != 650 {
		t.Fatalf("eyebrow = %v/%v, want 10.5/650", eyebrowTextSize, eyebrowWeight)
	}
	if eyebrowRowHeight != 28 {
		t.Fatalf("eyebrow row = %v, want 28", eyebrowRowHeight)
	}
	if appearance.SectionLabel(false) == appearance.SectionLabel(true) {
		t.Fatal("the eyebrow token does not follow the appearance")
	}
}

// TestRowActionsPaintOnlyWhenTheRowIsRevealed pins the interaction the renders
// show: the trailing cluster is invisible at rest and paints on the row's
// hover. The band still reserves its width, but no disabled-looking icons sit
// there.
func TestRowActionsPaintOnlyWhenTheRowIsRevealed(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(map[bool]string{false: "light", true: "dark"}[dark], func(t *testing.T) {
			state := &state{}
			model := ViewModel{Fields: []Field{{
				Key: "type", Label: "Type", Value: "note", DisplayValue: "Note",
				Editable: true, Kind: doctypes.KindText, CanPin: true, CanHide: true,
			}}}
			var th ui.Theme
			tester := ui.NewTesterWith(func() {
				c := ui.Current()
				th = *c.Theme()
				renderPanel(state, model, nil)
			}, 360, 300, ui.TesterOptions{Dark: dark})
			tester.Frame()
			pin, ok := tester.Find(i18n.PropertyPin())
			if !ok {
				t.Fatalf("the pin control is missing: %q", tester.Texts())
			}
			if got := inkPixels(tester.Image(), pin, th.Background, 2); got != 0 {
				t.Fatalf("%d action pixels paint at rest, want none", got)
			}
			value, ok := tester.Find("Type Note")
			if !ok {
				t.Fatalf("the value is missing: %q", tester.Texts())
			}
			tester.Move(value.X+value.W/2, value.Y+value.H/2)
			tester.Frame()
			wash := blend(appearance.RowHover(th.SurfaceHover), th.Background)
			if got := inkPixels(tester.Image(), pin, wash, 2); got == 0 {
				t.Fatal("the pin control does not paint on the row's hover")
			}
		})
	}
}

// inkPixels counts the pixels of rect that differ from the expected ground.
func inkPixels(img *image.RGBA, rect ui.Rect, ground s.Color, tolerance int) int {
	count := 0
	for y := int(rect.Y); y < int(rect.Y+rect.H); y++ {
		for x := int(rect.X); x < int(rect.X+rect.W); x++ {
			c := img.RGBAAt(x, y)
			d := func(a, b uint8) int {
				v := int(a) - int(b)
				if v < 0 {
					return -v
				}
				return v
			}
			if d(c.R, ground.R) > tolerance || d(c.G, ground.G) > tolerance || d(c.B, ground.B) > tolerance {
				count++
			}
		}
	}
	return count
}

func blend(fg, bg s.Color) s.Color {
	a := float32(fg.A) / 255
	channel := func(f, b uint8) uint8 {
		return uint8(float32(f)*a + float32(b)*(1-a) + .5)
	}
	return s.RGB(channel(fg.R, bg.R), channel(fg.G, bg.G), channel(fg.B, bg.B))
}

// TestPinnedMarkIsQuietAtRest pins the state mark: a pinned row keeps one pin
// glyph in the trailing band whether or not the row is hovered, it is painted
// in the quiet glyph ink rather than the row's text ink, and it is still the
// control that unpins.
func TestPinnedMarkIsQuietAtRest(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(map[bool]string{false: "light", true: "dark"}[dark], func(t *testing.T) {
			var actions []Action
			state := &state{}
			model := ViewModel{Fields: []Field{{
				Key: "type", Label: "Type", Value: "note", DisplayValue: "Note",
				Editable: true, Kind: doctypes.KindText, CanPin: true, CanHide: true, Pinned: true,
			}}}
			var th ui.Theme
			tester := ui.NewTesterWith(func() {
				c := ui.Current()
				th = *c.Theme()
				renderPanel(state, model, func(a Action) { actions = append(actions, a) })
			}, 360, 300, ui.TesterOptions{Dark: dark})
			tester.Frame()
			mark, ok := tester.Find(i18n.PropertyUnpin())
			if !ok {
				t.Fatalf("the pinned mark is missing: %q", tester.Texts())
			}
			if mark.H != actionSize {
				t.Fatalf("pinned mark height = %v, want %v", mark.H, actionSize)
			}
			img := tester.Image()
			if got := inkPixels(img, mark, th.Background, 2); got == 0 {
				t.Fatal("the pinned mark does not paint at rest")
			}
			ink := farthestPixel(img, mark, th.Background)
			quiet := blend(appearance.SidebarIconQuiet(dark), th.Background)
			text := blend(appearance.SidebarText(dark), th.Background)
			if colorDistance(ink, quiet) >= colorDistance(ink, text) {
				t.Fatalf("pinned mark ink = %+v; want quiet %+v, not text %+v", ink, quiet, text)
			}
			if err := tester.Click(i18n.PropertyUnpin()); err != nil {
				t.Fatalf("the pinned mark is not a target: %v", err)
			}
			if len(actions) != 1 || actions[0].Kind != TogglePinned || actions[0].FieldKey != "type" {
				t.Fatalf("unpin actions = %+v", actions)
			}
		})
	}
}

// farthestPixel returns the pixel of rect that differs most from ground, which
// is the closest the antialiased glyph gets to its declared ink.
func farthestPixel(img *image.RGBA, rect ui.Rect, ground s.Color) s.Color {
	best, bestDistance := ground, -1
	for y := int(rect.Y); y < int(rect.Y+rect.H); y++ {
		for x := int(rect.X); x < int(rect.X+rect.W); x++ {
			c := img.RGBAAt(x, y)
			got := s.RGB(c.R, c.G, c.B)
			if d := colorDistance(got, ground); d > bestDistance {
				best, bestDistance = got, d
			}
		}
	}
	return best
}

func colorDistance(a, b s.Color) int {
	d := func(x, y uint8) int {
		v := int(x) - int(y)
		if v < 0 {
			return -v
		}
		return v
	}
	return d(a.R, b.R) + d(a.G, b.G) + d(a.B, b.B)
}

// TestBacklinkGlyphClassifiesWithTheDocumentRegistry pins the inspector's
// backlink mark to the document registry rather than a local list. The formats
// the old six-extension switch missed (.bmp/.tif/.tiff/.ico/.heif) now draw the
// image mark; extensionless and unknown paths stay files.
func TestBacklinkGlyphClassifiesWithTheDocumentRegistry(t *testing.T) {
	cases := []struct {
		target string
		glyph  *ui.SVG
		name   string
	}{
		{"Index.md", componenticons.Note(), "note"},
		{"Index.mdx", componenticons.Note(), "note"},
		{"Index.mdown", componenticons.Note(), "note"},
		{"Index.mkd", componenticons.Note(), "note"},
		{"assets/photo.png", componenticons.Image(), "image"},
		{"assets/scan.bmp", componenticons.Image(), "image"},
		{"assets/scan.tif", componenticons.Image(), "image"},
		{"assets/scan.tiff", componenticons.Image(), "image"},
		{"assets/icon.ico", componenticons.Image(), "image"},
		{"assets/photo.heif", componenticons.Image(), "image"},
		{"README", componenticons.File(), "file"},
		{"notes/report.pdf", componenticons.File(), "file"},
	}
	for _, tc := range cases {
		if got := backlinkGlyph(tc.target); got != tc.glyph {
			t.Errorf("backlinkGlyph(%q) is not the %s glyph", tc.target, tc.name)
		}
	}
}
