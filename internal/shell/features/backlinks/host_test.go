package backlinks

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/vault/links"
)

// testControls stands in for the window manager: the surface only asks it to
// close itself.
type testControls struct{ closes int }

func (c *testControls) CloseSelf() { c.closes++ }
func (c *testControls) FocusSelf() {}

func TestHostOwnsCloseLifecycleAndDoesNotReadPortsAfterClose(t *testing.T) {
	dataCalls, closeCalls := 0, 0
	host := NewView(Ports{
		Data: func() Model {
			dataCalls++
			return Model{Ready: true}
		},
		OnClose: func() { closeCalls++ },
	})
	tester := ui.NewTester(host.Render, 800, 600)
	tester.Frame()
	if dataCalls == 0 {
		t.Fatal("Host did not read its model port during Render")
	}
	callsBeforeClose := dataCalls
	host.Close()
	host.Close()
	tester.Frame()
	if closeCalls != 1 {
		t.Fatalf("OnClose calls = %d, want once", closeCalls)
	}
	if dataCalls != callsBeforeClose {
		t.Fatalf("Data called after host closed: before %d, after %d", callsBeforeClose, dataCalls)
	}
}

func TestNewContentRemainsAHostConstructor(t *testing.T) {
	var _ *View = NewContent(Ports{})
}

func TestHostRoutesBacklinkSelectionThroughTypedPorts(t *testing.T) {
	var openedPath, openedTarget string
	var openedOffset int
	host := NewView(Ports{
		Data: func() Model {
			return Model{
				Ready:    true,
				Incoming: []links.BacklinkSource{{Source: "projects/source.md", Start: 27}},
				Outgoing: []links.Link{{Target: "guide/target"}},
			}
		},
		OpenSource: func(path string, offset int) { openedPath, openedOffset = path, offset },
		OpenTarget: func(target string) { openedTarget = target },
	})
	tester := ui.NewTester(host.Render, 800, 600)
	tester.Frame()
	// A source row reads as its note's name with its folder beside it, so
	// the click lands on the name.
	if err := tester.Click("source.md"); err != nil {
		t.Fatal(err)
	}
	if openedPath != "projects/source.md" || openedOffset != 27 {
		t.Fatalf("OpenSource = %q at %d", openedPath, openedOffset)
	}
	tester.Frame()
	if err := tester.Click("target"); err != nil {
		t.Fatal(err)
	}
	if openedTarget != "guide/target" {
		t.Fatalf("OpenTarget = %q", openedTarget)
	}
}

func TestEscapeDismissesThePopup(t *testing.T) {
	controls := &testControls{}
	host := NewView(Ports{Data: func() Model { return Model{Ready: true} }})
	host.Bind(controls)
	// The surface is content of a modal overlay in the app; the tester shows
	// that layer explicitly so the overlay's Escape is the surface's.
	tester := ui.NewTester(func() {
		ui.Overlay(func() { host.Render() })
	}, 800, 600)
	tester.Frame()
	if controls.closes != 0 {
		t.Fatal("the popup closed before Escape")
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if controls.closes != 1 {
		t.Fatalf("Escape closed the popup %d times, want once", controls.closes)
	}
}

func TestAPressOnTheScrimDismissesButAPressOnTheCardDoesNot(t *testing.T) {
	controls := &testControls{}
	host := NewView(Ports{
		Data: func() Model {
			return Model{Ready: true, Incoming: []links.BacklinkSource{{Source: "projects/source.md"}}}
		},
	})
	host.Bind(controls)
	tester := ui.NewTester(host.Render, 800, 600)
	tester.Frame()
	// The card is 760 wide in an 800 window: (2, 2) is scrim, (400, 80) is
	// the card's header band (the card starts at y=60).
	tester.ClickAt(ui.Point{X: 400, Y: 80})
	tester.Frame()
	if controls.closes != 0 {
		t.Fatal("a press on the card's paper dismissed the popup")
	}
	tester.ClickAt(ui.Point{X: 2, Y: 2})
	tester.Frame()
	if controls.closes != 1 {
		t.Fatalf("a press on the scrim closed the popup %d times, want once", controls.closes)
	}
}

func TestThePreviewActionOpensTheSelectedNote(t *testing.T) {
	var openedPath string
	var openedOffset int
	host := NewView(Ports{
		Data: func() Model {
			return Model{
				Ready:    true,
				Incoming: []links.BacklinkSource{{Source: "projects/source.md", Start: 27}},
			}
		},
		OpenSource: func(path string, offset int) { openedPath, openedOffset = path, offset },
	})
	tester := ui.NewTester(host.Render, 900, 700)
	tester.Frame()
	if err := tester.Click(i18n.CommonOpen()); err != nil {
		t.Fatalf("click the preview's 打开: %v\ntexts=%q", err, tester.Texts())
	}
	if openedPath != "projects/source.md" || openedOffset != 27 {
		t.Fatalf("打开 opened %q at %d", openedPath, openedOffset)
	}
}
