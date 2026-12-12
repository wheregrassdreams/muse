// Package vaulthome renders a collection's home page: the notes of one
// collection as a searchable card grid or a compact list. It is a pure view:
// the application supplies the view model and handles the typed actions this
// package emits. It owns no application state.
package vaulthome

import (
	"path"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
	"github.com/wheregrassdreams/tarn/internal/ui/preview/peek"
	scrollui "github.com/wheregrassdreams/tarn/internal/ui/scroll"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/grip"
)

// Mode is the presentation of a collection's notes.
type Mode uint8

const (
	// Grid shows notes as cards in two columns.
	Grid Mode = iota
	// List shows notes as compact one-line rows.
	List
)

// Card is one note on a collection home.
type Card struct {
	// Path identifies the note. OpenNote carries it back to the caller.
	Path string
	// Title is the note's display title.
	Title string
	// Tags are kept for callers and future tag UI; the card itself shows
	// the title and the rendered body only.
	Tags []string
	// Doc is the note's parsed Markdown. A nil Doc shows the title only.
	Doc *markdownui.Doc
	// Meta is the note's folder. The overview card does not draw it — a card
	// starts at its title — but the hover popover keeps it as the context
	// line for a link the reader did not come from.
	Meta string
	// Preview supplies the Markdown renderer's environment, such as
	// BaseDir, AssetRoot, ResolveImage and ImageCacheStore. The card sets
	// its own preview typography and clears editor callbacks.
	Preview markdownui.Options
	// Variant is the card's position in the collection. The application sets
	// it when it builds the card list, so the grid never copies the list to
	// number it per frame. The grid does not read it yet.
	Variant int
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// ViewModel is everything a collection home draws.
type ViewModel struct {
	// Title names the collection, as 收件箱 or a vault folder.
	Title string
	// CountLabel is the muted count below the title, as "12 篇笔记".
	CountLabel string
	// Mode selects the grid or the list.
	Mode Mode
	// Search is the current local filter text.
	Search string
	// SearchPlaceholder labels an empty search field.
	SearchPlaceholder string
	// Width is the content pane the overview is laid out in, in DIPs, less
	// the page's side margins. The host measured it; zero falls back to the
	// grid box the previous frame committed.
	Width float32
	// Cards are the filtered notes of the collection, in order.
	Cards []Card
	// Revision names the card set, so the grid can keep its layout across
	// frames and rebuild it only when the cards change. It should change
	// whenever Cards, their order or their content does.
	Revision uint64
	// Scroll is the overview body's own scroll state. Supplying it keeps the
	// home position from being shared with the editor's scroll state.
	Scroll *ui.ScrollState
	// ScrollIndicator keeps the bar's short window after a real move. A host
	// that leaves it nil draws no bar at all, never a hover one.
	ScrollIndicator *scrollbar.Indicator
	// EmptyTitle and EmptyMessage fill the empty state; either may be
	// empty.
	EmptyTitle, EmptyMessage string
	// Grid keeps where the cards showed last frame, so a reflow slides them
	// to their new places. A nil Grid lays the grid out without that.
	Grid *GridState
	// ScrollEdge softens cards that scroll under the fixed header.
	ScrollEdge bool
	// NewLabel and OpenLabel name the empty state's actions.
	NewLabel, OpenLabel string
	// MoveFolders lists the vault's folders as vault-relative paths, in the
	// order the tree shows them. It is called when a card's Move To menu
	// opens, so a large vault is not walked every frame.
	MoveFolders func() []string
	// FolderDrop is the vault-relative path of the folder the tree's own
	// drop judgment answers to this frame, empty when nothing that takes a
	// drop is under the hand. A card shrinks the copy that follows the
	// pointer while a folder is where it would land: the sheet is wider
	// than the sidebar column, and at full size it hides the very rows
	// that are judging it.
	FolderDrop string
}

// ActionKind is what a collection home asks the application to do.
type ActionKind uint8

const (
	// OpenNote opens the note at Path as a tab.
	OpenNote ActionKind = iota + 1
	// SetGrid switches the page to the card grid.
	SetGrid
	// SetList switches the page to the compact list.
	SetList
	// SearchChanged replaces the local filter with Query.
	SearchChanged
	// NewNote creates a note in the collection.
	NewNote
	// OpenFile opens the system file picker.
	OpenFile
	// CopyPath puts the card's vault-relative path on the clipboard.
	CopyPath
	// CopyLink puts a link to the card's note on the clipboard.
	CopyLink
	// Reveal expands the tree to where the card's note sits.
	Reveal
	// MoveInto moves the note at Path into the folder at TargetPath.
	MoveInto
	// Trash moves the note at Path into the vault's .trash folder, as a drop
	// on the sidebar's trash target does.
	Trash
)

// Action carries exactly the values its Kind uses.
type Action struct {
	Kind  ActionKind
	Path  string
	Query string
	// TargetPath is the folder a MoveInto moves to; empty is the vault root.
	TargetPath string
	// Label is the title a copied link shows, when the surface has one.
	Label string
}

const (
	headerGap        = 12
	titleMinWidth    = 150
	searchWidth      = 160
	searchMinWidth   = 150
	cardFade         = 34
	excerptRuneLimit = 240
	gridGap          = 16
	homeHeaderH      = 76
	// homeBodyTop is where the scrolling body's cards begin, below the room
	// the header needs.
	homeBodyTop   = homeHeaderH + 18
	homeEdgeReach = 30
	homeEdgeBlur  = 10
	// The cards blur as they slide under the bar and are sharp again this
	// far below it.

	// gridCullOverscan is how far beyond the window a card is still built.
	// A fling moves the page by a few hundred DIPs between frames, so this
	// is about two cards: what it reveals is already built.
	gridCullOverscan = 200

	// Icon-only buttons need an accessible name; the view model has no place
	// for one, so the labels are stable and package-local.
	// previewUnmeasuredHeight is how much of the note a card shows before its
	// column has given it a width: enough for the title's first line.
	previewUnmeasuredHeight = 120

	gridAccessibleLabel = "Grid view"
	listAccessibleLabel = "List view"
	searchAccessible    = "Search"

	// dragFolderScale is how big a card's drag copy shows while the hand is
	// over the folder the drop would land in: a quarter of the sheet, kept
	// in its own proportions — small enough that the tree it would land in
	// stays readable, large enough to still know what it carries.
	dragFolderScale = 0.25
	// cardDraggedFade is how much a card dims in its slot while it is the
	// one being carried.
	cardDraggedFade = 0.4
)

// cardPadding is the whole inset from a card's edge to its text: the small
// card padding (where the scrollbar lives, plus the paper hairline) and the
// reading padding inside the viewport.
var cardPadding = peek.Inset(peek.GridSurface) + peek.DefaultContentPadding

// Render draws the collection home: a fixed header with the collection's
// title, count, new-note control and search, then a scrolling body of cards
// or rows. Actions are emitted through dispatch, which may be nil in a
// read-only embedding.
func Render(model ViewModel, dispatch func(Action)) {
	c := ui.Current()
	dark := c.Theme().Dark
	// page is the surface the cards live on. A handle bound in this build has
	// no committed bounds yet, so the width comes from the host's content
	// pane, then from the grid box the previous frame committed — never from
	// the window.
	pageW := model.Width
	if pageW <= 0 && model.Grid != nil {
		pageW = model.Grid.handle.Bounds().W
		if pageW > 0 {
			pageW -= 2 * 24 // the page's own side margins
		}
	}
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		if len(model.Cards) == 0 {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(homeBodyTop, 24, 20, 24)).Children(func() {
				emptyState(model, dark, dispatch)
			})
			headerOverlay(model, dark, dispatch)
			return
		}
		var body ui.Element
		if model.ScrollIndicator != nil {
			body = scrollui.MutedScroll(model.Scroll, model.ScrollIndicator)
		} else {
			body = ui.ScrollView().TrackScroll(model.Scroll).Scrollbars(false)
		}
		// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Fill is an attribute now: put s.Width(s.Fill), s.Height(s.Fill) in the element's Style, given a signal or a function of the state
		body = body.Key("vaulthome-scroll-"+model.Title).Fill().MinHeight(0).
			ScrollbarInsets(0, 8, 0, 0)
		if model.ScrollEdge && model.Scroll != nil && model.Scroll.Y > 0.5 {
			// The band grows as the cards slide up: at rest it is only the
			// bar's own height, so the first row never fades for nothing.
			band := homeHeaderH + min(model.Scroll.Y, homeEdgeReach)
			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			if _, height := c.Size(); height > 0 {
				frac := min(band/height, 0.5)
				// TODO(mygo 1.0): masks are el.Mask(ui.Mask{Image: ui.LinearGradient{…}}) in 1.0
				// TODO(mygo 1.0): .GradedBlur is not in 1.0: see docs/ui/migration.md
				body = body.
					GradedBlur(homeEdgeBlur, ui.LinearGradient{
						Angle: 180, From: s.RGB(0, 0, 0), To: s.Transparent,
						Start: 0, End: frac,
					}).
					MaskLinearGradient(ui.LinearGradient{
						Angle: 180, From: s.Transparent, To: s.RGB(0, 0, 0),
						Start: 0, End: frac,
					})
			}
		}
		body.Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(homeBodyTop, 24, 24, 24)).Children(func() {
				switch model.Mode {
				case List:
					listView(model.Cards, dark, model.MoveFolders, dispatch)
				default:
					gridView(model.Cards, dark, model.Grid, pageW, model.Scroll, model.Revision, model.MoveFolders, model.FolderDrop != "", dispatch)
				}
			})
		})
		headerOverlay(model, dark, dispatch)
	})
}

// headerOverlay places the bar's controls over the scrolling cards. The bar
// paints nothing itself: the cards give up their alpha as they slide under
// it (see Render), so the window's own background shows through and no
// surface can read as a block of its own colour.
func headerOverlay(model ViewModel, dark bool, dispatch func(Action)) {
	// The bar floats above the scroll. It takes no wheel of its own: the
	// engine offers it to what lies under the bar when nothing here takes it.
	bar := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Height(homeHeaderH))
	bar.Children(func() {
		ui.Box().Style(s.Padding(18, 24, 0, 24)).Children(func() {
			header(model, dark, dispatch)
		})
	})
}

// header draws the collection's title and count beside the mode toggle and
// the local search field. It stays put while the overview scrolls. There is
// no new-note button here: the sidebar's brand row owns that verb, and a
// second plus beside it read as two controls for one action.
func header(model ViewModel, dark bool, dispatch func(Action)) {
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(headerGap)).Children(func() {
		// The title is the collection's H1: the same step and weight a note
		// starts with, so the page and the cards below it share one type
		// system instead of a hand-typed display size competing with them.
		ui.Column().Style(s.Grow(1), s.MinWidth(titleMinWidth), s.Gap(2)).Children(func() {
			if model.Title != "" {
				ui.Text(model.Title).Style(s.FontSize(markdownui.HeadingSize(1, 16)), s.FontWeight(s.Weight(
					markdownui.HeadingWeight(1))), s.LineHeight(markdownui.HeadingLineHeight(1)), s.TextColor(theme.SidebarText(dark)), s.SingleLine(true), s.Ellipsis("…"))
			}
			if model.CountLabel != "" {
				ui.Text(model.CountLabel).Style(s.FontSize(13), s.LineHeight(1.3), s.TextColor(s.Palette.
					TextMuted), s.SingleLine(true), s.Ellipsis("…"))
			}
		})
		ui.Row().Style(s.NoShrink(true), s.Gap(2), s.Align(s.Center)).Children(func() {
			modeButton(componenticons.Grid(), gridAccessibleLabel, model.Mode == Grid, SetGrid, dark, dispatch)
			modeButton(componenticons.List(), listAccessibleLabel, model.Mode == List, SetList, dark, dispatch)
		})
		searchField(model, dark, dispatch)
	})
}

// modeButton is a small chrome-control icon button (theme.ControlSize). The
// active mode carries the selected sidebar tint — the same "selected" the
// lists use — and its icon at full ink; an inactive mode sits at the chrome's
// ControlInk rest ink and lifts to full on hover over the surface's hover
// field, so hover never reads as selected.
func modeButton(icon *ui.SVG, label string, active bool, kind ActionKind, dark bool, dispatch func(Action)) {
	b := ui.ButtonBase().Style(s.Width(theme.ControlSize), s.Height(theme.ControlSize), s.Radius(theme.ControlRadius), s.Cursor(s.CursorPointer)).Role(ui.RoleButton).Label(label)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if active {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(theme.SidebarSelected(dark))
	} else if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(s.Palette.SurfaceHover)
	}
	lit := float32(0)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if active || b.Hovered() {
		lit = 1
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	ink := b.AnimateTo("ink", lit, grip.InkMotion)
	b.OnClick(func() { emit(dispatch, Action{Kind: kind}) })
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(theme.ControlInk(dark, ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon).Style(s.Width(theme.ControlGlyph), s.Height(theme.ControlGlyph), s.TextColor(theme.ControlInk(dark, ink)))
	})
}

// searchField is the local filter: a 15 DIP magnifier over a borderless text
// input, above a 1 DIP rule. Typing emits SearchChanged.
func searchField(model ViewModel, dark bool, dispatch func(Action)) {
	label := model.SearchPlaceholder
	if label == "" {
		label = searchAccessible
	}
	query := model.Search
	ui.Row().Style(s.Width(searchWidth), s.MinWidth(searchMinWidth), s.Shrink(1), s.Height(30), s.Align(s.Center), s.Gap(7), s.Padding(0, 0, 4, 0), s.BorderColor(theme.Divider(dark)), s.BorderWidth(0, 0, 1, 0)).
		Children(func() {
			ui.Icon(componenticons.Search()).Style(s.Width(15), s.Height(15), s.TextColor(theme.SidebarIcon(dark)))
			// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep query in a *ui.Signal and pass it
			field := ui.TextInputBase(&query).Style(s.Grow(1), s.FontSize(13), s.TextColor(theme.SidebarText(dark))).Label(label)
			// TODO(mygo 1.0): .PlaceholderColor is an attribute now: put s.PlaceholderColor(…) in the element's Style, given a signal or a function of the state
			field.Placeholder(model.SearchPlaceholder).PlaceholderColor(theme.SectionLabel(dark))
			if query != model.Search {
				emit(dispatch, Action{Kind: SearchChanged, Query: query})
			}
		})
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// gridView lays the cards out as independent columns, so cards of different
// heights nest like Craft's overview rather than forcing a rigid equal-height
// row. The masonry is cached by revision and settled width, and only the band
// of cards the window can show is walked and built each frame: the rest of a
// column is one empty sheet of its exact height, so a collection of ten
// thousand notes costs what the ten on screen cost.
func gridView(cards []Card, dark bool, state *GridState, pageW float32, scroll *ui.ScrollState, revision uint64, moveFolders func() []string, shrinkDrag bool, dispatch func(Action)) {
	c := ui.Current()
	if state == nil {
		// A bare embedding without a host width: the flexible columns are the
		// only layout that needs no measurement.
		masonryGrid(cards, dark, scroll, moveFolders, shrinkDrag, true, dispatch)
		return
	}
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	box := ui.Box().Style(s.Width(s.Fill)).Bind(&state.handle)
	width := pageW
	if width <= 0 {
		width = state.handle.Bounds().W
	}
	if width <= 0 {
		width = state.width
	}
	if width <= 0 {
		// No width from the host and none measured yet. A card laid out at its
		// parent's width is what drew one card across the pane; keep the page
		// empty for this frame and ask for the measured one.
		state.cardW = 0
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(16 * time.Millisecond)
		return
	}
	// A resize is not urgent: the grid keeps the width it has until the
	// measured one has been quiet for a moment, then takes it in one step.
	// Scrolling and a card's slide are untouched by this.
	if w := state.settleWidth(width, c.Now()); w != width {
		width = w
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(gridResizeSettle)
	}
	// The cards lift for the pointer only while the page stands still; the
	// quiet tail is the wheel glide's (see GridState.Scrolling).
	still := !state.Scrolling(scroll, c.Now())
	layout := state.layoutFor(revision, width, cards)
	state.cardW = layout.cardW
	if !layout.advance(cards, gridLayoutChunk) {
		// The first layout of a large collection, and the one after a settled
		// resize, is placed a slice a frame: the rows already placed show,
		// the rest keeps its estimated room, and no frame freezes.
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(time.Millisecond)
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, windowH := c.Size()
	scrollY := float32(0)
	if scroll != nil {
		scrollY = scroll.Y
	}
	// The band the window can show, in the grid's own coordinates: the
	// scrolling body starts homeBodyTop below its content's top. The extra
	// overscan covers a card sliding into the band from its old column.
	bandTop := scrollY - homeBodyTop - 2*gridCullOverscan
	bandBottom := scrollY + windowH - homeBodyTop + 2*gridCullOverscan
	slots := layout.window(cards, bandTop, bandBottom)
	now := c.Now()
	moving := false
	box.Children(func() {
		// A band whose cards sit at the stretch cap hands its spare width to
		// the two sides, split evenly: the cards stop at the cap and the page
		// breathes instead of carrying poster-wide sheets.
		pad := gridSidePad(width, layout.cardW, layout.cols)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(gridGap)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if pad > 0 {
				// TODO(mygo 1.0): .Width(pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(pad), s.NoShrink(true))
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for col := 0; col < layout.cols; col++ {
				col := col
				// TODO(mygo 1.0): .Width(layout.cardW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Width(layout.cardW), s.NoShrink(true), s.Gap(gridGap)).Children(func() {
					items := layout.rows[col]
					first, last := -1, -1
					for k, si := range items {
						slot := slots[si]
						if slot.y+slot.h < bandTop {
							continue
						}
						if first < 0 {
							first = k
						}
						if slot.y > bandBottom {
							break
						}
						last = k
					}
					end := layout.columnEnd(col)
					if first < 0 {
						// No card of this column is near the window: one
						// empty sheet keeps its whole height in the flow.
						if end > 0 {
							gridSheet(end)
						}
						return
					}
					// The cards above the window keep their room as one
					// sheet, exactly as tall as the gap between them and the
					// column's next card.
					if lead := slots[items[first]].y - gridGap; lead > 0 {
						gridSheet(lead)
					}
					for k := first; k <= last; k++ {
						si := items[k]
						slot := slots[si]
						card := cards[layout.bandStart+si]
						// A card whose column moved slides there: its slot is
						// fixed by the layout, the translate carries it.
						tx, ty, onWay := state.place(card.Path, slot.x, slot.y, now)
						if onWay {
							moving = true
						}
						// A card outside the window keeps its place in the
						// flow as an empty sheet of the same height. It is
						// not built, so its note, its preview and its layers
						// cost nothing until it comes near.
						if !cardInView(slot, ty, scroll, windowH) {
							gridSheet(slot.h)
							continue
						}
						// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
						ui.Box().Translate(tx, ty).Children(func() {
							noteCard(card, dark, layout.cardW, slot.h, moveFolders, shrinkDrag, still, dispatch)
						})
					}
					// And the cards below it keep theirs as one sheet, so the
					// page's height is the whole collection's, not the band's.
					if tail := end - (slots[items[last]].y + slots[items[last]].h) - gridGap; tail > 0 {
						gridSheet(tail)
					}
				})
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if pad > 0 {
				// TODO(mygo 1.0): .Width(pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(pad), s.NoShrink(true))
			}
		})
	})
	motion.Frame(moving)
}

// gridSheet keeps a card's room in the column flow without building it.
func gridSheet(height float32) {
	ui.Box().Style(s.Width(s.Fill), s.Height(height)).IgnoreInput(true)
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// masonryGrid lays the cards in one flexible column for the frame whose page
// width is not measured yet — a bare embedding's first frame. One column
// cannot draw a card small: the old two-column fallback split an unmeasured
// pane in half and greeted the collection with ~90 DIP sheets. It culls like
// the measured grid does — a card out of the window keeps its estimated
// height as an empty sheet — because a live resize asks for this frame again
// at every new width. Only the first screenful is distributed, so a
// collection of thousands never builds a sheet per note for one frame.
func masonryGrid(cards []Card, dark bool, scroll *ui.ScrollState, moveFolders func() []string, shrinkDrag bool, still bool, dispatch func(Action)) {
	c := ui.Current()
	if len(cards) > gridUnmeasuredCards {
		cards = cards[:gridUnmeasuredCards]
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, windowH := c.Size()
	ui.Column().Style(s.Width(s.Fill), s.Gap(gridGap)).Children(func() {
		y := float32(0)
		for _, card := range cards {
			height := float32(estimateCardHeight(card))
			if !cardInView(gridSlot{y: y, h: height}, 0, scroll, windowH) {
				gridSheet(height)
			} else {
				noteCard(card, dark, 0, 0, moveFolders, shrinkDrag, still, dispatch)
			}
			y += height + gridGap
		}
	})
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// cardInView reports whether the card at slot, drawn where its slide puts it,
// can show in the window while the body scrolls at scroll. The window's
// height is an upper bound of the scroll's own, so the answer errs toward
// building a card.
func cardInView(slot gridSlot, dy float32, scroll *ui.ScrollState, windowH float32) bool {
	top, bottom := float32(0), windowH
	if scroll != nil {
		top, bottom = scroll.Y, scroll.Y+windowH
	}
	top -= gridCullOverscan
	bottom += gridCullOverscan
	y := homeBodyTop + slot.y + dy
	return y+slot.h >= top && y <= bottom
}

func estimateCardHeight(card Card) int {
	return int(360 / cardAspectFor(card))
}

// cardAspectFor is every overview card's width over its height: a page of
// A4, so a card reads as a sheet at any size and its preview keeps the same
// proportions.
func cardAspectFor(card Card) float32 {
	return cardA4
}

// cardPreview is the preview a card draws and the masonry measures. Both read
// one model, so the room the grid reserves and the ink the card paints cannot
// disagree. A card starts at its title: the folder eyebrow is the hover
// popover's context line, not a card element.
//
// The paper is part of the model, not something the drawing adds: the window
// padding and the hairline sit inside every card the grid reserves room for.
// The estimate pays for them, so a long note's sheet is as tall as the one
// the card paints instead of clipping at a room the bare model measured.
func cardPreview(card Card, width float32) peek.ViewModel {
	m := peek.ViewModel{
		Title: card.Title, Body: card.Doc,
		Width: width, Density: peek.CardDensity, Images: peek.CardImages,
		Surface: peek.GridSurface,
	}
	if width > 0 {
		// MaxHeight is the viewport, so the paper's inset comes off the
		// sheet before the note is measured.
		m.MaxHeight = width/cardA4 - 2*peek.Inset(peek.GridSurface)
		// Pictures decode for the widest card the family can draw, not for
		// this card's live column: a settled resize reflows the columns (186
		// DIP at a 6-column band, 209 at 4), and a decode keyed to the live
		// width threw the pixels away and showed a re-sharpen for a change
		// no picture actually needed. The widest box covers every column the
		// reflow can produce, so the resize reuses the pixels it has.
		m.DecodeWidth = cardImageDecodeWidth()
	}
	return m
}

// cardImageDecodeWidth is the device-pixel width every overview card's
// pictures decode for: the content box of a card at the grid's stretch cap —
// the widest the family can draw — at the window's display scale, rounded up
// the shared decode ladder. The cap covers the measured 186–209 DIP band, so
// a column reflow never changes the loader's (source, width) key. It is a
// policy of the card family, not of the window: a card drawn at 186 DIP keeps
// its 192-pixel decode when the band grows to 209, and a 2x window asks for
// the same size at 384.
func cardImageDecodeWidth() int {
	return imagebitmap.TargetWidth(peek.ContentWidthAt(gridCardStretchCap, peek.GridSurface))
}

// noteCard is one whole-note button rendered as a miniature of the note: the
// note's own content, starting at its title. When the note starts with an H1
// that heading is the card title, so the card never repeats a separate title
// above it. Notes without a leading H1 fall back to the vault title at the
// same visual level.
func noteCard(card Card, dark bool, width, height float32, moveFolders func() []string, shrinkDrag bool, still bool, dispatch func(Action)) {
	opts := cardPreview(card, width)
	// While the page scrolls the card keeps its rest pose: the hover lift's
	// animated frames re-paint the card's whole text, and a scroll slides
	// cards under a still pointer nearly every frame (see GridState.Scrolling).
	opts.Surface.Lift = opts.Surface.Lift && still
	opts.Markdown = card.Preview
	opts.Dark = dark
	opts.Height = height
	opts.Label = card.Title
	// A card shows a picture of its note, not a page of its own: the
	// viewport clips but never scrolls, so the wheel turns the overview
	// and a click on the note opens it like a click on the margin.
	opts.Scroll = peek.Scroll{EdgeFade: cardFade}
	opts.OnClick = func() { emit(dispatch, Action{Kind: OpenNote, Path: card.Path}) }
	if width <= 0 && height > 0 {
		opts.MaxHeight = height
	}
	if height <= 0 {
		// A card whose column has not given it a width yet keeps its aspect
		// ratio, so its height is unknown. Bound the preview to a first
		// paragraph's worth: shaping the whole note for a frame the next one
		// replaces costs every paragraph in it.
		opts.AspectRatio = cardA4
		opts.MaxHeight = previewUnmeasuredHeight
	}
	b := peek.Render(opts)
	// The card is the note: it can be dragged onto the tab strip, into a
	// folder, or anywhere else a zone takes notes.
	b = dnd.Carries(b, dnd.Item{Kind: dnd.Note, ID: card.Path, Label: card.Title}, "overview")
	// Over a folder the drop would land in, the copy steps down to a quarter
	// of the sheet, about the hand, so it stops covering the rows that judge
	// it and grows back the moment the hand leaves the tree's answer.
	scale := float32(1)
	if shrinkDrag {
		scale = dragFolderScale
	}
	b = b.DragScale(scale)
	// And the card left behind fades while its picture is out with the hand:
	// what stays in the slot reads as held, not abandoned (the copy carries
	// the toolkit's own drag fade; this one is the source's).
	if b.Dragging() {
		b = b.Style(ui.LiveOpacity(cardDraggedFade))
	}
	cardMenu(b, card, moveFolders, dispatch)
}

func listView(cards []Card, dark bool, moveFolders func() []string, dispatch func(Action)) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		for _, card := range cards {
			noteRow(card, dark, moveFolders, dispatch)
		}
	})
}

// cardMenu is what the card and the list row share as a context menu: they
// show the same note, so they offer the same ways into it.
func cardMenu(b ui.Element, card Card, moveFolders func() []string, dispatch func(Action)) {
	b.ContextMenu(func(m *ui.Menu) {
		m.Item(i18n.CommonOpen()).OnClick(func() {
			emit(dispatch, Action{Kind: OpenNote, Path: card.Path})
		})
		moveToMenu(m, card.Path, moveFolders, dispatch)
		m.Item(i18n.CommonRevealInSidebar()).OnClick(func() {
			emit(dispatch, Action{Kind: Reveal, Path: card.Path})
		})
		m.Item(i18n.CommonCopyLink()).OnClick(func() {
			emit(dispatch, Action{Kind: CopyLink, Path: card.Path, Label: card.Title})
		})
		m.Item(i18n.DocumentCopyPathMenu()).OnClick(func() {
			emit(dispatch, Action{Kind: CopyPath, Path: card.Path})
		})
		// The last item takes the card away, so nothing follows it.
		m.Separator()
		m.Item(i18n.CommonMoveToTrash()).Danger().OnClick(func() {
			emit(dispatch, Action{Kind: Trash, Path: card.Path})
		})
	})
}

// parentPath is the folder holding a vault-relative path, empty at the root.
func parentPath(id string) string {
	if dir := path.Dir(id); dir != "." && dir != "/" {
		return dir
	}
	return ""
}

// moveToMenu fills a card's Move To submenu, the menu form of dragging the
// note into a folder. It offers the vault's folders and, for a nested note,
// the vault root; the note's current parent shows disabled because moving
// there would change nothing. The entries choose the same MoveInto action a
// drop emits.
func moveToMenu(m *ui.Menu, notePath string, moveFolders func() []string, dispatch func(Action)) {
	if moveFolders == nil {
		return
	}
	parent := parentPath(notePath)
	folders := moveFolders()
	targets := make([]string, 0, len(folders)+1)
	if parent != "" {
		// An empty target is the vault root; a root note has no further root.
		targets = append(targets, "")
	}
	for _, folder := range folders {
		if folder == "" || folder == notePath {
			continue
		}
		targets = append(targets, folder)
	}
	if len(targets) == 0 {
		return
	}
	m.Submenu(i18n.CommonMoveTo(), func(sub *ui.Menu) {
		for _, target := range targets {
			label := target
			if target == "" {
				label = i18n.CommonVaultRoot()
			}
			item := sub.Item(label).Disabled(target == parent)
			if item.Chosen() && target != parent {
				emit(dispatch, Action{Kind: MoveInto, Path: notePath, TargetPath: target})
			}
		}
	})
}

// noteRow is the compact list form: a title and one clipped plain-text line.
func noteRow(card Card, dark bool, moveFolders func() []string, dispatch func(Action)) {
	b := theme.DressCard(ui.ButtonBase().Style(s.Width(s.Fill), s.MinWidth(0), s.MinHeight(64), s.Padding(12, 18), s.Radius(12), s.Align(s.Start)), dark).
		Clip().Role(ui.RoleButton).Cursor(s.CursorPointer).Label(card.Title)
	switch {
	case b.Pressed():
		b.Background(theme.SidebarSelected(dark).Over(theme.Paper(dark)))
	case b.Hovered():
		b.BorderColor(theme.Divider(dark))
	}
	b.OnClick(func() { emit(dispatch, Action{Kind: OpenNote, Path: card.Path}) })
	cardMenu(b, card, moveFolders, dispatch)
	b.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(card.Title).Style(s.FontSize(15), s.FontWeight(600), s.LineHeight(1.35), s.TextColor(theme.SidebarText(dark)), s.SingleLine(true), s.Ellipsis("…"))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if text := excerpt(card.Doc); text != "" {
				ui.Text(text).Style(s.FontSize(13), s.LineHeight(1.45), s.TextColor(s.Palette.
					TextMuted), s.SingleLine(true), s.Ellipsis("…"))
			}
		})
	})
}

// excerpt turns a note into a short, readable paragraph fragment. Headings,
// tables, code and images are skipped so an overview card never shows a
// half-drawn table or a bare list marker.
func excerpt(doc *markdownui.Doc) string {
	if doc == nil {
		return ""
	}
	parts := make([]string, 0, 2)
	for _, block := range doc.Blocks {
		if len(parts) >= 2 {
			break
		}
		if block.Kind != markdownui.Paragraph {
			continue
		}
		var b strings.Builder
		for _, span := range block.Inlines {
			b.WriteString(span.Text)
		}
		text := strings.Join(strings.Fields(b.String()), " ")
		if text != "" {
			parts = append(parts, text)
		}
	}
	text := strings.Join(parts, " ")
	if text == "" {
		text = strings.Join(strings.Fields(doc.PlainText()), " ")
	}
	r := []rune(text)
	if len(r) > excerptRuneLimit {
		text = strings.TrimSpace(string(r[:excerptRuneLimit])) + "…"
	}
	return text
}

func emptyState(model ViewModel, dark bool, dispatch func(Action)) {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(14)).Children(func() {
		if model.EmptyMessage != "" {
			// TODO(mygo 1.0): .Background(theme.Paper(dark).Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(theme.PaperBorder(dark).Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(s.Fill), s.Padding(9, 14), s.Radius(8), s.Background(theme.Paper(dark).Alpha(0.35)), s.BorderWidth(1), s.BorderColor(theme.PaperBorder(dark).Alpha(0.5))).Children(func() {
				ui.Text(model.EmptyMessage).Style(s.FontSize(12.5), s.LineHeight(1.5), s.TextColor(s.Palette.
					TextMuted), s.TextAlign(s.Center))
			})
		}
		ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
			// The ghosts fade by their own alpha, not under a painted canvas:
			// a translucent window would show that canvas as a rectangle with
			// hard corners. The mask is the same fade, done to the content.
			// TODO(mygo 1.0): masks are el.Mask(ui.Mask{Image: ui.LinearGradient{…}}) in 1.0
			ui.Box().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill)).IgnoreInput(true).
				MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
					{Color: s.Transparent, At: 0},
					{Color: s.RGB(0, 0, 0), At: 0.18},
					{Color: s.RGB(0, 0, 0), At: 0.68},
					{Color: s.Transparent, At: 1},
				}}).
				Children(func() { ghostGrid(dark) })
			ui.Column().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(7)).Children(func() {
				if model.EmptyTitle != "" {
					ui.Text(model.EmptyTitle).Style(s.FontSize(18), s.FontWeight(650), s.LineHeight(1.3), s.TextColor(theme.SidebarText(dark)), s.TextAlign(s.Center))
				}
				ui.Row().Style(s.Gap(10)).Children(func() {
					emptyLink(model.NewLabel, componenticons.New(), NewNote, dark, dispatch)
					emptyLink(model.OpenLabel, componenticons.OpenFile(), OpenFile, dark, dispatch)
				})
			})
		})
	})
}

// ghostGrid is a quiet paper silhouette of the collection grid. It is purely
// decorative; the fade below dissolves it into the canvas.
func ghostGrid(dark bool) {
	ghost := func(height float32) {
		// TODO(mygo 1.0): .Background(theme.Paper(dark).Alpha(0.38)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(theme.PaperBorder(dark).Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(s.Fill), s.Height(height), s.Radius(theme.CardRadius), s.Background(theme.Paper(dark).Alpha(0.38)), s.BorderWidth(1), s.BorderColor(theme.PaperBorder(dark).Alpha(0.45))).
			IgnoreInput(true)
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(gridGap)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(gridGap)).Children(func() {
			ghost(286)
			ghost(204)
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(gridGap)).Children(func() {
			ghost(226)
			ghost(318)
		})
	})
}

// emptyLink is a compact ghost action, unlike the old 240x56 white pills.
func emptyLink(label string, icon *ui.SVG, kind ActionKind, dark bool, dispatch func(Action)) {
	if label == "" {
		return
	}
	b := ui.ButtonBase().Style(s.Height(30), s.NoShrink(true), s.Padding(0, 8), s.Radius(7), s.Cursor(s.CursorPointer)).Role(ui.RoleButton).Label(label)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(theme.SidebarSelected(dark).Over(theme.Paper(dark)))
	}
	b.OnClick(func() { emit(dispatch, Action{Kind: kind}) })
	b.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
			tint := theme.SidebarText(dark)
			if kind == OpenFile {
				tint = theme.SidebarIcon(dark)
			}
			ui.Icon(icon).Style(s.Width(14), s.Height(14), s.TextColor(tint))
			ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(550), s.TextColor(tint))
		})
	})
}

func emit(dispatch func(Action), action Action) {
	if dispatch != nil {
		dispatch(action)
	}
}
