// Package icons adapts the shared, UI-independent Lucide catalog to MyGo SVGs.
package icons

import (
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"muse/stylelab"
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
//
// Under the Style Lab's Solar setting, a mapped id comes from the Solar table
// instead; uncompiled labs and unmapped ids take the catalog path. The two
// tables keep separate caches, so toggling the set never leaves one set's
// parse in the other's map.
func Lookup(id string) (*ui.SVG, bool) {
	if stylelab.IconSet() == stylelab.Solar {
		if icon, ok := solarIcon(id); ok {
			return icon, true
		}
	}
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
// It is no longer a control's weight. The block action moved to the
// row-action rank (14 DIP at 2.0), the sidebar's 12 and 16 DIP controls take
// their named accessors, and the one remaining caller is the grip: a drag
// handle scaled past 15 DIP, furniture rather than a button, where lucide's
// own 1.5 is the weight the table's hand-drawn dots grow into (see
// components/grip.GripScaled). A new control should ask for a registered or
// catalog mark at 2.0, not for this.
//
// Every catalog asset sets stroke-width on its root, which its shapes inherit;
// Fine rewrites that one attribute and parses the result once, keeping it
// beside Lookup's, so a frame neither parses nor re-strokes anything. It
// panics on an id outside the catalog, as the named accessors below do.
func Fine(id string) *ui.SVG {
	if stylelab.IconSet() == stylelab.Solar {
		if icon, ok := solarFineIcon(id); ok {
			return icon
		}
	}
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

// AllNotes is the destination that holds every note. A stack of pages reads as
// "all the notes"; the four-square grid it replaces read as a view switch, the
// same mark the library's grid button uses, so the two said different things
// with one symbol.
func AllNotes() *ui.SVG   { return must("files") }
func List() *ui.SVG       { return must("list") }
func Coffee() *ui.SVG     { return must("coffee") }
func Calendar() *ui.SVG   { return must("calendar") }
func Checklist() *ui.SVG  { return must("list-checks") }
func Plus() *ui.SVG       { return must("plus") }
func Note() *ui.SVG       { return must("file-text") }
func OpenFile() *ui.SVG   { return must("file-up") }
func FolderOpen() *ui.SVG { return must("folder-open") }
func Files() *ui.SVG      { return must("files") }

// Library is the vault's own mark: a shelf of notes, which is what a vault is.
func Library() *ui.SVG        { return must("library") }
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
func EyeOff() *ui.SVG         { return must("eye-off") }
func Pin() *ui.SVG            { return must("pin") }
func PinOff() *ui.SVG         { return must("pin-off") }
func Tag() *ui.SVG            { return must("tag") }
func Link() *ui.SVG           { return must("link") }
func Type() *ui.SVG           { return must("type") }
func Check() *ui.SVG          { return must("check") }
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

// ChevronsUpDown is the vault switcher's mark: two chevrons facing away, at
// Lucide's own 2.0 because the control is 12 DIP. It replaced
// icons.Fine("chevrons-up-down"), whose 1.5 stroke is 0.75 DIP there.
func ChevronsUpDown() *ui.SVG { return must("chevrons-up-down") }

// Minus is the zoom-out bar. Lucide's asset is the shape the control means at
// any size, and its own 2 stroke holds a 16 DIP row beside PlusMark and the
// fullscreen brackets; a font's minus carries the font's weight instead.
func Minus() *ui.SVG { return must("minus") }

// FitWindow is "fit the picture to the window": Lucide's maximize-2, the same
// mark the picture preview's fit control uses, so the two surfaces name one
// action with one glyph.
func FitWindow() *ui.SVG { return must("maximize-2") }

// SourceMark is the block action that shows a block as its Markdown source:
// Lucide's code-xml at its own 2 stroke, the weight a 14 DIP control mark
// needs. It replaced icons.Fine("code-xml") when the block action moved to the
// row-action rank.
func SourceMark() *ui.SVG { return must("code-xml") }

// The sidebar toggles use SVG Repo's filled sidebar marks, the pair the Style
// Lab tried and the shell shipped (see registered.go for the licence). The
// three-line window variant in the reference is not part of Lucide (or the
// other open-source sets we checked), and the filled family pairs with the
// inspector toggle's mark, so the lab's alternative became the shipped glyph.
func PanelLeftClose() *ui.SVG { return Registered("panel-left-mark") }
func PanelLeftOpen() *ui.SVG  { return Registered("panel-left-mark") }

func ArrowUp() *ui.SVG   { return must("arrow-up") }
func ArrowDown() *ui.SVG { return must("arrow-down") }
func Stop() *ui.SVG      { return must("square") }
func Trash() *ui.SVG     { return must("trash") }
func TrashOpen() *ui.SVG { return must("trash-2") }

func AlignLeft() *ui.SVG   { return must("align-left") }
func AlignCenter() *ui.SVG { return must("align-center") }
func AlignRight() *ui.SVG  { return must("align-right") }
func Eraser() *ui.SVG      { return must("eraser") }

// BetweenVerticalStart is a vertical insert: Lucide's arrow dropping into the
// gap between two vertical rules. The table's column-boundary dot expands
// into it, naming the insert column the dot performs.
func BetweenVerticalStart() *ui.SVG { return must("between-vertical-start") }

// BetweenHorizontalStart is the row-side twin: the arrow entering between two
// horizontal rules, the horizontal insert a row-boundary dot performs.
func BetweenHorizontalStart() *ui.SVG { return must("between-horizontal-start") }
