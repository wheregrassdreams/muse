package tabs

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestControllerDwellOpensAndCapturesThePage(t *testing.T) {
	source := &fakeSource{revision: "r1", column: 700, fill: testInk}
	h := newHarness(t, Ports{LiveSource: func(string) (Source, bool) { return source.source(), true }})
	alpha := testHover("alpha", "alpha.md", 20, 20, 100, 30)

	h.hover(alpha)
	h.advance(200 * time.Millisecond)
	if h.card.Showing() {
		t.Fatal("the card opened before the dwell")
	}
	if source.draws != 0 {
		t.Fatalf("the waiting card painted the page %d times", source.draws)
	}

	h.advance(600 * time.Millisecond)
	if !h.card.Showing() {
		t.Fatalf("the card did not open after the dwell, phase %v", h.card.state.currentPhase())
	}
	if source.draws != 1 {
		t.Fatalf("the opening card painted the page %d times, want 1", source.draws)
	}
	snapshot := h.card.Snapshot()
	if snapshot.Canvas == nil {
		t.Fatal("the card holds no page snapshot")
	}
	if w, hgt := snapshot.Canvas.Size(); w != 267 || hgt != 212 {
		t.Fatalf("canvas = %dx%d, want 267x212 at 1x", w, hgt)
	}
	if snapshot.TabID != "alpha" || snapshot.Path != "alpha.md" {
		t.Fatalf("sample key = %+v", snapshot)
	}
	// The card is the page's own pixels inside the mat: wait out the entrance
	// so the page is drawn at full opacity.
	h.advance(200 * time.Millisecond)
	img := h.tt.Image()
	if got := img.RGBAAt(40, 100); got != testInk {
		t.Fatalf("page pixel = %v, want the fake page's ink %v", got, testInk)
	}
	if got := img.RGBAAt(21, 100); got != testMat {
		t.Fatalf("mat pixel = %v, want %v", got, testMat)
	}

	// A hit never paints the page again, however many frames pass.
	h.advance(500 * time.Millisecond)
	if source.draws != 1 {
		t.Fatalf("a settled card repainted the page: %d draws", source.draws)
	}
}

func TestControllerOneCardTravels(t *testing.T) {
	source := &fakeSource{revision: "r1", column: 700, fill: testInk}
	h := newHarness(t, Ports{LiveSource: func(string) (Source, bool) { return source.source(), true }})
	alpha := testHover("alpha", "alpha.md", 20, 20, 100, 30)
	beta := testHover("beta", "beta.md", 300, 20, 100, 30)

	h.hover(alpha)
	h.advance(Dwell + 100*time.Millisecond)
	if !h.card.Showing() {
		t.Fatal("the first card did not open")
	}
	from := h.card.Card().At

	h.hover(beta)
	if !h.card.Showing() || h.card.Card().Path != "beta.md" {
		t.Fatalf("crossing pills dropped the card: showing=%v path=%q", h.card.Showing(), h.card.Card().Path)
	}
	if h.card.Card().At.X <= from.X {
		t.Fatalf("the second target %.1f is not right of the first %.1f", h.card.Card().At.X, from.X)
	}
	target := h.card.state.target.X
	// The spring carries the one card to the new place and lands exactly.
	last := h.card.Card().At.X
	for i := 0; i < 8; i++ {
		h.advance(20 * time.Millisecond)
		x := h.card.Card().At.X
		if x < last-1 || x > target+1 {
			t.Fatalf("the card's x went %.1f -> %.1f toward %.1f", last, x, target)
		}
		last = x
	}
	h.advance(120 * time.Millisecond)
	if got := h.card.Card().At.X; got != target {
		t.Fatalf("the card settled at %.1f, want exactly %.1f", got, target)
	}
	// The new tab's page was captured after the move.
	if source.draws != 2 {
		t.Fatalf("the travelling card painted %d pages, want 2", source.draws)
	}
	if got := h.card.Snapshot().Path; got != "beta.md" {
		t.Fatalf("the sample belongs to %q, want beta.md", got)
	}
}

func TestControllerEntranceAndExit(t *testing.T) {
	source := &fakeSource{revision: "r1", column: 700, fill: testInk}
	h := newHarness(t, Ports{LiveSource: func(string) (Source, bool) { return source.source(), true }})
	alpha := testHover("alpha", "alpha.md", 20, 20, 100, 30)

	h.hover(alpha)
	h.advance(200 * time.Millisecond)
	h.advance(500 * time.Millisecond) // exactly the dwell
	if !h.card.Showing() {
		t.Fatal("the card did not open")
	}
	if got := h.card.Card().Scale; got <= CardInScale || got >= 1 {
		t.Fatalf("the card opens at scale %.3f, want the entrance part way from %.2f", got, CardInScale)
	}
	if got := h.card.Card().Alpha; got < 0 || got >= 0.5 {
		t.Fatalf("the card opens at alpha %.2f, want the fade part way", got)
	}
	// Halfway through the entrance both are part way up, and inside the
	// entrance window both are whole.
	h.advance(60 * time.Millisecond)
	if s, a := h.card.Card().Scale, h.card.Card().Alpha; s <= CardInScale || s >= 1 || a <= 0 || a >= 1 {
		t.Fatalf("halfway the card is at scale %.3f alpha %.3f, want both part way", s, a)
	}
	h.advance(100 * time.Millisecond)
	if s, a := h.card.Card().Scale, h.card.Card().Alpha; s < 0.99 || a < 0.99 {
		t.Fatalf("after the entrance the card is at scale %.3f alpha %.3f, want both 1", s, a)
	}

	// Leaving keeps the card at rest through the grace, then fades it.
	h.hide()
	h.advance(100 * time.Millisecond)
	if !h.card.Showing() {
		t.Fatal("the card did not survive the grace")
	}
	if got := h.card.Card().Alpha; got < 0.99 {
		t.Fatalf("the card faded before the grace ended: alpha %.2f", got)
	}
	// Cross the grace: the fade starts, still holding the card in the tree.
	h.advance(100 * time.Millisecond)
	if !h.card.Showing() || h.card.state.currentPhase() != phaseClosing {
		t.Fatalf("the fade did not begin after the grace: phase %v", h.card.state.currentPhase())
	}
	h.frame()
	if a := h.card.Card().Alpha; a <= 0 || a >= 1 {
		t.Fatalf("mid-fade alpha = %.2f, want it fading", a)
	}
	h.advance(100 * time.Millisecond)
	if h.card.Showing() {
		t.Fatal("the card survived the fade")
	}
	if got := h.tt.Image().RGBAAt(40, 100); got == testInk {
		t.Fatal("an invisible card still paints its page")
	}
}

func TestControllerMuteAfterClick(t *testing.T) {
	source := &fakeSource{revision: "r1", column: 700, fill: testInk}
	h := newHarness(t, Ports{LiveSource: func(string) (Source, bool) { return source.source(), true }})
	alpha := testHover("alpha", "alpha.md", 20, 20, 100, 30)

	h.card.Mute("alpha")
	h.hover(alpha)
	h.advance(Dwell + 500*time.Millisecond)
	if h.card.Showing() {
		t.Fatal("the clicked pill opened a card")
	}
	// A short absence is still the same visit.
	h.hide()
	h.advance(100 * time.Millisecond)
	h.hover(alpha)
	h.advance(Dwell + 100*time.Millisecond)
	if h.card.Showing() {
		t.Fatal("coming straight back lifted the mute")
	}
	// Off long enough, coming back is a new visit and previews.
	h.hide()
	h.advance(UnmuteAfter + 50*time.Millisecond)
	h.hover(alpha)
	h.advance(Dwell + 100*time.Millisecond)
	if !h.card.Showing() {
		t.Fatal("a new visit to the clicked pill did not preview")
	}
}

func TestControllerDisabledClosesAndReopens(t *testing.T) {
	source := &fakeSource{revision: "r1", column: 700, fill: testInk}
	h := newHarness(t, Ports{LiveSource: func(string) (Source, bool) { return source.source(), true }})
	alpha := testHover("alpha", "alpha.md", 20, 20, 100, 30)

	h.hover(alpha)
	h.advance(Dwell + 100*time.Millisecond)
	if !h.card.Showing() {
		t.Fatal("the card did not open")
	}
	// Turning the card off closes it on the next build, and no card opens
	// while the tooltip is the channel.
	h.card.SetEnabled(false)
	h.frame()
	if h.card.Showing() {
		t.Fatal("the card survived its setting being turned off")
	}
	if got := h.tt.Image().RGBAAt(40, 100); got == testInk {
		t.Fatal("the disabled card still paints its page")
	}
	h.hide()
	h.hover(alpha)
	h.advance(Dwell + 100*time.Millisecond)
	if h.card.Showing() {
		t.Fatal("the card opened while disabled")
	}
	// Turning it back on brings the card back on the next visit.
	h.card.SetEnabled(true)
	h.hide()
	h.advance(UnmuteAfter + 10*time.Millisecond)
	h.hover(alpha)
	h.advance(Dwell + 100*time.Millisecond)
	if !h.card.Showing() {
		t.Fatal("the card did not return after its setting was turned back on")
	}
}

func TestControllerSnapshotCacheAcrossTabs(t *testing.T) {
	source := &fakeSource{revision: "r1", column: 700, fill: testInk}
	h := newHarness(t, Ports{LiveSource: func(string) (Source, bool) { return source.source(), true }})
	alpha := testHover("alpha", "alpha.md", 20, 20, 100, 30)
	beta := testHover("beta", "beta.md", 300, 20, 100, 30)
	gamma := testHover("gamma", "gamma.md", 30, 200, 100, 30)

	h.hover(alpha)
	h.advance(Dwell + 100*time.Millisecond)
	if source.draws != 1 {
		t.Fatalf("the first card painted %d pages, want 1", source.draws)
	}
	// Returning to a tab the cache holds paints nothing.
	h.hide()
	h.advance(LeaveGrace + ExitDuration + 50*time.Millisecond)
	h.hover(alpha)
	h.advance(Dwell + 100*time.Millisecond)
	if source.draws != 1 {
		t.Fatalf("returning to a cached tab painted the page again: %d draws", source.draws)
	}
	// Another tab is a miss, and going back keeps both entries.
	h.hover(beta)
	h.frame()
	if source.draws != 2 {
		t.Fatalf("the second tab painted %d pages, want 2", source.draws)
	}
	h.hover(alpha)
	h.frame()
	if source.draws != 2 {
		t.Fatalf("a cached tab painted again: %d draws", source.draws)
	}
	// The cache is bounded per window: visiting more tabs than the bound
	// evicts the least recently used, never grows the cache.
	for i := 0; i < SnapshotLimit+2; i++ {
		tab := gamma
		tab.TabID = string(rune('0' + i))
		tab.Path = tab.TabID + ".md"
		h.hover(tab)
		h.advance(20 * time.Millisecond)
	}
	if got := h.card.SnapshotCount(); got > SnapshotLimit {
		t.Fatalf("cache grew to %d entries, limit %d", got, SnapshotLimit)
	}
	if got := h.card.SnapshotBytes(); got > SnapshotLimit*267*212*4 {
		t.Fatalf("cache holds %d bytes, over the %d-entry bound", got, SnapshotLimit)
	}
}

func TestControllerFollowsThePagesRevision(t *testing.T) {
	source := &fakeSource{revision: "r1", column: 700, fill: testInk}
	h := newHarness(t, Ports{LiveSource: func(string) (Source, bool) { return source.source(), true }})
	alpha := testHover("alpha", "alpha.md", 20, 20, 100, 30)

	h.hover(alpha)
	h.advance(Dwell + 100*time.Millisecond)
	if source.draws != 1 {
		t.Fatalf("the card painted %d pages, want 1", source.draws)
	}
	// A new revision with no explicit refresh: the next build the host asks
	// for repaints the page.
	source.revision = "r2"
	h.card.Refresh()
	h.frame()
	if source.draws != 2 {
		t.Fatalf("a new revision painted %d times, want 2", source.draws)
	}
	if got := h.card.Snapshot().Revision; got != "r2" {
		t.Fatalf("sample revision = %q, want r2", got)
	}
	// An unchanged revision is a hit.
	h.card.Refresh()
	h.frame()
	if source.draws != 2 {
		t.Fatalf("an unchanged revision repainted the page: %d draws", source.draws)
	}
}

func TestControllerLivePaneFallsBackToTheFilePage(t *testing.T) {
	live := &fakeSource{revision: "live", column: 700, fill: testInk}
	file := &fakeSource{revision: "file", column: 640, fill: testInk}
	liveOK := false
	opened := 0
	h := newHarness(t, Ports{
		LiveSource: func(string) (Source, bool) { return live.source(), liveOK },
		OpenSource: func(path string) (Source, bool) {
			opened++
			if path != "ghost.md" {
				t.Errorf("OpenSource path = %q", path)
			}
			return file.source(), true
		},
	})
	ghost := testHover("ghost", "ghost.md", 20, 20, 100, 30)
	h.hover(ghost)
	h.advance(Dwell + 100*time.Millisecond)
	if !h.card.Showing() {
		t.Fatal("a page-less tab drew no card")
	}
	if opened == 0 {
		t.Fatal("the card never asked for the file-backed page")
	}
	if got := h.card.Snapshot().Revision; got != "file" {
		t.Fatalf("sample revision = %q, want the file's", got)
	}
	// A live pane wins over the file page for the same tab.
	liveOK = true
	h.card.Refresh()
	h.frame()
	if got := h.card.Snapshot().Revision; got != "live" {
		t.Fatalf("sample revision = %q, want the live pane's", got)
	}
}

func TestControllerPictureCard(t *testing.T) {
	picture := Picture{
		Path: "photo.png", Bitmap: solidCanvas(64, 64, testInk).Bitmap(),
		Width: 320, Height: 200,
	}
	loaded := 0
	h := newHarness(t, Ports{
		LiveSource: func(string) (Source, bool) {
			t.Error("an image tab asked for a page")
			return Source{}, false
		},
		LoadPicture: func(path string, width float32) Picture {
			loaded++
			if path != "photo.png" {
				t.Errorf("picture path = %q", path)
			}
			if width != CardWidth {
				t.Errorf("picture width = %.1f, want the card's %.1f", width, CardWidth)
			}
			return picture
		},
	})
	photo := Hover{TabID: "photo", Title: "photo", Path: "photo.png", Image: true, Valid: true,
		Rect: ui.Rect{X: 20, Y: 20, W: 100, H: 30}}
	h.hover(photo)
	h.advance(Dwell + 100*time.Millisecond)
	if !h.card.Showing() {
		t.Fatal("the picture card did not open")
	}
	if loaded != 1 {
		t.Fatalf("the picture loaded %d times, want 1", loaded)
	}
	if !h.tt.HasText("320 × 200 · PNG") {
		t.Fatalf("caption missing; texts: %v", h.tt.Texts())
	}
	// The picture stays loaded while the pointer rests.
	h.advance(300 * time.Millisecond)
	if loaded != 1 {
		t.Fatalf("the resting card reloaded the picture %d times", loaded)
	}
}

func TestControllerPictureStillLoadingAsksAgain(t *testing.T) {
	loading := true
	picture := Picture{Path: "photo.png", Width: 100, Height: 50, Loading: true}
	h := newHarness(t, Ports{
		LoadPicture: func(string, float32) Picture {
			if loading {
				return picture
			}
			return Picture{Path: "photo.png", Width: 100, Height: 50, Bitmap: solidCanvas(32, 16, testInk).Bitmap()}
		},
	})
	photo := Hover{TabID: "photo", Path: "photo.png", Image: true, Valid: true,
		Rect: ui.Rect{X: 20, Y: 20, W: 100, H: 30}}
	h.hover(photo)
	h.advance(Dwell + 100*time.Millisecond)
	if !h.card.Showing() {
		t.Fatal("the loading picture card did not open")
	}
	if !h.card.Picture().Loading {
		t.Fatal("the card forgot the picture is loading")
	}
	h.advance(100 * time.Millisecond)
	if !h.card.Picture().Loading {
		t.Fatal("the card stopped asking while the picture loaded")
	}
	// The picture lands: the card shows it without another hover.
	loading = false
	h.advance(100 * time.Millisecond)
	if h.card.Picture().Bitmap == nil {
		t.Fatal("the landed picture never reached the card")
	}
	if got := h.tt.Image().RGBAAt(40, 100); got != testInk {
		t.Fatalf("the landed picture pixel = %v, want the picture's ink", got)
	}
}

func TestControllerWindowClampsTheCard(t *testing.T) {
	source := &fakeSource{revision: "r1", column: 700, fill: testInk}
	h := newHarness(t, Ports{LiveSource: func(string) (Source, bool) { return source.source(), true }})
	alpha := testHover("alpha", "alpha.md", 600, 20, 30, 30)

	h.hover(alpha)
	h.advance(Dwell + 300*time.Millisecond)
	if !h.card.Showing() {
		t.Fatal("the card did not open")
	}
	at := h.card.Card().At
	if at.X != 640-CardWidth-WindowMargin {
		t.Fatalf("card x = %.1f, want it clamped inside the window", at.X)
	}
	if at.X+at.W > 640-WindowMargin {
		t.Fatalf("card runs off the right edge: %+v", at)
	}
}

func TestControllersAreIsolatedWindows(t *testing.T) {
	alphaSource := &fakeSource{revision: "a", column: 700, fill: testInk}
	betaSource := &fakeSource{revision: "b", column: 700, fill: testInk}
	one := newHarness(t, Ports{LiveSource: func(string) (Source, bool) { return alphaSource.source(), true }})
	two := newHarness(t, Ports{LiveSource: func(string) (Source, bool) { return betaSource.source(), true }})

	one.hover(testHover("alpha", "alpha.md", 20, 20, 100, 30))
	one.advance(Dwell + 100*time.Millisecond)
	if !one.card.Showing() {
		t.Fatal("window one's card did not open")
	}
	if two.card.Showing() {
		t.Fatal("window two's card opened without its own hover")
	}
	if two.card.SnapshotCount() != 0 {
		t.Fatalf("window two's cache holds %d pages", two.card.SnapshotCount())
	}
	two.hover(testHover("beta", "beta.md", 20, 20, 100, 30))
	two.advance(Dwell + 100*time.Millisecond)
	if !two.card.Showing() || one.card.Snapshot().Path != "alpha.md" {
		t.Fatal("the windows share hover or sample state")
	}
	if got := two.card.Snapshot().Path; got != "beta.md" {
		t.Fatalf("window two's sample is %q", got)
	}
	// Each window owns its cache, and neither holds the other's page.
	if one.card.SnapshotCount() != 1 || two.card.SnapshotCount() != 1 {
		t.Fatalf("window caches = %d and %d, want one page each", one.card.SnapshotCount(), two.card.SnapshotCount())
	}
	onePage := 267 * 212 * 4
	if one.card.SnapshotBytes() != onePage || two.card.SnapshotBytes() != onePage {
		t.Fatalf("window cache bytes = %d and %d, want %d each", one.card.SnapshotBytes(), two.card.SnapshotBytes(), onePage)
	}
	// Each window keeps its own hover.
	if got := one.card.Hovered().Path; !one.card.Hovered().Valid || got != "alpha.md" {
		t.Fatalf("window one's hover = %+v", one.card.Hovered())
	}
	if got := two.card.Hovered().Path; !two.card.Hovered().Valid || got != "beta.md" {
		t.Fatalf("window two's hover = %+v", two.card.Hovered())
	}
}

func TestControllerSnapshotRecapturesAtNewDisplayScale(t *testing.T) {
	source := &fakeSource{revision: "r1", column: 700, fill: testInk}
	h := newHarness(t, Ports{LiveSource: func(string) (Source, bool) { return source.source(), true }})
	h.hover(testHover("alpha", "alpha.md", 20, 20, 100, 30))
	h.advance(Dwell + 100*time.Millisecond)
	h.advance(200 * time.Millisecond) // let the entrance settle
	if source.draws != 1 {
		t.Fatalf("the first capture painted %d pages", source.draws)
	}
	h.tt.SetScale(2)
	h.frame()
	if source.draws != 2 {
		t.Fatalf("a display-scale change painted %d pages, want 2", source.draws)
	}
	if w, hgt := h.card.Snapshot().Canvas.Size(); w != 534 || hgt != 424 {
		t.Fatalf("2x canvas = %dx%d, want 534x424", w, hgt)
	}
	// A hit at the new scale paints nothing.
	h.advance(100 * time.Millisecond)
	if source.draws != 2 {
		t.Fatalf("the 2x hit repainted the page: %d draws", source.draws)
	}
}

func TestControllerArmsExactDeadlinesNotFramePolls(t *testing.T) {
	source := &fakeSource{revision: "r1", column: 700, fill: testInk}
	h := newHarness(t, Ports{LiveSource: func(string) (Source, bool) { return source.source(), true }})
	alpha := testHover("alpha", "alpha.md", 20, 20, 100, 30)

	h.hover(alpha)
	if got := h.tt.Timers(); got != 1 {
		t.Fatalf("the waiting card armed %d timers, want one", got)
	}
	wait, ok := h.tt.NextTimer()
	if !ok || wait < Dwell-100*time.Millisecond {
		t.Fatalf("the dwell timer is %v, want the exact deadline, not a frame poll", wait)
	}
	// The deadline opening the card leaves no timer behind: the motion drives
	// its own frames.
	h.advance(Dwell)
	if !h.card.Showing() {
		t.Fatal("the dwell did not open the card")
	}
	if got := h.tt.Timers(); got != 0 {
		t.Fatalf("an open, resting card armed %d timers", got)
	}
	// The leave grace is one exact deadline too.
	h.hide()
	wait, ok = h.tt.NextTimer()
	if !ok || wait < LeaveGrace-100*time.Millisecond || wait > LeaveGrace {
		t.Fatalf("the grace timer is %v, want about %v", wait, LeaveGrace)
	}
	if got := h.tt.Timers(); got != 1 {
		t.Fatalf("the leaving card armed %d timers, want one", got)
	}
}

func TestControllerFollowsABoundHover(t *testing.T) {
	pageSource := &fakeSource{revision: "r1", column: 700, fill: testInk}
	source := ui.NewSignal(Hover{})
	clock := &fakeClock{t: time.Unix(1_700_000_000, 0)}
	card := NewPeekController(PeekOptions{
		Ports: Ports{LiveSource: func(string) (Source, bool) { return pageSource.source(), true }},
		Now:   clock.now,
	})
	tt := ui.NewTester(func() {
		card.BindHover(source.Get)
		card.Render()
	}, 640, 400)
	h := &harness{t: t, clock: clock, card: card, tt: tt}

	// A host that binds the strip's own hover signal needs no push: the card
	// rebuilds from the same signal the strip writes.
	source.Set(testHover("alpha", "alpha.md", 20, 20, 100, 30))
	h.advance(Dwell + 100*time.Millisecond)
	if !card.Showing() {
		t.Fatal("the bound hover did not open the card")
	}
	if got := card.Card().Path; got != "alpha.md" {
		t.Fatalf("the card shows %q", got)
	}
	// The strip reports the leave through the same signal.
	source.Set(Hover{})
	h.frame()
	h.advance(LeaveGrace + ExitDuration + 50*time.Millisecond)
	if card.Showing() {
		t.Fatal("the bound leave did not end the card")
	}
}
