//go:build stylelab

package icons

import (
	"fmt"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Zen Browser's sidebar tab-group folder, split into the two layers its CSS
// animates between. The artwork is Zen's own: src/zen/folders/ZenFolder.mjs
// (static rawIcon), zen-browser/desktop, branch dev, commit
// 0599ff661f9f4a154193a98166b2239416a1b454. Both layers keep the reference's
// 0 0 27 27 viewBox and its paths, unmodified, so they overlay exactly.
//
// This Source Code Form is subject to the terms of the Mozilla Public License,
// v. 2.0. If a copy of the MPL was not distributed with this file, You can
// obtain one at http://mozilla.org/MPL/2.0/.
//
// Zen paints each layer twice: a flat fill, then the same shape carrying a
// white-to-black linearGradient at fill-opacity .1 and a 1.5-unit stroke. The
// gradient is the soft inner shading, the stroke the crisp outline; both are
// kept.
//
// The fills are real colours, not one tint at three alphas. The layers overlap
// while the folder opens, so a translucent front would show the back through
// it; the caller hands in already-flattened colours and the marks paint at full
// alpha. That is also what lets the three roles be three colours, as in Zen,
// rather than three weights of one.
const (
	zenFolderBackSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="28" height="28" viewBox="0 0 27 27" fill="none">
<defs>
<linearGradient gradientUnits="userSpaceOnUse" x1="14" y1="5.625" x2="14" y2="22.375" id="zf-back-grad">
<stop offset="0" stop-color="#ffffff"/>
<stop offset="1" stop-color="#000000"/>
</linearGradient>
</defs>
<path d="M8 5.625H11.9473C12.4866 5.625 13.0105 5.80861 13.4316 6.14551L14.2881 6.83105C14.9308 7.34508 15.7298 7.625 16.5527 7.625H20C21.3117 7.625 22.375 8.68832 22.375 10V20C22.375 21.3117 21.3117 22.375 20 22.375H8C6.68832 22.375 5.625 21.3117 5.625 20V8C5.625 6.68832 6.68832 5.625 8 5.625Z" fill="%s"/>
<path d="M8 5.625H11.9473C12.4866 5.625 13.0105 5.80861 13.4316 6.14551L14.2881 6.83105C14.9308 7.34508 15.7298 7.625 16.5527 7.625H20C21.3117 7.625 22.375 8.68832 22.375 10V20C22.375 21.3117 21.3117 22.375 20 22.375H8C6.68832 22.375 5.625 21.3117 5.625 20V8C5.625 6.68832 6.68832 5.625 8 5.625Z" fill="url(#zf-back-grad)" fill-opacity="0.1" stroke="%s" stroke-width="1.5"/>
</svg>`
	zenFolderFrontSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="28" height="28" viewBox="0 0 27 27" fill="none">
<defs>
<linearGradient gradientUnits="userSpaceOnUse" x1="14" y1="9.625" x2="14" y2="22.375" id="zf-front-grad">
<stop offset="0" stop-color="#ffffff"/>
<stop offset="1" stop-color="#000000"/>
</linearGradient>
</defs>
<rect x="5.625" y="9.625" width="16.75" height="12.75" rx="2.375" fill="%s"/>
<rect x="5.625" y="9.625" width="16.75" height="12.75" fill="url(#zf-front-grad)" fill-opacity="0.1" stroke="%s" stroke-width="1.5"/>
</svg>`
)

// FolderInk is the folder's three colours: the pale band its top edge shows,
// the front panel, and the outline. Pass opaque colours — the layers overlap as
// the folder opens.
type FolderInk struct {
	Behind, Front, Stroke ui.Color
}

type folderPair struct{ back, front *ui.SVG }

var zenFolders sync.Map // FolderInk -> folderPair

func hexOf(c ui.Color) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// ZenFolder returns the two layers in the given colours. Each pair is parsed
// once and shared: the colours are a small, fixed set per appearance.
func ZenFolder(ink FolderInk) (back, front *ui.SVG) {
	if pair, ok := zenFolders.Load(ink); ok {
		p := pair.(folderPair)
		return p.back, p.front
	}
	pair := folderPair{
		back:  ui.MustParseSVG([]byte(fmt.Sprintf(zenFolderBackSVG, hexOf(ink.Behind), hexOf(ink.Stroke)))),
		front: ui.MustParseSVG([]byte(fmt.Sprintf(zenFolderFrontSVG, hexOf(ink.Front), hexOf(ink.Stroke)))),
	}
	actual, _ := zenFolders.LoadOrStore(ink, pair)
	p := actual.(folderPair)
	return p.back, p.front
}
