package agent

import (
	"github.com/egoist/mygo/ui"
	applicationagent "github.com/wheregrassdreams/tarn/agent"
	"github.com/wheregrassdreams/tarn/config"
)

// PanelOptions supplies the application session and the small set of host
// capabilities needed by the assistant feature. The feature owns its
// transient presentation state, settings snapshot, provider selection, and
// model discovery lifecycle; the caller owns construction of the session and
// adapters for documents, settings storage, and notifications.
type PanelOptions struct {
	Session  AgentSession
	Settings config.AssistantSettings
	Ports    Ports
}

// Panel is the public boundary for embedding the assistant feature in a
// workbench. It has no dependency on the workbench shell or its App type.
type Panel struct {
	controller *Controller
	settings   config.AssistantSettings
}

func NewPanel(options PanelOptions) *Panel {
	controller := NewController(ControllerOptions{
		Session: options.Session, Settings: options.Settings, Ports: options.Ports,
	})
	controller.SetSettings(options.Settings)
	return &Panel{controller: controller, settings: options.Settings}
}

func (h *Panel) Render(ctx *ui.Context) {
	if h == nil || h.controller == nil {
		return
	}
	h.controller.Render(ctx, h.settings)
}

func (h *Panel) Dispatch(action Action) {
	if h != nil && h.controller != nil {
		h.controller.Dispatch(action)
	}
}

func (h *Panel) Settings() config.AssistantSettings {
	if h == nil {
		return config.AssistantSettings{}
	}
	return h.settings
}

func (h *Panel) SetSettings(settings config.AssistantSettings) {
	if h == nil {
		return
	}
	h.settings = settings
	if h.controller != nil {
		h.controller.SetSettings(settings)
	}
}

func (h *Panel) SelectProvider(magpie bool) config.AssistantSettings {
	if h == nil || h.controller == nil {
		return config.AssistantSettings{}
	}
	h.settings = h.controller.SelectProvider(h.settings, magpie)
	h.controller.SetSettings(h.settings)
	return h.settings
}

func (h *Panel) SaveSettings() error {
	if h == nil || h.controller == nil {
		return applicationagent.ErrUnavailable
	}
	return h.controller.SaveSettings(h.settings)
}

func (h *Panel) SetClient(client applicationagent.StreamClient) error {
	if h == nil || h.controller == nil {
		return applicationagent.ErrUnavailable
	}
	return h.controller.SetClient(client)
}

func (h *Panel) SetModelProvider(provider ModelProvider) {
	if h != nil && h.controller != nil {
		h.controller.SetModelProvider(provider)
	}
}

func (h *Panel) FetchModels() {
	if h != nil && h.controller != nil {
		h.controller.FetchModels(h.settings)
	}
}

func (h *Panel) ModelCatalogSnapshot() applicationagent.ModelCatalogSnapshot {
	if h == nil || h.controller == nil {
		return applicationagent.ModelCatalogSnapshot{}
	}
	return h.controller.ModelCatalogSnapshot()
}

func (h *Panel) Close() {
	if h != nil && h.controller != nil {
		h.controller.Close()
	}
}
