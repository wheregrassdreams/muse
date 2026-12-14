//go:build e2e

package e2e_test

// Remaining UI end-to-end flows migrated from the in-package app-package suite.
// Each scenario still drives the shipped App view through the headless UI
// tester and observes documents, disk, caret, and editor selections exactly as
// a user would; the e2e-tagged shell.E2EApp adapter supplies assembly and
// the few seams (save dialog, find/replace host) that tests have to inject.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/shell"
	"github.com/wheregrassdreams/tarn/internal/shell/features/search"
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
	e2eApp := shell.NewE2EUntitledApp(t)
	tt := ui.NewTester(e2eApp.View, 1200, 800)
	tt.Frame()
	tt.Frame()

	// A new window is an empty document with the caret in it: type away.
	e2eApp.NoteEditor().FocusCommands().Focus()
	tt.Frame()
	tt.Type("# E2E 已验证")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Type("正文")
	tt.Frame()
	if got := e2eApp.DocumentSource(); got != "# E2E 已验证\n正文" {
		t.Fatalf("source = %q", got)
	}

	dir := t.TempDir()
	target := filepath.Join(dir, "e2e-untitled.md")
	e2eApp.StubSaveDialog(t, target)

	e2eApp.Save()
	tt.Frame()

	b := []byte(shell.WaitFileContains(t, target, "E2E 已验证"))
	if !strings.Contains(string(b), "# E2E 已验证\n正文") {
		t.Fatalf("saved doc missing typed text; got:\n%s", b)
	}
	deadline := time.Now().Add(2 * time.Second)
	for e2eApp.DocumentPath() != target && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := e2eApp.DocumentPath(); got != target {
		t.Fatalf("DocumentPath() = %q, want %q", got, target)
	}
}

func TestE2ESwitchFilesKeepsSavedState(t *testing.T) {
	dir, one := e2eWorkspace(t)
	two := filepath.Join(dir, "notes.md")
	if err := os.WriteFile(two, []byte("# 笔记\n\n第二份文档。\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	e2eApp := shell.NewE2EApp(t, dir)
	e2eApp.SetWorkspace(dir)
	tt := ui.NewTester(e2eApp.View, 1200, 800)
	tt.Frame()

	e2eApp.ClickTreeRow(t, tt, "周报")
	tt.Frame()
	e2eApp.ClickSource(t, tt, "原始行")
	tt.Key(0, ui.KeyEnd)
	tt.Type(" 已保存再切走")
	tt.Frame()
	e2eApp.Save()
	shell.WaitFileContains(t, one, "已保存再切走")
	if e2eApp.NoteEditor().Snapshot().Dirty {
		t.Fatal("dirty after save")
	}

	e2eApp.ClickTreeRow(t, tt, "notes")
	tt.Frame()
	if e2eApp.DocumentPath() != two || !strings.Contains(e2eApp.DocumentSource(), "第二份文档。") {
		t.Fatalf("notes.md not opened: path=%q source=%q", e2eApp.DocumentPath(), e2eApp.DocumentSource())
	}
	e2eApp.ClickTreeRow(t, tt, "周报")
	tt.Frame()
	if !strings.Contains(e2eApp.DocumentSource(), "已保存再切走") {
		t.Fatalf("saved edit not loaded after switching back: %q", e2eApp.DocumentSource())
	}
	if e2eApp.DocumentPath() != one {
		t.Fatalf("DocumentPath() = %q, want %q", e2eApp.DocumentPath(), one)
	}
}

func TestE2ETableCmdEnterAddsRow(t *testing.T) {
	dir := t.TempDir()
	one := filepath.Join(dir, "表.md")
	if err := os.WriteFile(one, []byte("| a | b |\n| --- | --- |\n| 1 | 2 |\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e2eApp := shell.NewE2EApp(t, dir)
	e2eApp.SetWorkspace(dir)
	tt := ui.NewTester(e2eApp.View, 1200, 800)
	tt.Frame()
	e2eApp.ClickTreeRow(t, tt, "表")
	tt.Frame()
	e2eApp.ClickSource(t, tt, "1 |")
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	tt.Type("新行")
	tt.Frame()
	e2eApp.Save()
	got := shell.WaitFileContains(t, one, "新行")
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
	e2eApp := shell.NewE2EApp(t, dir)
	e2eApp.SetWorkspace(dir)
	tt := ui.NewTester(e2eApp.View, 1200, 800)
	tt.Frame()
	e2eApp.ClickTreeRow(t, tt, "crlf")
	tt.Frame()
	if strings.Contains(e2eApp.DocumentSource(), "\r") {
		t.Fatalf("the editor sees carriage returns: %q", e2eApp.DocumentSource())
	}
	e2eApp.ClickSource(t, tt, "正文")
	tt.Key(0, ui.KeyEnd)
	tt.Type("。")
	tt.Frame()
	e2eApp.Save()
	got := shell.WaitFileContains(t, one, "正文。")
	if !strings.HasSuffix(got, "# 标题\r\n\r\n正文。\r\n") {
		t.Fatalf("saved body did not preserve Windows line endings: %q", got)
	}
}

func TestOutlineClickMovesCaret(t *testing.T) {
	e2eApp := shell.NewE2EBareApp()
	e2eApp.LoadSource(t, "# 一\n\n正文\n\n## 二\n\n更多\n")
	e2eApp.ToggleOutline()
	tt := ui.NewTester(e2eApp.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("二"); err != nil {
		t.Fatalf("outline row: %v", err)
	}
	tt.Frame()
	if want := strings.Index(e2eApp.DocumentSource(), "二"); e2eApp.NoteEditor().NavigationCommands().Caret() != want {
		t.Fatalf("caret = %d, want %d", e2eApp.NoteEditor().NavigationCommands().Caret(), want)
	}
}

func TestFindReplaceSelectsMatch(t *testing.T) {
	e2eApp := shell.NewE2EBareApp()
	e2eApp.LoadSource(t, "第一段 Muse\n\n第二段 muse 结束\n")
	find := e2eApp.NewFindReplaceHost(t)
	find.Apply(search.FindReplaceAction{Kind: search.FindReplaceQueryChanged, Query: "muse"})
	if count := len(find.Snapshot().Matches); count != 2 {
		t.Fatalf("matches = %d, want 2", count)
	}
	find.Apply(search.FindReplaceAction{Kind: search.FindReplaceOpenMatch, Index: 1})
	if got := e2eApp.NoteEditor().ClipboardCommands().SelectedText(); got != "muse" {
		t.Fatalf("selected %q", got)
	}
}

func TestAIEditIsUndoable(t *testing.T) {
	e2eApp := shell.NewE2EBareApp()
	e2eApp.LoadSource(t, "原文。\n")
	tt := ui.NewTester(e2eApp.View, 1200, 800)
	tt.Frame()
	if err := e2eApp.NoteEditor().ReplaceUser("原文。\n\nAI 新增。\n"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !e2eApp.NoteEditor().Snapshot().Dirty || e2eApp.DocumentSource() != "原文。\n\nAI 新增。\n" {
		t.Fatalf("tool edit not applied: dirty=%v source=%q", e2eApp.NoteEditor().Snapshot().Dirty, e2eApp.DocumentSource())
	}
	e2eApp.NoteEditor().Undo()
	tt.Frame()
	if e2eApp.DocumentSource() != "原文。\n" {
		t.Fatalf("undo left %q", e2eApp.DocumentSource())
	}
}

func TestCodeFilesOpenAsCode(t *testing.T) {
	e2eApp := shell.NewE2EBareApp()
	if e2eApp.CodeLanguageFor("a.md") != "" || e2eApp.CodeLanguageFor("README") != "" {
		t.Fatal("Markdown files open as code")
	}
	if e2eApp.CodeLanguageFor("main.go") == "" || e2eApp.CodeLanguageFor("notes.txt") != "text" {
		t.Fatalf("code files: go=%q txt=%q", e2eApp.CodeLanguageFor("main.go"), e2eApp.CodeLanguageFor("notes.txt"))
	}
}

func TestSearchReplace(t *testing.T) {
	e2eApp := shell.NewE2EBareApp()
	e2eApp.LoadSource(t, "cat and cat and Cat\n")
	find := e2eApp.NewFindReplaceHost(t)
	find.Apply(search.FindReplaceAction{Kind: search.FindReplaceQueryChanged, Query: "cat"})
	find.Apply(search.FindReplaceAction{Kind: search.FindReplaceReplacementChanged, Text: "dog"})
	find.Apply(search.FindReplaceAction{Kind: search.FindReplaceOpenMatch, Index: 1})
	find.Apply(search.FindReplaceAction{Kind: search.FindReplaceReplaceOne})
	if got := e2eApp.DocumentSource(); got != "cat and dog and Cat\n" {
		t.Fatalf("replace one: %q", got)
	}
	find.Apply(search.FindReplaceAction{Kind: search.FindReplaceReplaceAll})
	if got := e2eApp.DocumentSource(); got != "dog and dog and dog\n" {
		t.Fatalf("replace all: %q", got)
	}
	e2eApp.NoteEditor().Undo()
	if got := e2eApp.DocumentSource(); got != "cat and dog and Cat\n" {
		t.Fatalf("undo replace all: %q", got)
	}
}
