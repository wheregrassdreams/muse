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

func TestPublicDiffHeadlessExample(t *testing.T) {
	d := buildDiff()
	defer d.Close()

	old, nw := d.Texts()
	if !strings.Contains(old, "editor facade") || !strings.Contains(nw, "DiffView") {
		t.Fatalf("diff texts = %q, %q", old, nw)
	}
	tester := mountDiff(d)
	img := tester.Image()
	if img == nil || img.Bounds().Dx() != 960 || img.Bounds().Dy() != 640 {
		t.Fatalf("rendered diff image = %v, want 960x640", img)
	}

	d.SetTexts("same\n", "same\n")
	tester.Frame()
	tester.Frame()
	if gotOld, gotNew := d.Texts(); gotOld != "same\n" || gotNew != "same\n" {
		t.Fatalf("Texts after SetTexts = %q, %q", gotOld, gotNew)
	}
}

func TestPublicSourceHeadlessExample(t *testing.T) {
	src := buildSource()
	defer src.Close()

	if got := src.Text(); !strings.Contains(got, "package main") {
		t.Fatalf("source text = %q", got)
	}
	tester := mountSource(src)
	img := tester.Image()
	if img == nil || img.Bounds().Dx() != 960 || img.Bounds().Dy() != 640 {
		t.Fatalf("rendered source image = %v, want 960x640", img)
	}
	src.Find("main")
	tester.Frame()
	tester.Frame()
	if count, _ := src.FindMatches(); count != 2 {
		t.Fatalf("source find matches = %d, want 2", count)
	}
	src.SetText("package main\n")
	tester.Frame()
	if got := src.Text(); got != "package main\n" {
		t.Fatalf("source text after SetText = %q", got)
	}
}
