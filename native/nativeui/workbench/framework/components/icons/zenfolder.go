//go:build stylelab

package icons

import (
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
// Zen paints each layer twice, and so do we: a flat fill, then the same shape
// carrying a white-to-black linearGradient at fill-opacity .1 and a 1.5-unit
// stroke. The gradient is the soft inner shading — light at the top of a
// layer, dark at its bottom — and the stroke is the crisp outline. The fills
// and the stroke take currentColor, so the caller gives the mark one tint for
// either appearance.
//
// The three accent roles become three weights of that one tint. The behind
// layer is the pale band that shows above the front panel: it takes 35% of the
// ink on the light ground, and 85% on the dark one, where it needs more of a
// light ink to read as the pale band. The stroke is the full ink on light and
// 70% on dark: an edge that still sits beside a 54% row glyph instead of
// glaring over it.
//
// Zen's front role is the accent mixed with 40% black, i.e. a shade of the
// behind colour. A second alpha of the same tint cannot do that: it would sit
// over the behind layer and always be lighter, which inverts the reference's
// pale band over a darker panel. So the front is the behind colour shaded by
// 34% black — the gradient's own black — before the gradient and its stroke.
// That keeps the band lighter than the panel in both appearances, as in Zen.
const (
	// The behind layer: the folder outline, whose top edge is the pale band
	// that shows above the front panel.
	zenFolderBack = `<svg xmlns="http://www.w3.org/2000/svg" width="28" height="28" viewBox="0 0 27 27" fill="none">
<style>
.back-flat{fill:#b8b8b8}
.outline{stroke-opacity:1}
@media (prefers-color-scheme: dark){.back-flat{fill:#8f8f8f}.outline{stroke-opacity:.70}}
</style>
<defs>
<linearGradient gradientUnits="userSpaceOnUse" x1="14" y1="5.625" x2="14" y2="22.375" id="zen-folder-back-grad">
<stop offset="0" stop-color="#ffffff"/>
<stop offset="1" stop-color="#000000"/>
</linearGradient>
</defs>
<path class="back-flat" d="M8 5.625H11.9473C12.4866 5.625 13.0105 5.80861 13.4316 6.14551L14.2881 6.83105C14.9308 7.34508 15.7298 7.625 16.5527 7.625H20C21.3117 7.625 22.375 8.68832 22.375 10V20C22.375 21.3117 21.3117 22.375 20 22.375H8C6.68832 22.375 5.625 21.3117 5.625 20V8C5.625 6.68832 6.68832 5.625 8 5.625Z" fill="currentColor"/>
<path d="M8 5.625H11.9473C12.4866 5.625 13.0105 5.80861 13.4316 6.14551L14.2881 6.83105C14.9308 7.34508 15.7298 7.625 16.5527 7.625H20C21.3117 7.625 22.375 8.68832 22.375 10V20C22.375 21.3117 21.3117 22.375 20 22.375H8C6.68832 22.375 5.625 21.3117 5.625 20V8C5.625 6.68832 6.68832 5.625 8 5.625Z" class="outline" fill="url(#zen-folder-back-grad)" fill-opacity="0.1" stroke="currentColor" stroke-width="1.5"/>
</svg>`
	// The front layer: Zen's rounded rect, kept a rect so its corners are the
	// reference's own rx rather than an approximation of it.
	zenFolderFront = `<svg xmlns="http://www.w3.org/2000/svg" width="28" height="28" viewBox="0 0 27 27" fill="none">
<style>
.outline{stroke-opacity:1}
@media (prefers-color-scheme: dark){.outline{stroke-opacity:.70}}
</style>
<defs>
<linearGradient gradientUnits="userSpaceOnUse" x1="14" y1="9.625" x2="14" y2="22.375" id="zen-folder-front-grad">
<stop offset="0" stop-color="#ffffff"/>
<stop offset="1" stop-color="#000000"/>
</linearGradient>
</defs>
<style>
.front-flat{fill:#7f7f7f}
@media (prefers-color-scheme: dark){.front-flat{fill:#606060}}
</style>
<rect x="5.625" y="9.625" width="16.75" height="12.75" rx="2.375" class="front-flat"/>
<rect x="5.625" y="9.625" width="16.75" height="12.75" rx="2.375" class="outline" fill="url(#zen-folder-front-grad)" fill-opacity="0.1" stroke="currentColor" stroke-width="1.5"/>
</svg>`
)

var (
	zenFolderOnce      sync.Once
	zenFolderBackIcon  *ui.SVG
	zenFolderFrontIcon *ui.SVG
)

// ZenFolderBack and ZenFolderFront are the two layers of Zen's folder, in the
// 27-unit box they share so they overlay exactly.
func ZenFolderBack() *ui.SVG {
	zenFolderOnce.Do(func() {
		zenFolderBackIcon = ui.MustParseSVG([]byte(zenFolderBack))
		zenFolderFrontIcon = ui.MustParseSVG([]byte(zenFolderFront))
	})
	return zenFolderBackIcon
}

// ZenFolderFront is the near layer.
func ZenFolderFront() *ui.SVG {
	ZenFolderBack()
	return zenFolderFrontIcon
}
