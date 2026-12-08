package types

import (
	"testing"
)

func TestIsTextDataRejectsBinaryContent(t *testing.T) {
	for _, data := range [][]byte{
		{'a', 0, 'b'},
		{0xff, 0xfe},
	} {
		if IsTextData(data) {
			t.Errorf("IsTextData(%v) = true, want false", data)
		}
	}
	if !IsTextData(nil) || !IsTextData([]byte("plain text 中文")) {
		t.Fatal("IsTextData rejected empty or valid UTF-8 text")
	}
}

func TestLookupKnownAndFallback(t *testing.T) {
	r := NewRegistry()

	if tp, ok := r.Lookup(".md"); !ok || tp.ID != "markdown" {
		t.Errorf(".md -> %v %v, want markdown", tp, ok)
	}
	// Case does not matter.
	if tp, ok := r.Lookup(".TXT"); !ok || tp.ID != "text" {
		t.Errorf(".TXT -> %v %v, want text", tp, ok)
	}
	// An unknown but text-editable extension opens as plain text.
	if tp, ok := r.Lookup(".rs"); !ok || tp.ID != "text" {
		t.Errorf(".rs -> %v %v, want the text fallback", tp, ok)
	}
	// A registered binary format resolves to its own type, not the text
	// fallback and not a refusal.
	if tp, ok := r.Lookup(".png"); !ok || tp.ID != "media" || tp.Surface != MediaSurface {
		t.Errorf(".png -> %v %v, want the media type", tp, ok)
	}
}

func TestResolveSelectsParserWithoutParsing(t *testing.T) {
	r := NewRegistry()
	tp, err := r.Resolve("notes.txt")
	if err != nil {
		t.Fatal(err)
	}
	if tp.ID != "text" || !tp.Editable || tp.Parser != TextParser {
		t.Errorf("type = %+v, want editable text", tp)
	}
	if tp, err := r.Resolve("note.md"); err != nil || tp.Parser != MarkdownParser {
		t.Errorf("Markdown parser selection = %v, %v", tp, err)
	}
}

func TestResolveSelectsMediaWithoutAParser(t *testing.T) {
	r := NewRegistry()
	tp, err := r.Resolve("logo.png")
	if err != nil {
		t.Fatal(err)
	}
	if tp.ID != "media" || tp.Editable || tp.Parser != "" || tp.Surface != MediaSurface {
		t.Errorf("type = %+v, want a read-only media type with no parser", tp)
	}
	if tp.Icon != "wiki-image" || !tp.Previewable {
		t.Errorf("media type = %+v, want the image mark and a preview overlay", tp)
	}
}

func TestMediaOwnsTheEngineImageSet(t *testing.T) {
	r := NewRegistry()
	for _, ext := range ImageExtensions() {
		tp, ok := r.Lookup(ext)
		if !ok || tp.ID != "media" || tp.Surface != MediaSurface {
			t.Errorf("%s -> %+v %v, want the media type", ext, tp, ok)
		}
		if !IsMediaPath("picture" + ext) {
			t.Errorf("IsMediaPath(picture%s) = false", ext)
		}
	}
	if IsMediaPath("note.md") || IsMediaPath("archive.zip") {
		t.Fatal("a note or an unclaimed binary was classified as media")
	}
}

// The note surface is what makes a tab a note; the type registry is the only
// place that answer lives.
func TestNoteTypesDeclareTheNoteSurface(t *testing.T) {
	for _, path := range []string{"note.md", "readme.txt", "main.go"} {
		tp := TypeOfPath(path)
		if tp == nil || tp.Surface != NoteSurface {
			t.Errorf("%s -> %+v, want the note surface", path, tp)
		}
	}
}

// A plugin can claim a new extension, and it wins over the fallback.
func TestRegisterOverrides(t *testing.T) {
	r := NewRegistry()
	r.Register(&Type{ID: "diary", Name: "Diary", Extensions: []string{".diary"}})
	if tp, ok := r.Lookup(".diary"); !ok || tp.ID != "diary" {
		t.Errorf(".diary -> %v %v, want diary", tp, ok)
	} else if tp.Surface != NoteSurface {
		t.Errorf("a plugin type with no surface = %q, want the note surface", tp.Surface)
	}
}

func TestEditableVisibilityUsesRegisteredAllowlist(t *testing.T) {
	r := NewRegistry()
	for _, path := range []string{"note.md", "src/main.go", "config.json5", "README", "Makefile"} {
		if !r.IsEditablePath(path) {
			t.Errorf("IsEditablePath(%q) = false, want true", path)
		}
	}
	for _, path := range []string{"payload.unknown", "photo.png", "archive.zip"} {
		if r.IsEditablePath(path) {
			t.Errorf("IsEditablePath(%q) = true, want false", path)
		}
	}
	if got := r.EditableExtensions(); len(got) == 0 || got[0] == ".md" {
		t.Fatalf("EditableExtensions should be a non-empty suffix list without dots: %v", got)
	}
}

func TestForPathReturnsAnObjectForEveryPath(t *testing.T) {
	cases := []struct {
		path   string
		wantID string
	}{
		{"note.md", "markdown"},
		{"notes/readme.markdown", "markdown"},
		{"draft.mdx", "markdown"},
		{"picture.png", "media"},
		{"favicon.ico", "media"},
		{"photo.heif", "media"},
		{"plain.txt", "text"},
		{"code.rs", "text"},
		{"README", "text"},
		{"manual.pdf", Unknown.ID},
		{"", Unknown.ID},
		{"dir/", Unknown.ID},
		{"/", Unknown.ID},
		{"nested/dir/", Unknown.ID},
	}
	for _, tc := range cases {
		got := ForPath(tc.path)
		if got == nil {
			t.Fatalf("ForPath(%q) = nil, want a non-nil type", tc.path)
		}
		if got.ID != tc.wantID {
			t.Errorf("ForPath(%q).ID = %q, want %q", tc.path, got.ID, tc.wantID)
		}
	}
}

func TestForPathDerivesCategoryAndPreview(t *testing.T) {
	if tp := ForPath("note.md"); !tp.Is(CategoryText) || tp.Category != CategoryText {
		t.Errorf("markdown type = %+v, want the text category", tp)
	}
	if tp := ForPath("picture.png"); !tp.Is(CategoryImage) || tp.Category != CategoryImage {
		t.Errorf("png type = %+v, want the image category", tp)
	}
	if got := ForPath("picture.png").Preview(); got != PreviewImage {
		t.Errorf("image preview = %v, want %v", got, PreviewImage)
	}
	if got := ForPath("note.md").Preview(); got != PreviewNone {
		t.Errorf("note preview = %v, want %v", got, PreviewNone)
	}
	if got := ForPath("manual.pdf").Preview(); got != PreviewNone {
		t.Errorf("unknown preview = %v, want %v", got, PreviewNone)
	}
}

func TestPreviewKindFollowsCategory(t *testing.T) {
	cases := []struct {
		name string
		typ  *Type
		want PreviewKind
	}{
		{"image", &Type{Category: CategoryImage}, PreviewImage},
		{"audio", &Type{Category: CategoryAudio}, PreviewWaveform},
		{"video", &Type{Category: CategoryVideo}, PreviewPlayer},
		{"data previewable", &Type{Category: CategoryData, Previewable: true}, PreviewDocument},
		{"data plain", &Type{Category: CategoryData}, PreviewNone},
		{"text", &Type{Category: CategoryText}, PreviewNone},
	}
	for _, tc := range cases {
		if got := tc.typ.Preview(); got != tc.want {
			t.Errorf("%s: Preview() = %v, want %v", tc.name, got, tc.want)
		}
	}
	if got := PreviewWaveform.String(); got != "waveform" {
		t.Errorf("PreviewWaveform.String() = %q, want waveform", got)
	}
}

func TestUnknownIsTheReadOnlyEmptyObject(t *testing.T) {
	if Unknown == nil {
		t.Fatal("Unknown is nil")
	}
	if Unknown.ID != "unknown" || Unknown.Name != "File" || Unknown.Icon != "file" || Unknown.Category != CategoryData {
		t.Errorf("Unknown = %+v, want the file empty object", Unknown)
	}
	if !Unknown.IsUnknown() || Unknown.CanEdit() || Unknown.IsMedia() || Unknown.IndexesText() {
		t.Errorf("Unknown capabilities = unknown:%v edit:%v media:%v text:%v, want true/false/false/false",
			Unknown.IsUnknown(), Unknown.CanEdit(), Unknown.IsMedia(), Unknown.IndexesText())
	}
	if got := Unknown.Preview(); got != PreviewNone {
		t.Errorf("Unknown.Preview() = %v, want %v", got, PreviewNone)
	}
}

func TestUnknownIsNotRegistered(t *testing.T) {
	for _, tp := range builtins.Types() {
		if tp.ID == Unknown.ID {
			t.Fatalf("Unknown appears in Types(): %+v", tp)
		}
	}
	if _, ok := builtins.ByID(Unknown.ID); ok {
		t.Fatal("Unknown resolved through ByID")
	}
	if len(Unknown.Extensions) != 0 {
		t.Errorf("Unknown claims extensions %v, want none", Unknown.Extensions)
	}
}

func TestTypeSemanticMethodsAreNilSafe(t *testing.T) {
	var tp *Type
	if tp.Is(CategoryText) {
		t.Error("nil.Is(CategoryText) = true, want false")
	}
	if tp.IsMedia() || tp.CanEdit() || tp.IndexesText() {
		t.Error("nil type reported a capability")
	}
	if !tp.IsUnknown() {
		t.Error("nil.IsUnknown() = false, want true")
	}
	if got := tp.Preview(); got != PreviewNone {
		t.Errorf("nil.Preview() = %v, want %v", got, PreviewNone)
	}
}

func TestIsAcceptsSeveralCategories(t *testing.T) {
	tp := ForPath("note.md")
	if !tp.Is(CategoryImage, CategoryText) {
		t.Error("Is did not match the second category")
	}
	if tp.Is(CategoryImage, CategoryVideo) {
		t.Error("Is matched an unrelated category")
	}
}

func TestTypeOfPathKeepsItsNilContract(t *testing.T) {
	if tp := TypeOfPath("manual.pdf"); tp != nil {
		t.Errorf("TypeOfPath(pdf) = %+v, want nil", tp)
	}
	if tp := TypeOfPath("archive.zip"); tp != nil {
		t.Errorf("TypeOfPath(zip) = %+v, want nil", tp)
	}
	if tp := TypeOfPath("note.md"); tp == nil || tp.ID != "markdown" {
		t.Errorf("TypeOfPath(md) = %+v, want markdown", tp)
	}
	if tp := TypeOfPath("unknown.unknownext"); tp == nil || tp.ID != "text" {
		t.Errorf("TypeOfPath(unknown text ext) = %+v, want the text fallback", tp)
	}
}

func TestImageExtensionsAreSharedWithPathClassification(t *testing.T) {
	for _, ext := range ImageExtensions() {
		if !IsImagePath("image" + ext) {
			t.Errorf("IsImagePath(image%s) = false", ext)
		}
	}
	if IsImagePath("note.md") {
		t.Fatal("markdown path classified as image")
	}
}
