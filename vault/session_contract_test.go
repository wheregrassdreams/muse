package vault

import "testing"

func TestSnapshotCanNavigate(t *testing.T) {
	for _, test := range []struct {
		name     string
		snapshot Snapshot
		want     bool
	}{
		{"ready with root", Snapshot{Ready: true, Root: "/vault"}, true},
		{"not ready with root", Snapshot{Root: "/vault"}, false},
		{"ready without root", Snapshot{Ready: true}, false},
		{"zero value", Snapshot{}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := test.snapshot.CanNavigate(); got != test.want {
				t.Fatalf("CanNavigate() = %v, want %v for %+v", got, test.want, test.snapshot)
			}
		})
	}
}

func TestSnapshotSearchStatus(t *testing.T) {
	ready := Snapshot{Ready: true, Root: "/vault", SearchAvailable: true}
	for _, test := range []struct {
		name     string
		snapshot Snapshot
		want     SearchStatus
	}{
		{"zero value", Snapshot{}, SearchUnavailable},
		{"not ready", Snapshot{SearchAvailable: true, Search: SearchSnapshot{Busy: true}}, SearchUnavailable},
		{"ready without search index", Snapshot{Ready: true, Root: "/vault", Search: SearchSnapshot{Error: "no store"}}, SearchUnavailable},
		{"available", ready, SearchAvailable},
		{"busy", func() Snapshot { s := ready; s.Search.Busy = true; return s }(), SearchBusy},
		{"failed", func() Snapshot { s := ready; s.Search.Error = "query failed"; return s }(), SearchFailed},
		{"failure wins over busy", func() Snapshot {
			s := ready
			s.Search.Busy, s.Search.Error = true, "query failed"
			return s
		}(), SearchFailed},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := test.snapshot.SearchStatus(); got != test.want {
				t.Fatalf("SearchStatus() = %v, want %v for %+v", got, test.want, test.snapshot)
			}
		})
	}
}
