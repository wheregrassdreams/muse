package shell

import (
	"testing"

	applicationvault "github.com/wheregrassdreams/tarn/vault"
)

// TestApplyVaultResultRefreshesForMergedChanged pins the widened refresh
// gate: a result whose Changed was merged in from an overwritten notification
// must run the external-change coordination even though its Kind is not
// FilesRefreshed.
func TestApplyVaultResultRefreshesForMergedChanged(t *testing.T) {
	a := New()
	result := applicationvault.Result{
		Kind:     applicationvault.QueryCompleted,
		Changed:  []string{"/vault/a.md", "/vault/b.md"},
		Snapshot: applicationvault.SessionSnapshot{IndexRevision: 4},
	}
	if !a.applyVaultResult(result) {
		t.Fatal("applyVaultResult skipped the refresh coordination for merged Changed")
	}
	if a.workspace.vaultSnapshot.IndexRevision != 4 {
		t.Fatalf("vault snapshot = %+v, want the result snapshot", a.workspace.vaultSnapshot)
	}
}

// TestApplyVaultResultRefreshesOnFull keeps the full-rescan signal working
// when no path was named.
func TestApplyVaultResultRefreshesOnFull(t *testing.T) {
	a := New()
	result := applicationvault.Result{
		Kind:     applicationvault.LinksRefreshed,
		Full:     true,
		Snapshot: applicationvault.SessionSnapshot{IndexRevision: 5},
	}
	if !a.applyVaultResult(result) {
		t.Fatal("applyVaultResult skipped the refresh coordination for a full result")
	}
}

// TestApplyVaultResultSkipsRefreshWithoutChangeSignal guards against running
// the coordination for notifications that only update state or search.
func TestApplyVaultResultSkipsRefreshWithoutChangeSignal(t *testing.T) {
	a := New()
	result := applicationvault.Result{
		Kind:     applicationvault.QueryCompleted,
		Snapshot: applicationvault.SessionSnapshot{IndexRevision: 6},
	}
	if a.applyVaultResult(result) {
		t.Fatal("applyVaultResult ran the refresh coordination without Changed or Full")
	}
	if a.workspace.vaultSnapshot.IndexRevision != 6 {
		t.Fatalf("vault snapshot = %+v, want the result snapshot", a.workspace.vaultSnapshot)
	}
}
