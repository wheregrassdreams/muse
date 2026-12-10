package shell

import (
	"testing"
	"time"

	vaultlinksapp "github.com/wheregrassdreams/tarn/vault"
)

func TestActiveLinkIndexQueueClearsWhenVaultIsUnavailable(t *testing.T) {
	now := time.Now()
	index := &vaultlinksapp.ActiveLinkIndex{}
	if _, scheduled := index.ScheduleDocument("notes/current.md", "[[stale]]", now); !scheduled {
		t.Fatal("fixture did not schedule Markdown source")
	}

	app := &App{features: featureHosts{activeLinks: index}}
	app.queueLinkIndexSnapshot()
	if _, remaining, ready := index.Take(now.Add(time.Hour)); ready || remaining != 0 {
		t.Fatalf("unavailable vault left link indexing pending: ready=%v remaining=%v", ready, remaining)
	}
}
