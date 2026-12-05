//go:build !stylelab

package icons

import "github.com/egoist/mygo/ui"

// SidebarLeftLab is nil in a shipped build: the lab's alternative mark is not
// part of what we distribute.
func SidebarLeftLab() *ui.SVG { return nil }
