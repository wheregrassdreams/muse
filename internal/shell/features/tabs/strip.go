// Package tabs is the shell's tab feature: the tab strip, the hover card, the
// projection of workspace state and the tab use cases. It owns the strip's own
// state — scroll, hover, press, the reorder in flight, the reveal and the
// growth of its pills — as signals and animated values, and reports the user's
// intents as StripActions. The host supplies tab data and receives intents; it
// owns no pointer or motion state for the strip, and the package imports no
// shell root, window or other feature.
package tabs

import (
	"slices"
	"time"

	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
)

// Mode selects the layout the bar serves.
type Mode uint8

const (
	// ModeCard is the floating-card layout: the bar sits on the canvas above
	// the editor card, with an optional Home button at the left.
	ModeCard Mode = iota
	// ModeFlat is the flush editor layout: back and forward move into the bar
	// at the left, information and more at the right.
	ModeFlat
	// ModeStrip is the browser-like chrome strip above a flush editor: tabs
	// only, history and document actions live in the editor's own header.
	ModeStrip
)

// Style selects the tab surface treatment. The package only paints the pills;
// the shell owns the surrounding paper or chrome.
type Style uint8

const (
	// StyleInline is a tab strip on the editor paper: the active tab is a
	// quiet grey pill.
	StyleInline Style = iota
	// StyleFloating is a tab strip on the canvas: the active tab is paper.
	StyleFloating
	// StyleChrome is a strip above a flush editor: tabs are flush with the
	// paper below, with rounded top corners only.
	StyleChrome
)

// StripTab is one open document. Path is the note the tab shows, vault-relative, so
// a tab dragged out of the strip carries the note itself.
type StripTab struct {
	ID     string
	Title  string
	Active bool
	Dirty  bool
	Path   string
	// Type is the registered document type's ID ("media", "markdown", "text").
	Type string
	// Image marks a media tab: its leading slot falls back to the media mark
	// rather than the note glyph while the thumbnail is not ready.
	Image bool
	// Thumbnail is the picture's ready thumbnail, drawn in the pill's leading
	// icon slot. Nil draws the tab's own fallback glyph.
	Thumbnail *ui.Bitmap
}

// MenuItem is one entry of the flat bar's more menu.
type MenuItem struct {
	ID      string
	Label   string
	Enabled bool
}

// StripActionKind names a user intent.
type StripActionKind uint8

const (
	Activate StripActionKind = iota + 1
	Close
	NewTab
	Home
	Back
	Forward
	Info
	More
	// OpenPath opens a note dropped on the strip as a tab; Path is set.
	OpenPath
	// MoveTab reorders the strip: TabID moves to Index.
	MoveTab
	// CloseOthers closes every tab but TabID.
	CloseOthers
	// CopyPath puts the tab's document path on the clipboard; Path is set.
	CopyPath
	// CopyLink puts a link to the tab's document on the clipboard.
	CopyLink
	// Reveal expands the tree to where the tab's document sits.
	Reveal
	// OpenInNewWindow opens the note a pill was dragged out of the window
	// with in a window of its own; Path is set and the tab stays.
	OpenInNewWindow
)

// StripAction is one user intent. TabID is set for Activate, Close and
// OpenInNewWindow; ItemID for More; Path for OpenPath and OpenInNewWindow.
type StripAction struct {
	Kind   StripActionKind
	TabID  string
	ItemID string
	Path   string
	Index  int
	// Label is the tab's shown title, for the text of a copied link.
	Label string
}

// Chrome is the bar's composition around the pills: which fixed controls show
// and whether the history controls are enabled. It changes rarely, so it is
// one settable value rather than eight signals.
type Chrome struct {
	HomeActive  bool
	ShowHome    bool
	ShowHistory bool
	CanBack     bool
	CanForward  bool
	ShowInfo    bool
	ShowMore    bool
}

// HoverInfo is the pill the pointer rests on, in window coordinates, for the
// host's preview card. It is a value read from the strip, not state the host
// writes.
type HoverInfo struct {
	TabID, Title, Path string
	Rect               ui.Rect
	Valid              bool
}

// PressInfo is the pill the pointer is holding down.
type PressInfo struct {
	TabID string
	Valid bool
}

// StripOptions configure a strip. New must be called while a window's view, handler
// or effect is current: the strip's signals and animated values belong to that
// window.
type StripOptions struct {
	Mode  Mode
	Style Style
	// Dispatch receives the strip's intents. Nil drops them.
	Dispatch func(StripAction)
	// Scroll keeps the strip's horizontal scrolling. Nil makes one owned by
	// the strip; Scroll returns it either way.
	Scroll *ui.ScrollState
}

// Strip is one window's tab bar. Its public methods set the data it shows and
// read the interaction it owns; View builds the retained bar once.
type Strip struct {
	opts   StripOptions
	scroll *ui.ScrollState
	// ctx is the window the strip belongs to: text is shaped against it even
	// when a signal change recomputes the row list outside a view body.
	ctx *ui.Context

	tabs   *ui.Signal[[]StripTab]
	chrome *ui.Signal[Chrome]
	menu   *ui.Signal[[]MenuItem]

	surface     *ui.Signal[sty.Color]
	rightInset  *ui.Signal[float32]
	hideTooltip *ui.Signal[bool]

	// config is bumped by the setters whose value is read while the bar's
	// structure is built. Tab data is read through the For list and does not
	// bump it.
	config *ui.Signal[uint64]
	// reveal is bumped by Reveal so the reveal effect runs again without the
	// bar being built anew.
	reveal *ui.Signal[uint64]

	hover     *ui.Signal[HoverInfo]
	pressInfo *ui.Signal[PressInfo]
	dragging  *ui.Signal[bool]
	dragShown *ui.Signal[bool]
	freeze    *ui.Signal[bool]
	dropIndex *ui.Signal[int]
	dragID    *ui.Signal[string]

	// press is the held pill's horizontal squeeze, one value for the strip:
	// only one pointer holds one pill.
	press *ui.Animated
	// ghostX and ghostY carry the drag's ghost, in window coordinates. They
	// are paint-time values, so the ghost follows the hand without laying the
	// bar out again.
	ghostX, ghostY *ui.Animated
	// ghostLocal is the ghost's left edge in the pills row's coordinates: the
	// held row starts there, so a drop animates from the hand's last place to
	// the target instead of from the row's old index.
	ghostLocal *ui.Signal[float32]
	// drag is the toolkit's report of the press that became a carry. It is
	// the strip's own memory, not the host's.
	drag dnd.DragSession
	// lastX, hasLast and forward carry the hand's direction of travel between
	// moves, so a jittering pointer cannot flip the place.
	lastX   float32
	hasLast bool
	forward bool

	// entered is the strip's first measured frame. A restored tab is put in
	// view at once then; a later activation scrolls.
	entered    bool
	lastActive string
	// gapIndex is where the gap the hand opened stands, valid only while the
	// drag is. dropIndex mirrors it for the host.
	gapIndex  int
	hasGap    bool
	gapAt     *ui.Signal[int]
	lastDrop  int
	viewportW float32
	// edgeLeft and edgeRight are the cut ends the last frame faded, read by
	// EdgeFade. They are the strip's own view state, not the host's.
	edgeLeft, edgeRight bool
}

// NewStrip makes a strip. It must run while a window's view, handler or effect is
// current.
func NewStrip(opts StripOptions) *Strip {
	scroll := opts.Scroll
	if scroll == nil {
		scroll = ui.NewScrollState()
	}
	s := &Strip{
		opts:        opts,
		scroll:      scroll,
		ctx:         ui.Current(),
		tabs:        ui.NewSignalFunc([]StripTab(nil), slices.Equal),
		chrome:      ui.NewSignal(Chrome{}),
		menu:        ui.NewSignalFunc([]MenuItem(nil), slices.Equal),
		surface:     ui.NewSignal(sty.Color{}),
		rightInset:  ui.NewSignal(float32(0)),
		hideTooltip: ui.NewSignal(false),
		config:      ui.NewSignal(uint64(0)),
		reveal:      ui.NewSignal(uint64(0)),
		hover:       ui.NewSignal(HoverInfo{}),
		pressInfo:   ui.NewSignal(PressInfo{}),
		dragging:    ui.NewSignal(false),
		dragShown:   ui.NewSignal(false),
		freeze:      ui.NewSignal(false),
		dropIndex:   ui.NewSignal(0),
		gapAt:       ui.NewSignal(-1),
		dragID:      ui.NewSignal(""),
		press:       ui.NewAnimated(1, motion.Press),
		ghostX:      ui.NewAnimated(0, motion.Reorder),
		ghostY:      ui.NewAnimated(0, motion.Reorder),
		ghostLocal:  ui.NewSignal(float32(0)),
		gapIndex:    -1,
		lastDrop:    -1,
	}
	return s
}

// SetTabs replaces the tabs the strip shows. It copies the slice so a caller
// that mutates its own view cannot change what the strip draws behind its
// back.
func (s *Strip) SetTabs(tabs []StripTab) {
	if s == nil {
		return
	}
	s.freeze.Set(false)
	s.setDragShown(false)
	s.dragID.Set("")
	s.gapAt.Set(-1)
	s.tabs.Set(append([]StripTab(nil), tabs...))
}

// SetActive marks the tab the window shows active, leaving every other tab
// inactive. It is the per-window activation a shared workspace needs.
func (s *Strip) SetActive(id string) {
	if s == nil {
		return
	}
	s.tabs.Update(func(tabs []StripTab) []StripTab {
		out := append([]StripTab(nil), tabs...)
		for i := range out {
			out[i].Active = out[i].ID == id
		}
		return out
	})
}

// SetChrome replaces the bar's fixed controls.
func (s *Strip) SetChrome(chrome Chrome) {
	if s == nil {
		return
	}
	s.chrome.Set(chrome)
	s.bump()
}

// SetMenu replaces the flat bar's more-menu items.
func (s *Strip) SetMenu(items []MenuItem) {
	if s == nil {
		return
	}
	s.menu.Set(append([]MenuItem(nil), items...))
	s.bump()
}

// SetMoreItems is SetMenu under the name the host's ports use.
func (s *Strip) SetMoreItems(items []MenuItem) { s.SetMenu(items) }

// SetSurface sets the colour behind the bar, which the overflow edges dissolve
// into.
func (s *Strip) SetSurface(color sty.Color) {
	if s == nil {
		return
	}
	s.surface.Set(color)
	s.bump()
}

// SetRightInset sets room the host already reserved outside the bar, such as a
// window's own caption buttons.
func (s *Strip) SetRightInset(inset float32) {
	if s == nil {
		return
	}
	s.rightInset.Set(inset)
	s.bump()
}

// SetHideTooltip drops the pills' tooltips while the host's hover card is up.
func (s *Strip) SetHideTooltip(hide bool) {
	if s == nil {
		return
	}
	s.hideTooltip.Set(hide)
	s.bump()
}

// SetMode selects the bar's layout.
func (s *Strip) SetMode(mode Mode) {
	if s == nil || s.opts.Mode == mode {
		return
	}
	s.opts.Mode = mode
	s.bump()
}

// SetStyle selects the pills' surface treatment.
func (s *Strip) SetStyle(style Style) {
	if s == nil || s.opts.Style == style {
		return
	}
	s.opts.Style = style
	s.bump()
}

// Mode reports the layout the strip serves.
func (s *Strip) Mode() Mode { return s.opts.Mode }

// Style reports the pill treatment.
func (s *Strip) Style() Style { return s.opts.Style }

// Scroll returns the strip's horizontal scroll state.
func (s *Strip) Scroll() *ui.ScrollState { return s.scroll }

// Hovered reports the pill the pointer rests on.
func (s *Strip) Hovered() (HoverInfo, bool) {
	if s == nil {
		return HoverInfo{}, false
	}
	h := s.hover.Peek()
	return h, h.Valid
}

// HoverSignal follows the hovered pill, for a host that binds to it.
func (s *Strip) HoverSignal() *ui.Signal[HoverInfo] { return s.hover }

// Pressed reports the pill holding a press.
func (s *Strip) Pressed() (PressInfo, bool) {
	if s == nil {
		return PressInfo{}, false
	}
	p := s.pressInfo.Peek()
	return p, p.Valid
}

// PressSignal follows the pressed pill.
func (s *Strip) PressSignal() *ui.Signal[PressInfo] { return s.pressInfo }

// PressScale is the held pill's horizontal squeeze: 1 at rest, below it while
// held, and just over it as the release settles.
func (s *Strip) PressScale() float32 {
	if s == nil {
		return 1
	}
	return s.press.Get()
}

// Dragging reports whether a pill is out of the strip in the hand.
func (s *Strip) Dragging() bool {
	return s != nil && s.dragging.Peek()
}

// DropIndex is where the held pill would land among the tabs left in the flow.
func (s *Strip) DropIndex() (int, bool) {
	if s == nil || !s.dragging.Peek() || !s.hasGap {
		return 0, false
	}
	return s.gapIndex, true
}

// EdgeFade reports which ends of the strip the last frame faded: the left
// when content continues past its start, the right when it continues past its
// end. Content that fits fades neither.
func (s *Strip) EdgeFade() (left, right bool) {
	if s == nil {
		return false, false
	}
	return s.edgeLeft, s.edgeRight
}

// Reveal scrolls the active tab into view. New tabs and a restored strip do
// this themselves; the host calls it after a change it made itself.
func (s *Strip) Reveal() {
	if s == nil {
		return
	}
	s.entered = false
	s.reveal.Update(func(v uint64) uint64 { return v + 1 })
}

func (s *Strip) bump() {
	s.config.Update(func(v uint64) uint64 { return v + 1 })
}

// View builds the retained bar. It is called once per window, while that
// window's view is current; every later change arrives through the strip's
// signals.
func (s *Strip) View() {
	if s == nil {
		return
	}
	ui.DynamicOn(func() uint64 { return s.config.Get() }, func(uint64) {
		s.build()
	})
}

// emit hands one intent to the host.
func (s *Strip) emit(action StripAction) {
	if s.opts.Dispatch != nil {
		s.opts.Dispatch(action)
	}
}

// now is the window's clock, or the wall clock outside a frame.
func nowOf() time.Time {
	if c := ui.Current(); c != nil {
		return c.Now()
	}
	return time.Now()
}

// tabByID returns the tab with id as the strip last set it.
func (s *Strip) tabByID(id string) (StripTab, bool) {
	for _, tab := range s.tabs.Peek() {
		if tab.ID == id {
			return tab, true
		}
	}
	return StripTab{}, false
}

// tabFunc reads a tab's current fields from the tabs signal. A row uses it for
// what may change while the row stays where it is — the active mark, the dirty
// dot, the title, the thumbnail — so those fields repaint the pill instead of
// changing the row's identity and remaking it.
func (s *Strip) tabFunc(id string) func() StripTab {
	return func() StripTab {
		for _, tab := range s.tabs.Get() {
			if tab.ID == id {
				return tab
			}
		}
		return StripTab{}
	}
}

// activeKey names what the strip shows as its location.
func (s *Strip) activeKey() string {
	if s.chrome.Peek().HomeActive && s.homeRoom() > 0 {
		return homeKey
	}
	for _, tab := range s.tabs.Peek() {
		if tab.Active {
			return tab.ID
		}
	}
	return ""
}

// hoveredID is the pill under the pointer, empty for none.
func (s *Strip) hoveredID() string {
	return s.hover.Peek().TabID
}
