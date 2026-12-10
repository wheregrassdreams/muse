package properties

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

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
	tester := ui.NewTester(func(c *ui.Context) { renderPanel(c, state, model, nil) }, 360, 460)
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
	tester := ui.NewTester(func(c *ui.Context) { renderPanel(c, state, model, func(a Action) { actions = append(actions, a) }) }, 360, 220)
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
	tester := ui.NewTester(func(c *ui.Context) { renderPanel(c, state, model, func(a Action) { actions = append(actions, a) }) }, 360, 220)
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
	tester := ui.NewTester(func(c *ui.Context) { renderPanel(c, state, model, func(a Action) { actions = append(actions, a) }) }, 360, 420)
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
	tester := ui.NewTester(func(c *ui.Context) { renderPanel(c, state, model, func(a Action) { actions = append(actions, a) }) }, 360, 420)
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
	tester := ui.NewTester(func(c *ui.Context) { renderPanel(c, state, model, nil) }, 320, 180)
	tester.Frame()
	if !tester.HasText("No metadata yet") {
		t.Fatalf("empty message missing: %q", tester.Texts())
	}
}

func TestEmptyBacklinksCardRemainsVisible(t *testing.T) {
	tester := ui.NewTester(func(c *ui.Context) {
		renderBacklinks(c, nil, nil)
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
	tester := ui.NewTester(func(c *ui.Context) {
		renderHeader(c, ViewModel{DocumentType: "note"}, i18n.PropertyTitle(), func(action Action) {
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
	tester := ui.NewTester(func(c *ui.Context) { renderPanel(c, state, model, func(a Action) { actions = append(actions, a) }) }, 360, 220)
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
	tester := ui.NewTester(func(c *ui.Context) {
		renderMetadataHeader(c, state, model, func(action Action) { actions = append(actions, action) })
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
	tester := ui.NewTester(func(c *ui.Context) {
		renderMetadataHeader(c, state, ViewModel{Summary: []Field{{Key: "status", DisplayValue: "Draft", Editable: true}}}, func(action Action) {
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
	tester := ui.NewTester(func(c *ui.Context) { renderPanel(c, state, model, nil) }, 360, 400)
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

// TestSectionLabelsUseTheEyebrow pins the section rank: 10.5 DIP at 650 in
// theme.Eyebrow, not the 14 DIP muted body text the old cards used.
func TestSectionLabelsUseTheEyebrow(t *testing.T) {
	if eyebrowTextSize != 10.5 || eyebrowWeight != 650 {
		t.Fatalf("eyebrow = %v/%v, want 10.5/650", eyebrowTextSize, eyebrowWeight)
	}
	if eyebrowRowHeight != 28 {
		t.Fatalf("eyebrow row = %v, want 28", eyebrowRowHeight)
	}
	if appearance.Eyebrow(false) == appearance.Eyebrow(true) {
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
			tester := ui.NewTesterWith(func(c *ui.Context) {
				th = *c.Theme()
				renderPanel(c, state, model, nil)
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
func inkPixels(img *image.RGBA, rect ui.Rect, ground ui.Color, tolerance int) int {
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

func blend(fg, bg ui.Color) ui.Color {
	a := float32(fg.A) / 255
	channel := func(f, b uint8) uint8 {
		return uint8(float32(f)*a + float32(b)*(1-a) + .5)
	}
	return ui.RGB(channel(fg.R, bg.R), channel(fg.G, bg.G), channel(fg.B, bg.B))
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
			tester := ui.NewTesterWith(func(c *ui.Context) {
				th = *c.Theme()
				renderPanel(c, state, model, func(a Action) { actions = append(actions, a) })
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
func farthestPixel(img *image.RGBA, rect ui.Rect, ground ui.Color) ui.Color {
	best, bestDistance := ground, -1
	for y := int(rect.Y); y < int(rect.Y+rect.H); y++ {
		for x := int(rect.X); x < int(rect.X+rect.W); x++ {
			c := img.RGBAAt(x, y)
			got := ui.RGB(c.R, c.G, c.B)
			if d := colorDistance(got, ground); d > bestDistance {
				best, bestDistance = got, d
			}
		}
	}
	return best
}

func colorDistance(a, b ui.Color) int {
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
