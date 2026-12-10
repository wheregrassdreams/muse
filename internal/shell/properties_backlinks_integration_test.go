package shell

import (
	"path/filepath"
	"testing"
	"time"
)

func TestPropertyBacklinksUseSharedSourceProjection(t *testing.T) {
	a, tt, _ := runtimeFixtureWithNotes(t, map[string]string{
		"Source.md": "first [[note]] and later [[note]]",
	})
	a.features.properties.Open()
	// The sheet slides in the panel's own way, so the clock moves past the
	// motion before the tree is read or clicked in.
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()

	sources := a.currentBacklinkSources()
	if len(sources) != 1 {
		t.Fatalf("source projection has %d rows, want 1: %+v", len(sources), sources)
	}
	if got := sources[0]; got.Source != "Source.md" || got.Count != 2 || got.Start <= 0 {
		t.Fatalf("unexpected grouped source: %+v", got)
	}
	// The count is its own quiet number in the row (§10), not a suffix baked
	// into the name, so both strings are on the card.
	if !tt.HasText("Source") || !tt.HasText("（2 处）") {
		t.Fatalf("property backlinks card did not display grouped count: %q", tt.Texts())
	}
	targetPath := a.documentPath()
	if err := tt.Click("属性反向链接：Source.md"); err != nil {
		t.Fatalf("click grouped property backlink: %v", err)
	}
	if filepath.Clean(a.documentPath()) != filepath.Join(a.root, "Source.md") || a.indexedOffset != sources[0].Start {
		t.Fatalf("grouped backlink did not navigate to first link: path=%q offset=%d want path=%q offset=%d", a.documentPath(), a.indexedOffset, filepath.Join(a.root, "Source.md"), sources[0].Start)
	}
	// Keep the original target selected while checking live index updates below.
	setDocumentPathForTest(a, targetPath)
	a.features.properties.Open()
	tt.Frame()

	if err := a.workspace.vault.ApplyActiveDocument(filepath.Join(a.root, "Source.md"), "link changed to [[another-note]]"); err != nil {
		t.Fatal(err)
	}
	a.workspace.vaultSnapshot = a.workspace.vault.Snapshot()
	tt.Frame()
	if got := a.currentBacklinkSources(); len(got) != 0 {
		t.Fatalf("property projection retained stale links after target changed: %+v", got)
	}
	if !tt.HasText("无数值") {
		t.Fatalf("empty backlinks state was not rendered after index update: %q", tt.Texts())
	}

	if err := a.workspace.vault.ApplyActiveDocument(filepath.Join(a.root, "Source.md"), "[[note]]"); err != nil {
		t.Fatal(err)
	}
	a.workspace.vaultSnapshot = a.workspace.vault.Snapshot()
	tt.Frame()
	if got := a.currentBacklinkSources(); len(got) != 1 || got[0].Count != 1 {
		t.Fatalf("property projection did not reflect changed link count: %+v", got)
	}
	if tt.HasText("（2 处）") {
		t.Fatalf("property card retained stale grouped count after index update: %q", tt.Texts())
	}
}
