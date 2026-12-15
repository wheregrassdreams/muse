package popup

import (
	"testing"
	"time"
)

func TestHoverMachineDwellGraceFade(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	m := NewHoverMachine(HoverPolicy{
		Dwell: 700 * time.Millisecond, LeaveGrace: 220 * time.Millisecond,
		ExitDuration: 110 * time.Millisecond,
	})
	hover := HoverInput{Target: "alpha", Valid: true}

	ch := m.Update(now, hover)
	if ch.Showing || ch.Opened || !ch.Due.Equal(now.Add(700*time.Millisecond)) {
		t.Fatalf("rest = %+v", ch)
	}
	ch = m.Update(now.Add(700*time.Millisecond), hover)
	if !ch.Showing || !ch.Opened || !ch.Due.IsZero() {
		t.Fatalf("dwell elapsed = %+v", ch)
	}
	leftAt := now.Add(800 * time.Millisecond)
	ch = m.Update(leftAt, HoverInput{})
	if !ch.Showing || !ch.Due.Equal(leftAt.Add(220*time.Millisecond)) {
		t.Fatalf("leave grace = %+v", ch)
	}
	graceEnd := leftAt.Add(220 * time.Millisecond)
	ch = m.Update(graceEnd, HoverInput{})
	if !ch.Showing || !ch.Fade || !ch.Due.Equal(graceEnd.Add(110*time.Millisecond)) {
		t.Fatalf("fade = %+v", ch)
	}
	ch = m.Update(graceEnd.Add(110*time.Millisecond), HoverInput{})
	if ch.Showing || !ch.Dismissed || ch.Target != "" {
		t.Fatalf("dismiss = %+v", ch)
	}
}

func TestHoverMachineQuickPassAndMute(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	m := NewHoverMachine(HoverPolicy{
		Dwell: 700 * time.Millisecond, LeaveGrace: 220 * time.Millisecond,
		ExitDuration: 110 * time.Millisecond, UnmuteAfter: 250 * time.Millisecond,
	})
	ch := m.Update(now, HoverInput{Target: "alpha", Valid: true})
	_ = ch
	ch = m.Update(now.Add(100*time.Millisecond), HoverInput{})
	if ch.Showing || !ch.Dismissed {
		t.Fatalf("quick pass = %+v", ch)
	}

	m.Mute("alpha", now)
	ch = m.Update(now, HoverInput{Target: "alpha", Valid: true})
	if ch.Input.Valid || ch.Input.Target != "" {
		t.Fatalf("muted input was not suppressed: %+v", ch)
	}
	ch = m.Update(now.Add(time.Second), HoverInput{Target: "alpha", Valid: true})
	if ch.Showing {
		t.Fatalf("muted visit opened: %+v", ch)
	}
	m.Update(now.Add(1100*time.Millisecond), HoverInput{})
	ch = m.Update(now.Add(1500*time.Millisecond), HoverInput{Target: "alpha", Valid: true})
	if !ch.Input.Valid || !ch.Entered {
		t.Fatalf("mute did not lift after leaving: %+v", ch)
	}
}

func TestHoverMachineRetargetPolicy(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	alpha := HoverInput{Target: "alpha", Valid: true}
	beta := HoverInput{Target: "beta", Valid: true}

	// Tab-like policy: a shown card retargets in place without another dwell.
	m := NewHoverMachine(HoverPolicy{Dwell: 700 * time.Millisecond, LeaveGrace: 220 * time.Millisecond})
	m.Update(now, alpha)
	m.Update(now.Add(700*time.Millisecond), alpha)
	ch := m.Update(now.Add(800*time.Millisecond), beta)
	if !ch.Showing || !ch.Entered || ch.Opened || ch.Phase != HoverShown {
		t.Fatalf("tab retarget = %+v", ch)
	}

	// Link-like policy: retargeting waits a fresh dwell.
	ml := NewHoverMachine(HoverPolicy{
		Dwell: 450 * time.Millisecond, LeaveGrace: 220 * time.Millisecond,
		WaitDwellOnRetarget: true,
	})
	ml.Update(now, alpha)
	ch = ml.Update(now.Add(450*time.Millisecond), alpha)
	if !ch.Opened {
		t.Fatalf("link did not open: %+v", ch)
	}
	ch = ml.Update(now.Add(500*time.Millisecond), beta)
	if ch.Showing || ch.Phase != HoverWaiting || !ch.Due.Equal(now.Add(950*time.Millisecond)) {
		t.Fatalf("link retarget = %+v", ch)
	}
	ch = ml.Update(now.Add(950*time.Millisecond), beta)
	if !ch.Showing || !ch.Opened {
		t.Fatalf("link retarget dwell = %+v", ch)
	}
}

func TestHoverMachineOverlayHoveredGrace(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	m := NewHoverMachine(HoverPolicy{Dwell: 450 * time.Millisecond, LeaveGrace: 220 * time.Millisecond})
	target := HoverInput{Target: "alpha", Valid: true}
	m.Update(now, target)
	m.Update(now.Add(450*time.Millisecond), target)

	ch := m.Update(now.Add(500*time.Millisecond), HoverInput{})
	if !ch.Showing || ch.LeaveAt.IsZero() {
		t.Fatalf("leave did not start: %+v", ch)
	}
	m.SetOverlayHovered(true, now.Add(510*time.Millisecond))
	if !m.OverlayHovered() || !m.LeaveAt().IsZero() {
		t.Fatalf("entering the card did not cancel leave: hovered=%v leave=%v", m.OverlayHovered(), m.LeaveAt())
	}
	m.SetOverlayHovered(false, now.Add(600*time.Millisecond))
	if m.LeaveAt().IsZero() {
		t.Fatal("leaving the card did not start the grace")
	}
	ch = m.Update(now.Add(600*time.Millisecond+220*time.Millisecond), HoverInput{})
	if ch.Showing || !ch.Dismissed {
		t.Fatalf("grace did not dismiss: %+v", ch)
	}
}
