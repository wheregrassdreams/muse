package render

import "github.com/egoist/mygo/ui"

// ExternalLinkUnderlineAlpha is the resting hairline's share of the link ink:
// visible as an edge without becoming a second colour.
const ExternalLinkUnderlineAlpha = 0.38

// LinkUnderlineOffset is where our underline sits below the baseline, as a
// share of the type's size: 1.5 DIP at the shipped 15 DIP body.
func LinkUnderlineOffset(size float32) float32 { return size * .1 }

func clamp01(v float32) float32 { return max(0, min(v, 1)) }

// ResolveInlineStyle turns detached Markdown/HTML inline semantics into the
// concrete MyGo text span used by a visible frame. Theme resolution remains
// with the host; style precedence and typography rules live here.
func ResolveInlineStyle(base Style, st InlineStyle, size float32) ui.Span {
	span := ui.Span{Color: base.Text}
	// A heading's weight comes from the heading scale; body text follows the
	// lab's document weight, with emphasis never falling below its bold step.
	if !st.Heading && base.BodyWeight > 0 {
		span.Weight = base.BodyWeight
	}
	if st.Heading {
		span.Color = base.Heading
		if base.HeadingFont != "" {
			span.Font = base.HeadingFont
		}
	}
	if st.Muted {
		span.Color = base.Text.Mix(base.Muted, .25)
		if st.Strike {
			span.Color = base.Muted
		}
	}
	if st.Bold {
		span.Weight = max(span.Weight, 600)
	}
	if st.Italic {
		span.Italic = true
	}
	if st.Strike {
		span.Strikethrough = true
		span.Color = base.Text.Mix(base.Muted, .4)
	}
	if st.Under {
		span.Underline = true
	}
	if st.Link {
		glow := clamp01(st.LinkGlow)
		if st.LinkHover {
			glow = 1
		}
		span.Color = base.Link.Mix(base.LinkHover, glow)
		// A link is underlined by us, not by the face: the rest state is
		// either quiet (internal) or a hairline (external), and hover is the
		// full link ink. The offset and weight are fixed for the page's type.
		span.UnderlineOffset = LinkUnderlineOffset(size)
		span.DecorationThickness = 1
		if st.LinkInvalid {
			if glow < 1 {
				span.Color = span.Color.Mix(base.Muted, .45)
			}
			span.DottedUnderline = true
			span.Underline = true
			span.DecorationColor = span.Color
		} else {
			decoAlpha := glow
			if st.LinkExternal {
				// A quiet hairline says "this leaves the app" before the
				// pointer arrives; hover takes it to the full ink.
				decoAlpha = ExternalLinkUnderlineAlpha + (1-ExternalLinkUnderlineAlpha)*glow
			}
			span.Underline = st.LinkExternal || glow > 0
			span.DecorationColor = span.Color.Alpha(decoAlpha)
		}
	}
	if st.Mark {
		span.Background = base.MarkBackground
	}
	if st.Code {
		span.Font = base.Mono
		span.Size = size * .875
		if st.CodeJoined {
			span.Background = ui.Color{}
		} else {
			span.Background = base.InlineCodeBackground
			span.Radius = max(3, size/5)
			span.PaddingX = size * .2
			span.PaddingY = size * .1
		}
		if !st.Link {
			span.Color = base.InlineCodeText
		}
	}
	if st.Kbd {
		span.Font = base.Mono
		span.Size = size * .85
		span.Background = base.InlineCodeBackground
		span.Radius = 3
	}
	if st.Mono {
		span.Font = base.Mono
		span.Size = size * .9
	}
	if (st.Code || st.Mono) && base.MonoWeight > 0 {
		span.Weight = base.MonoWeight
	}
	if st.Color.A != 0 {
		span.Color = st.Color
	}
	if st.Background.A != 0 {
		span.Background = st.Background
	}
	if st.Sup || st.Sub {
		span.Size = size * .75
		span.BaselineShift = size * .35
		if st.Sub {
			span.BaselineShift = -size * .2
		}
	}
	if st.Marker {
		if !st.CodeJoined {
			span.Font = base.Font
			span.Background = ui.Color{}
			span.Radius = 0
			span.PaddingX, span.PaddingY = 0, 0
		}
		span.Italic = false
		span.Color = base.Marker
		span.Underline, span.Strikethrough = false, false
	}
	return span
}
