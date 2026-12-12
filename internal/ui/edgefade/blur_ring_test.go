package edgefade

import (
	"image"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ringPaper, ringStroke and ringMaterial are the page card as the editor
// draws it: the paper, the card's 1 DIP hairline (theme.PaperBorder over the
// paper), and the window material the card is set into (theme.Canvas).
var (
	ringPaper    = s.Hex("#fbfbfb")
	ringStroke   = s.RGBA(0, 0, 0, 0.07)
	ringMaterial = s.Hex("#e5e5e5")
	ringInk      = s.RGB(32, 32, 32)
)

// absInt is the absolute value of an int, for the per-channel differences.
func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// blurRingShot paints a page card the editor draws: a 1 DIP stroke around a
// paper content box, the window material outside it, and, when rule is set,
// one ink rule inside the box. The Blur band is painted over the content box's
// top, as the editor's edge does, and only when on.
func blurRingShot(on, rule bool) *image.RGBA {
	const cardX, cardY, cardW, cardH = 20, 20, 200, 300
	edge := ScrollEdge{
		Edges:     Edges{Top: true},
		Treatment: Blur,
		Reach:     32,
		Header:    20,
		ScrollY:   64,
		KeepOut:   BarKeepOut,
		Radius:    11,
	}
	tester := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(ringMaterial)).Children(func() {
			card := ui.Box().Style(s.Position(s.Absolute), s.Left(cardX), s.Top(cardY), s.Width(cardW), s.Height(cardH), s.Background(ringPaper), s.Radius(12), s.BorderWidth(1), s.BorderColor(ringStroke))
			card.Children(func() {
				page := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(ringPaper))
				page.Children(func() {
					if rule {
						// One ink rule inside the box, clear of the ring probes:
						// it is the content the band must still blur.
						ui.Box().Style(s.Position(s.Absolute), s.Left(40), s.Top(16), s.Width(60), s.Height(5), s.Background(ringInk))
					}
				})
				if on {
					// The page rect is the card's content box: its 1 DIP
					// stroke lies just outside it.
					edge.PaintBand(ui.Rect{W: cardW - 2, H: cardH - 2})
				}
			})
		})
	}, 260, 360)
	tester.Frame()
	return tester.Image()
}

// TestBlurSamplesOnlyItsOwnRect is the page card's ring bug: the band's
// backdrop blur reaches three sigma above the strip, so at its top rows it
// used to average the card's 1 DIP stroke and the window material outside it
// into the page. The pixels just inside the ring must stay paper, while an
// ink rule inside the box still spreads under the strip: the band still
// blurs and fades the content, it just does not read past its own rect.
func TestBlurSamplesOnlyItsOwnRect(t *testing.T) {
	const cardX, cardY = 20, 20
	// The ring probes use a card with no ink rule: the stroke and the
	// material are the only colour near the ring.
	on, off := blurRingShot(true, false), blurRingShot(false, false)
	diff := func(x, y int) int {
		a, b := on.RGBAAt(x, y), off.RGBAAt(x, y)
		return max(absInt(int(a.R)-int(b.R)), max(absInt(int(a.G)-int(b.G)), absInt(int(a.B)-int(b.B))))
	}

	// The card's content box starts 1 DIP in; rows 1..3 DIP inside the ring
	// are its first three rows. The paper there must survive the band's veil
	// and blur within a couple of levels.
	for dy := 1; dy <= 3; dy++ {
		y := cardY + 1 + dy
		t.Logf("ring row %d DIP inside: on=%v off=%v", dy, on.RGBAAt(cardX+150, y), off.RGBAAt(cardX+150, y))
		if got := diff(cardX+150, y); got > 2 {
			t.Errorf("the ring's row %d DIP inside differs from the paper by %d: the band read the stroke", dy, got)
		}
	}
	// The side clamp: the same 1 DIP inside the ring's left column, halfway
	// down the band, where the strip's side guard applies.
	for dx := 1; dx <= 3; dx++ {
		x := cardX + 1 + dx
		t.Logf("ring column %d DIP inside: on=%v off=%v", dx, on.RGBAAt(x, cardY+30), off.RGBAAt(x, cardY+30))
		if got := diff(x, cardY+30); got > 2 {
			t.Errorf("the ring's column %d DIP inside differs from the paper by %d", dx, got)
		}
	}

	// The band still does its job: the ink rule inside the box spreads into
	// the paper below it under the strip, which the settled frame never does.
	withRuleOn, withRuleOff := blurRingShot(true, true), blurRingShot(false, true)
	// The rule is page (40,16)-(100,21); probe 1 DIP under it at page x=70.
	const ix, iy = cardX + 1 + 70, cardY + 1 + 22
	got, was := withRuleOn.RGBAAt(ix, iy), withRuleOff.RGBAAt(ix, iy)
	t.Logf("in-band content 1 DIP under the rule: on=%v off=%v", got, was)
	if channelDiff(got, was) < 20 || got.R >= was.R {
		t.Fatalf("the band no longer blurs the content inside it: %v against %v", got, was)
	}
	// And the rule itself, under the strip, is not left sharp: the blurred
	// ink is lighter than the ink and darker than the paper.
	sharp, blurred := withRuleOff.RGBAAt(ix, cardY+1+18), withRuleOn.RGBAAt(ix, cardY+1+18)
	t.Logf("in-band rule: on=%v off=%v", blurred, sharp)
	if blurred.R <= ringInk.R || blurred.R >= 250 {
		t.Fatalf("the rule under the band is %v: neither blurred ink nor paper", blurred)
	}
}
