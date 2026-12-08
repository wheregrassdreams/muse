package app

import (
	"os"
	"path/filepath"
	"testing"
)

// TestNewVaultWatcherReturnsNilOnError pins the interface nil. A typed nil
// *watch.Watcher would satisfy `watcher != nil` and panic when the session
// reads Events(); a vault the watcher cannot cover must open without it.
func TestNewVaultWatcherReturnsNilOnError(t *testing.T) {
	file := filepath.Join(t.TempDir(), "note.md")
	if err := os.WriteFile(file, []byte("# note"), 0o600); err != nil {
		t.Fatal(err)
	}
	watcher, err := newVaultWatcher(file)
	if err == nil {
		if watcher != nil {
			_ = watcher.Close()
		}
		t.Fatal("a file root started a watcher")
	}
	if watcher != nil {
		_ = watcher.Close()
		t.Fatal("a failed watcher factory returned a non-nil interface")
	}
}

func TestNewVaultWatcherCoversADirectory(t *testing.T) {
	dir := t.TempDir()
	watcher, err := newVaultWatcher(dir)
	if err != nil {
		t.Skipf("this filesystem cannot be watched: %v", err)
	}
	if watcher == nil {
		t.Fatal("a directory did not start a watcher")
	}
	defer watcher.Close()
}
