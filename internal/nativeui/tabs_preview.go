package nativeui

import (
	"time"

	"github.com/egoist/mygo/ui"

	doctypes "github.com/wheregrassdreams/tarn/document/types"
	noteeditor "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/surface"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/tabs"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/motion"
	"github.com/wheregrassdreams/tarn/internal/theme"
	"github.com/wheregrassdreams/tarn/internal/workspace"
)

// A tab's preview follows the house hover-card rules: the pointer rests for the
// same dwell the wiki-link preview uses, a leave keeps the card alive for the
// same grace, and the card is the note's page in a mat, not a tooltip.
const (
	tabPreviewDwell = 700 * time.Millisecond
	// tabPreviewUnmuteAfter is how long the pointer must stay off the pill a
	// click settled before that pill may preview again.
	tabPreviewUnmuteAfter = 250 * time.Millisecond
	tabPreviewLeave       = 220 * time.Millisecond
	tabPreviewIn          = 120 * time.Millisecond
	tabPreviewOut         = 110 * time.Millisecond
	tabPreviewFrame       = 16 * time.Millisecond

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

	// muted is the pill a click just settled, and mutedSeen the last frame the
	// pointer was still on it. The visit that began with a click raises no
	// card. The mute lifts when the pointer rests on another pill, or when it
	// has been off this one long enough that coming back is a new visit — not
	// on a single frame without a hover, because switching windows produces
	// exactly one such frame and used to lift the mute immediately.
	muted     string
	mutedSeen time.Time

	// target is the rect the hovered pill reports; at is the card's own rect,
	// driven by the house spring (workbench/framework/motion) so the frame
	// follows the pointer from the first frame and keeps its momentum when a
	// new pill moves the target. vel is that momentum in DIP/s per axis, and
	// stepped is the last time the spring advanced, so a step integrates the
	// time that really passed.
	target  ui.Rect
	at      ui.Rect
	vel     ui.Rect
	stepped time.Time

	tabID, path string
	dark        bool
	snapshot    tabPreviewSnapshot
	// picture is an image tab's card content. An image never reaches the page
	// above: its bytes are not Markdown, and parsing them would cost a large
	// file's whole decode for a card that cannot show text anyway.
	picture tabPreviewPicture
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
	// A pill the pointer just clicked is not asking for a preview: the click
	// already did what the card would describe. The mute lifts as soon as the
	// pointer rests on another pill, or leaves this one, so the card is only
	// suppressed for the visit that began with a click — an active pill whose
	// title is truncated can still be previewed by coming back to it.
	if st.muted != "" {
		switch {
		case hover.Valid && hover.TabID != st.muted:
			st.muted = ""
		case hover.Valid:
			st.mutedSeen = now
		case now.Sub(st.mutedSeen) > tabPreviewUnmuteAfter:
			st.muted = ""
		}
	}
	if hover.Valid && hover.TabID == st.muted {
		hover = tabs.Hover{}
	}

	if hover.Valid {
		if hover.TabID != st.tabID {
			wasShown := st.shown
			st.tabID, st.path = hover.TabID, hover.Path
			// A tab the pointer visited before brings its page canvas back:
			// the card is drawn from it at once, and refresh below only asks
			// for a new capture if the page, its place or the card changed.
			st.snapshot = a.tabPreviewSnapshots.get(workspace.TabID(hover.TabID))
			st.picture = tabPreviewPicture{}
			if !wasShown {
				st.opened = now
			}
			st.closing = time.Time{}
		}
		st.dark = c.Theme().Dark
		windowW, _ := c.Size()
		if doctypes.IsImagePath(hover.Path) {
			// A picture tab's card is the picture, not its bytes read as a
			// page: the viewer's own loader decodes it at the card's width,
			// and the caption below carries the facts a reader wants.
			st.snapshot = tabPreviewSnapshot{}
			st.scroll = 0
			st.picture = a.refreshTabPreviewPicture(st.picture, hover.Path, tabPreviewCardWidth(windowW))
		} else {
			// The pane is read every frame: its buffer covers unsaved edits and
			// its scroll is the place switching to the tab would land on. The
			// page itself is painted only when its revision, place or card
			// changed; the rest of the time the card is one image.
			st.picture = tabPreviewPicture{}
			a.refreshTabPreviewSnapshot(c, st, workspace.TabID(hover.TabID), hover.Path)
		}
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
			st.resetKeepMute()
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
			st.resetKeepMute()
		}
	}
}

// slideTabPreview advances the card's position spring by the time that has
// really passed since the last advance. The primitive owns the integrator and
// the tokens; the card hands it its state and takes it back, so a resting card
// is exactly the target and a retarget keeps the velocity it had.
// resetKeepMute clears the card's state but keeps the pill a click muted, so
// the reset that ends a cancelled dwell cannot also cancel the mute and let the
// card appear a dwell later on the same visit.
func (st *tabPreviewState) resetKeepMute() {
	muted, seen := st.muted, st.mutedSeen
	*st = tabPreviewState{muted: muted, mutedSeen: seen}
}

func (st *tabPreviewState) slideTabPreview(now time.Time) {
	spring := motion.RectSpring{Value: st.at, Velocity: st.vel, Target: st.target, At: st.stepped}
	spring.Advance(now)
	st.at, st.vel, st.stepped = spring.Value, spring.Velocity, spring.At
}

// tabPreviewScale is the card's entrance: it grows from 96 % of its box to the
// whole of it over tabPreviewIn, on its own clock, so the position spring is
// free to carry the card between pills while the appearance arrives.
func (st *tabPreviewState) tabPreviewScale(now time.Time) float32 {
	if !st.shown || !st.closing.IsZero() {
		return 1
	}
	return motion.Tween{
		From: tabPreviewInScale, To: 1, Start: st.opened,
		Duration: tabPreviewIn, Curve: ui.EaseOut,
	}.At(now)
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
		return motion.Tween{From: 0, To: 1, Start: st.opened, Duration: tabPreviewIn}.At(now)
	}
	if !st.closing.IsZero() && now.After(st.closing) {
		return motion.Tween{From: 1, To: 0, Start: st.closing, Duration: tabPreviewOut}.At(now)
	}
	return 1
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
	at := tabPreviewEntranceRect(card, st.tabPreviewScale(now))
	if st.picture.path != "" {
		renderTabPreviewPictureCard(c, st.picture, st.dark, alpha, at)
		return
	}
	renderTabPreviewCard(c, st, st.dark, alpha, at, func(p *ui.Painter) {
		a.captureTabPreview(p, st)
	})
}

// A pill's press is a squeeze along the strip: it compresses while the pointer
// holds it and springs back with a small overshoot when it is let go, so a
// press reads as a physical touch rather than a click animation that plays
// after the fact.
const (
	tabPressDown = 90 * time.Millisecond
	tabPressUp   = 200 * time.Millisecond
	// tabPressDepth is the strip's share of the shared press depth: the same
	// squeeze a lifted card takes (theme.PressDepth), so a held press reads
	// as one gesture everywhere.
	tabPressDepth = theme.PressDepth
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
