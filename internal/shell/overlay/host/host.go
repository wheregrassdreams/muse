// Package host is the window-level OverlayHost: one retained, full-window
// absolute layer per window that shows every transient panel of that window.
//
// The host owns the parts a feature must not own: the stacking order of the
// contract's overlay layers, the modal backdrop, Escape and outside-press
// dismissal, focus entry and return, and anchor placement. A feature only
// names an ID, a layer, a placement and a panel factory; it never writes a
// z-index, draws a backdrop or moves the focus back.
//
// It is built on the pure state and geometry of internal/shell/overlay: the
// Stack decides what is open, what is on top and what may close, and
// overlay.Place turns an anchor and a window rect into the panel's rect. No
// app, feature, workbench or shell-root type is imported here, so a window can
// compose the host from element factories alone.
//
// The zero value is not bound to a window. Create one per window with New,
// call Bind once from that window's view, and Close when the window closes.
// All methods run on the window's UI thread; a Host has no lock.
package host

import (
	"errors"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/contract"
	"github.com/wheregrassdreams/tarn/internal/shell/overlay"
)

var (
	// ErrClosed is returned once the window the host belonged to has closed.
	ErrClosed = errors.New("overlay: the window is closed")
	// ErrNotBound is returned when an entry is opened before Bind ran in the
	// window's view. Bind makes the retained layer; opening into no layer
	// would have nowhere to paint.
	ErrNotBound = errors.New("overlay: the host is not bound to a window")
	// ErrNoID is returned for an entry without an ID. IDs make an entry
	// replaceable and dismissable.
	ErrNoID = errors.New("overlay: an entry needs an ID")
	// ErrNoPanel is returned for an entry without a panel factory.
	ErrNoPanel = errors.New("overlay: an entry needs a panel factory")
)

// Request is one entry the host should show. The host fills in everything the
// panel does not decide: its window rectangle, z-index, backdrop, input
// blocking, focus and dismissal. Panel gets the host-owned box to style and
// fill; it must not set Position or a z-index of its own.
type Request struct {
	// ID names the entry. Opening an open ID replaces it and raises it to the
	// newest position of its layer.
	ID string
	// Layer is the contract's stacking layer. Layers order entries; the host
	// never asks a feature for a number.
	Layer contract.OverlayLayer
	// Placement says where the panel goes. For PlacementAnchored the anchor
	// is tracked; an anchor that leaves the window closes the entry when
	// Dismiss.AnchorLost allows it.
	Placement contract.Placement
	// AnchorShift keeps an anchored panel on its requested side when that
	// side lacks room and slides it along the axis to stay whole, instead of
	// flipping it to the other side. A tall picker next to a low row wants
	// this: flipping leaves its list far from the row it edits.
	AnchorShift bool
	// Size is the panel's desired size. A zero axis is measured from the
	// panel's content once, as the panel reaches its first layout.
	Size ui.Size
	// SizeOf, when set, is asked for the panel's desired size every time the
	// host lays an entry out again: a dialog that follows the window rather
	// than a fixed card. A zero axis falls back to Size and then to the
	// measured content.
	SizeOf func(window ui.Size) ui.Size
	// Avoid lists window areas the panel should not cover, such as the title
	// band's system controls. overlay.Place dodges them where the window has
	// room.
	Avoid []ui.Rect
	// Modal makes the entry a dialog layer: it paints a backdrop that takes
	// the pointer, and BlocksInput reports true while it is open.
	Modal bool
	// Backdrop paints the dimming backdrop even when the entry is not modal.
	// The backdrop takes the pointer; the panel still takes only its own
	// rect.
	Backdrop bool
	// BackdropClear paints the backdrop without dimming: it still takes the
	// pointer, so a dialog that wants no dim keeps its rest-of-window
	// dismissal without darkening the page.
	BackdropClear bool
	// BackdropDismiss closes the entry when its backdrop is pressed, even
	// though the stack forbids an outside press closing a modal. A dialog
	// that treats its dimmed (or clear) backdrop as its cancel target sets
	// it; the backdrop still blocks the page below.
	BackdropDismiss bool
	// Focus says whether opening moves the focus into the panel, and whether
	// Tab stays there.
	Focus contract.FocusPolicy
	// Dismiss says which gestures may close the entry. The host owns the
	// listeners and the top-only rule; a feature only states the policy.
	Dismiss contract.DismissPolicy
	// ReturnFocus is where the focus goes back when the entry closes while
	// the focus is inside it. It defaults to Placement.Anchor.
	ReturnFocus *ui.Element
	// OnClose runs exactly once after the entry's elements are removed, for
	// any close: a dismiss gesture, CloseEntry, CloseAll or replacing the ID.
	OnClose func()
	// Panel makes the content inside the host-owned panel box. The box
	// already has an absolute window rect; Panel styles the content and may
	// make the panel ignore input (a drag ghost does).
	Panel func(panel ui.Element)
}

// Host is one window's overlay layer. Create it with New and bind it once.
type Host struct {
	stack   overlay.Stack
	entries map[string]*live
	root    ui.Element
	ctx     *ui.Context
	loop    *ui.FrameLoop
	bound   bool
	closed  bool
}

// live is one open entry: the host's retained elements and the geometry it
// last gave them.
type live struct {
	req      Request
	box      ui.Element
	panel    ui.Element
	backdrop ui.Element
	rect     ui.Rect
	size     ui.Size
	z        int
	closing  bool
	// lost says an anchored entry's anchor is gone but its policy keeps it
	// open; placement stops following it.
	lost bool
}

// New makes an unbound host. Bind it in the window's view.
func New() *Host {
	return &Host{entries: map[string]*live{}}
}

// Bind opens the retained full-window layer. It is idempotent and does
// nothing after Close. Call it from the window's view, after the page content
// is built, so the layer paints above that content and every later overlay.
func (h *Host) Bind() {
	if h == nil || h.bound || h.closed {
		return
	}
	c := ui.Current()
	h.ctx = c
	ui.Overlay(func() {
		// The layer itself takes nothing: it is one absolute, transparent,
		// pass-through box over the window. Only an entry's panel (and a
		// modal entry's backdrop) takes the pointer, so an empty host
		// leaves hover, clicks and scrolling to the page under it.
		h.root = ui.Box().Key("overlay-host").Label("overlay-host").Style(
			s.Position(s.Absolute),
			s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
			s.Background(s.Transparent),
		).PassThrough(true)
	})
	if !h.root.Valid() {
		return
	}
	h.bound = true
	// Placement follows a moving anchor while an anchored entry is open. A
	// centered dialog needs no frame: the window's size signal below lays it
	// out again on a resize, so an idle window asks for no frames.
	h.loop = ui.OnFrame(func(ui.Frame) bool {
		h.follow()
		return !h.closed && h.needsFollow()
	})
	// A resize moves every entry, anchored or centered; a signal rather than
	// a frame loop keeps a static dialog from asking for frames of its own.
	ui.Watch(h.ctx.Size().Get, func(size, prev ui.Size) {
		if size == prev || h.closed {
			return
		}
		h.reflow()
	})
}

// Bound reports whether Bind opened the window layer.
func (h *Host) Bound() bool { return h != nil && h.bound && !h.closed }

// Following reports whether the host is asking for frames to track an
// anchored entry. An idle host, or one holding only centered dialogs, follows
// nothing.
func (h *Host) Following() bool {
	return h != nil && h.loop != nil && h.loop.Running()
}

// Len returns the number of open entries.
func (h *Host) Len() int {
	if h == nil {
		return 0
	}
	return h.stack.Len()
}

// Entries returns the open entries in paint order, lowest layer first and
// insertion order within a layer. It is a copy, as overlay.Stack.Entries is.
func (h *Host) Entries() []overlay.Entry {
	if h == nil {
		return nil
	}
	return h.stack.Entries()
}

// Top returns the visually topmost entry, as overlay.Stack.Top does.
func (h *Host) Top() (overlay.Entry, bool) {
	if h == nil {
		return overlay.Entry{}, false
	}
	return h.stack.Top()
}

// BlocksInput reports whether a modal entry owns the window. Toasts and drag
// ghosts above that modal paint but do not make the window interactive again.
func (h *Host) BlocksInput() bool {
	if h == nil {
		return false
	}
	return h.stack.BlocksInput()
}

// Has reports whether the entry with id is open.
func (h *Host) Has(id string) bool {
	if h == nil {
		return false
	}
	_, ok := h.entries[id]
	return ok
}

// Open shows req, replacing and raising an entry with the same ID. It returns
// an error only for an unusable request or a window whose host is not bound.
// Opening while a modal entry is open does not bypass it: the modal's backdrop
// still takes the pointer and BlocksInput still reports true.
func (h *Host) Open(req Request) error {
	if h == nil || h.closed {
		return ErrClosed
	}
	if req.ID == "" {
		return ErrNoID
	}
	if req.Panel == nil {
		return ErrNoPanel
	}
	if !h.bound || !h.root.Valid() {
		return ErrNotBound
	}
	if old := h.entries[req.ID]; old != nil {
		h.remove(old, true, true)
	}
	entry := overlay.Entry{
		ID:        req.ID,
		Layer:     req.Layer,
		Modal:     req.Modal,
		Focus:     req.Focus,
		Dismiss:   req.Dismiss,
		Placement: req.Placement,
	}
	h.stack.Push(entry)

	l := &live{req: req, size: req.Size}
	h.entries[req.ID] = l
	h.root.Children(func() {
		// The entry box is full-window and passes the pointer through; its
		// backdrop, when it has one, takes it, and its panel takes only its
		// own rect. Keeping every entry a sibling of the root is what makes
		// the host's z-index the only z-index in the window's overlays.
		l.box = ui.Box().Key("overlay-entry:"+req.ID).Style(
			s.Position(s.Absolute),
			s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
			s.Background(s.Transparent),
		).PassThrough(true)
		l.box.Children(func() {
			if req.Backdrop || req.Modal {
				dim := s.RGBA(0, 0, 0, 0.40)
				if req.BackdropClear {
					dim = s.Transparent
				}
				l.backdrop = ui.Box().Key("overlay-backdrop:"+req.ID).Label("overlay-backdrop").Style(
					s.Position(s.Absolute),
					s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
					s.Background(dim),
				).OnClick(func() {
					if req.BackdropDismiss {
						h.dismissBackdrop(req.ID)
						return
					}
					h.dismissID(req.ID, overlay.DismissOutside)
				})
			}
			l.panel = ui.Box().Key("overlay-panel:"+req.ID).Style(
				s.Position(s.Absolute),
				// Transparent until the content paints: the panel still
				// takes the pointer across its whole rect.
				s.Background(s.Transparent),
			)
			if req.Modal {
				l.panel.Role(ui.RoleDialog)
			}
			// The factory runs inside the panel, not beside it: its
			// elements are the panel's content, positioned from the
			// panel's padding box and hit-tested through it.
			l.panel.Children(func() { req.Panel(l.panel) })
			if req.Focus == contract.FocusFirst || req.Focus == contract.FocusTrap {
				// The panel holds the focus itself, so Tab goes on into its
				// content; ReturnFocus brings it back on close.
				l.panel.TabStop(false)
			}
			if req.Dismiss.Escape {
				// Escape is the host's wherever the focus is, as an
				// overlay's key: registering it on the entry rather than on
				// the layer keeps an empty host from swallowing the key the
				// window's own Escape handling needs. The top-only rule is
				// DismissTop's; a lower entry cannot close through an upper
				// one. A stale registration is skipped by MyGo once the
				// element is gone.
				l.box.OverlayShortcut(0, ui.KeyEscape, func() {
					h.DismissTop(overlay.DismissEscape)
				})
			}
			if req.Focus == contract.FocusTrap {
				// Tab from the last control would leave the panel; this
				// takes the focus back to the panel, the stop it entered
				// from, so Tab cannot reach the page behind a dialog.
				l.panel.OnFocusLeave(func() {
					if l.closing || !l.panel.Valid() || h.closed {
						return
					}
					if top, ok := h.stack.Top(); !ok || top.ID != req.ID {
						return
					}
					l.panel.Focus()
				})
			}
			if req.Dismiss.Outside {
				l.panel.OnPressOutside(func() {
					h.dismissID(req.ID, overlay.DismissOutside)
				})
			}
		})
	})
	h.measure(l)
	h.restack()
	h.place(l)
	if req.Focus == contract.FocusFirst || req.Focus == contract.FocusTrap {
		l.panel.Focus()
	}
	if h.loop != nil && h.needsFollow() {
		h.loop.Start()
	}
	return nil
}

// CloseEntry closes id for any reason the caller has, whether or not a
// dismiss gesture would have closed it. It reports whether the entry was open.
func (h *Host) CloseEntry(id string) bool {
	if h == nil {
		return false
	}
	l := h.entries[id]
	if l == nil {
		return false
	}
	h.stack.Remove(id)
	h.remove(l, true, true)
	return true
}

// DismissTop offers reason to the top entry, as Escape or an outside press
// does. The entry's DismissPolicy decides; an outside press never closes a
// modal, whose backdrop swallows it. It reports whether an entry closed.
func (h *Host) DismissTop(reason overlay.DismissReason) bool {
	if h == nil || h.closed {
		return false
	}
	top, ok := h.stack.Top()
	if !ok {
		return false
	}
	return h.dismissID(top.ID, reason)
}

// dismissID dismisses id only when it is the top entry and its policy allows
// the reason. A lower entry's listener therefore cannot close it through an
// entry above it.
func (h *Host) dismissID(id string, reason overlay.DismissReason) bool {
	top, ok := h.stack.Top()
	if !ok || top.ID != id {
		return false
	}
	if !h.stack.CanDismissTop(reason) {
		return false
	}
	l := h.entries[id]
	if l == nil {
		return false
	}
	h.stack.Remove(id)
	h.remove(l, true, true)
	return true
}

// dismissBackdrop closes an entry whose backdrop was pressed. A backdrop is
// the dialog's own cancel target, so it closes even a modal entry; the press
// still never reaches the page below.
func (h *Host) dismissBackdrop(id string) {
	if h == nil || h.closed {
		return
	}
	top, ok := h.stack.Top()
	if !ok || top.ID != id {
		return
	}
	l := h.entries[id]
	if l == nil {
		return
	}
	h.stack.Remove(id)
	h.remove(l, true, true)
}

// stopWhenEmpty stops the follow loop once the last entry is gone: an empty
// host asks for no frames.
func (h *Host) stopWhenEmpty() {
	if h.loop != nil && h.stack.Len() == 0 {
		h.loop.Stop()
	}
}

// CloseAll closes every entry, top-first, for a window that is going away or
// a page that is being replaced. It does not move the focus back into a window
// being closed.
func (h *Host) CloseAll() {
	if h == nil {
		return
	}
	entries := h.stack.Entries()
	for i := len(entries) - 1; i >= 0; i-- {
		if l := h.entries[entries[i].ID]; l != nil {
			h.stack.Remove(entries[i].ID)
			h.remove(l, false, true)
		}
	}
}

// Close detaches the host from its window: entries are removed, their
// OnClose callbacks run, focus is not restored into a closing window, and the
// frame loop stops. It is idempotent.
func (h *Host) Close() {
	if h == nil || h.closed {
		return
	}
	h.closed = true
	h.CloseAll()
	if h.loop != nil {
		h.loop.Stop()
	}
	if h.root.Valid() {
		h.root.Remove()
	}
	h.entries = map[string]*live{}
	h.bound = false
}

// remove takes l's elements out of the window, keeps the stack in sync and
// runs its callback. restore says whether the focus may go back to its return
// target; a window that is closing never takes the focus.
func (h *Host) remove(l *live, restore, fireOnClose bool) {
	if l == nil || l.closing {
		return
	}
	l.closing = true
	delete(h.entries, l.req.ID)
	wasInside := restore && !h.closed && l.panel.Valid() && l.panel.FocusWithin()
	target := l.returnTarget()
	if l.box.Valid() {
		l.box.Remove()
	}
	h.restack()
	if wasInside && target != nil && target.Valid() && !h.closed {
		target.Focus()
	}
	if fireOnClose && l.req.OnClose != nil {
		l.req.OnClose()
	}
	h.stopWhenEmpty()
}

// returnTarget is where the focus goes after l closes: the caller's explicit
// element, else the anchor the panel was placed beside.
func (l *live) returnTarget() *ui.Element {
	if l.req.ReturnFocus != nil && l.req.ReturnFocus.Valid() {
		return l.req.ReturnFocus
	}
	if l.req.Placement.Anchor != nil && l.req.Placement.Anchor.Valid() {
		return l.req.Placement.Anchor
	}
	return nil
}

// measure resolves the panel's size: SizeOf, when the request supplies one,
// then the request's own Size, and the content the factory made for any axis
// still zero. It runs before the host pins the panel to a rect.
func (h *Host) measure(l *live) {
	window := h.window()
	if l.req.SizeOf != nil {
		if size := l.req.SizeOf(ui.Size{Width: window.W, Height: window.H}); size.Width > 0 || size.Height > 0 {
			l.size = size
		}
	}
	if l.size.Width > 0 && l.size.Height > 0 {
		return
	}
	w, hgt := l.panel.MeasureWithin(window.W, window.H)
	if l.size.Width <= 0 {
		l.size.Width = w
	}
	if l.size.Height <= 0 {
		l.size.Height = hgt
	}
}

// place computes l's rect and gives it to the panel. Anchored placement uses
// the anchor's laid-out bounds, so an entry opened before its anchor laid out
// is placed by the first frame's follow.
func (h *Host) place(l *live) {
	if l == nil || !l.panel.Valid() {
		return
	}
	window := h.window()
	anchor, ok := overlay.AnchorRect(l.req.Placement.Anchor)
	p := l.req.Placement
	if p.Kind == contract.PlacementAnchored && !ok {
		if l.lost {
			return
		}
		// Keep it reachable while the anchor is not laid out yet; the first
		// frame with bounds places it beside the anchor, and follow closes
		// it when the policy says an anchor that stays gone dismisses it.
		p.Kind = contract.PlacementCentered
	}
	rect := overlay.Place(p, anchor, window, l.size, l.req.Avoid)
	if l.req.AnchorShift {
		rect = overlay.PlaceShift(p, anchor, window, l.size, l.req.Avoid)
	}
	if rect == l.rect {
		return
	}
	l.rect = rect
	l.panel.Style(
		s.Position(s.Absolute),
		s.Left(rect.X), s.Top(rect.Y),
		s.Width(rect.W), s.Height(rect.H),
	)
}

// restack gives every entry the z-index of its layer and its position within
// that layer, so the contract's order decides paint and hit order no matter
// which entry opened first.
func (h *Host) restack() {
	order := h.stack.Entries()
	inLayer := 0
	last := contract.OverlayLayer(0)
	for _, e := range order {
		if e.Layer != last {
			last, inLayer = e.Layer, 0
		}
		z := int(e.Layer)*1000 + inLayer
		inLayer++
		l := h.entries[e.ID]
		if l == nil {
			continue
		}
		if l.z != z && l.box.Valid() {
			l.z = z
			l.box.Style(s.ZIndex(z))
		}
	}
}

// follow runs each frame while the host has entries: it keeps anchored panels
// beside their anchors, drops entries whose anchor went when their policy says
// so, and re-places every panel as the window resizes.
func (h *Host) follow() {
	if h == nil || h.closed {
		return
	}
	for _, e := range h.stack.Entries() {
		l := h.entries[e.ID]
		if l == nil || l.closing {
			continue
		}
		if e.Placement.Kind == contract.PlacementAnchored {
			_, ok := overlay.AnchorRect(e.Placement.Anchor)
			if !ok {
				if l.req.Dismiss.AnchorLost {
					h.stack.Remove(e.ID)
					h.remove(l, false, true)
					continue
				}
				l.lost = true
			} else {
				l.lost = false
			}
			if l.lost {
				continue
			}
		}
		if l.req.SizeOf != nil {
			h.measure(l)
		}
		h.place(l)
	}
}

// needsFollow reports whether a frame would move anything: an anchored entry
// whose anchor is still tracked. A centered entry is laid out by Open and by
// the window's resize signal instead.
func (h *Host) needsFollow() bool {
	if h == nil || h.closed {
		return false
	}
	for _, e := range h.stack.Entries() {
		if e.Placement.Kind != contract.PlacementAnchored {
			continue
		}
		l := h.entries[e.ID]
		if l == nil || l.closing || l.lost {
			continue
		}
		return true
	}
	return false
}

// reflow lays every open entry out again, as a window resize does: sizes from
// SizeOf, then each panel's rect. It leaves the stack, the z-order and every
// panel's content untouched.
func (h *Host) reflow() {
	if h == nil || h.closed {
		return
	}
	for _, e := range h.stack.Entries() {
		l := h.entries[e.ID]
		if l == nil || l.closing {
			continue
		}
		h.measure(l)
		h.place(l)
	}
}

// window is the window rect overlays use. The host receives no layout state
// beyond the window size, as contract.Frame's Width reader does.
func (h *Host) window() ui.Rect {
	if h.ctx == nil {
		return ui.Rect{}
	}
	size := h.ctx.Size().Get()
	return ui.Rect{W: size.Width, H: size.Height}
}
