//go:build !stylelab

// Package stylelab is the development-only style harness. A normal build takes
// this file instead of the lab's own: every call site compiles unchanged, and
// the compiler is left with constant defaults and an empty renderer, so neither
// the panel nor the comparison state reaches a shipped binary.
package stylelab

import "github.com/egoist/mygo/ui"

// WindowWidth and WindowHeight are the lab window's own size, kept here so a
// host that lays the window out needs no build tag of its own.
const (
	WindowWidth  = 288
	WindowHeight = 176
)

// The choices a tagged build knows about. A normal build has one answer each,
// so the call sites that compare against these compile to a constant path.
const (
	Solid    = "solid"
	Glass    = "glass"
	Tinted   = "tinted"
	Joined   = "joined"
	Lucide   = "lucide"
	Solar    = "solar"
	Resident = "resident"
	Hover    = "hover"
)

// Enabled reports whether this build carries the style lab.
func Enabled() bool { return false }

// Section is one group another development harness contributes to the panel.
// A normal build has no panel, so the shape only has to satisfy the caller.
type Section struct {
	Label  string
	Height int
	Render func(c *ui.Context, changed func())
}

// RegisterSection is a no-op in a normal build: there is no panel to hold the
// group and no window to grow.
func RegisterSection(Section) {}

// IconSet and TabClose are the shipped choices; a normal build cannot change
// them.
func IconSet() string  { return Lucide }
func TabClose() string { return Resident }

// SetIconSet and SetTabClose exist so the panel's setters reach a production
// build without a build tag. Neither observes the value.
func SetIconSet(string)  {}
func SetTabClose(string) {}

// Guides and SetGuides exist for the same reason: a normal build has no grid
// to draw and nothing to save.
func TabStyle() string   { return Solid }
func SetTabStyle(string) {}
func Guides() bool       { return false }
func SetGuides(bool)     {}
func Grid() bool         { return false }
func SetGrid(bool)       {}

// The two background moves exist for the same reason: a normal build has
// nothing to adjust.
func CanvasMove() int   { return 0 }
func SetCanvasMove(int) {}
func PaperMove() int    { return 0 }
func SetPaperMove(int)  {}

// RenderPanel and RenderWindow draw nothing: a normal build has no panel.
func RenderPanel(c *ui.Context, changed func())                  {}
func RenderWindow(c *ui.Context, changed func(), onClose func()) {}
