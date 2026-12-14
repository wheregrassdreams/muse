package example

import (
	"strings"
	"testing"
)

func TestPublicFacadeHeadlessExample(t *testing.T) {
	ed, opts := build()
	defer ed.Close()

	if got, want := ed.Source(), "# Demo\n\nEdited through SetSource.\n"; got != want {
		t.Fatalf("source = %q, want %q", got, want)
	}
	tester := mount(ed, opts)
	img := tester.Image()
	if img == nil || img.Bounds().Dx() != 960 || img.Bounds().Dy() != 640 {
		t.Fatalf("rendered image = %v, want 960x640", img)
	}

	ed.Replace(0, 0, "preface\n\n")
	if got := ed.Source(); !strings.HasPrefix(got, "preface\n\n# Demo") {
		t.Fatalf("source after Replace = %q, want preface prefix", got)
	}
}
