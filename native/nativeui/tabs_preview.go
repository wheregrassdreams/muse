package nativeui

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	noteeditor "muse/nativeui/workbench/features/editor/surface"
	"muse/nativeui/workbench/features/tabs"
	"muse/workspace"
)

// A tab's preview follows the house hover-card rules: the pointer rests for the
// same dwell the wiki-link preview uses, a leave keeps the card alive for the
// same grace, and the card is the note's page in a mat, not a tooltip.
const (
	tabPreviewDwell = 450 * time.Millisecond
	tabPreviewLeave = 220 * time.Millisecond
	tabPreviewIn    = 120 * time.Millisecond
	tabPreviewOut   = 110 * time.Millisecond
	tabPreviewFrame = 16 * time.Millisecond

	// tabPreviewResponse and tabPreviewDamping are the card's spring: a 180 ms
	// period at 0.90 damping, eye-tuned against Craft's preview. A spring
	// rather than a duration curve because the card has to be 跟手: it starts
	// moving on the frame the target changes, where a symmetric ease spends
	// its first ~20 ms at rest, and a retarget can only move the target, so an
	// interrupted flight keeps its velocity instead of restarting a leg.
	tabPreviewResponse = 180 * time.Millisecond
	tabPreviewDamping  = 0.90

	// tabPreviewSubstep caps one integration step. ω is stiff enough that a
	// 100 ms hitched frame taken in one step would fling the card past its
	// target, so a frame is cut into steps the integrator can follow.
	tabPreviewSubstep = 4 * time.Millisecond
	// tabPreviewSettleDist and tabPreviewSettleVel are where the spring is
	// pronounced landed; it then snaps, so a resting card has no permanent
	// epsilon to jitter against and the last frame is exactly the target.
	tabPreviewSettleDist float32 = 0.05 // DIP
	tabPreviewSettleVel  float32 = 2    // DIP/s
	// tabPreviewInScale is where the entrance starts: the card arrives at 96 %
	// of its box, so its appearance is a short scale and fade and the position
	// spring never has to carry the whole arrival.
	tabPreviewInScale float32 = 0.96

	// tabPreviewWidth and tabPreviewHeight are the card's box, eye-tuned
	// against Craft's preview: a little more square than the old 340 x 240.
	// The mat insets it and the page miniature's scale follows what is left;
	// a narrow window narrows the card — never the type: the page keeps its
	// scale floor and the mat crops instead.
	tabPreviewWidth  float32 = 285
	tabPreviewHeight float32 = 230
	tabPreviewGap    float32 = 6
	// tabPreviewWindowMargin keeps the card off the window's edge.
	tabPreviewWindowMargin float32 = 8
)

// tabPreviewState is one window's tab preview: where it is, where it is going,
// and which note it is showing.
type tabPreviewState struct {
	shown   bool
	closing time.Time
	opened  time.Time

	// target is the rect the hovered pill reports; at is the card's own rect,
	// driven by a spring so the frame follows the pointer from the first frame
	// and keeps its momentum when a new pill moves the target. vel is that
	// momentum in DIP/s per axis, and stepped is the last time the spring
	// advanced, so a step integrates the time that really passed.
	target  ui.Rect
	at      ui.Rect
	vel     ui.Rect
	stepped time.Time

	tabID, path string
	dark        bool
	page        tabPreviewPage
	// scroll is the hovered tab's own pane offset, in page DIPs: the card
	// shows what switching to that tab would show, not the top of the file.
	scroll float32
}

// tabPreviewCardEnabled is the user's choice of hover affordance: the page
// miniature, or the pill's tooltip. The card is the default.
func (a *App) tabPreviewCardEnabled() bool {
	if a == nil || a.settingsPanel == nil {
		return true
	}
	return a.settingsPanel.Runtime().Appearance.TabPreviewCard
}

// updateTabPreview advances the dwell, the slide and the leave grace from the
// hover the strip reported this frame.
func (a *App) updateTabPreview(c *ui.Context) {
	if !a.tabPreviewCardEnabled() {
		// The tooltip is the channel now: no dwell, no timers, and a card
		// that was open when the setting flipped closes on this frame.
		if a.tabPreview.tabID != "" || a.tabPreview.shown {
			a.tabPreview = tabPreviewState{}
		}
		return
	}
	now := c.Now()
	st := &a.tabPreview
	hover := a.tabHover

	if hover.Valid {
		if hover.TabID != st.tabID {
			wasShown := st.shown
			st.tabID, st.path = hover.TabID, hover.Path
			st.page = tabPreviewPage{}
			if !wasShown {
				st.opened = now
			}
			st.closing = time.Time{}
		}
		st.dark = c.Theme().Dark
		// The pane is read every frame: its buffer covers unsaved edits and
		// its scroll is the place switching to the tab would land on. Only a
		// changed text costs a parse; the scroll alone is free.
		st.page, st.scroll = a.refreshTabPreviewPage(st.page, workspace.TabID(hover.TabID), hover.Path, c.Theme().Font)
		windowW, _ := c.Size()
		st.target = ui.Rect{
			X: hover.Rect.X,
			Y: hover.Rect.Y + hover.Rect.H + tabPreviewGap,
			W: tabPreviewCardWidth(windowW),
			H: tabPreviewHeight,
		}
		if !st.shown && now.Sub(st.opened) >= tabPreviewDwell {
			st.shown = true
			// Open at the pill's place and at rest: the scale and fade bring
			// the card in, and only a later target change has to travel.
			st.at, st.vel, st.stepped = st.target, ui.Rect{}, now
		}
		if st.shown {
			c.After(tabPreviewFrame)
		} else {
			c.After(tabPreviewDwell - now.Sub(st.opened))
		}
	} else if st.tabID != "" {
		if !st.shown {
			// The pointer left before the dwell finished, so no card ever
			// opened: there is nothing to fade, and the state must not linger
			// as a card that shows up after the pointer is gone.
			*st = tabPreviewState{}
			return
		}
		if st.closing.IsZero() {
			st.closing = now.Add(tabPreviewLeave)
		}
		if now.Before(st.closing) {
			c.After(tabPreviewFrame)
		} else if now.Sub(st.closing) < tabPreviewOut {
			c.After(tabPreviewFrame) // the fade-out is still drawing
		} else {
			*st = tabPreviewState{}
		}
	}
}

// slideTabPreview advances the card's position spring by the time that has
// really passed since the last advance. The card is a mass on a damped spring,
// so it starts moving on the frame its target changes, and a retarget writes
// the target only — the velocity it had is left alone, which is what carries a
// card from one pill to the next instead of restarting it from rest.
func (st *tabPreviewState) slideTabPreview(now time.Time) {
	if st.at == st.target {
		st.vel = ui.Rect{}
		st.stepped = now
		return
	}
	if st.stepped.IsZero() || now.Before(st.stepped) {
		// The first frame anchors the clock: there is no elapsed time yet.
		st.stepped = now
		return
	}
	omega := float32(2*math.Pi) / float32(tabPreviewResponse.Seconds())
	zeta := float32(tabPreviewDamping)
	for left := now.Sub(st.stepped); left > 0; {
		dt := min(left, tabPreviewSubstep)
		left -= dt
		h := float32(dt.Seconds())
		st.at.X, st.vel.X = tabPreviewSpringStep(st.at.X, st.vel.X, st.target.X, omega, zeta, h)
		st.at.Y, st.vel.Y = tabPreviewSpringStep(st.at.Y, st.vel.Y, st.target.Y, omega, zeta, h)
		st.at.W, st.vel.W = tabPreviewSpringStep(st.at.W, st.vel.W, st.target.W, omega, zeta, h)
		st.at.H, st.vel.H = tabPreviewSpringStep(st.at.H, st.vel.H, st.target.H, omega, zeta, h)
	}
	st.stepped = now
	if st.tabPreviewLanded() {
		st.at, st.vel = st.target, ui.Rect{}
	}
}

// tabPreviewSpringStep is one semi-implicit Euler step of
//
//	x'' = -ω²(x - target) - 2ζωx'
//
// Velocity first, then position with the new velocity: the symplectic form
// stays stable under a stiff spring, where explicit Euler would feed energy
// into a large step and throw the card past its target.
func tabPreviewSpringStep(x, v, target, omega, zeta, h float32) (float32, float32) {
	accel := -omega*omega*(x-target) - 2*zeta*omega*v
	v += accel * h
	x += v * h
	return x, v
}

// tabPreviewLanded reports whether the card sits on its target to within a
// sub-pixel and has stopped; the caller then puts it exactly there, so a card
// at rest is the target, not a rounding error away from it.
func (st *tabPreviewState) tabPreviewLanded() bool {
	near := func(d, v float32) bool {
		return d > -tabPreviewSettleDist && d < tabPreviewSettleDist &&
			v > -tabPreviewSettleVel && v < tabPreviewSettleVel
	}
	return near(st.at.X-st.target.X, st.vel.X) && near(st.at.Y-st.target.Y, st.vel.Y) &&
		near(st.at.W-st.target.W, st.vel.W) && near(st.at.H-st.target.H, st.vel.H)
}

// tabPreviewScale is the card's entrance: it grows from 96 % of its box to the
// whole of it over tabPreviewIn, on its own clock, so the position spring is
// free to carry the card between pills while the appearance arrives.
func (st *tabPreviewState) tabPreviewScale(now time.Time) float32 {
	if !st.shown || !st.closing.IsZero() {
		return 1
	}
	t := now.Sub(st.opened)
	if t >= tabPreviewIn {
		return 1
	}
	return tabPreviewInScale + (1-tabPreviewInScale)*ui.EaseOut(max(float32(t)/float32(tabPreviewIn), 0))
}

// tabPreviewEntranceRect shrinks a card's box about its centre for that scale.
// Scaling the rect keeps the whole appearance — mat, crop, miniature — on the
// entrance's curve; at 96 % the 8 DIP mount still reads as itself.
func tabPreviewEntranceRect(at ui.Rect, scale float32) ui.Rect {
	if scale >= 1 {
		return at
	}
	scale = max(scale, 0)
	insetX := at.W * (1 - scale) / 2
	insetY := at.H * (1 - scale) / 2
	return ui.Rect{X: at.X + insetX, Y: at.Y + insetY, W: at.W - 2*insetX, H: at.H - 2*insetY}
}

// tabPreviewAlpha is the card's opacity: it fades in when it opens and out
// through the leave grace.
func (st *tabPreviewState) tabPreviewAlpha(now time.Time) float32 {
	if st.shown && st.closing.IsZero() {
		if t := now.Sub(st.opened); t < tabPreviewIn {
			return float32(t) / float32(tabPreviewIn)
		}
		return 1
	}
	if !st.closing.IsZero() && now.After(st.closing) {
		if t := now.Sub(st.closing); t < tabPreviewOut {
			return 1 - float32(t)/float32(tabPreviewOut)
		}
	}
	return 1
}

// stripFrontMatter drops a leading YAML block: the card shows the note, and a
// note that opens with front matter would otherwise stop reading as one that
// opens with its own title.
func stripFrontMatter(source string) string {
	lines := strings.Split(source, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return source
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			return strings.Join(lines[i+1:], "\n")
		}
	}
	return source
}

// tabPreviewCardWidth keeps the card inside a narrow window: the type never
// shrinks for it — the scale floor and the mat's crop absorb the loss.
func tabPreviewCardWidth(windowW float32) float32 {
	return min(tabPreviewWidth, max(windowW-2*tabPreviewWindowMargin, 1))
}

// tabPreviewLivePane reads the hovered tab's own pane: the text it is editing,
// unsaved included, and where it is scrolled. A tab whose pane was never built
// has no live buffer; the caller falls back to the file on disk.
func (a *App) tabPreviewLivePane(tabID workspace.TabID) (source string, scroll float32, live bool) {
	if a == nil || a.workspaceHost == nil || a.windows == nil {
		return "", 0, false
	}
	tab, ok := a.tabByID(tabID)
	if !ok {
		return "", 0, false
	}
	panes := tab.Panes()
	pane := tab.ActivePaneID
	if pane == "" && len(panes) > 0 {
		pane = panes[0].ID
	}
	handle := a.workspaceHost.PaneHandle(pane)
	if pane == "" || handle.IsZero() {
		return "", 0, false
	}
	err := noteeditor.WithCommands(a.windows, handle, func(commands noteeditor.Commands) error {
		source, live = commands.Source(), true
		if navigation := commands.NavigationCommands(); navigation != nil {
			scroll = max(navigation.ScrollY(), 0)
		}
		return nil
	})
	return source, scroll, live && err == nil
}

// tabPreviewCardX keeps the card fully on screen: a pill near either end of
// the strip nudges the frame inward rather than letting it hang off the window.
func tabPreviewCardX(x, width, windowW float32) float32 {
	margin := tabPreviewWindowMargin
	return min(max(x, margin), max(windowW-width-margin, margin))
}

// renderTabPreview draws the card above the page.
func (a *App) renderTabPreview(c *ui.Context) {
	st := &a.tabPreview
	if !a.tabPreviewCardEnabled() || !st.shown || st.tabID == "" || st.at.W <= 0 || st.at.H <= 0 {
		return
	}
	now := c.Now()
	st.slideTabPreview(now)
	alpha := st.tabPreviewAlpha(now)
	if alpha <= 0 {
		return
	}
	windowW, _ := c.Size()
	x := tabPreviewCardX(st.at.X, st.at.W, windowW)
	card := ui.Rect{X: x, Y: st.at.Y, W: st.at.W, H: st.at.H}
	renderTabPreviewCard(c, st.page, st.scroll, st.dark, alpha, tabPreviewEntranceRect(card, st.tabPreviewScale(now)))
}

// A pill's press is a squeeze along the strip: it compresses while the pointer
// holds it and springs back with a small overshoot when it is let go, so a
// press reads as a physical touch rather than a click animation that plays
// after the fact.
const (
	tabPressDown  = 90 * time.Millisecond
	tabPressUp    = 200 * time.Millisecond
	tabPressDepth = 0.03
)

type tabPressState struct {
	id       string
	at       time.Time
	released time.Time
}

// updateTabPress advances the squeeze from the pill the strip reported.
func (a *App) updateTabPress(c *ui.Context) {
	now := c.Now()
	// Valid is authoritative: the strip reports the hold, and a TabID left
	// over from an earlier frame must not keep the pill squeezed.
	held := ""
	if a.tabPressed.Valid {
		held = a.tabPressed.TabID
	}
	if held != "" {
		if a.tabHold.id != held {
			a.tabHold = tabPressState{id: held, at: now}
		}
		a.tabPress = tabs.Press{ID: held, ScaleX: pressDepth(now.Sub(a.tabHold.at))}
		c.After(tabPreviewFrame)
		return
	}
	if a.tabPress.ID == "" {
		return
	}
	if a.tabHold.released.IsZero() {
		a.tabHold.released = now
	}
	if scale, live := pressRelease(now.Sub(a.tabHold.released)); live {
		a.tabPress.ScaleX = scale
		c.After(tabPreviewFrame)
		return
	}
	a.tabPress, a.tabHold = tabs.Press{}, tabPressState{}
}

// pressDepth is the squeeze a hold has reached: it eases in over tabPressDown
// and then stays put, which is what a held press looks like.
func pressDepth(since time.Duration) float32 {
	t := float32(since) / float32(tabPressDown)
	t = min(max(t, 0), 1)
	return 1 - tabPressDepth*ui.EaseOut(t)
}

// pressRelease is the spring back: past 1 a hair, then settled.
func pressRelease(since time.Duration) (float32, bool) {
	t := float32(since) / float32(tabPressUp)
	switch {
	case t < 0.35:
		return 1 - tabPressDepth + tabPressDepth*1.33*ui.EaseOut(t/0.35), true
	case t < 1:
		return 1 + tabPressDepth*0.33*(1-ui.EaseInOut((t-0.35)/0.65)), true
	}
	return 1, false
}
