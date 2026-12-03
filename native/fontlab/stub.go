//go:build !fontlab

// Package fontlab is the development-only font comparison harness. A normal
// build takes this file instead of the lab's own: every call site compiles
// unchanged, and the compiler is left with a constant false and an empty
// renderer, so neither the candidate faces nor the panel reach a shipped
// binary.
package fontlab

import "github.com/egoist/mygo/ui"

// WindowWidth and WindowHeight are the lab window's own size, kept here so a
// host that lays the window out needs no build tag of its own.
const (
	WindowWidth  = 336
	WindowHeight = 212
)

// Enabled reports whether this build carries the comparison harness.
func Enabled() bool { return false }

// Register adds the candidate faces to the text engine. A normal build has
// none.
func Register() {}

// DocumentFamily, HeadingFamily, CodeFamily and ChromeFamily are the faces the
// lab chose; empty keeps the platform's own.
func DocumentFamily() string { return "" }
func HeadingFamily() string  { return "" }
func CodeFamily() string     { return "" }
func ChromeFamily() string   { return "" }

// DocumentWeight and CodeWeight are the chosen text and code weights; zero
// keeps the shared typography's.
func DocumentWeight() int { return 0 }
func CodeWeight() int     { return 0 }

// HeadingWeights are the heading scale's two weights; zero, zero keeps the
// shared typography's.
func HeadingWeights() (h12, h36 int) { return 0, 0 }

// RenderWindow draws the comparison window. A normal build has no window to
// draw.
func RenderWindow(c *ui.Context, changed func(), onClose func()) {}
