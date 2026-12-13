package editor

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// spanWith merges style attributes over a span's own. v1 carries a run's look
// in Span.Style; the old per-field setters became attributes.
func spanWith(sp ui.Span, attrs ...style.Attr) ui.Span {
	sp.Style = style.Of(append([]style.Attr{sp.Style}, attrs...)...)
	return sp
}
