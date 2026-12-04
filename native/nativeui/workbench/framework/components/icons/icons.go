// Package icons adapts the shared, UI-independent Lucide catalog to MyGo SVGs.
package icons

import (
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"muse/ui/iconlibrary"
)

var parsed sync.Map // map[string]*ui.SVG; catalog assets are immutable.

// fine holds the re-stroked twins of parsed, so a thin icon is laid out once
// as well: the catalog's assets never change.
var fine sync.Map // map[string]*ui.SVG

// fineStroke is the one weight a button's icon uses. Lucide draws at 2, which
// a 16 DIP icon reads too heavy for at that size.
const fineStroke = "1.5"

// Lookup adapts one catalog entry to a MyGo SVG. The parsed SVG is shared and
// immutable; callers apply their own size and color when rendering it.
func Lookup(id string) (*ui.SVG, bool) {
	if cached, ok := parsed.Load(id); ok {
		return cached.(*ui.SVG), true
	}
	asset, ok := iconlibrary.Lookup(id)
	if !ok {
		return nil, false
	}
	icon := ui.MustParseSVG([]byte(asset.SVG))
	actual, _ := parsed.LoadOrStore(id, icon)
	return actual.(*ui.SVG), true
}

// Fine is Lookup with a finer stroke: lucide draws at 2, and a 16 DIP icon in a
// button reads heavy at that weight.
//
// Every catalog asset sets stroke-width on its root, which its shapes inherit;
// Fine rewrites that one attribute and parses the result once, keeping it
// beside Lookup's, so a frame neither parses nor re-strokes anything. It
// panics on an id outside the catalog, as the named accessors below do.
func Fine(id string) *ui.SVG {
	if cached, ok := fine.Load(id); ok {
		return cached.(*ui.SVG)
	}
	asset, ok := iconlibrary.Lookup(id)
	if !ok {
		panic("nativeui/icons: missing catalog icon " + id)
	}
	svg := strings.Replace(asset.SVG, `stroke-width="2"`, `stroke-width="`+fineStroke+`"`, 1)
	icon := ui.MustParseSVG([]byte(svg))
	actual, _ := fine.LoadOrStore(id, icon)
	return actual.(*ui.SVG)
}

func must(id string) *ui.SVG {
	icon, ok := Lookup(id)
	if !ok {
		panic("nativeui/icons: missing catalog icon " + id)
	}
	return icon
}

func New() *ui.SVG     { return must("square-pen") }
func Home() *ui.SVG    { return must("house") }
func Inbox() *ui.SVG   { return must("inbox") }
func Clock() *ui.SVG   { return must("clock") }
func Archive() *ui.SVG { return must("archive") }
func Grid() *ui.SVG    { return must("layout-grid") }
func List() *ui.SVG    { return must("list") }

// listRows is lucide's list with its middle row taken out. The catalog draws
// the mark only three times over, which at a button's size reads as a
// document outline; two rows read as a pair of properties. The viewBox,
// coordinates and stroke are lucide's own — the third row is the only thing
// this build removes.
var listRows = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 9h.01"/><path d="M3 15h.01"/><path d="M8 9h13"/><path d="M8 15h13"/></svg>`))

// ListRows is the two-row form of lucide's list.
func ListRows() *ui.SVG       { return listRows }
func Coffee() *ui.SVG         { return must("coffee") }
func Calendar() *ui.SVG       { return must("calendar") }
func Checklist() *ui.SVG      { return must("list-checks") }
func Plus() *ui.SVG           { return must("plus") }
func Note() *ui.SVG           { return must("file-text") }
func OpenFile() *ui.SVG       { return must("file-up") }
func FolderOpen() *ui.SVG     { return must("folder-open") }
func Files() *ui.SVG          { return must("files") }
func Outline() *ui.SVG        { return must("list") }
func Search() *ui.SVG         { return must("search") }
func AI() *ui.SVG             { return must("sparkles") }
func Sun() *ui.SVG            { return must("sun") }
func Moon() *ui.SVG           { return must("moon") }
func Settings() *ui.SVG       { return must("settings") }
func File() *ui.SVG           { return must("file") }
func Image() *ui.SVG          { return must("image") }
func Folder() *ui.SVG         { return must("folder") }
func FilePlus() *ui.SVG       { return must("file-plus") }
func FolderPlus() *ui.SVG     { return must("folder-plus") }
func Edit() *ui.SVG           { return must("pencil") }
func Eye() *ui.SVG            { return must("eye") }
func Save() *ui.SVG           { return must("save") }
func Close() *ui.SVG          { return must("x") }
func WindowMinimize() *ui.SVG { return must("minimize") }
func WindowMaximize() *ui.SVG { return must("maximize") }
func WindowRestore() *ui.SVG  { return must("copy") }
func Chevron() *ui.SVG        { return must("chevron-right") }
func ChevronLeft() *ui.SVG    { return must("chevron-left") }
func Info() *ui.SVG           { return must("info") }
func More() *ui.SVG           { return must("ellipsis") }
func ChevronDown() *ui.SVG    { return must("chevron-down") }

// The sidebar toggle uses Lucide's stock panel-left glyph. The three-line
// window variant in the reference is not part of Lucide (or the other
// open-source sets we checked), so we prefer the upstream asset over a
// hand-drawn approximation.
func PanelLeftClose() *ui.SVG { return must("panel-left") }
func PanelLeftOpen() *ui.SVG  { return must("panel-left") }

func ArrowUp() *ui.SVG   { return must("arrow-up") }
func Stop() *ui.SVG      { return must("square") }
func Trash() *ui.SVG     { return must("trash") }
func TrashOpen() *ui.SVG { return must("trash-2") }
