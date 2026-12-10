package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// A dialog call must return at once from the UI thread; these fakes stand in
// for the system pickers, whose real implementations block until chosen.
func TestOpenFileDialogReturnsImmediately(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "one.md")
	if err := os.WriteFile(file, []byte("# One\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := openDialog
	openDialog = func(mygo.OpenDialogOptions) ([]string, error) {
		return []string{file}, nil
	}
	defer func() { openDialog = old }()

	a := New()
	withDocumentPorts(t, a)
	done := make(chan struct{})
	go func() {
		a.openFileDialog()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("openFileDialog blocked")
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && a.documentPath() != file {
		time.Sleep(5 * time.Millisecond)
	}
	if a.documentPath() != file {
		t.Fatalf("path = %q, want %q", a.documentPath(), file)
	}
	if a.statusLine.busy {
		t.Fatal("busy stayed set")
	}
}

func TestOpenFolderDialogReturnsImmediately(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "one.md"), []byte("# One\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := openDialog
	openDialog = func(mygo.OpenDialogOptions) ([]string, error) {
		return []string{dir}, nil
	}
	defer func() { openDialog = old }()

	a := New()
	done := make(chan struct{})
	go func() {
		a.openFolderDialog()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("openFolderDialog blocked")
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && (a.root != dir || a.statusLine.busy) {
		time.Sleep(5 * time.Millisecond)
	}
	if a.root != dir {
		t.Fatalf("root = %q, want %q", a.root, dir)
	}
	if a.statusLine.busy {
		t.Fatal("busy stayed set")
	}
}

// The empty Files surface used to stack a folder button and a "或打开单个文件"
// link. The redesigned sidebar leaves its folder tree empty ("还没有文件夹")
// and opens a vault or a file from the brand row's one workspace menu.
func TestFilesEmptyStateOpensFileOrFolderFromOneButton(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "one.md"), []byte("# One\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := openDialog
	openDialog = func(opts mygo.OpenDialogOptions) ([]string, error) {
		if !opts.Directory {
			t.Error("the folder item should ask for a directory")
		}
		return []string{dir}, nil
	}
	defer func() { openDialog = old }()

	a := New()
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("还没有文件夹") {
		t.Fatalf("empty tree copy missing; texts=%q", tt.Texts())
	}
	if tt.HasText("打开文件或文件夹") || tt.HasText("或打开单个文件") {
		t.Fatal("the retired one-button empty-state copy is still rendered")
	}
	// The brand row's workspace button is the one place that opens a vault or
	// a single file now; its menu must offer both.
	if err := tt.Click("打开文件夹…"); err != nil {
		t.Fatalf("workspace menu: %v", err)
	}
	items := strings.Join(tt.Menu(), ",")
	if !strings.Contains(items, "打开文件…") || !strings.Contains(items, "打开文件夹…") {
		t.Fatalf("menu items = %q", items)
	}
	if err := tt.ChooseMenuItem("打开文件夹…"); err != nil {
		t.Fatalf("choose folder: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && (a.root != dir || a.statusLine.busy) {
		time.Sleep(5 * time.Millisecond)
	}
	if a.root != dir || a.statusLine.busy {
		t.Fatalf("root = %q busy=%v, want %q", a.root, a.statusLine.busy, dir)
	}
}
