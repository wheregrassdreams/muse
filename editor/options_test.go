package editor

import (
	"io/fs"
	"reflect"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/editor/core/markdown/diagrams"
	tablemodel "github.com/wheregrassdreams/tarn/editor/core/markdown/table"
	"github.com/wheregrassdreams/tarn/editor/ports"
	core "github.com/wheregrassdreams/tarn/internal/editor"
)

type testImageCache struct{}

func (testImageCache) Read(string) ([]byte, error) { return nil, nil }
func (testImageCache) Write(string, []byte) error  { return nil }
func (testImageCache) Delete(string) error         { return nil }

type testLocalFiles struct{}

func (testLocalFiles) Stat(string) (fs.FileInfo, error)    { return nil, nil }
func (testLocalFiles) ReadFile(string) ([]byte, error)     { return nil, nil }
func (testLocalFiles) EvalSymlinks(string) (string, error) { return "", nil }

type testSourceFilter struct{}

func (testSourceFilter) SpanOf(string) ports.SourceSpan { return ports.SourceSpan{} }

type testFileKindResolver struct{}

func (testFileKindResolver) IsImagePath(string) bool            { return false }
func (testFileKindResolver) IsMarkdownDocumentPath(string) bool { return true }
func (testFileKindResolver) IsMarkdownPath(string) bool         { return true }
func (testFileKindResolver) CodeLanguageFor(string) string      { return "text" }

type testWikiLinkProvider struct{}

func (testWikiLinkProvider) Suggestions(string) []ports.WikiSuggestion { return nil }
func (testWikiLinkProvider) LinkText(string, []string) string          { return "" }
func (testWikiLinkProvider) LinkTexts([]string) map[string]string      { return nil }

type testLinkResolver struct{}

func (testLinkResolver) TargetState(string, string) ports.LinkTargetState {
	return ports.LinkTargetUnknown
}
func (testLinkResolver) ResolveEmbed(string, string) (string, string, bool) {
	return "", "", false
}

type testSuggestionRanker struct{}

func (testSuggestionRanker) Rank(string, []ports.SuggestionCandidate) []ports.RankedSuggestion {
	return nil
}

func TestCoreOptionsMapsAllGroups(t *testing.T) {
	noop := func() {}
	onChange := func() {}
	onClose := func() {}
	onCopied := func(string) {}
	resolve := func(src, base, root string) string { return src }
	readClip := func() transfer.Data { return transfer.Data{} }
	writeClip := func(transfer.Data) {}
	linkNavigates := func(string) bool { return true }
	suggestions := func(string) []string { return nil }
	thumbnail := func(string, float32) *ui.Bitmap { return nil }
	createNote := func(string) (string, error) { return "", nil }
	hover := func(string, int, int) {}
	embed := func(string, string) (string, string, bool) { return "", "", false }

	opts := Options{
		Behavior: Behavior{
			FontSize:                17,
			LineHeight:              1.6,
			DisableSmartTypography:  true,
			SoftBreaksAsSpaces:      true,
			PreserveTypedLineBreaks: true,
			VimBlockWalk:            BlockWalkOneStop,
			HeadingMarkerReveal:     true,
			CursorFade:              true,
			SmoothCursor:            true,
			HideMouseCursor:         true,
			SmoothPageJumps:         true,
			SearchMatchPulse:        true,
			VimYankFlash:            true,
			Font:                    "Body",
			MonoFont:                "Mono",
			HeadingFont:             "Head",
			BodyWeight:              500,
			MonoWeight:              400,
			HeadingWeightH12:        600,
			HeadingWeightH36:        700,
			MaxWidth:                800,
			PadX:                    24,
			TopInset:                48,
			HideFrontmatter:         true,
			SourceFilter:            testSourceFilter{},
			Code:                    "go",
			OnChange:                onChange,
			OnClose:                 onClose,
			OnCopied:                onCopied,
		},
		Theme: Theme{Radius: 10},
		Text: Text{
			Placeholder: "placeholder",
			Label:       "label",
		},
		Assets: Assets{
			BaseDir:          "base",
			AssetRoot:        "root",
			ResolveImage:     resolve,
			ImageCache:       testImageCache{},
			LocalFiles:       testLocalFiles{},
			ReadClipboard:    readClip,
			WriteClipboard:   writeClip,
			FileKindResolver: testFileKindResolver{},
		},
		Links: Links{
			Wikilinks:                   true,
			CurrentPath:                 "/note.md",
			LinkContext:                 "context",
			LinkRevision:                7,
			LinkNavigates:               linkNavigates,
			WikiLinkSuggestions:         suggestions,
			WikiLinkSuggestionThumbnail: thumbnail,
			WikiLinkCreateNote:          createNote,
			OnWikiLinkHover:             hover,
			ResolveWikiEmbed:            embed,
			WikiLinkProvider:            testWikiLinkProvider{},
			LinkResolver:                testLinkResolver{},
			SuggestionRanker:            testSuggestionRanker{},
		},
		Host: HostFuncs{
			InvalidateFunc: noop,
			OpenLinkFunc:   func(string) {},
			SaveImageFunc:  func([]byte, string) (string, error) { return "", nil },
			DropFilesFunc:  func([]string) {},
			PreviewFunc:    func(PreviewKind, any) {},
		},
	}

	co := coreOptions(opts)
	if co.FontSize != 17 || co.LineHeight != 1.6 || !co.DisableSmartTypography ||
		!co.SoftBreaksAsSpaces || !co.PreserveTypedLineBreaks ||
		co.VimBlockWalk != core.VimWalkOneStop || !co.HeadingMarkerReveal ||
		!co.CursorFade || !co.SmoothCursor || !co.HideMouseCursor ||
		!co.SmoothPageJumps || !co.SearchMatchPulse || !co.VimYankFlash {
		t.Fatalf("Behavior interaction mapping mismatch: %+v", co)
	}
	if co.Font != "Body" || co.MonoFont != "Mono" || co.HeadingFont != "Head" ||
		co.BodyWeight != 500 || co.MonoWeight != 400 ||
		co.HeadingWeightH12 != 600 || co.HeadingWeightH36 != 700 ||
		co.MaxWidth != 800 || co.PadX != 24 || co.TopInset != 48 ||
		!co.HideFrontmatter || co.SourceFilter == nil || co.Code != "go" {
		t.Fatalf("Behavior typography/layout mapping mismatch: %+v", co)
	}
	if co.OnChange == nil || co.OnClose == nil || co.OnCopied == nil {
		t.Fatal("Behavior lifecycle callbacks were not mapped")
	}
	if co.MainRadius != 10 {
		t.Fatalf("Theme.Radius mapped to MainRadius = %v, want 10", co.MainRadius)
	}
	if co.Placeholder != "placeholder" || co.Label != "label" {
		t.Fatalf("Text mapping = %q/%q", co.Placeholder, co.Label)
	}
	if co.BaseDir != "base" || co.AssetRoot != "root" ||
		co.ResolveImage == nil || co.ImageCacheStore == nil ||
		co.ImageLocalFiles == nil || co.ReadClipboard == nil || co.WriteClipboard == nil ||
		co.FileKindResolver == nil {
		t.Fatal("Assets mapping is incomplete")
	}
	if !co.Wikilinks || co.CurrentPath != "/note.md" || co.LinkContext != "context" ||
		co.LinkRevision != 7 || co.LinkNavigates == nil ||
		co.WikiLinkSuggestions == nil || co.WikiLinkSuggestionThumbnail == nil ||
		co.WikiLinkCreateNote == nil || co.OnWikiLinkHover == nil ||
		co.ResolveWikiEmbed == nil || co.WikiLinkProvider == nil ||
		co.LinkResolver == nil || co.SuggestionRanker == nil {
		t.Fatal("Links mapping is incomplete")
	}
	if co.Invalidate == nil || co.OnLink == nil || co.SaveImage == nil || co.OnDropFiles == nil ||
		co.OnImagePreview == nil || co.OnDiagramPreview == nil || co.OnTablePreview == nil {
		t.Fatal("Host mapping is incomplete")
	}
}

func TestZeroOptionsAndPartialHostLeaveCallbacksUnset(t *testing.T) {
	zero := coreOptions(Options{})
	if zero.VimBlockWalk != core.VimWalkLines {
		t.Fatalf("zero VimBlockWalk = %v, want lines", zero.VimBlockWalk)
	}
	if zero.Invalidate != nil || zero.OnLink != nil || zero.SaveImage != nil ||
		zero.OnDropFiles != nil || zero.OnImagePreview != nil ||
		zero.OnDiagramPreview != nil || zero.OnTablePreview != nil {
		t.Fatal("zero Options mapped host callbacks")
	}
	if zero.SourceFilter != nil || zero.FileKindResolver != nil ||
		zero.WikiLinkProvider != nil || zero.LinkResolver != nil || zero.SuggestionRanker != nil {
		t.Fatal("zero Options mapped domain ports")
	}

	host := coreOptions(Options{Host: HostFuncs{InvalidateFunc: func() {}}})
	if host.Invalidate == nil {
		t.Fatal("HostFuncs.InvalidateFunc was not mapped")
	}
	if host.SaveImage != nil || host.OnDropFiles != nil || host.OnImagePreview != nil ||
		host.OnDiagramPreview != nil || host.OnTablePreview != nil {
		t.Fatal("nil HostFuncs fields were mapped as callbacks")
	}
}

func TestHostPreviewPayloadsArePublic(t *testing.T) {
	var gotKind PreviewKind
	var gotPayload any
	co := coreOptions(Options{Host: HostFuncs{PreviewFunc: func(kind PreviewKind, payload any) {
		gotKind, gotPayload = kind, payload
	}}})

	co.OnImagePreview("picture.png")
	if gotKind != PreviewImage || gotPayload != "picture.png" {
		t.Fatalf("image preview = %v %#v", gotKind, gotPayload)
	}

	co.OnDiagramPreview("graph LR", diagrams.Result{
		Width: 10, Height: 20, Shapes: "shapes",
		Labels: []diagrams.Label{{X: 1, Y: 2, Size: 3, Bold: true, Anchor: 4, Text: "A"}},
	})
	if gotKind != PreviewDiagram {
		t.Fatalf("diagram preview kind = %v", gotKind)
	}
	diagram, ok := gotPayload.(DiagramPreview)
	if !ok || diagram.Source != "graph LR" || diagram.Width != 10 || diagram.Height != 20 ||
		diagram.Shapes != "shapes" || len(diagram.Labels) != 1 || diagram.Labels[0].Text != "A" {
		t.Fatalf("diagram preview payload = %#v", gotPayload)
	}

	co.OnTablePreview(core.TableSnapshot{
		Cells:      [][]string{{"a", "b"}},
		Alignments: []tablemodel.Alignment{tablemodel.AlignmentRight},
		HeaderRows: 1,
	})
	if gotKind != PreviewTable {
		t.Fatalf("table preview kind = %v", gotKind)
	}
	table, ok := gotPayload.(TablePreview)
	if !ok || table.Rows() != 1 || table.Columns() != 2 || table.HeaderRows != 1 ||
		!reflect.DeepEqual(table.Alignments, []Alignment{AlignmentRight}) {
		t.Fatalf("table preview payload = %#v", gotPayload)
	}
}
