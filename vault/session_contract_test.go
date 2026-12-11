package vault

import "testing"

func TestSnapshotCanNavigate(t *testing.T) {
	for _, test := range []struct {
		name     string
		snapshot SessionSnapshot
		want     bool
	}{
		{"ready with root", SessionSnapshot{Ready: true, Root: "/vault"}, true},
		{"not ready with root", SessionSnapshot{Root: "/vault"}, false},
		{"ready without root", SessionSnapshot{Ready: true}, false},
		{"zero value", SessionSnapshot{}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := test.snapshot.CanNavigate(); got != test.want {
				t.Fatalf("CanNavigate() = %v, want %v for %+v", got, test.want, test.snapshot)
			}
		})
	}
}

func TestSnapshotSearchStatus(t *testing.T) {
	ready := SessionSnapshot{Ready: true, Root: "/vault", SearchAvailable: true}
	for _, test := range []struct {
		name     string
		snapshot SessionSnapshot
		want     SearchStatus
	}{
		{"zero value", SessionSnapshot{}, SearchUnavailable},
		{"not ready", SessionSnapshot{SearchAvailable: true, Search: SearchSnapshot{Busy: true}}, SearchUnavailable},
		{"ready without search index", SessionSnapshot{Ready: true, Root: "/vault", Search: SearchSnapshot{Error: "no store"}}, SearchUnavailable},
		{"available", ready, SearchAvailable},
		{"busy", func() SessionSnapshot { s := ready; s.Search.Busy = true; return s }(), SearchBusy},
		{"failed", func() SessionSnapshot { s := ready; s.Search.Error = "query failed"; return s }(), SearchFailed},
		{"failure wins over busy", func() SessionSnapshot {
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
