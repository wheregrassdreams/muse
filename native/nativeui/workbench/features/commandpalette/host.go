package commandpalette

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
	"muse/locales"
)

// Host owns the palette's state and the candidate snapshot. It never owns
// command availability or effects: the composition root builds the catalog and
// runs the CommandID the palette reports.
type Host struct {
	state command.State
	items []command.Item
}

func NewHost() *Host { return &Host{} }

// Open replaces the candidate snapshot and opens a fresh query session.
func (h *Host) Open(commands []Command) {
	if h == nil {
		return
	}
	h.SetCommands(commands)
	h.state.Open = true
	h.state.Query = ""
	h.state.Label = locales.CommandPaletteTitle()
	h.state.Placeholder = locales.CommandPalettePlaceholder()
	h.state.EmptyText = locales.CommandPaletteNoMatch()
}

// SetCommands refreshes candidates without changing the query or the choice.
func (h *Host) SetCommands(commands []Command) {
	if h == nil {
		return
	}
	h.items = h.items[:0]
	for _, command := range commands {
		h.items = append(h.items, command.item())
	}
}

func (h *Host) Close() {
	if h == nil {
		return
	}
	h.state.Open = false
	h.state.Query = ""
}

func (h *Host) IsOpen() bool { return h != nil && h.state.Open }

// Render shows the palette, in Muse's colors, and dispatches the command the
// user chose. It is called every frame, open or closed, so the palette can
// clear its query and report a choice made while it closes.
func (h *Host) Render(c *ui.Context, dispatch func(CommandID)) {
	if h == nil {
		return
	}
	prev := c.Theme()
	pal := paletteTheme(prev)
	c.SetTheme(&pal)
	id, chosen := command.Palette(c, &h.state, h.items)
	c.SetTheme(prev)
	if chosen && id != "" && dispatch != nil {
		dispatch(CommandID(id))
	}
}
