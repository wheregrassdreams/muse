//go:build !stylelab

package nativeui

import "github.com/egoist/mygo/ui"

// renderGuides draws nothing in a normal build: the spacing grid belongs to
// the Style Lab, and a shipped window has no grid to switch on.
func (a *App) renderGuides(c *ui.Context) {}
