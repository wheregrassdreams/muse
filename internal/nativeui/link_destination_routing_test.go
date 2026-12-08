package nativeui

import (
	"testing"

	applicationvault "github.com/wheregrassdreams/tarn/vault"
)

func TestRouteLinkDestinationClearsPendingWikiUnlessStillPending(t *testing.T) {
	var a App
	a.routeLinkDestination(applicationvault.LinkDestination{Kind: applicationvault.LinkDestinationPending, Value: "First"})
	if a.pendingWiki != "First" {
		t.Fatalf("pending wiki after pending destination = %q, want First", a.pendingWiki)
	}
	a.routeLinkDestination(applicationvault.LinkDestination{Kind: applicationvault.LinkDestinationPending, Value: "Second"})
	if a.pendingWiki != "Second" {
		t.Fatalf("pending wiki after newer pending destination = %q, want Second", a.pendingWiki)
	}
	for _, destination := range []applicationvault.LinkDestination{
		{Kind: applicationvault.LinkDestinationIgnored},
		{Kind: applicationvault.LinkDestinationHeading, Value: "Section"},
		{Kind: applicationvault.LinkDestinationImage, Path: "assets/image.png"},
		{Kind: applicationvault.LinkDestinationNote, Path: "notes/other.md"},
	} {
		a.pendingWiki = "Stale"
		a.routeLinkDestination(destination)
		if a.pendingWiki != "" {
			t.Fatalf("pending wiki after %v destination = %q, want cleared", destination.Kind, a.pendingWiki)
		}
	}
}
