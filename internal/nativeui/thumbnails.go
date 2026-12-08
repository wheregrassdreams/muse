package nativeui

import (
	"github.com/egoist/mygo/ui"

	doctypes "github.com/wheregrassdreams/tarn/document/types"
	searchui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/search/workspace"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/thumbnail"
)

// thumbnailStore is the sidebar's and the tabs' one thumbnail cache. It is
// built on first use, after the image filesystem capability exists, and its
// decode budget is stated by the component: 256 entries and 2^21 pixels,
// evicting the least recently used entry first. When the composition root
// supplies a persistent cache, encoded blobs survive launches and evictions;
// without one the store remains memory-only exactly as before.
func (a *App) thumbnailStore() *thumbnail.Store {
	if a == nil || a.imageLocalFiles == nil {
		return nil
	}
	if a.thumbnails == nil {
		a.thumbnails = thumbnail.NewStore(thumbnail.Options{
			Files:   a.imageLocalFiles,
			Cache:   a.thumbnailCache,
			OnReady: a.invalidate,
		})
	}
	return a.thumbnails
}

// thumbnailFor is the host's lookup at the sidebar's and the tabs' 14 DIP
// icon slot. It asks the store with the path only, so a stat stays off the
// frame path; a picture that is not ready (or cannot be decoded) returns nil
// and the row keeps its ordinary icon.
func (a *App) thumbnailFor(path string) *ui.Bitmap {
	return a.thumbnailForSize(path, thumbnail.SlotSize)
}

// thumbnailForSize is the host's one thumbnail lookup at a chosen DIP edge.
// The store decodes for the edge asked and caches by content, so the search
// pane's 40 DIP slot gets a 40 DIP picture rather than an upscaled 14 DIP
// icon, and asking never decodes on the frame path.
func (a *App) thumbnailForSize(path string, size float32) *ui.Bitmap {
	store := a.thumbnailStore()
	if store == nil || path == "" {
		return nil
	}
	return store.Thumbnail(thumbnail.Source{Path: path}, size)
}

// searchThumbnail is the search pane's row-picture gate. Only an image row
// asks the store, and it asks at the pane's own 40 DIP media slot. The pane
// builds its View only while it is on screen, so a closed pane reads nothing.
// A nil answer (still loading, undecodable, or a vector such as SVG, which the
// store keeps as an icon) leaves the row's Image glyph in place.
func (a *App) searchThumbnail(path string) *ui.Bitmap {
	if !doctypes.IsImagePath(path) {
		return nil
	}
	return a.thumbnailForSize(path, searchui.SlotSize)
}
