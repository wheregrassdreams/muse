package tablepreview

import (
	hosting "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/hosting"
)

// NativePorts are the toolkit/workbench capabilities required by the table
// preview feature. The feature owns the content and controller construction;
// the caller supplies only the host, the body type and the frame seam.
type NativePorts struct {
	Windows    *hosting.Manager
	Font       func() Font
	Invalidate func()
	OnError    func(error)
}

func NewNativeHost(ports NativePorts) Host {
	return NewController(ControllerOptions{
		Windows: ports.Windows,
		Placement: hosting.Placement{
			Host: "main", Layer: hosting.ModalOverlay,
		},
		Font:       ports.Font,
		Invalidate: ports.Invalidate,
		OnError:    ports.OnError,
	})
}
