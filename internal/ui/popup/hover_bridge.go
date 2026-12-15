package popup

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// HoverHost is the narrow hover-card sink a document hover bridge drives.
// Any hover popup controller with Hover(target, anchor) satisfies it.
type HoverHost interface {
	Hover(target string, anchor Anchor)
}

// HoverBridge turns editor hover reports into document anchors for a
// document-anchored hover popup. Hosts supply the anchor identity, pointer
// offset and popup sink as narrow callbacks, so this layer is independent of
// App, the editor surface, and the link-preview feature.
type HoverBridge struct {
	Note       func() string
	OffsetAt   func(x, y float32) int
	Host       func() HoverHost
	Invalidate func()
}

// HoverRange opens a popup on a document range. The range is the anchor; the
// screen rect is derived from it on every frame. An empty target still
// notifies the host so it can dismiss its current card.
func (b *HoverBridge) HoverRange(target string, from, to int) {
	if b == nil {
		return
	}
	target = strings.TrimSpace(target)
	anchor := Anchor{}
	if target != "" {
		note := ""
		if b.Note != nil {
			note = b.Note()
		}
		anchor = Anchor{Note: note, From: from, To: to}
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
	if b.OffsetAt != nil {
		if offset := b.OffsetAt(x, y); offset >= 0 {
			from = offset
		}
	}
	b.HoverRange(target, from, from)
}

// AnchorResolver turns a preview's document anchor into the rect it covers
// this frame. A note that is no longer the one on screen has no rect: the
// preview dismisses rather than keeping the place it opened at.
type AnchorResolver struct {
	Note      func() string
	RangeRect func(from, to int) (ui.Rect, bool)
	Enabled   func() bool
}

var _ Resolver = (&AnchorResolver{}).Resolve

// Resolve maps an anchor to its current window rect. It reports false while
// disabled, for another document, or when the editor has no current layout.
func (r *AnchorResolver) Resolve(anchor Anchor) (ui.Rect, bool) {
	if r == nil || anchor.Note == "" {
		return ui.Rect{}, false
	}
	if r.Enabled != nil && !r.Enabled() {
		return ui.Rect{}, false
	}
	note := ""
	if r.Note != nil {
		note = r.Note()
	}
	if anchor.Note != note || r.RangeRect == nil {
		return ui.Rect{}, false
	}
	return r.RangeRect(anchor.From, anchor.To)
}
