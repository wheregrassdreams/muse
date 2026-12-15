package noteeditor

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/popup"
	"github.com/wheregrassdreams/tarn/workspace"
)

// HoverHost is the narrow hover-card surface the editor bridge drives. The
// shell's link-preview controller satisfies it without exposing its lifecycle
// to this package.
type HoverHost interface {
	Hover(target string, anchor popup.Anchor)
}

// AnchorNote names the document a preview anchor belongs to. A saved note is
// its path; a new one has none until its first save, and the pane that holds
// it is the only identity it has.
func AnchorNote(commands Commands, pane workspace.PaneID) string {
	if commands != nil {
		if path := commands.Snapshot().Path; path != "" {
			return path
		}
	}
	return "pane:" + string(pane)
}

// HoverBridge turns editor hover reports into document anchors for a hover
// host. The callback ports keep the bridge independent of App and of the
// shell's preview controller.
type HoverBridge struct {
	Commands   func() Commands
	Pane       func() workspace.PaneID
	Host       func() HoverHost
	Invalidate func()
}

// HoverRange opens a preview on a link's document range. The range is the
// anchor; the screen rect is derived from it on every frame. An empty target
// still notifies the host so it can dismiss its current card.
func (b *HoverBridge) HoverRange(target string, from, to int) {
	if b == nil {
		return
	}
	target = strings.TrimSpace(target)
	anchor := popup.Anchor{}
	if target != "" {
		anchor = popup.Anchor{Note: b.anchorNote(), From: from, To: to}
	}
	if b.Host != nil {
		if host := b.Host(); host != nil {
			host.Hover(target, anchor)
		}
	}
	if b.Invalidate != nil {
		b.Invalidate()
	}
}

// HoverPoint opens a preview from a pointer position, for a host that has no
// link range at hand: the point becomes a document offset now, so the preview
// still follows the page afterwards.
func (b *HoverBridge) HoverPoint(target string, x, y float32) {
	if b == nil {
		return
	}
	from := 0
	if commands := b.commands(); commands != nil {
		if navigation := commands.NavigationCommands(); navigation != nil {
			if off := navigation.OffsetAt(x, y); off >= 0 {
				from = off
			}
		}
	}
	b.HoverRange(target, from, from)
}

func (b *HoverBridge) commands() Commands {
	if b.Commands == nil {
		return nil
	}
	return b.Commands()
}

func (b *HoverBridge) anchorNote() string {
	var pane workspace.PaneID
	if b.Pane != nil {
		pane = b.Pane()
	}
	return AnchorNote(b.commands(), pane)
}

// AnchorResolver turns a preview's document anchor into the rect it covers
// this frame, through the editor's current layout. A note that is no longer
// the one on screen has no rect: the preview dismisses rather than keeping the
// place it opened at.
type AnchorResolver struct {
	Commands func() Commands
	Pane     func() workspace.PaneID
	Enabled  func() bool
}

var _ popup.Resolver = (&AnchorResolver{}).Resolve

// Note is the current anchor identity, the value a fresh anchor must carry to
// resolve through this resolver.
func (r *AnchorResolver) Note() string {
	if r == nil {
		return ""
	}
	var commands Commands
	if r.Commands != nil {
		commands = r.Commands()
	}
	var pane workspace.PaneID
	if r.Pane != nil {
		pane = r.Pane()
	}
	return AnchorNote(commands, pane)
}

// Resolve maps an anchor to its current window rect. It reports false while
// disabled, for another document, or when the editor has no current layout.
func (r *AnchorResolver) Resolve(anchor popup.Anchor) (ui.Rect, bool) {
	if r == nil || anchor.Note == "" {
		return ui.Rect{}, false
	}
	if r.Enabled != nil && !r.Enabled() {
		return ui.Rect{}, false
	}
	var commands Commands
	if r.Commands != nil {
		commands = r.Commands()
	}
	if commands == nil {
		return ui.Rect{}, false
	}
	var pane workspace.PaneID
	if r.Pane != nil {
		pane = r.Pane()
	}
	if anchor.Note != AnchorNote(commands, pane) {
		return ui.Rect{}, false
	}
	navigation := commands.NavigationCommands()
	if navigation == nil {
		return ui.Rect{}, false
	}
	return navigation.RangeRect(anchor.From, anchor.To)
}
