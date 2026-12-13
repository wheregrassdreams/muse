package viewer

import (
	"testing"

	"github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
)

type hostStub struct {
	Session
	renders int
}

func (s *hostStub) Render() { s.renders++ }

func TestHostOpensReplacesAndClosesOneSurface(t *testing.T) {
	manager := hosting.NewManager(nil)
	invalidations := 0
	host := NewHost(HostOptions{
		Windows:    manager,
		Placement:  hosting.Placement{Host: "main", Layer: hosting.ModalOverlay},
		Invalidate: func() { invalidations++ },
	})

	first := &hostStub{Session: NewSession(false)}
	handle, err := host.Open(first)
	if err != nil {
		t.Fatal(err)
	}
	if handle.IsZero() || !host.IsOpen() || !manager.HasModal() {
		t.Fatalf("opened state handle=%v open=%v modal=%v", handle, host.IsOpen(), manager.HasModal())
	}

	second := &hostStub{Session: NewSession(false)}
	if _, err := host.Open(second); err != nil {
		t.Fatal(err)
	}
	if !first.Closed() || !host.IsOpen() || host.Handle() == handle {
		t.Fatalf("replacement closed=%v open=%v handle=%v", first.Closed(), host.IsOpen(), host.Handle())
	}

	host.Close()
	host.Close()
	if host.IsOpen() || manager.HasModal() || !host.Handle().IsZero() {
		t.Fatal("Close did not clear the hosted preview")
	}
	if invalidations < 3 {
		t.Fatalf("invalidate count = %d, want open/replacement/close notifications", invalidations)
	}
}

func TestSessionClosesOnceAndRunsItsRelease(t *testing.T) {
	session := NewSession(true)
	releases, closes := 0, 0
	session.Hooks = Hooks{Release: func() { releases++ }}
	session.SetOnClose(func() { closes++ })

	session.Close()
	session.Close()
	if !session.Closed() || releases != 1 || closes != 1 {
		t.Fatalf("closed=%v releases=%d closes=%d, want one each", session.Closed(), releases, closes)
	}
}
