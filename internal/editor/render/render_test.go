package render

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	uieditor "github.com/egoist/mygo/ui/editor"
	"math"
	"reflect"
	"testing"
)

func TestProjectCalloutsGroupsLinesAndRevealsEditedTitle(t *testing.T) {
	blocks := ProjectCallouts([]CalloutLine{
		{ID: 4, X: 12, Y: 30, Height: 20, Right: 212, FontSize: 16, Title: "Warning", Alert: AlertWarning},
		{ID: 4, X: 12, Y: 50, Height: 24, Right: 212, FontSize: 16, Title: "Warning", Alert: AlertWarning, HeaderSourceRevealed: true},
		{ID: 9, X: 0, Y: 500, Height: 20, Right: 212, FontSize: 16, Title: "Offscreen"},
	}, 0, 100)
	if len(blocks) != 1 {
		t.Fatalf("projected blocks = %+v", blocks)
	}
	block := blocks[0]
	if block.Kind != CalloutBlock || block.Alert != AlertWarning || block.Title != "" {
		t.Errorf("callout metadata = %+v", block)
	}
	if block.Bounds.X != 12 || math.Abs(float64(block.Bounds.Y-22.8)) > .001 || block.Bounds.W != 200 || math.Abs(float64(block.Bounds.H-60.8)) > .001 {
		t.Errorf("callout bounds = %+v", block.Bounds)
	}
}

func TestContentClipInsetsByTheBorderAndDropsTheSameRadius(t *testing.T) {
	for _, c := range []struct {
		name       string
		box        ui.Rect
		radius     float32
		border     float32
		want       ui.Rect
		wantRadius float32
	}{
		{
			name: "panel without a border keeps its box and radius",
			box:  ui.Rect{X: 10, Y: 20, W: 300, H: 80}, radius: 6,
			want: ui.Rect{X: 10, Y: 20, W: 300, H: 80}, wantRadius: 6,
		},
		{
			name: "a one DIP border insets the box and the radius",
			box:  ui.Rect{X: 10, Y: 20, W: 300, H: 80}, radius: 4, border: 1,
			want: ui.Rect{X: 11, Y: 21, W: 298, H: 78}, wantRadius: 3,
		},
		{
			name: "a border wider than the radius does not go negative",
			box:  ui.Rect{X: 0, Y: 0, W: 100, H: 40}, radius: 2, border: 3,
			want: ui.Rect{X: 3, Y: 3, W: 94, H: 34}, wantRadius: 0,
		},
		{
			name: "a border wider than half the box leaves no clip",
			box:  ui.Rect{X: 0, Y: 0, W: 4, H: 10}, radius: 2, border: 3,
			want: ui.Rect{}, wantRadius: 0,
		},
		{
			name: "a negative border is no border",
			box:  ui.Rect{X: 1, Y: 2, W: 30, H: 40}, radius: 5, border: -2,
			want: ui.Rect{X: 1, Y: 2, W: 30, H: 40}, wantRadius: 5,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, gotRadius := ContentClip(c.box, c.radius, c.border)
			if got != c.want || gotRadius != c.wantRadius {
				t.Fatalf("ContentClip(%+v, %v, %v) = %+v, %v; want %+v, %v", c.box, c.radius, c.border, got, gotRadius, c.want, c.wantRadius)
			}
		})
	}
}

func TestCodeWindowKeepsWholeBlockAtAndBelowBudget(t *testing.T) {
	for _, size := range []int{CodeBlockBudgetBytes - 1, CodeBlockBudgetBytes} {
		window := CodeWindow(100, 100+size, -1, CodeBlockBudgetBytes)
		got, ok := window.RangeAt(0)
		if window.Compact() || window.RangeCount() != 1 || !ok || got != (CodeRange{Start: 100, End: 100 + size}) {
			t.Fatalf("CodeWindow(size=%d) = %+v", size, window)
		}
	}
}

func TestCodeWindowCentersOnCaretAndClampsAtEdges(t *testing.T) {
	const start, end, budget = 50, 50 + CodeBlockBudgetBytes*3, CodeBlockBudgetBytes
	cases := []struct {
		name  string
		caret int
		want  CodeRange
	}{
		{name: "near start", caret: start, want: CodeRange{Start: start, End: start + budget}},
		{name: "middle", caret: start + budget, want: CodeRange{Start: start + budget/2, End: start + budget/2 + budget}},
		{name: "at end", caret: end, want: CodeRange{Start: end - budget, End: end}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			window := CodeWindow(start, end, tc.caret, budget)
			got, ok := window.RangeAt(0)
			if !window.Compact() || window.RangeCount() != 1 || !ok || got != tc.want {
				t.Fatalf("CodeWindow(caret=%d) = %+v; want %+v", tc.caret, window, tc.want)
			}
		})
	}
}

func TestCodeWindowWithoutCaretKeepsBothEnds(t *testing.T) {
	const start, end, budget = 25, 25 + CodeBlockBudgetBytes*2, CodeBlockBudgetBytes
	window := CodeWindow(start, end, -1, budget)
	wantFirst := CodeRange{Start: start, End: start + budget/2}
	wantSecond := CodeRange{Start: end - budget/2, End: end}
	first, firstOK := window.RangeAt(0)
	second, secondOK := window.RangeAt(1)
	if !window.Compact() || window.RangeCount() != 2 || !firstOK || !secondOK || first != wantFirst || second != wantSecond {
		t.Fatalf("CodeWindow(no caret) = %+v; want [%+v %+v]", window, wantFirst, wantSecond)
	}
}

func TestCodeLineInRangesHandlesContentAndEmptyLines(t *testing.T) {
	window := CodeWindow(20, 30, -1, CodeBlockBudgetBytes)
	cases := []struct {
		line CodeLine
		want bool
	}{
		{CodeLine{Start: 19, End: 21, ByteLength: 2}, true},
		{CodeLine{Start: 30, End: 32, ByteLength: 2}, false},
		{CodeLine{Start: 24, End: 24, ByteLength: 0}, true},
		{CodeLine{Start: 30, End: 30, ByteLength: 0}, false},
	}
	for _, tc := range cases {
		if got := CodeLineInRanges(tc.line, window); got != tc.want {
			t.Errorf("CodeLineInRanges(%+v) = %v, want %v", tc.line, got, tc.want)
		}
	}
}

func TestCodeLineInRangesSkipsOmittedMiddle(t *testing.T) {
	window := CodeWindow(0, 100, -1, 20)
	cases := []struct {
		line CodeLine
		want bool
	}{
		{CodeLine{Start: 5, End: 8, ByteLength: 3}, true},
		{CodeLine{Start: 20, End: 25, ByteLength: 5}, false},
		{CodeLine{Start: 95, End: 100, ByteLength: 5}, true},
	}
	for _, tc := range cases {
		if got := CodeLineInRanges(tc.line, window); got != tc.want {
			t.Errorf("CodeLineInRanges(%+v) = %v, want %v", tc.line, got, tc.want)
		}
	}
}

func TestCodeOmittedLabel(t *testing.T) {
	if got, want := CodeOmittedLabel(1234), "… 1234 source bytes omitted …"; got != want {
		t.Fatalf("CodeOmittedLabel() = %q, want %q", got, want)
	}
}

type testPieceMap []MappedPiece

func (m testPieceMap) MappedPieceCount() int           { return len(m) }
func (m testPieceMap) MappedPieceAt(i int) MappedPiece { return m[i] }

func TestSourceAndDisplayMappingPreservesUTF8AndUTF16Boundaries(t *testing.T) {
	mapper := testPieceMap{
		{Kind: MappingText, SourceStart: 0, SourceEnd: 6, DisplayStart: 0, DisplayEnd: 4, Text: "a😀b"},
		{Kind: MappingAtom, SourceStart: 7, SourceEnd: 10, DisplayStart: 5, DisplayEnd: 7},
		{Kind: MappingDecoration, SourceStart: 12, SourceEnd: 14, DisplayStart: 7, DisplayEnd: 7},
	}
	if got, ok := SourceToDisplay(mapper, 5); !ok || got != 3 {
		t.Fatalf("SourceToDisplay(5) = %d,%v, want 3,true", got, ok)
	}
	if got, ok := SourceToDisplay(mapper, 7); !ok || got != 5 {
		t.Fatalf("atom start mapping = %d,%v", got, ok)
	}
	if got, ok := SourceToDisplay(mapper, 8); ok || got != 0 {
		t.Fatalf("atom interior mapping = %d,%v, want inaccessible", got, ok)
	}
	if got := DisplayToSource(mapper, 2, false); got != 5 {
		t.Fatalf("surrogate-interior display position = %d, want following rune boundary 5", got)
	}
	if got := DisplayToSource(mapper, 6, false); got != 7 {
		t.Fatalf("DisplayToSource(atom middle) = %d, want nearer start 7", got)
	}
	if got := DisplayToSource(mapper, 7, true); got != 10 {
		t.Fatalf("DisplayToSource(hidden syntax edge, up) = %d, want 10", got)
	}
	if got := DisplayToSource(mapper, 7, false); got != 12 {
		t.Fatalf("DisplayToSource(hidden syntax edge, down) = %d, want 12", got)
	}
	if got, want := CaretStops(mapper), []int{0, 1, 5, 6, 7, 10, 12}; !reflect.DeepEqual(got, want) {
		t.Fatalf("CaretStops = %v, want %v", got, want)
	}
}

func TestDisplayMappingRetainsDecorationAndClampBehavior(t *testing.T) {
	mapper := testPieceMap{
		{Kind: MappingText, SourceStart: 0, SourceEnd: 1, DisplayStart: 0, DisplayEnd: 1, Text: "a"},
		{Kind: MappingDecoration, SourceStart: 4, SourceEnd: 8, DisplayStart: 1, DisplayEnd: 3, Text: "↗↗"},
		{Kind: MappingText, SourceStart: 9, SourceEnd: 10, DisplayStart: 3, DisplayEnd: 4, Text: "b"},
	}
	if got := DisplayToSource(mapper, 2, false); got != 4 {
		t.Fatalf("decoration interior = %d, want anchor 4", got)
	}
	if got, ok := SourceToDisplay(mapper, 6); ok || got != 0 {
		t.Fatalf("hidden source mapping = %d,%v, want inaccessible", got, ok)
	}
	if got := DisplayToSource(mapper, -1, false); got != 0 {
		t.Fatalf("negative display clamp = %d, want first source edge 0", got)
	}
	if got := DisplayToSource(mapper, 10, false); got != 10 {
		t.Fatalf("display-end clamp = %d, want final source edge 10", got)
	}
	if got, want := CaretStops(nil), []int{0}; !reflect.DeepEqual(got, want) {
		t.Fatalf("empty display caret stops = %v, want %v", got, want)
	}
}

func TestProjectHTMLBlockStylesAndMapsSegments(t *testing.T) {
	segments := ProjectHTMLBlock([]HTMLLine{{Offset: 40, Text: `<div><b>Hi</b> there<br>go</div>`}}, Style{Text: s.RGB(20, 30, 40)}, 16)
	if len(segments) != 5 {
		t.Fatalf("got %d segments: %+v", len(segments), segments)
	}
	want := []struct {
		kind HTMLSegmentKind
		text string
	}{
		{HTMLText, "Hi"},
		{HTMLAtom, " "},
		{HTMLText, "there"},
		{HTMLAtom, "\n"},
		{HTMLText, "go"},
	}
	for i, expected := range want {
		got := segments[i]
		if got.Kind != expected.kind || got.Text != expected.text {
			t.Errorf("segment %d = (%d, %q), want (%d, %q)", i, got.Kind, got.Text, expected.kind, expected.text)
		}
	}
	if s.Resolve(segments[0].Style.Style).FontWeight() < 600 {
		t.Errorf("bold tag was not projected into its text style: %+v", segments[0].Style)
	}
	if segments[1].SourceStart != 54 || segments[1].SourceEnd != 55 {
		t.Errorf("collapsed whitespace range = [%d,%d), want [54,55)", segments[1].SourceStart, segments[1].SourceEnd)
	}
}

func TestProjectHTMLBlockPreservesPreAndHidesCommentsAndScripts(t *testing.T) {
	lines := []HTMLLine{
		{Offset: 0, Text: "<pre>one  two"},
		{Offset: 14, Text: "three</pre><script>hidden()"},
		{Offset: 42, Text: "still hidden</script> visible<!-- hidden"},
		{Offset: 83, Text: "hidden too --> done"},
	}
	segments := ProjectHTMLBlock(lines, Style{Mono: "mono"}, 16)
	var got string
	for _, segment := range segments {
		got += segment.Text
	}
	if got != "one  two\nthree\nvisible done" {
		t.Fatalf("projected text = %q", got)
	}
	if len(segments) == 0 || s.Resolve(segments[0].Style.Style).Font() != "mono" {
		t.Errorf("pre style was not resolved: %+v", segments)
	}
}

func TestProjectHTMLBlockReturnsImageRequestsAsValues(t *testing.T) {
	segments := ProjectHTMLBlock([]HTMLLine{{Offset: 7, Text: `<img src="diagram.png" alt="Diagram" width="120" height="60">`}}, Style{}, 16)
	if len(segments) != 1 {
		t.Fatalf("segments = %+v", segments)
	}
	image := segments[0]
	if image.Kind != HTMLImage || image.ImageSource != "diagram.png" || image.Alt != "Diagram" || image.ImageWidth != 120 || image.ImageHeight != 60 {
		t.Fatalf("image projection = %+v", image)
	}
	if image.SourceStart != 7 || image.SourceEnd != 7+len(`<img src="diagram.png" alt="Diagram" width="120" height="60">`) {
		t.Errorf("image range = [%d,%d)", image.SourceStart, image.SourceEnd)
	}
}

func TestResolveInlineStyleAppliesHostPaletteAndSemanticOverrides(t *testing.T) {
	base := Style{
		Text: s.RGB(20, 30, 40), Muted: s.RGB(80, 90, 100), Heading: s.RGB(120, 20, 30),
		Marker: s.RGB(30, 120, 60), Link: s.RGB(20, 60, 180), LinkHover: s.RGB(100, 20, 180),
		InlineCodeText: s.RGB(10, 10, 10), InlineCodeBackground: s.RGB(220, 220, 220),
		MarkBackground: s.RGB(240, 220, 80), Mono: "mono", Font: "body",
	}

	heading := s.Resolve(ResolveInlineStyle(base, InlineStyle{Heading: true, Bold: true}, 16).Style)
	if heading.TextColor() != base.Heading || heading.FontWeight() != 600 {
		t.Fatalf("heading style = %+v", heading)
	}
	invalidInk := base.Link.Mix(base.LinkHover, 0).Mix(base.Muted, .45)
	wantInvalid := ui.Span{Style: s.Of(
		s.TextColor(invalidInk),
		s.FontWeight(0),
		s.Font(""),
		s.FontSize(0),
		s.Italic(false),
		s.Underline(true),
		s.DottedUnderline(true),
		s.Strikethrough(false),
		s.DecorationColor(invalidInk),
		s.DecorationThickness(1),
		s.UnderlineOffset(1.6),
		s.Background(s.Transparent),
		s.Radius(0),
		s.Padding(0, 0),
		s.BaselineShift(0),
	)}
	if got := ResolveInlineStyle(base, InlineStyle{Link: true, LinkInvalid: true}, 16); !reflect.DeepEqual(s.Resolve(got.Style), s.Resolve(wantInvalid.Style)) {
		t.Fatalf("invalid link style = %+v, want dotted underline in %+v", got, wantInvalid)
	}
	hover := s.Resolve(ResolveInlineStyle(base, InlineStyle{Link: true, LinkInvalid: true, LinkHover: true}, 16).Style)
	if hover.TextColor() != base.LinkHover {
		t.Fatalf("hover color = %+v, want %+v", hover.TextColor(), base.LinkHover)
	}
	code := s.Resolve(ResolveInlineStyle(base, InlineStyle{Code: true}, 16).Style)
	if code.Font() != base.Mono || code.FontSize() != 14 || code.Background() != base.InlineCodeBackground || code.TextColor() != base.InlineCodeText {
		t.Fatalf("code style = %+v", code)
	}
	marker := s.Resolve(ResolveInlineStyle(base, InlineStyle{Code: true, Marker: true, Italic: true, Under: true}, 16).Style)
	if marker.Font() != base.Font || marker.TextColor() != base.Marker || marker.Italic() || marker.Underline() || marker.Background() != s.Transparent {
		t.Fatalf("revealed marker style = %+v", marker)
	}
	sub := s.Resolve(ResolveInlineStyle(base, InlineStyle{Sub: true}, 16).Style)
	if sub.FontSize() != 12 || sub.BaselineShift() >= 0 {
		t.Fatalf("subscript style = %+v", sub)
	}
}

func TestResolveInlineStyleCarriesBodyAndMonoWeights(t *testing.T) {
	base := Style{Text: s.RGB(20, 30, 40), Font: "body", Mono: "mono", BodyWeight: 500, MonoWeight: 700}

	body := s.Resolve(ResolveInlineStyle(base, InlineStyle{}, 16).Style)
	if body.FontWeight() != 500 {
		t.Errorf("body weight = %d, want 500", body.FontWeight())
	}
	bold := s.Resolve(ResolveInlineStyle(base, InlineStyle{Bold: true}, 16).Style)
	if bold.FontWeight() != 600 {
		t.Errorf("bold weight = %d, want the 600 step above the body", bold.FontWeight())
	}
	code := s.Resolve(ResolveInlineStyle(base, InlineStyle{Code: true}, 16).Style)
	if code.FontWeight() != 700 {
		t.Errorf("code weight = %d, want 700", code.FontWeight())
	}
	heading := s.Resolve(ResolveInlineStyle(base, InlineStyle{Heading: true}, 16).Style)
	if heading.FontWeight() != 0 {
		t.Errorf("heading span weight = %d, want the heading scale's", heading.FontWeight())
	}
}

func TestLinkUnderlineOffsetScalesWithTheType(t *testing.T) {
	if got := LinkUnderlineOffset(15); got != 1.5 {
		t.Fatalf("offset at 15 DIP = %.2f, want 1.5", got)
	}
	if got := LinkUnderlineOffset(20); got != 2 {
		t.Fatalf("offset at 20 DIP = %.2f, want 2", got)
	}
}

func TestResolveInlineStyleLinkRestAndHover(t *testing.T) {
	base := Style{
		Text: s.RGB(20, 30, 40), Muted: s.RGB(80, 90, 100),
		Link: s.RGB(20, 60, 180), LinkHover: s.RGB(100, 20, 180),
	}
	internal := s.Resolve(ResolveInlineStyle(base, InlineStyle{Link: true}, 15).Style)
	if internal.TextColor() != base.Link || internal.Underline() {
		t.Fatalf("internal link at rest = %+v, want link ink and no underline", internal)
	}
	external := s.Resolve(ResolveInlineStyle(base, InlineStyle{Link: true, LinkExternal: true}, 15).Style)
	if !external.Underline() || external.UnderlineOffset() != 1.5 || external.DecorationThickness() != 1 {
		t.Fatalf("external link at rest = %+v, want a 1 DIP hairline 1.5 below the baseline", external)
	}
	if external.DecorationColor().A == 255 || external.DecorationColor().A == 0 {
		t.Fatalf("external rest underline alpha = %d, want a quiet hairline", external.DecorationColor().A)
	}
	hover := s.Resolve(ResolveInlineStyle(base, InlineStyle{Link: true, LinkGlow: 1}, 15).Style)
	if hover.TextColor() != base.LinkHover || !hover.Underline() || hover.DecorationColor().A != 255 {
		t.Fatalf("hovered internal link = %+v, want the lifted ink and its full underline", hover)
	}
	half := s.Resolve(ResolveInlineStyle(base, InlineStyle{Link: true, LinkGlow: .5}, 15).Style)
	if half.TextColor() == base.Link || half.TextColor() == base.LinkHover {
		t.Fatalf("mid-transition link = %+v, want a mix of rest and hover", half)
	}
}

func TestRendererBuildCarriesBorrowedVisibleSnapshot(t *testing.T) {
	blocks := []Block{{Kind: TextBlock, Bounds: ui.Rect{X: 4, Y: 8, W: 80, H: 20}}}
	behind := []Overlay{{Kind: FillOverlay, Bounds: ui.Rect{W: 3, H: 5}}}
	front := []Overlay{{Kind: StrokeOverlay, Bounds: ui.Rect{X: 1, Y: 1, W: 2, H: 2}}}
	snapshot := RenderSnapshot{
		Revision: 17, Viewport: ui.Rect{X: 2, Y: 3, W: 100, H: 60}, Style: Style{Font: "sans", FontSize: 14},
		Behind: behind, Blocks: blocks, InFront: front,
	}

	frame := (Renderer{}).Build(snapshot, Resources{})
	if frame.Revision != snapshot.Revision || frame.Viewport != snapshot.Viewport || frame.Style != snapshot.Style {
		t.Fatalf("frame metadata = %+v, want snapshot metadata", frame)
	}
	if len(frame.Behind) != 1 || len(frame.Blocks) != 1 || len(frame.InFront) != 1 {
		t.Fatalf("frame layers = %d/%d/%d", len(frame.Behind), len(frame.Blocks), len(frame.InFront))
	}
	if frame.Blocks[0].Kind != blocks[0].Kind || frame.Blocks[0].Bounds != blocks[0].Bounds ||
		frame.Behind[0].Bounds != behind[0].Bounds || frame.InFront[0].Bounds != front[0].Bounds {
		t.Fatalf("frame did not preserve the borrowed view values: %+v", frame)
	}
}

func TestProjectSourceTokensClipsAndFillsGaps(t *testing.T) {
	base := ui.Span{Style: s.TextColor(s.RGB(10, 20, 30))}
	palette := &uieditor.Theme{}
	palette.Tokens[uieditor.TokenKeyword] = uieditor.TokenStyle{Color: s.RGB(200, 10, 20), Bold: true}
	palette.Tokens[uieditor.TokenString] = uieditor.TokenStyle{Color: s.RGB(20, 180, 40)}
	palette.Tokens[uieditor.TokenNumber] = uieditor.TokenStyle{Italic: true}
	runs := ProjectSourceTokens(12, []SourceToken{
		{Start: -2, End: 2, Kind: TokenKeyword},
		{Start: 4, End: 7, Kind: TokenString},
		{Start: 6, End: 9, Kind: TokenComment},
		{Start: 10, End: 30, Kind: TokenNumber},
	}, base, palette)
	want := []struct {
		start, end int
		style      s.Resolved
	}{
		{0, 2, s.Resolve(base.Style, s.TextColor(s.RGB(200, 10, 20)), s.Italic(false), s.FontWeight(700))},
		{2, 4, s.Resolve(base.Style)},
		{4, 7, s.Resolve(base.Style, s.TextColor(s.RGB(20, 180, 40)), s.Italic(false))},
		{7, 10, s.Resolve(base.Style)},
		{10, 12, s.Resolve(base.Style, s.Italic(true))},
	}
	if len(runs) != len(want) {
		t.Fatalf("runs = %+v, want %d", runs, len(want))
	}
	for i, expected := range want {
		if runs[i].Start != expected.start || runs[i].End != expected.end || !reflect.DeepEqual(s.Resolve(runs[i].Style.Style), expected.style) {
			t.Fatalf("run %d = %+v, want [%d,%d) %+v", i, runs[i], expected.start, expected.end, expected.style)
		}
	}
}

func TestVisibleRangeUsesHalfOpenIndexIntervalAndIncludesBoundary(t *testing.T) {
	blocks := []VerticalBounds{{Y: 0, H: 10}, {Y: 10, H: 10}, {Y: 20, H: 10}, {Y: 30, H: 10}}
	boundsAt := func(i int) VerticalBounds { return blocks[i] }
	cases := []struct {
		name        string
		top, bottom float32
		start, end  int
	}{
		{name: "middle block", top: 11, bottom: 19, start: 1, end: 2},
		{name: "touching bounds", top: 10, bottom: 20, start: 0, end: 3},
		{name: "after document", top: 50, bottom: 60, start: 4, end: 4},
		{name: "before document", top: -20, bottom: -1, start: 0, end: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			start, end := VisibleRange(len(blocks), boundsAt, tc.top, tc.bottom)
			if start != tc.start || end != tc.end {
				t.Fatalf("VisibleRange = [%d,%d), want [%d,%d)", start, end, tc.start, tc.end)
			}
		})
	}
}

func TestVisibleRangeHandlesEmptyAndInvalidInput(t *testing.T) {
	if start, end := VisibleRange(0, func(int) VerticalBounds { return VerticalBounds{} }, 0, 1); start != 0 || end != 0 {
		t.Fatalf("empty range = [%d,%d)", start, end)
	}
	if start, end := VisibleRange(2, nil, 0, 1); start != 0 || end != 0 {
		t.Fatalf("nil callback range = [%d,%d)", start, end)
	}
	if start, end := VisibleRange(2, func(int) VerticalBounds { return VerticalBounds{} }, 2, 1); start != 0 || end != 0 {
		t.Fatalf("reversed viewport range = [%d,%d)", start, end)
	}
}
