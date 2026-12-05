package nativeui

import (
	"github.com/egoist/mygo/ui"

	"muse/nativeui/workbench/framework/components/thumbnail"
)

// thumbnailStore is the sidebar's and the tabs' one thumbnail cache. It is
// built on first use, after the image filesystem capability exists, and its
// decode budget is stated by the component: 256 entries and 2^21 pixels,
// evicting the least recently used entry first.
func (a *App) thumbnailStore() *thumbnail.Store {
	if a == nil || a.imageLocalFiles == nil {
		return nil
	}
	if a.thumbnails == nil {
		a.thumbnails = thumbnail.NewStore(thumbnail.Options{
			Files:   a.imageLocalFiles,
			OnReady: a.invalidate,
		})
	}
	return a.thumbnails
}

// thumbnailFor is the host's one thumbnail lookup. It asks the store with the
// path only, so a stat stays off the frame path; a picture that is not ready
// (or cannot be decoded) returns nil and the row keeps its ordinary icon.
func (a *App) thumbnailFor(path string) *ui.Bitmap {
	store := a.thumbnailStore()
	if store == nil || path == "" {
		return nil
	}
	return store.Thumbnail(thumbnail.Source{Path: path}, thumbnail.SlotSize)
}
