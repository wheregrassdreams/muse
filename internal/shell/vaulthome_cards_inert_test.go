package shell

import (
	"strings"
	"testing"
	"time"
)

// TestHomeCardPreviewIsInert checks that an All-notes card is one button
// showing a picture of its note: a wheel over the preview scrolls the
// overview, never anything inside the card, and the card still opens its
// note on a click.
func TestHomeCardPreviewIsInert(t *testing.T) {
	a, tt, _ := runtimeFixtureCopy(t, "../../testdata/vault-fixture")
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Projects/Atlas/Overview.md")
		return ok
	})
	// Smaller than the fixture's overview: the rows overflow, so the page
	// has somewhere to scroll.
	tt.SetSize(800, 600)
	a.selectCollection("all")
	tt.SetWindowActive(true)
	tt.Frame()

	card, ok := tt.Find("Atlas Overview")
	if !ok {
		t.Fatalf("no Atlas Overview card; texts: %v", tt.Texts())
	}
	// A wheel over the preview turns the overview.
	before := a.home.scroll.Y
	tt.Move(card.X+card.W/2, card.Y+150)
	tt.Frame()
	tt.Wheel(card.X+card.W/2, card.Y+150, 0, 120)
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if got := a.home.scroll.Y; got <= before {
		t.Fatalf("a wheel over a card scrolled nothing: the page's scroll %v -> %v", before, got)
	}

	a.selectCollection("all")
	tt.Frame()
	card, ok = tt.Find("Atlas Overview")
	if !ok {
		t.Fatalf("no Atlas Overview card after returning to the overview")
	}
	// A click on the preview, in the card's body, opens the note.
	tt.Move(card.X+card.W/2, card.Y+200)
	tt.Frame()
	tt.ClickAt(card.X+card.W/2, card.Y+200)
	waitDocument(t, tt, func() bool {
		return strings.HasSuffix(a.documentPath(), "Projects/Atlas/Overview.md")
	})
}
