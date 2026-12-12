// Package preview draws a full-window content viewer: a dimmed scrim, a
// title and command row, a framed and zoomable content plate, and optional
// text selection. It is view-only: the caller owns the transform, selection,
// content lifetime and hosting, and applies the typed actions Render emits.
//
// The package is the one viewer behind the image preview, and is designed so
// the Mermaid preview and a table preview can plug in as thin adapters: a
// vector content draws itself through Content, an opaque plate is available
// for transparent content, and a TextLayer makes runs of text selectable
// without reflowing the content.
package viewer

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// DefaultBand is the top band the chrome occupies. A press there belongs to
	// the chrome, never to the backdrop; the image preview has always used it.
)

const DefaultBand float32 = 60

// DefaultSlop is how far a press may travel and still count as the click
// that dismisses the preview.
const DefaultSlop float32 = 4

// DefaultScrim is the near-black sheet every full-window preview sits on.
var DefaultScrim = s.RGBA(0, 0, 0, 0.88)

// ActionKind names one user intent emitted by Render. State transitions stay
// in the caller's model; app-level effects stay in the feature package.
type ActionKind uint8

const (
	Close ActionKind = iota
	Copy
	ZoomBy
	PanBy
	BeginDrag
	EndDrag
	ResetView
	SetBaseZoom
	SelectBegin
	SelectTo
	SelectEnd
)

// Action describes a viewer intent. The first eight kinds mirror the image
// preview's original actions exactly; the Select kinds extend them.
type Action struct {
	Kind               ActionKind
	Source             string
	Scale              float32
	DX, DY             float32
	PointerX, PointerY float32
	// AtPointer marks a zoom whose anchor is PointerX/PointerY (a pinch or a
	// modified wheel), rather than the canvas centre (the toolbar or keys).
	AtPointer bool
	// OnContent marks a BeginDrag press that started on the content or its
	// plate rather than on the dimmed backdrop. A press elsewhere may
	// dismiss the preview.
	OnContent bool
	// Caret locates a selection press or extension in the content's text
	// layer. HasCaret is false when the content has no text layer there.
	Caret    Caret
	HasCaret bool
}

// WheelMode says what a wheel or trackpad means.
type WheelMode uint8

const (
	// WheelPrecisePans is the image preview's rule: a trackpad's precise
	// scroll pans, a mouse wheel's notch zooms. It is the zero value.
	WheelPrecisePans WheelMode = iota
	// WheelModifierZooms is the diagram preview's rule: the wheel pans unless
	// the platform's zoom modifier is held, and then it zooms about the
	// pointer.
	WheelModifierZooms
)

// Policy is how one preview behaves. Its zero value is the image preview's
// accepted behaviour, so an adapter that only fills Content keeps it.
type Policy struct {
	// Band is the top chrome band in DIPs. Zero takes DefaultBand.
	Band float32
	// DismissSlop is the click slop in DIPs. Zero takes DefaultSlop.
	DismissSlop float32
	// KeepOpenOnBackdrop keeps a backdrop click from closing the viewer.
	KeepOpenOnBackdrop bool
	// Wheel selects the pan/zoom gesture rule.
	Wheel WheelMode
	// NoFit frames content at its intrinsic size (times BaseZoom) instead of
	// fitting it into the canvas. The diagram preview uses it; the image
	// preview fits.
	NoFit bool
	// Keyboard turns on the viewer's zoom and pan keys (+ − 0, arrows).
	// Escape always closes.
	Keyboard bool
	// DoubleClickReset returns the transform to fit on a double click.
	DoubleClickReset bool
	// Fades draws overflow fades where content runs past the canvas.
	Fades bool
	// MinZoom and MaxZoom bound the zoom controls. Zero takes the viewport
	// package's limits.
	MinZoom, MaxZoom float32
}

// SecondaryAction is an optional command after the standard close mark: a
// surface-specific action (copy as Markdown, open source, and so on).
type SecondaryAction struct {
	Key   string
	Label string
	Icon  *ui.SVG
	Run   func()
}

// Model is the viewer's state for one frame. Frames are rebuilt, so every
// piece of mutable state — the transform, the press, the selection — lives
// here in the caller.
type Model struct {
	Open bool
	// Key is the element key prefix, "image-preview" for the image viewer.
	Key string

	Title        string
	Subtitle     string
	TitleTooltip string

	// Source is the fallback clipboard value when no text is selected.
	Source string
	// Status is the line shown while Content is nil (loading or missing).
	Status string
	// Loading only names the status when Status is empty.
	Loading bool

	Content Content

	Zoom, BaseZoom float32
	X, Y           float32
	Dragging       bool
	DragX, DragY   float32
	PressX, PressY float32
	PressOnContent bool
	Selection      Selection

	Policy Policy
	// Secondary is an optional extra command in the chrome.
	Secondary *SecondaryAction
	// Scrim is the backdrop colour. Transparent takes DefaultScrim.
	Scrim s.Color
	// CloseLabel names the close mark. Empty takes the image preview's label.
	CloseLabel string
	// Viewport, when non-zero, frames content in that window box instead of
	// the full window. The diagram preview can leave the title band outside
	// its canvas this way.
	Viewport ui.Rect
}

// Policy returns the model's policy with the package defaults filled in.
func (m Model) policy() Policy {
	p := m.Policy
	if p.Band <= 0 {
		p.Band = DefaultBand
	}
	if p.DismissSlop <= 0 {
		p.DismissSlop = DefaultSlop
	}
	return p
}

func (m Model) key() string {
	if m.Key == "" {
		return "preview"
	}
	return m.Key
}

func (m Model) scrim() s.Color {
	if m.Scrim == s.Transparent {
		return DefaultScrim
	}
	return m.Scrim
}
