//go:build !stylelab

package icons

import "github.com/egoist/mygo/ui"

// The Zen folder only exists in a lab build, where the style switch can pick
// it; a shipped binary draws the set's own folder.
func ZenFolderBack() *ui.SVG  { return nil }
func ZenFolderFront() *ui.SVG { return nil }
