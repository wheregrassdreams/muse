package nativeui

import (
	"testing"

	"github.com/wheregrassdreams/tarn/platform"
	vaulticons "github.com/wheregrassdreams/tarn/vault/iconpreferences"
)

// TestTypeDisplaySharesTheIconStore: a type's icon and its display label are
// entries of one per-vault map, keyed apart, so one save carries both and a
// fresh store reads them back.
func TestTypeDisplaySharesTheIconStore(t *testing.T) {
	cacheDir := t.TempDir()
	vault := t.TempDir()
	repository, err := platform.NewNavIconStore(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	store, err := vaulticons.NewIconPreferences(repository)
	if err != nil {
		t.Fatal(err)
	}
	root := func() string { return vault }
	display := newTypeDisplay(store, root)

	// The picker writes a type's icon under the collection ID itself.
	if err := store.Set(vault, "type:project", "bookmark"); err != nil {
		t.Fatal(err)
	}
	if got := display.iconID("type:project"); got != "bookmark" {
		t.Fatalf("type icon = %q, want the picker's bookmark", got)
	}
	if err := display.setLabel("type:project", "  Bets  "); err != nil {
		t.Fatal(err)
	}
	if got := display.label("type:project"); got != "Bets" {
		t.Fatalf("display label = %q, want the trimmed draft", got)
	}

	// A store built over the same cache, as a restart does, sees both.
	restarted, err := platform.NewNavIconStore(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	reloadedStore, err := vaulticons.NewIconPreferences(restarted)
	if err != nil {
		t.Fatal(err)
	}
	reloaded := newTypeDisplay(reloadedStore, root)
	if got := reloaded.iconID("type:project"); got != "bookmark" {
		t.Fatalf("reloaded type icon = %q, want bookmark", got)
	}
	if got := reloaded.label("type:project"); got != "Bets" {
		t.Fatalf("reloaded display label = %q, want Bets", got)
	}

	// Dropping the label leaves the icon alone.
	if err := display.clearLabel("type:project"); err != nil {
		t.Fatal(err)
	}
	if got := display.label("type:project"); got != "" {
		t.Fatalf("cleared display label = %q, want none", got)
	}
	if got := display.iconID("type:project"); got != "bookmark" {
		t.Fatalf("clearing the label dropped the icon: %q", got)
	}
}
