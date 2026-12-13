package linkpreview

import (
	"time"

	"github.com/wheregrassdreams/tarn/internal/ui/popup"
)

// Controller owns the transient state and view lifecycle for one link-preview
// feature instance. Application-specific vault, image, and placement behavior
// is supplied through typed callbacks rather than an App dependency.
type Controller struct {
	handle *handle
	ports  Ports
}

// Host is the narrow rendering and lifecycle surface consumed by the shell.
// The shell can display and dismiss previews without depending on the
// controller implementation or owning its transient hover state.
type Host interface {
	Snapshot() PreviewSnapshot
	Hover(target string, anchor popup.Anchor)
	Clear()
	IsOpen() bool
	Render()
}

var _ Host = (*Controller)(nil)

type ControllerOptions struct {
	Ports Ports
	// Now is the clock the dwell and the leave grace read. Nil reads the
	// system clock, as a window's own clock tells it in production; a test
	// gives the controller and the tester's clock the same base and advances
	// both together.
	Now func() time.Time
}

func NewController(options ControllerOptions) *Controller {
	h := newHandle()
	h.now = options.Now
	return &Controller{handle: h, ports: options.Ports}
}

func (c *Controller) Snapshot() PreviewSnapshot {
	if c == nil {
		return PreviewSnapshot{}
	}
	return c.handle.Snapshot()
}

func (c *Controller) Hover(target string, anchor popup.Anchor) {
	if c != nil {
		c.handle.Hover(target, anchor)
	}
}

func (c *Controller) Clear() {
	if c != nil {
		c.handle.Clear()
	}
}

func (c *Controller) IsOpen() bool {
	return c != nil && c.handle.Snapshot().Target != ""
}

func (c *Controller) Render() {
	if c != nil {
		c.handle.RenderActive(c.ports)
	}
}
