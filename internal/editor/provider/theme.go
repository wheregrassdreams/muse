// Package provider defines the editor core's Theme and Text injection
// contracts. Their zero values resolve to the editor's historical defaults:
// internal/ui/theme colors and the built-in source-language Text labels.
// Hosts that want to replace either supply values through editor.Options or
// the core Options; the shell injects the i18n-backed Text provider.
package provider

import (
	"image/color"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	uieditor "github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/syntax"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// Theme holds optional overrides for the editor's visual surface. A zero
// field keeps the current window/theme default, so the zero Theme renders
// exactly as the editor did before injection existed.
type Theme struct {
	// Surfaces and text.
	BackgroundOverride color.RGBA
	PaperOverride      color.RGBA
	SlotOverride       color.RGBA
	ForegroundOverride color.RGBA
	HeadingOverride    color.RGBA
	MutedOverride      color.RGBA
	MarkerOverride     color.RGBA

	// Accent, selection and links.
	AccentOverride         color.RGBA
	OnAccentOverride       color.RGBA
	CaretOverride          color.RGBA
	SelectionOverride      color.RGBA
	LinkOverride           color.RGBA
	LinkHoverOverride      color.RGBA
	MarkBackgroundOverride color.RGBA

	// Borders and chrome tokens.
	BorderOverride            color.RGBA
	PaperBorderOverride       color.RGBA
	CardBorderOverride        color.RGBA
	DividerOverride           color.RGBA
	RowSelectedOverride       color.RGBA
	RowHoverOverride          color.RGBA
	SidebarSelectedOverride   color.RGBA
	SidebarIconOverride       color.RGBA
	SidebarIconActiveOverride color.RGBA
	SidebarIconQuietOverride  color.RGBA
	SidebarTextOverride       color.RGBA

	// Code and Markdown content colors.
	CodeBackgroundOverride         color.RGBA
	CodeTextOverride               color.RGBA
	CodePanelOverride              color.RGBA
	RuleOverride                   color.RGBA
	TableRuleOverride              color.RGBA
	TableControlBackgroundOverride color.RGBA
	TableControlInkOverride        color.RGBA

	// Metrics. Zero keeps the shipped value.
	CardRadius  float32
	BorderWidth float32

	// HeadingSizes and HeadingWeights override the H1..H6 scale. Zero entries
	// keep the shared typography defaults.
	HeadingSizesOverride   [6]float32
	HeadingWeightsOverride [6]int

	// CodeTokens overrides syntax token colors, indexed by syntax.TokenKind.
	// A zero entry keeps MyGo's default token color.
	CodeTokensOverride [syntax.TokenKinds]color.RGBA
}

// MarkdownPalette is the editor's resolved Markdown content palette.
type MarkdownPalette struct {
	Heading, Body, InlineCodeBackground, Marker color.RGBA
	InlineCodeText, CodePanel, Rule, TableRule  color.RGBA
	TableControlBackground, TableControlInk     color.RGBA
}

// Palette is a resolved accent-derived palette.
type Palette struct {
	Accent, Hover, Pressed, OnAccent, Link, LinkHover, Selection, Soft, Ink style.Color
}

// CodeTokenIndex maps a portable token name to its syntax.TokenKind index.
func CodeTokenIndex(name string) (int, bool) {
	switch name {
	case "text":
		return int(uieditor.TokenText), true
	case "keyword":
		return int(uieditor.TokenKeyword), true
	case "type":
		return int(uieditor.TokenType), true
	case "function":
		return int(uieditor.TokenFunction), true
	case "variable":
		return int(uieditor.TokenVariable), true
	case "property":
		return int(uieditor.TokenProperty), true
	case "constant":
		return int(uieditor.TokenConstant), true
	case "number":
		return int(uieditor.TokenNumber), true
	case "string":
		return int(uieditor.TokenString), true
	case "escape":
		return int(uieditor.TokenEscape), true
	case "regexp":
		return int(uieditor.TokenRegexp), true
	case "comment":
		return int(uieditor.TokenComment), true
	case "operator":
		return int(uieditor.TokenOperator), true
	case "punctuation":
		return int(uieditor.TokenPunctuation), true
	case "tag":
		return int(uieditor.TokenTag), true
	case "attribute":
		return int(uieditor.TokenAttribute), true
	case "meta":
		return int(uieditor.TokenMeta), true
	case "heading":
		return int(uieditor.TokenHeading), true
	case "emphasis":
		return int(uieditor.TokenEmphasis), true
	case "strong":
		return int(uieditor.TokenStrong), true
	case "link":
		return int(uieditor.TokenLink), true
	case "code":
		return int(uieditor.TokenCode), true
	case "inserted":
		return int(uieditor.TokenInserted), true
	case "deleted":
		return int(uieditor.TokenDeleted), true
	case "invalid":
		return int(uieditor.TokenInvalid), true
	}
	return 0, false
}

func pick(override, fallback color.RGBA) color.RGBA {
	if override != (color.RGBA{}) {
		return override
	}
	return fallback
}

func rgbaOf(c style.Color) color.RGBA {
	return color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A}
}

func styleOf(c color.RGBA) style.Color {
	if c.A == 0 {
		return style.RGBA(c.R, c.G, c.B, 0)
	}
	return style.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

func uiOf(c color.RGBA) style.Color {
	return styleOf(c)
}

// Paper returns the page surface color.
func (th Theme) Paper(dark bool) style.Color {
	return styleOf(pick(th.PaperOverride, rgbaOf(theme.Paper(dark))))
}

// Slot returns the recessed slot surface color.
func (th Theme) Slot(dark bool) style.Color {
	return styleOf(pick(th.SlotOverride, rgbaOf(theme.Slot(dark))))
}

// SidebarIcon returns the primary row icon ink.
func (th Theme) SidebarIcon(dark bool) style.Color {
	return styleOf(pick(th.SidebarIconOverride, rgbaOf(theme.SidebarIcon(dark))))
}

// SidebarIconActive returns the active row icon ink.
func (th Theme) SidebarIconActive(dark bool) style.Color {
	return styleOf(pick(th.SidebarIconActiveOverride, rgbaOf(theme.SidebarIconActive(dark))))
}

// SidebarIconQuiet returns the quiet glyph ink.
func (th Theme) SidebarIconQuiet(dark bool) style.Color {
	return styleOf(pick(th.SidebarIconQuietOverride, rgbaOf(theme.SidebarIconQuiet(dark))))
}

// SidebarText returns the primary sidebar/toolbar text ink.
func (th Theme) SidebarText(dark bool) style.Color {
	return styleOf(pick(th.SidebarTextOverride, rgbaOf(theme.SidebarText(dark))))
}

// SidebarSelected returns the selected-surface tint.
func (th Theme) SidebarSelected(dark bool) style.Color {
	return styleOf(pick(th.SidebarSelectedOverride, rgbaOf(theme.SidebarSelected(dark))))
}

// RowSelected returns the selected-row wash.
func (th Theme) RowSelected(dark bool) style.Color {
	return styleOf(pick(th.RowSelectedOverride, rgbaOf(theme.RowSelected(dark))))
}

// RowHover returns the row hover wash derived from a hover color.
func (th Theme) RowHover(hover style.Color) style.Color {
	if th.RowHoverOverride != (color.RGBA{}) {
		return styleOf(th.RowHoverOverride)
	}
	return theme.RowHover(hover)
}

// CardBorder returns the floating card outline.
func (th Theme) CardBorder(dark bool) style.Color {
	return styleOf(pick(th.CardBorderOverride, rgbaOf(theme.CardBorder(dark))))
}

// PaperBorder returns the page outline.
func (th Theme) PaperBorder(dark bool) style.Color {
	return styleOf(pick(th.PaperBorderOverride, rgbaOf(theme.PaperBorder(dark))))
}

// Divider returns the hairline divider color.
func (th Theme) Divider(dark bool) style.Color {
	return styleOf(pick(th.DividerOverride, rgbaOf(theme.Divider(dark))))
}

// MarkdownColors returns the resolved Markdown content palette.
func (th Theme) MarkdownColors(dark bool) MarkdownPalette {
	m := theme.MarkdownColors(dark)
	p := MarkdownPalette{
		Heading:                m.Heading,
		Body:                   m.Body,
		InlineCodeBackground:   m.InlineCodeBackground,
		Marker:                 m.Marker,
		InlineCodeText:         m.InlineCodeText,
		CodePanel:              m.CodePanel,
		Rule:                   m.Rule,
		TableRule:              m.TableRule,
		TableControlBackground: m.TableControlBackground,
		TableControlInk:        m.TableControlInk,
	}
	p.Heading = pick(th.HeadingOverride, p.Heading)
	p.Body = pick(th.ForegroundOverride, p.Body)
	p.InlineCodeBackground = pick(th.CodeBackgroundOverride, p.InlineCodeBackground)
	p.Marker = pick(th.MarkerOverride, p.Marker)
	p.InlineCodeText = pick(th.CodeTextOverride, p.InlineCodeText)
	p.CodePanel = pick(th.CodePanelOverride, p.CodePanel)
	p.Rule = pick(th.RuleOverride, p.Rule)
	p.TableRule = pick(th.TableRuleOverride, p.TableRule)
	p.TableControlBackground = pick(th.TableControlBackgroundOverride, p.TableControlBackground)
	p.TableControlInk = pick(th.TableControlInkOverride, p.TableControlInk)
	return p
}

// Muted returns the editor's muted text color.
func (th Theme) MutedColor(dark bool) color.RGBA {
	return pick(th.MutedOverride, theme.EditorColors(dark).Muted)
}

// AccentColor returns the resolved accent color.
func (th Theme) AccentColor(fallback style.Color) style.Color {
	if th.AccentOverride != (color.RGBA{}) {
		return styleOf(th.AccentOverride)
	}
	return fallback
}

// OnAccent returns the ink on the accent.
func (th Theme) OnAccent(accent style.Color, dark bool) style.Color {
	if th.OnAccentOverride != (color.RGBA{}) {
		return styleOf(th.OnAccentOverride)
	}
	return theme.From(accent, dark).OnAccent
}

// LinkColors returns the resting and hover link colors for an accent.
func (th Theme) LinkColors(accent style.Color, dark bool) (link, linkHover style.Color) {
	p := theme.From(accent, dark)
	link, linkHover = p.Link, p.LinkHover
	if th.LinkOverride != (color.RGBA{}) {
		link = styleOf(th.LinkOverride)
	}
	if th.LinkHoverOverride != (color.RGBA{}) {
		linkHover = styleOf(th.LinkHoverOverride)
	}
	return link, linkHover
}

// SelectionColor returns the text selection highlight color.
func (th Theme) SelectionColor(fallback style.Color) style.Color {
	if th.SelectionOverride != (color.RGBA{}) {
		return styleOf(th.SelectionOverride)
	}
	return fallback
}

// CaretColor returns the caret color.
func (th Theme) CaretColor(fallback style.Color) style.Color {
	if th.CaretOverride != (color.RGBA{}) {
		return styleOf(th.CaretOverride)
	}
	return fallback
}

// BorderColor returns the control/panel border color.
func (th Theme) BorderColor(fallback style.Color) style.Color {
	if th.BorderOverride != (color.RGBA{}) {
		return styleOf(th.BorderOverride)
	}
	return fallback
}

// BackgroundColor returns the editor/code background color.
func (th Theme) BackgroundColor(fallback style.Color) style.Color {
	if th.BackgroundOverride != (color.RGBA{}) {
		return styleOf(th.BackgroundOverride)
	}
	return fallback
}

// MarkBackground returns the mark/highlight background for an accent.
func (th Theme) MarkBackground(accent style.Color, dark bool) style.Color {
	if th.MarkBackgroundOverride != (color.RGBA{}) {
		return styleOf(th.MarkBackgroundOverride)
	}
	return theme.From(accent, dark).Soft.Alpha(2.1)
}

// CardRadius returns the floating card corner radius.
func (th Theme) CardRadiusValue() float32 {
	if th.CardRadius > 0 {
		return th.CardRadius
	}
	return theme.CardRadius
}

// CardBorderWidth returns the floating card hairline width.
func (th Theme) CardBorderWidthValue() float32 {
	if th.BorderWidth > 0 {
		return th.BorderWidth
	}
	return theme.CardBorderWidth
}

// FloatPanelInset returns the margin a floating panel keeps from the window edge.
func (th Theme) FloatPanelInset() float32 { return theme.FloatPanelInset }

// WindowInset returns the margin a window-clamped popup keeps from the edge.
func (th Theme) WindowInset() float32 {
	return theme.FrameInsets().EdgeInset() + theme.CanvasInset
}

// CodeTheme resolves the syntax-highlighting theme against the window theme.
func (th Theme) CodeTheme(base *ui.Theme) *uieditor.Theme {
	ct := uieditor.DefaultTheme(base)
	if th.BackgroundOverride != (color.RGBA{}) {
		ct.Background = uiOf(th.BackgroundOverride)
	}
	if th.ForegroundOverride != (color.RGBA{}) {
		ct.Text = uiOf(th.ForegroundOverride)
	}
	if th.SelectionOverride != (color.RGBA{}) {
		ct.Selection = uiOf(th.SelectionOverride)
	}
	if th.CaretOverride != (color.RGBA{}) {
		ct.Cursor = uiOf(th.CaretOverride)
	}
	for k, c := range th.CodeTokensOverride {
		if c != (color.RGBA{}) {
			ct.Tokens[uieditor.TokenKind(k)].Color = uiOf(c)
		}
	}
	return ct
}
