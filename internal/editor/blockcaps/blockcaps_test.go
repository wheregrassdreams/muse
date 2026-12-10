package blockcaps

import (
	"testing"
	"time"
)

// The fakes are the smallest possible implementations: the point of the
// registry test is the names, and the point of the policy test is the enum.

type fakeDraggable struct{ payload Payload }

func (fakeDraggable) Name() Name             { return CapDraggable }
func (f fakeDraggable) DragPayload() Payload { return f.payload }

type fakeExpandable struct {
	policy  ExpandPolicy
	state   ExpandState
	layout  ExpandLayout
	toggled *bool
}

func (fakeExpandable) Name() Name                   { return CapExpandable }
func (f fakeExpandable) ExpandPolicy() ExpandPolicy { return f.policy }
func (f fakeExpandable) ExpandState() ExpandState   { return f.state }
func (f fakeExpandable) ExpandLayout() ExpandLayout { return f.layout }
func (f fakeExpandable) ToggleExpand() bool {
	if f.toggled != nil {
		*f.toggled = true
	}
	return true
}

type fakeCopySource struct{ flavours []Flavour }

func (fakeCopySource) Name() Name            { return CapCopySource }
func (f fakeCopySource) Flavours() []Flavour { return f.flavours }

type fakeHoverCard struct{ spec CardSpec }

func (fakeHoverCard) Name() Name { return CapHoverCard }
func (f fakeHoverCard) CardFor(target CardTarget, at Range) (CardSpec, bool) {
	if target != TargetNoteLink {
		return CardSpec{}, false
	}
	spec := f.spec
	spec.Source = at
	return spec, true
}

type fakeClickable struct{ action ClickAction }

func (fakeClickable) Name() Name                       { return CapClickable }
func (f fakeClickable) Click(ClickContext) ClickAction { return f.action }

func TestRegistryDeclaresEachKindsCapabilities(t *testing.T) {
	registry := NewRegistry(map[Kind][]Name{
		"paragraph": {CapSelectable, CapCopySource, CapSourceView, CapHoverCard},
		"table":     {CapDraggable, CapSelectable, CapExpandable, CapCopySource},
	})

	if got := registry.Declared("paragraph"); !got.Has(CapSelectable) || got.Has(CapDraggable) {
		t.Fatalf("paragraph declared %b, want selection but not drag", got)
	}
	if got := registry.Declared("table"); !got.Has(CapExpandable) || got.Has(CapHoverCard) {
		t.Fatalf("table declared %b, want expansion but no card", got)
	}
	if got := registry.Declared("unknown"); got != 0 {
		t.Fatalf("unknown kind declared %b, want nothing", got)
	}
	var nilRegistry *Registry
	if got := nilRegistry.Declared("table"); got != 0 {
		t.Fatalf("nil registry declared %b, want nothing", got)
	}
}

func TestForAttachesOverridesPerBlock(t *testing.T) {
	registry := NewRegistry(map[Kind][]Name{
		"raw": {CapSelectable, CapCopySource},
	})
	base := registry.For("raw").With(fakeCopySource{flavours: []Flavour{{MIME: MIMEText, Data: []byte("x")}}})
	if _, ok := base.Expandable(); ok {
		t.Fatal("a plain raw block expanded before any override")
	}
	if got, ok := base.CopySource(); !ok || string(got.Flavours()[0].Data) != "x" {
		t.Fatalf("copy capability = %v, %v", got, ok)
	}

	expanded := base.With(fakeExpandable{policy: ExpandNever, state: ExpandExpanded})
	if x, ok := expanded.Expandable(); !ok || x.ExpandState() != ExpandExpanded {
		t.Fatalf("override did not attach expansion: %v, %v", x, ok)
	}
	if _, ok := base.Expandable(); ok {
		t.Fatal("the override leaked back into the base value")
	}
}

func TestCapabilitiesAreAValueWithTypedAccessors(t *testing.T) {
	var caps Capabilities
	if caps.Len() != 0 || caps.Has(CapDraggable) {
		t.Fatalf("zero capabilities = %b", caps.Names())
	}
	caps = caps.With(fakeDraggable{payload: Payload{Kind: "block", Source: Range{Start: 3, End: 9}}})
	caps = caps.With(fakeCopySource{flavours: []Flavour{{MIME: MIMEMarkdown, Data: []byte("![]()")}}})

	if caps.Len() != 2 {
		t.Fatalf("Len = %d, want 2", caps.Len())
	}
	drag, ok := caps.Draggable()
	if !ok || drag.DragPayload().Source != (Range{Start: 3, End: 9}) {
		t.Fatalf("draggable = %#v, %v", drag, ok)
	}
	if _, ok := caps.Expandable(); ok {
		t.Fatal("a capability the block does not have came back true")
	}
	if _, ok := caps.Get(CapSelectable); ok {
		t.Fatal("Get found an undeclared capability")
	}

	copySource, ok := caps.CopySource()
	if !ok || copySource.Flavours()[0].MIME != MIMEMarkdown {
		t.Fatalf("copy source = %#v, %v", copySource, ok)
	}
}

func TestWithRejectsCapabilitiesThatAreNotOneBit(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("a two-bit capability name did not panic")
		}
	}()
	_ = Capabilities{}.With(fakeCopySource{}).With(multiBit{})
}

// multiBit names two capabilities, which no one capability may do.
type multiBit struct{}

func (multiBit) Name() Name { return CapDraggable | CapSelectable }

func TestExpandPolicy(t *testing.T) {
	cases := []struct {
		name   string
		policy ExpandPolicy
		open   bool
		frame  Triggers
		want   bool
	}{
		{"never stays shut on its own", ExpandNever, false, Triggers{CaretInside: true, Hover: true, Selection: true, Modifier: true}, false},
		{"never ignores an explicit toggle", ExpandNever, true, Triggers{}, false},
		{"manual follows an explicit toggle", ExpandManual, true, Triggers{}, true},
		{"manual ignores ambient state", ExpandManual, false, Triggers{CaretInside: true, Hover: true, Selection: true, Modifier: true}, false},
		{"always is open", ExpandAlways, false, Triggers{}, true},
		{"caret enter opens", ExpandOnCaretEnter, false, Triggers{CaretInside: true}, true},
		{"caret enter closes when the caret leaves", ExpandOnCaretEnter, true, Triggers{}, false},
		{"hover opens", ExpandOnHover, false, Triggers{Hover: true}, true},
		{"selection opens", ExpandOnSelection, false, Triggers{Selection: true}, true},
		{"modifier opens", ExpandOnModifier, false, Triggers{Modifier: true}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.policy.Expanded(tc.open, tc.frame); got != tc.want {
				t.Fatalf("%s.Expanded(open=%v, %+v) = %v, want %v", tc.policy, tc.open, tc.frame, got, tc.want)
			}
		})
	}
}

func TestExpandPolicyNamesTheThreeSurfacesTheDesignUses(t *testing.T) {
	// The two real policies the first slice installs, spelled out so a rename
	// cannot quietly change what the image and the table do.
	if got := ExpandOnCaretEnter; got.Expanded(false, Triggers{CaretInside: true}) != true {
		t.Fatal("the image's caret policy does not open on the caret")
	}
	if got := ExpandManual; got.Expanded(false, Triggers{CaretInside: true, Hover: true}) != false {
		t.Fatal("the table's manual policy opened without its control")
	}
	if got := ExpandManual.Expanded(true, Triggers{}); !got {
		t.Fatal("the table's control could not open its source")
	}
	if got := ExpandNever.Expanded(true, Triggers{}); got {
		t.Fatal("a block that cannot expand expanded from a toggle")
	}
}

func TestHoverTriggerDiffersByMechanism(t *testing.T) {
	hover := CardSpec{Kind: CardNote, Trigger: TriggerHover, Dwell: 450 * time.Millisecond}
	caret := CardSpec{Kind: CardMath, Trigger: TriggerCaretInside}
	if !hover.Trigger.Holds(Triggers{Hover: true}) || hover.Trigger.Holds(Triggers{}) {
		t.Fatal("a hover card did not follow the pointer")
	}
	if !caret.Trigger.Holds(Triggers{CaretInside: true}) || caret.Trigger.Holds(Triggers{Hover: true}) {
		t.Fatal("a caret card did not follow the caret")
	}
	if !TriggerFocus.Holds(Triggers{Focus: true}) {
		t.Fatal("a focus card did not follow focus")
	}
	if !TriggerModifier.Holds(Triggers{Hover: true, Modifier: true}) ||
		TriggerModifier.Holds(Triggers{Modifier: true}) {
		t.Fatal("a modifier card did not require the pointer")
	}
}

func TestCardCarriesItsAnchor(t *testing.T) {
	caps := Capabilities{}.With(fakeHoverCard{spec: CardSpec{Kind: CardNote, Trigger: TriggerHover, Target: "Notes/Other"}})
	card, ok := caps.HoverCard()
	if !ok {
		t.Fatal("no hover card")
	}
	spec, ok := card.CardFor(TargetNoteLink, Range{Start: 10, End: 24})
	if !ok || spec.Target != "Notes/Other" || spec.Source != (Range{Start: 10, End: 24}) {
		t.Fatalf("card = %+v, %v", spec, ok)
	}
	if _, ok := card.CardFor(TargetMath, Range{}); ok {
		t.Fatal("the fake hosts a maths card it never declared")
	}
}

func TestClickFallsBackToTheCaret(t *testing.T) {
	ctx := ClickContext{Offset: 5, Source: Range{Start: 0, End: 10}}

	// No capability at all, and a capability with no opinion, are the same
	// answer: the caret enters. That is what lets the click handler drop its
	// kind switch.
	if got := (Capabilities{}).ClickAction(ctx); got != ClickDefault {
		t.Fatalf("no capability clicked as %s, want default", got)
	}
	if got := (Capabilities{}.With(fakeClickable{action: ClickDefault})).ClickAction(ctx); got != ClickDefault {
		t.Fatalf("a declining block clicked as %s, want default", got)
	}
	if got := (Capabilities{}.With(fakeClickable{action: ClickSelect})).ClickAction(ctx); got != ClickSelect {
		t.Fatalf("a picture clicked as %s, want select", got)
	}
	if got := (Capabilities{}.With(fakeClickable{action: ClickOpen})).ClickAction(ctx); got != ClickOpen {
		t.Fatalf("a link clicked as %s, want open", got)
	}
}

// BenchmarkCapabilitiesBuild measures the per-block cost the editor pays per
// frame: the registry lookup plus attaching one value per declared capability.
// The values themselves are the editor's adapters; these fakes are the same
// shape (a small struct behind an interface).
func BenchmarkCapabilitiesBuild(b *testing.B) {
	registry := NewRegistry(map[Kind][]Name{
		"table": {CapDraggable, CapExpandable, CapCopySource},
	})
	drag := fakeDraggable{payload: Payload{Kind: "block", Source: Range{Start: 0, End: 10}}}
	expand := fakeExpandable{policy: ExpandNever}
	copySource := fakeCopySource{flavours: []Flavour{{MIME: MIMEMarkdown, Data: []byte("md")}}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		caps := registry.For("table").With(drag, expand, copySource)
		if !caps.Has(CapExpandable) || caps.Len() != 3 {
			b.Fatalf("caps = %b, len %d", caps.Names(), caps.Len())
		}
	}
}

func TestMenuItemsFollowCapabilities(t *testing.T) {
	labels := MenuLabels{
		Open: "Open", Copy: "Copy", CopyMarkdown: "Copy as Markdown",
		CopyPlainText: "Copy as Plain Text", Expand: "Source", Collapse: "Hide source",
	}
	click := ClickContext{Offset: 2, Source: Range{Start: 0, End: 10}}
	// The editor's adapter offers all three representations, so that is the
	// shape the menu must be exercised with.
	rich := fakeCopySource{flavours: []Flavour{
		{MIME: MIMEText, Data: []byte("plain")},
		{MIME: MIMEMarkdown, Data: []byte("md")},
		{MIME: MIMEHTML, Data: []byte("<p>md</p>")},
	}}

	// A paragraph: the whole copy group, richest first. It hosts cards, but a
	// card is not a menu item.
	paragraph := Capabilities{}.With(rich)
	got := MenuItems(paragraph, click, labels)
	if len(got) != 3 ||
		got[0] != (MenuItem{ID: MenuItemCopy, Label: "Copy", Enabled: true}) ||
		got[1] != (MenuItem{ID: MenuItemCopyMarkdown, Label: "Copy as Markdown", Enabled: true}) ||
		got[2] != (MenuItem{ID: MenuItemCopyPlainText, Label: "Copy as Plain Text", Enabled: true}) {
		t.Fatalf("paragraph menu = %+v", got)
	}

	// A link: open before copy, because that is the order the generator fixes.
	link := Capabilities{}.With(fakeClickable{action: ClickOpen}, rich)
	got = MenuItems(link, click, labels)
	if len(got) != 4 || got[0].ID != MenuItemOpen || got[1].ID != MenuItemCopy {
		t.Fatalf("link menu = %+v, want open before the copy group", got)
	}

	// An image: the copy group, then its expansion toggle, checked while open.
	image := Capabilities{}.With(rich, fakeExpandable{policy: ExpandOnCaretEnter, state: ExpandExpanded})
	got = MenuItems(image, click, labels)
	last := got[len(got)-1]
	if len(got) != 4 || last.ID != MenuItemToggleExpand || !last.Checked || last.Label != "Hide source" {
		t.Fatalf("image menu = %+v", got)
	}

	// A block that cannot expand never offers the item, even with state.
	never := Capabilities{}.With(rich, fakeExpandable{policy: ExpandNever, state: ExpandExpanded})
	got = MenuItems(never, click, labels)
	if len(got) != 3 || got[len(got)-1].ID != MenuItemCopyPlainText {
		t.Fatalf("non-expanding block menu = %+v", got)
	}

	// A block with no capabilities leaves the menu to the caller.
	if got := MenuItems(Capabilities{}, click, labels); len(got) != 0 {
		t.Fatalf("empty menu = %+v", got)
	}
}

// TestCopyItemsFollowTheOfferedFlavours is the generator's copy contract: the
// named flavours appear only when the block can really produce them, and an
// unqualified copy of a block that offers nothing is not a copy at all.
func TestCopyItemsFollowTheOfferedFlavours(t *testing.T) {
	labels := MenuLabels{Copy: "Copy", CopyMarkdown: "Copy as Markdown", CopyPlainText: "Copy as Plain Text"}
	click := ClickContext{Source: Range{Start: 0, End: 10}}
	ids := func(flavours []Flavour) string {
		var out string
		for _, item := range MenuItems(Capabilities{}.With(fakeCopySource{flavours: flavours}), click, labels) {
			out += item.ID + ","
		}
		return out
	}

	cases := []struct {
		name     string
		flavours []Flavour
		want     string
	}{
		{"all three", []Flavour{
			{MIME: MIMEText, Data: []byte("plain")},
			{MIME: MIMEMarkdown, Data: []byte("md")},
			{MIME: MIMEHTML, Data: []byte("<p>md</p>")},
		}, MenuItemCopy + "," + MenuItemCopyMarkdown + "," + MenuItemCopyPlainText + ","},
		{"markdown and text", []Flavour{
			{MIME: MIMEText, Data: []byte("plain")},
			{MIME: MIMEMarkdown, Data: []byte("md")},
		}, MenuItemCopy + "," + MenuItemCopyPlainText + ","},
		{"markdown only", []Flavour{{MIME: MIMEMarkdown, Data: []byte("md")}}, MenuItemCopy + ","},
		{"an empty payload is not an offering", []Flavour{{MIME: MIMEMarkdown}}, ""},
		{"no flavours", nil, ""},
	}
	for _, tc := range cases {
		if got := ids(tc.flavours); got != tc.want {
			t.Fatalf("%s: items = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestCopyFlavourFollowsTheItem pins which representation each item writes, so
// the labels cannot drift from the bytes.
func TestCopyFlavourFollowsTheItem(t *testing.T) {
	rich := Capabilities{}.With(fakeCopySource{flavours: []Flavour{
		{MIME: MIMEText, Data: []byte("plain")},
		{MIME: MIMEMarkdown, Data: []byte("md")},
		{MIME: MIMEHTML, Data: []byte("<p>md</p>")},
	}})

	for item, want := range map[string]string{
		MenuItemCopy:          MIMEHTML,
		MenuItemCopyMarkdown:  MIMEMarkdown,
		MenuItemCopyPlainText: MIMEText,
	} {
		flavour, ok := CopyFlavour(rich, item)
		if !ok || flavour.MIME != want || len(flavour.Data) == 0 {
			t.Fatalf("%s = %+v, %v; want %s", item, flavour, ok, want)
		}
	}

	// A block with no rich flavour still has an unqualified copy, and the
	// item it does not offer writes nothing.
	plain := Capabilities{}.With(fakeCopySource{flavours: []Flavour{{MIME: MIMEText, Data: []byte("plain")}}})
	if flavour, ok := CopyFlavour(plain, MenuItemCopy); !ok || flavour.MIME != MIMEText {
		t.Fatalf("plain copy = %+v, %v; want text", flavour, ok)
	}
	if _, ok := CopyFlavour(plain, MenuItemCopyMarkdown); ok {
		t.Fatal("a block with no Markdown flavour wrote one anyway")
	}
	if _, ok := CopyFlavour(rich, MenuItemToggleExpand); ok {
		t.Fatal("a non-copy item wrote a flavour")
	}
}

func TestProviderReturnsEmptyForWhatItCannotFind(t *testing.T) {
	table := Capabilities{}.With(fakeCopySource{})
	var provider Provider = func(target Target) Capabilities {
		if target.Source.Start == 10 {
			return table
		}
		return Capabilities{}
	}
	if got := provider(Target{Kind: "table", Source: Range{Start: 10, End: 20}}); !got.Has(CapCopySource) {
		t.Fatal("the provider did not find the table")
	}
	if got := provider(Target{Kind: "table", Source: Range{Start: 99, End: 120}}); got.Len() != 0 {
		t.Fatalf("a miss returned %b, want nothing", got.Names())
	}
}
