//go:build e2e

package e2e_test

// Remaining UI end-to-end flows migrated from the in-package nativeui suite.
// Each scenario still drives the shipped App view through the headless UI
// tester and observes documents, disk, caret, and editor selections exactly as
// a user would; the e2e-tagged nativeui.E2EApp adapter supplies assembly and
// the few seams (save dialog, find/replace host) that tests have to inject.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/nativeui"
	findreplaceui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/search/findreplace"
)

func e2eWorkspace(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	one := filepath.Join(dir, "周报.md")
	src := "# 缪斯周报\n\n## 本周进展\n\n- 原始行\n\n> 所写，即所见。\n"
	if err := os.WriteFile(one, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, one
}

func TestE2ESaveUntitledViaDialog(t *testing.T) {
	app := nativeui.NewE2EUntitledApp(t)
	tt := ui.NewTester(app.View, 1200, 800)
	tt.Frame()
	tt.Frame()

	// A new window is an empty document with the caret in it: type away.
	app.NoteEditor().FocusCommands().Focus()
	tt.Frame()
	tt.Type("# E2E 已验证")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Type("正文")
	tt.Frame()
	if got := app.DocumentSource(); got != "# E2E 已验证\n正文" {
		t.Fatalf("source = %q", got)
	}

	dir := t.TempDir()
	target := filepath.Join(dir, "e2e-untitled.md")
	app.StubSaveDialog(t, target)

	app.Save()
	tt.Frame()

	b := []byte(nativeui.WaitFileContains(t, target, "E2E 已验证"))
	if !strings.Contains(string(b), "# E2E 已验证\n正文") {
		t.Fatalf("saved doc missing typed text; got:\n%s", b)
	}
	deadline := time.Now().Add(2 * time.Second)
	for app.DocumentPath() != target && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := app.DocumentPath(); got != target {
		t.Fatalf("DocumentPath() = %q, want %q", got, target)
	}
}

func TestE2ESwitchFilesKeepsSavedState(t *testing.T) {
	dir, one := e2eWorkspace(t)
	two := filepath.Join(dir, "notes.md")
	if err := os.WriteFile(two, []byte("# 笔记\n\n第二份文档。\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	app := nativeui.NewE2EApp(t, dir)
	app.SetWorkspace(dir)
	tt := ui.NewTester(app.View, 1200, 800)
	tt.Frame()

	app.ClickTreeRow(t, tt, "周报")
	tt.Frame()
	app.ClickSource(t, tt, "原始行")
	tt.Key(0, ui.KeyEnd)
	tt.Type(" 已保存再切走")
	tt.Frame()
	app.Save()
	nativeui.WaitFileContains(t, one, "已保存再切走")
	if app.NoteEditor().Snapshot().Dirty {
		t.Fatal("dirty after save")
	}

	app.ClickTreeRow(t, tt, "notes")
	tt.Frame()
	if app.DocumentPath() != two || !strings.Contains(app.DocumentSource(), "第二份文档。") {
		t.Fatalf("notes.md not opened: path=%q source=%q", app.DocumentPath(), app.DocumentSource())
	}
	app.ClickTreeRow(t, tt, "周报")
	tt.Frame()
	if !strings.Contains(app.DocumentSource(), "已保存再切走") {
		t.Fatalf("saved edit not loaded after switching back: %q", app.DocumentSource())
	}
	if app.DocumentPath() != one {
		t.Fatalf("DocumentPath() = %q, want %q", app.DocumentPath(), one)
	}
}

func TestE2ETableCmdEnterAddsRow(t *testing.T) {
	dir := t.TempDir()
	one := filepath.Join(dir, "表.md")
	if err := os.WriteFile(one, []byte("| a | b |\n| --- | --- |\n| 1 | 2 |\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := nativeui.NewE2EApp(t, dir)
	app.SetWorkspace(dir)
	tt := ui.NewTester(app.View, 1200, 800)
	tt.Frame()
	app.ClickTreeRow(t, tt, "表")
	tt.Frame()
	app.ClickSource(t, tt, "1 |")
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	tt.Type("新行")
	tt.Frame()
	app.Save()
	got := nativeui.WaitFileContains(t, one, "新行")
	if !strings.Contains(got, "新行") {
		t.Fatalf("saved table missing the new row; got:\n%s", got)
	}
	body := got
	if _, after, ok := strings.Cut(body, "---\n\n"); ok {
		body = after
	}
	lines := strings.Split(strings.TrimRight(body, "\n"), "\n")
	if len(lines) != 4 {
		t.Fatalf("expected header+alignment+2 body rows, got %d lines:\n%s", len(lines), got)
	}
	if !strings.HasPrefix(lines[3], "| 新行") {
		t.Fatalf("new row = %q", lines[3])
	}
}

func TestE2EWindowsLineEndingsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	one := filepath.Join(dir, "crlf.md")
	if err := os.WriteFile(one, []byte("# 标题\r\n\r\n正文\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := nativeui.NewE2EApp(t, dir)
	app.SetWorkspace(dir)
	tt := ui.NewTester(app.View, 1200, 800)
	tt.Frame()
	app.ClickTreeRow(t, tt, "crlf")
	tt.Frame()
	if strings.Contains(app.DocumentSource(), "\r") {
		t.Fatalf("the editor sees carriage returns: %q", app.DocumentSource())
	}
	app.ClickSource(t, tt, "正文")
	tt.Key(0, ui.KeyEnd)
	tt.Type("。")
	tt.Frame()
	app.Save()
	got := nativeui.WaitFileContains(t, one, "正文。")
	if !strings.HasSuffix(got, "# 标题\r\n\r\n正文。\r\n") {
		t.Fatalf("saved body did not preserve Windows line endings: %q", got)
	}
}

func TestOutlineClickMovesCaret(t *testing.T) {
	app := nativeui.NewE2EBareApp()
	app.LoadSource(t, "# 一\n\n正文\n\n## 二\n\n更多\n")
	app.ToggleOutline()
	tt := ui.NewTester(app.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("二"); err != nil {
		t.Fatalf("outline row: %v", err)
	}
	tt.Frame()
	if want := strings.Index(app.DocumentSource(), "二"); app.NoteEditor().NavigationCommands().Caret() != want {
		t.Fatalf("caret = %d, want %d", app.NoteEditor().NavigationCommands().Caret(), want)
	}
}

func TestFindReplaceSelectsMatch(t *testing.T) {
	app := nativeui.NewE2EBareApp()
	app.LoadSource(t, "第一段 Muse\n\n第二段 muse 结束\n")
	find := app.NewFindReplaceHost(t)
	find.Apply(findreplaceui.Action{Kind: findreplaceui.QueryChanged, Query: "muse"})
	if count := len(find.Snapshot().Matches); count != 2 {
		t.Fatalf("matches = %d, want 2", count)
	}
	find.Apply(findreplaceui.Action{Kind: findreplaceui.OpenMatch, Index: 1})
	if got := app.NoteEditor().ClipboardCommands().SelectedText(); got != "muse" {
		t.Fatalf("selected %q", got)
	}
}

func TestAIEditIsUndoable(t *testing.T) {
	app := nativeui.NewE2EBareApp()
	app.LoadSource(t, "原文。\n")
	tt := ui.NewTester(app.View, 1200, 800)
	tt.Frame()
	if err := app.NoteEditor().ReplaceUser("原文。\n\nAI 新增。\n"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !app.NoteEditor().Snapshot().Dirty || app.DocumentSource() != "原文。\n\nAI 新增。\n" {
		t.Fatalf("tool edit not applied: dirty=%v source=%q", app.NoteEditor().Snapshot().Dirty, app.DocumentSource())
	}
	app.NoteEditor().Undo()
	tt.Frame()
	if app.DocumentSource() != "原文。\n" {
		t.Fatalf("undo left %q", app.DocumentSource())
	}
}

func TestCodeFilesOpenAsCode(t *testing.T) {
	app := nativeui.NewE2EBareApp()
	if app.CodeLanguageFor("a.md") != "" || app.CodeLanguageFor("README") != "" {
		t.Fatal("Markdown files open as code")
	}
	if app.CodeLanguageFor("main.go") == "" || app.CodeLanguageFor("notes.txt") != "text" {
		t.Fatalf("code files: go=%q txt=%q", app.CodeLanguageFor("main.go"), app.CodeLanguageFor("notes.txt"))
	}
}

func TestSearchReplace(t *testing.T) {
	app := nativeui.NewE2EBareApp()
	app.LoadSource(t, "cat and cat and Cat\n")
	find := app.NewFindReplaceHost(t)
	find.Apply(findreplaceui.Action{Kind: findreplaceui.QueryChanged, Query: "cat"})
	find.Apply(findreplaceui.Action{Kind: findreplaceui.ReplacementChanged, Text: "dog"})
	find.Apply(findreplaceui.Action{Kind: findreplaceui.OpenMatch, Index: 1})
	find.Apply(findreplaceui.Action{Kind: findreplaceui.ReplaceOne})
	if got := app.DocumentSource(); got != "cat and dog and Cat\n" {
		t.Fatalf("replace one: %q", got)
	}
	find.Apply(findreplaceui.Action{Kind: findreplaceui.ReplaceAll})
	if got := app.DocumentSource(); got != "dog and dog and dog\n" {
		t.Fatalf("replace all: %q", got)
	}
	app.NoteEditor().Undo()
	if got := app.DocumentSource(); got != "cat and dog and Cat\n" {
		t.Fatalf("undo replace all: %q", got)
	}
}
