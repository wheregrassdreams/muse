package media

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/markdown/images"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/imagebitmap"
)

// RefreshImageBitmap returns the renderer bitmap for an image asset's current
// frame, creating one only when the asset has never had one. The bitmap is
// shared by every view of the same asset (and by the preview surfaces), so a
// layout rebuild or a second placement reuses the uploaded texture instead of
// making another.
func RefreshImageBitmap(asset *images.Asset, bitmap *ui.Bitmap, frameVersion uint64) (*ui.Bitmap, uint64) {
	if asset == nil {
		return bitmap, frameVersion
	}
	return imagebitmap.Bitmap(asset, bitmap, frameVersion)
}
