package inputadapter

import (
	helix "github.com/wheregrassdreams/tarn/editor/core/text/helix"
	"github.com/wheregrassdreams/tarn/internal/editor/provider"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// CommandLineHost supplies the editor-owned effects needed by the Vim search
// prompt. The adapter owns only MyGo presentation and text event translation.
type CommandLineHost interface {
	VimViewState() helix.ViewState
	CommandLineInset() float32
	SetSearchInputFocused(bool)
	UpdateSearchQuery(string)
	SubmitSearch()
	CancelSearch()
}

// ModalCommandLineView renders the search prompt with the default i18n labels.
func ModalCommandLineView(host CommandLineHost) {
	ModalCommandLineViewWith(host, provider.Text{})
}

// ModalCommandLineViewWith renders the search prompt from a detached Vim
// snapshot using the host's Text provider.
func ModalCommandLineViewWith(host CommandLineHost, tx provider.Text) {
	state := host.VimViewState()
	if !state.Searching {
		host.SetSearchInputFocused(false)
		return
	}

	prompt := "/"
	if state.SearchDirection < 0 {
		prompt = "?"
	}
	query := ui.NewSignal(state.SearchQuery)
	ui.Row().Style(s.Height(38), s.NoShrink(true), s.Margin(0, host.CommandLineInset()), s.Padding(0, 10), s.Gap(7), s.Align(s.Center), s.Radius(8), s.Background(s.Palette.
		SurfaceHover), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border)).Children(func() {
		ui.Text(prompt).Style(s.FontSize(12.5), s.FontWeight(620), s.TextColor(s.Palette.TextMuted))
		input := ui.TextInputBase(query).
			OnSubmit(host.SubmitSearch).
			OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEscape && k.Mods == 0 {
					host.CancelSearch()
					return true
				}
				return false
			}).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.TextColor(s.Palette.
			Text), s.Background(s.Palette.
			SurfaceHover)).AutoFocus().
			Label(tx.EditorVimSearch()).
			OnChange(func() { host.UpdateSearchQuery(query.Peek()) })

		ui.Effect(func() { host.SetSearchInputFocused(input.Focused()) })
	})
}
