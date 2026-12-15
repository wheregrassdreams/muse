package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
	uieditor "github.com/egoist/mygo/ui/editor"
)

func TestNewSourceMapsOptionsToMyGoState(t *testing.T) {
	theme := &uieditor.Theme{}
	font := uieditor.Font{Family: "Test Mono", Size: 14}
	renderFind := func(bar ui.Element, f *uieditor.FindBar) {
		uieditor.DefaultFindBar(bar, f)
	}
	src := NewSource("package main\n", SourceOptions{
		Language:      "go",
		Bindings:      []uieditor.Binding{{Key: ui.KeyF6, Command: uieditor.SelectAll}},
		Theme:         theme,
		Font:          font,
		LineHeight:    1.7,
		TabSize:       2,
		SoftWrap:      true,
		NoLineNumbers: true,
		NoFolding:     true,
		ReadOnly:      true,
		Placeholder:   "code",
		Label:         "Source editor",
		RenderFindBar: renderFind,
	})
	defer src.Close()
	st := src.state
	if st == nil || st.Buffer == nil {
		t.Fatal("Source has no MyGo buffer")
	}
	if lang := st.Buffer.Language(); lang == nil || lang.Name != "Go" {
		t.Fatalf("language = %+v, want Go", lang)
	}
	if len(st.Bindings) != 1 || st.Bindings[0].Key != ui.KeyF6 || st.Bindings[0].Command != uieditor.SelectAll {
		t.Fatalf("bindings = %+v", st.Bindings)
	}
	if st.Theme != theme || st.Font != font || st.LineHeight != 1.7 || st.TabSize != 2 ||
		!st.SoftWrap || st.LineNumbers != uieditor.LineNumbersOff || !st.NoFolding ||
		!st.ReadOnly || st.Placeholder != "code" || st.Label != "Source editor" ||
		st.RenderFindBar == nil {
		t.Fatalf("SourceOptions not mapped: %+v", st)
	}
	if src.Text() != "package main\n" {
		t.Fatalf("Text = %q", src.Text())
	}

	// Path chooses the language when Language is empty.
	byPath := NewSource("{\"a\": 1}", SourceOptions{Path: "data.json"})
	defer byPath.Close()
	if lang := byPath.state.Buffer.Language(); lang == nil || lang.Name != "JSON" {
		t.Fatalf("Path language = %+v, want JSON", lang)
	}

	// Zero options keep MyGo's defaults.
	zero := NewSource("plain", SourceOptions{})
	defer zero.Close()
	if zero.state.Buffer.Language() != nil || zero.state.LineNumbers != uieditor.LineNumbersOn ||
		zero.state.NoFolding || zero.state.ReadOnly || zero.state.Theme != nil {
		t.Fatalf("zero SourceOptions changed MyGo defaults: %+v", zero.state)
	}
}

func TestSourceCloseAndZeroValueSafety(t *testing.T) {
	var nilSrc *Source
	if nilSrc.View() != (ui.Element{}) {
		t.Fatal("nil View returned an element")
	}
	if nilSrc.Text() != "" {
		t.Fatalf("nil Text = %q", nilSrc.Text())
	}
	if count, current := nilSrc.FindMatches(); count != 0 || current != 0 {
		t.Fatalf("nil FindMatches = %d, %d", count, current)
	}
	if nilSrc.Folded() != nil {
		t.Fatalf("nil Folded = %v", nilSrc.Folded())
	}
	nilSrc.SetText("x")
	nilSrc.Find("x")
	nilSrc.Fold(0)
	nilSrc.Unfold(0)
	nilSrc.Close()

	src := NewSource("x", SourceOptions{})
	src.Close()
	src.Close()
	if src.View() != (ui.Element{}) || src.Text() != "" || src.Folded() != nil {
		t.Fatal("closed Source still has state")
	}
	src.SetText("y")
}
