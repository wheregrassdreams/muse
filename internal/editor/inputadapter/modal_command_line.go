package inputadapter

import (
	helix "github.com/wheregrassdreams/muse-editor/text/helix"
	"github.com/wheregrassdreams/tarn/i18n"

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

// ModalCommandLineView renders the search prompt from a detached Vim snapshot.
func ModalCommandLineView(host CommandLineHost) {
	state := host.VimViewState()
	if !state.Searching {
		host.SetSearchInputFocused(false)
		return
	}

	prompt := "/"
	if state.SearchDirection < 0 {
		prompt = "?"
	}
	query := state.SearchQuery
	// TODO(mygo 1.0): .Margin(host.CommandLineInset()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Margin(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Height(38), s.NoShrink(true), s.Margin(0, host.CommandLineInset()), s.Padding(0, 10), s.Gap(7), s.Align(s.Center), s.Radius(8), s.Background(s.Palette.
		SurfaceHover), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border)).Children(func() {
		ui.Text(prompt).Style(s.FontSize(12.5), s.FontWeight(620), s.TextColor(s.Palette.TextMuted))
		// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep query in a *ui.Signal and pass it
		input := ui.TextInputBase(&query).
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
			Label(i18n.EditorVimSearch()).
			OnChange(func() { host.UpdateSearchQuery(query) })

		host.SetSearchInputFocused(input.Focused())
	})
}
