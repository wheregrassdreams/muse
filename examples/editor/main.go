// Package example demonstrates the public editor facade headlessly.
// It imports only github.com/wheregrassdreams/tarn/editor and MyGo's public
// ui/style packages; no internal package is reachable from this package.
package example

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/editor"
)

// build creates an editor through the public New entry point, exercises
// Source, SetSource and Replace, and returns it with the grouped Options used
// to render it.
func build() (*editor.Editor, editor.Options) {
	opts := editor.Options{
		Behavior: editor.Behavior{
			FontSize:               16,
			LineHeight:             1.5,
			MaxWidth:               760,
			PadX:                   32,
			DisableSmartTypography: true,
		},
		Theme: editor.Theme{Radius: 8},
		Text: editor.Text{
			Placeholder: "Start writing",
			Label:       "Example editor",
		},
		Assets: editor.Assets{BaseDir: "."},
		Links:  editor.Links{Wikilinks: true},
		Host:   editor.HostFuncs{},
	}
	ed := editor.New("# Example\n\nWelcome to the public editor facade.\n", opts)
	_ = ed.Source()
	ed.SetSource("# Example\n\nEdited through SetSource.\n")
	// Replace "Example" with "Demo" in the heading.
	ed.Replace(2, 9, "Demo")
	return ed, opts
}

// mount renders the editor in a headless MyGo tester.
func mount(ed *editor.Editor, opts editor.Options) *ui.Tester {
	tester := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			editor.View(ed, opts).Style(style.Grow(1))
		})
	}, 960, 640)
	tester.Frame()
	tester.Frame()
	return tester
}
