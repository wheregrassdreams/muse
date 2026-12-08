package tablepreview

import (
	hosting "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/hosting"
)

// ControllerOptions are the application capabilities used by the preview.
// The composition root owns the window manager, the body type and the
// invalidation seam; the feature owns the snapshot, its layout and its view
// state.
type ControllerOptions struct {
	Windows   *hosting.Manager
	Placement hosting.Placement

	// Font reports the document body type at the moment the preview opens,
	// so a settings change applies to the next open, not to the last one.
	Font func() Font
	// Invalidate asks the shell for a frame.
	Invalidate func()
	OnError    func(error)
}

// Controller owns the lifecycle of the table preview hosted in the generic
// workbench hosting. All methods must be called on the UI-owner thread.
type Controller struct {
	options ControllerOptions
	handle  hosting.Handle
}

// Host is the shell-facing lifecycle contract for the table preview.
type Host interface {
	Open(snapshot Snapshot) error
	Close()
	IsOpen() bool
}

var _ Host = (*Controller)(nil)

func NewController(options ControllerOptions) *Controller {
	if options.Placement.Host == "" {
		options.Placement = hosting.Placement{Host: "main", Layer: hosting.ModalOverlay}
	}
	return &Controller{options: options}
}

// Open replaces the current preview and opens snapshot in the configured
// host. The preview copies the snapshot, so the caller may edit the source
// table immediately after this returns.
func (c *Controller) Open(snapshot Snapshot) error {
	if c == nil || c.options.Windows == nil {
		return hosting.ErrInvalidContent
	}
	if snapshot.Rows() == 0 || snapshot.Columns() == 0 {
		return nil
	}
	c.Close()

	font := Font{}
	if c.options.Font != nil {
		font = c.options.Font()
	}
	content := NewContent(snapshot, font, nil)

	var handle hosting.Handle
	content.onClose = func() {
		if c.handle == handle {
			c.handle = hosting.Handle{}
		}
		if c.options.Invalidate != nil {
			c.options.Invalidate()
		}
	}
	opened, err := c.options.Windows.Open(content, c.options.Placement)
	if err != nil {
		content.Close()
		if c.options.OnError != nil {
			c.options.OnError(err)
		}
		return err
	}
	handle = opened
	c.handle = opened
	if c.options.Invalidate != nil {
		c.options.Invalidate()
	}
	return nil
}

// Close dismisses the hosted preview if it is still present.
func (c *Controller) Close() {
	if c == nil {
		return
	}
	handle := c.handle
	c.handle = hosting.Handle{}
	if c.options.Windows != nil && !handle.IsZero() {
		_ = c.options.Windows.Close(handle)
	}
	if c.options.Invalidate != nil {
		c.options.Invalidate()
	}
}

// IsOpen reports whether the controller's hosted preview is still live.
func (c *Controller) IsOpen() bool {
	return c != nil && c.options.Windows != nil && c.options.Windows.Contains(c.handle)
}

// Handle returns the generic host handle while the preview is open.
func (c *Controller) Handle() hosting.Handle {
	if c == nil {
		return hosting.Handle{}
	}
	return c.handle
}
