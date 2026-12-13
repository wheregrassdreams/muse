package viewer

import (
	"github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
)

type HostOptions struct {
	Windows               *hosting.Manager
	Placement             hosting.Placement
	Invalidate            func()
	OnError               func(error)
	InvalidateOnSelfClose bool
}

type Host struct {
	options HostOptions
	handle  hosting.Handle
}

func NewHost(options HostOptions) *Host {
	if options.Placement.Host == "" {
		options.Placement = hosting.Placement{Host: "main", Layer: hosting.ModalOverlay}
	}
	return &Host{options: options}
}

func (h *Host) Open(content hosting.Content) (hosting.Handle, error) {
	if h == nil || h.options.Windows == nil || content == nil {
		return hosting.Handle{}, hosting.ErrInvalidContent
	}
	h.Close()
	opened, err := h.options.Windows.Open(content, h.options.Placement)
	if err != nil {
		content.Close()
		if h.options.InvalidateOnSelfClose {
			h.Invalidate()
		}
		if h.options.OnError != nil {
			h.options.OnError(err)
		}
		return hosting.Handle{}, err
	}
	h.handle = opened
	if hook, ok := content.(interface{ SetOnClose(func()) }); ok {
		hook.SetOnClose(func() {
			if h.handle == opened {
				h.handle = hosting.Handle{}
			}
			if h.options.InvalidateOnSelfClose {
				h.Invalidate()
			}
		})
	}
	h.Invalidate()
	return opened, nil
}

func (h *Host) Close() {
	if h == nil {
		return
	}
	handle := h.handle
	h.handle = hosting.Handle{}
	if h.options.Windows != nil && !handle.IsZero() {
		_ = h.options.Windows.Close(handle)
	}
	h.Invalidate()
}

func (h *Host) IsOpen() bool {
	return h != nil && h.options.Windows != nil && h.options.Windows.Contains(h.handle)
}

func (h *Host) Handle() hosting.Handle {
	if h == nil {
		return hosting.Handle{}
	}
	return h.handle
}

func (h *Host) Invalidate() {
	if h != nil && h.options.Invalidate != nil {
		h.options.Invalidate()
	}
}

type Controller[T any] struct {
	*Host
	empty func(T) bool
	build func(T) hosting.Content
}

func NewController[T any](options HostOptions, empty func(T) bool, build func(T) hosting.Content) *Controller[T] {
	return &Controller[T]{Host: NewHost(options), empty: empty, build: build}
}

func (c *Controller[T]) Open(value T) error {
	if c == nil || c.Host == nil || c.Host.options.Windows == nil {
		return hosting.ErrInvalidContent
	}
	if c.empty != nil && c.empty(value) {
		return nil
	}
	_, err := c.Host.Open(c.build(value))
	return err
}
