//go:build !stylelab

package icons

import "github.com/egoist/mygo/ui"

// FolderInk and the Zen folder only exist in a lab build, where the style
// switch can pick it; a shipped binary draws the set's own folder.
type FolderInk struct{ Behind, Front, Stroke ui.Color }

func ZenFolder(FolderInk) (back, front *ui.SVG) { return nil, nil }
