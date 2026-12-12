// Package agent renders the assistant conversation. It owns presentation
// state such as expanded parts and translates user input into typed actions;
// the caller owns the agent session, tool execution, and approval policy.
package agent

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

type Role uint8

const (
	User Role = iota + 1
	Assistant
)

type PartKind uint8

const (
	TextPart PartKind = iota + 1
	ThoughtPart
	ToolPart
)

type ToolStatus uint8

const (
	ToolRunning ToolStatus = iota + 1
	ToolNeedsApproval
	ToolSucceeded
	ToolFailed
)

// Tool is display data only. The panel never executes a tool or decides
// whether its result is trusted.
type Tool struct {
	ID, Name, Target string
	Status           ToolStatus
	Summary          string
	Details          string
}

type Part struct {
	Kind     PartKind
	Text     string
	Thinking time.Duration
	Expanded bool
	Tool     Tool
}

type Message struct {
	Role  Role
	Text  string
	Parts []Part
}

// state owns the assistant panel's transient presentation state. The
// application owns the agent session and supplies its current snapshot via
// View.
type state struct {
	draft     *ui.Signal[string]
	scroll    *ui.ScrollState
	indicator scrollbar.Indicator
}

// Handle is the opaque assistant presentation state retained by the host.
// Session and tool policy remain owned by application/agent.
type Handle struct{ state }

func NewHandle() *Handle { return &Handle{state: *newState()} }

func newState() *state {
	return &state{draft: ui.NewSignal(""), scroll: ui.NewScrollState()}
}

// ensure makes a zero Handle usable, as NewHandle makes one.
func (s *state) ensure() {
	if s.draft == nil {
		s.draft = ui.NewSignal("")
	}
	if s.scroll == nil {
		s.scroll = ui.NewScrollState()
	}
}

func (s *state) Draft() string {
	if s == nil || s.draft == nil {
		return ""
	}
	return s.draft.Peek()
}

func (s *state) SetDraft(draft string) {
	if s == nil {
		return
	}
	if s.draft == nil {
		s.draft = ui.NewSignal(draft)
		return
	}
	s.draft.Set(draft)
}

// ResetScroll clears the conversation's viewport after the host confirms a
// successful conversation clear.
func (s *state) ResetScroll() {
	if s == nil {
		return
	}
	s.scroll = ui.NewScrollState()
	s.indicator = scrollbar.Indicator{}
}

// View contains only the current session snapshot and host-provided
// capabilities needed to paint it. Transient draft and scroll state remain
// private to state.
type View struct {
	Messages       []Message
	Busy           bool
	Phase          string
	Error          string
	SetupTitle     string
	SetupDetail    string
	SetupButton    string
	Suggestions    []string
	Icon           *ui.SVG
	ContentWidth   float32
	RenderMarkdown func(source string, width float32)
}

type ActionKind uint8

const (
	DraftChanged ActionKind = iota + 1
	Send
	Stop
	OpenSettings
	UseSuggestion
	ClearConversation
	TogglePart
	ApproveTool
	AlwaysAllowTool
	RejectTool
)

// Action is the complete output of the panel. Part indexes address the
// immutable message snapshot supplied in View for the current frame.
type Action struct {
	Kind         ActionKind
	Text         string
	MessageIndex int
	PartIndex    int
	ToolID       string
}

func Render(handle *Handle, view View, dispatch func(Action)) {
	c := ui.Current()
	if handle == nil {
		handle = NewHandle()
	}
	state := &handle.state
	state.ensure()
	if dispatch != nil {
		hostDispatch := dispatch
		dispatch = func(action Action) {
			state.Apply(action)
			hostDispatch(action)
		}
	} else {
		dispatch = func(action Action) { state.Apply(action) }
	}
	model := view

	if model.SetupTitle != "" {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(10), style.Padding(20)).Children(func() {
			if model.Icon != nil {
				ui.Icon(model.Icon).Style(style.Width(28), style.Height(28), style.TextColor(style.Palette.TextMuted))
			}
			ui.Text(model.SetupTitle).Style(style.FontSize(13), style.FontWeight(600))
			if model.SetupDetail != "" {
				ui.Text(model.SetupDetail).Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted), style.TextAlign(style.Center))
			}
			if model.SetupButton != "" {
				button(model.SetupButton, func() { emit(dispatch, Action{Kind: OpenSettings}) })
			}
		})
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		showScrollbar := ui.NewSignal(false)
		var scrollTimer uint64
		ui.Watch(func() ui.Point {
			return ui.Point{X: state.scroll.X(), Y: state.scroll.Y()}
		}, func(p, _ ui.Point) {
			now := c.Now()
			visible := state.indicator.Visible(now, p.X, p.Y)
			showScrollbar.Set(visible)
			if visible {
				// Without this the bar keeps painting after its window:
				// nothing else asks for the frame that would hide it again.
				scrollTimer++
				timer := scrollTimer
				c.After(state.indicator.Remaining(now), func() {
					if timer == scrollTimer {
						showScrollbar.Set(false)
					}
				})
			}
		})
		scrollView := ui.ScrollView().Style(style.Grow(1)).TrackScroll(state.scroll)
		ui.Effect(func() { scrollView.Scrollbars(showScrollbar.Get()) })
		scrollView.Children(func() {
			conversation(model, dispatch)
		})
		if model.Busy {
			ui.Row().Style(style.Gap(7), style.Align(style.Center), style.Padding(8, 12)).Children(func() {
				ui.Spinner().Style(style.TextColor(style.Palette.TextMuted))
				phase := model.Phase
				if phase == "" {
					phase = i18n.AiThinkingShort()
				}
				ui.Text(phase).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Grow(1))
				button(i18n.CommonStop(), func() { emit(dispatch, Action{Kind: Stop}) })
			})
		}
		if model.Error != "" {
			ui.Text(model.Error).Style(style.Padding(8, 12), style.FontSize(11), style.TextColor(style.Palette.Danger))
		}
		composer(state, model, dispatch)
	})
}

func (s *state) Apply(action Action) {
	if s == nil {
		return
	}
	switch action.Kind {
	case DraftChanged:
		s.SetDraft(action.Text)
	case Send:
		s.SetDraft("")
	case UseSuggestion:
		s.SetDraft(action.Text)
	}
}

func conversation(model View, dispatch func(Action)) {
	if len(model.Messages) == 0 {
		ui.Column().Style(style.Width(style.Fill), style.Padding(24, 12), style.Gap(8), style.Align(style.Center)).Children(func() {
			if model.Icon != nil {
				ui.Icon(model.Icon).Style(style.Width(25), style.Height(25), style.TextColor(style.Palette.TextMuted))
			}
			ui.Text(i18n.AiChatWelcomeTitle()).Style(style.FontSize(13), style.FontWeight(600))
			ui.Text(i18n.AiChatWelcomeDetail()).Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted), style.TextAlign(style.Center))
			if len(model.Suggestions) > 0 {
				ui.Row().Style(style.Gap(6), style.Wrap(true), style.Justify(style.Center)).Children(func() {
					for _, suggestion := range model.Suggestions {
						suggestion := suggestion
						button(suggestion, func() { emit(dispatch, Action{Kind: UseSuggestion, Text: suggestion}) })
					}
				})
			}
		})
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Padding(10, 12, 12, 12), style.Gap(12)).Children(func() {
		for mi, message := range model.Messages {
			message := message
			switch message.Role {
			case User:
				userBubble(message.Text)
			case Assistant:
				assistantMessage(message, mi, model, dispatch)
			}
		}
		if !model.Busy {
			ui.Row().Style(style.Justify(style.End), style.Padding(2, 0)).Children(func() {
				button(i18n.AiClearConversation(), func() { emit(dispatch, Action{Kind: ClearConversation}) })
			})
		}
	})
}

func userBubble(text string) {
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
		ui.Column().Style(
			style.MaxWidth(style.Percent(88)), style.Padding(7, 11), style.Radius(14, 14, 4, 14),
			style.Background(style.LightDark(style.Palette.Accent.Alpha(0.10), style.Palette.Accent.Alpha(0.18))),
		).Selectable().Children(func() {
			ui.Text(text).Style(style.FontSize(12.5), style.TextColor(style.Palette.Text), style.LineHeight(1.55))
		})
	})
}

func assistantMessage(message Message, messageIndex int, model View, dispatch func(Action)) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		if len(message.Parts) == 0 {
			markdown(message.Text, model)
			return
		}
		for pi, part := range message.Parts {
			part := part
			switch part.Kind {
			case TextPart:
				if strings.TrimSpace(part.Text) != "" {
					markdown(part.Text, model)
				}
			case ThoughtPart:
				thought(part, messageIndex, pi, dispatch)
			case ToolPart:
				tool(part.Tool, part.Expanded, messageIndex, pi, dispatch)
			}
		}
	})
}

func markdown(text string, model View) {
	width := model.ContentWidth
	if width <= 0 {
		width = 360
	}
	if model.RenderMarkdown != nil {
		model.RenderMarkdown(text, width)
		return
	}
	ui.Text(text).Style(style.FontSize(12.5), style.TextColor(style.Palette.Text), style.LineHeight(1.55)).Selectable()
}

func thought(part Part, messageIndex, partIndex int, dispatch func(Action)) {
	label := i18n.AiThinkProcess()
	if part.Thinking > 0 {
		label = i18n.AiThinkingDuration(formatSeconds(part.Thinking))
	} else if strings.TrimSpace(part.Text) == "" {
		label = i18n.AiThinkingLong()
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
		if strings.TrimSpace(part.Text) == "" {
			ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
				ui.Text(label).Style(style.FontSize(10.5), style.TextColor(style.Palette.TextMuted))
			})
			return
		}
		b := ui.ButtonBase().Style(
			style.Height(22), style.Padding(4, 5), style.Radius(5),
			style.Hover(style.Background(style.Palette.SurfaceHover)),
		).Label(label)
		b.OnClick(func() { emit(dispatch, Action{Kind: TogglePart, MessageIndex: messageIndex, PartIndex: partIndex}) })
		b.Children(func() { ui.Text(label).Style(style.FontSize(10.5), style.TextColor(style.Palette.TextMuted)) })
		if part.Expanded {
			ui.Text(part.Text).Style(style.Padding(2, 0, 0, 9), style.FontSize(10.5), style.Italic(true), style.TextColor(style.Palette.TextMuted), style.LineHeight(1.55)).Selectable()
		}
	})
}

func formatSeconds(d time.Duration) string {
	return fmt.Sprintf("%.1f", d.Seconds())
}

func tool(value Tool, expanded bool, messageIndex, partIndex int, dispatch func(Action)) {
	if value.Status == ToolNeedsApproval {
		approval(value, dispatch)
		return
	}
	label := value.Name
	if label == "" {
		label = i18n.AiToolCallPrefix("tool")
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(3)).Children(func() {
		b := ui.ButtonBase().Style(
			style.Height(26), style.Padding(4, 8), style.Radius(7), style.Width(style.Fill), style.Align(style.Center),
			style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
			style.Hover(style.Background(style.Palette.SurfaceHover)),
		).Label(label)
		b.OnClick(func() { emit(dispatch, Action{Kind: TogglePart, MessageIndex: messageIndex, PartIndex: partIndex}) })
		b.Children(func() {
			ui.Text(label).Style(style.FontSize(11), style.TextColor(style.Palette.Text), style.SingleLine(true))
			if value.Target != "" {
				ui.Text(value.Target).Style(style.FontSize(10.5), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.SingleLine(true), style.Ellipsis("…"))
			} else {
				ui.Spacer()
			}
			switch value.Status {
			case ToolRunning:
				ui.Spinner().Style(style.TextColor(style.Palette.TextMuted))
			case ToolFailed:
				ui.Text("✕").Style(style.FontSize(10.5), style.TextColor(style.Palette.Danger))
			default:
				ui.Text("✓").Style(style.FontSize(10.5), style.TextColor(style.Palette.TextMuted))
			}
		})
		if expanded && value.Details != "" {
			ui.Text(value.Details).Style(style.Padding(4, 0, 0, 9), style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.LineHeight(1.45)).Selectable()
		}
	})
}

func approval(value Tool, dispatch func(Action)) {
	card := ui.Column().Style(
		style.Width(style.Fill), style.Radius(10), style.Padding(9, 10), style.Gap(7),
		style.Background(style.LightDark(style.Palette.Accent.Alpha(0.07), style.Palette.Accent.Alpha(0.12))),
	)
	card.Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			title := value.Name
			if title == "" {
				title = i18n.AiApprovalEditDocument()
			}
			ui.Text(title).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(style.Palette.Text))
			ui.Spacer()
			if value.Target != "" {
				ui.Text(value.Target).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.MaxWidth(120), style.SingleLine(true), style.Ellipsis("…"))
			}
		})
		if value.Summary != "" {
			ui.Text(value.Summary).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.LineHeight(1.5))
		}
		ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
			approvalButton(i18n.AiApproveChange(), true, func() { emit(dispatch, Action{Kind: ApproveTool, ToolID: value.ID}) })
			approvalButton(i18n.AiAlwaysAllow(), false, func() { emit(dispatch, Action{Kind: AlwaysAllowTool, ToolID: value.ID}) })
			approvalButton(i18n.CommonReject(), false, func() { emit(dispatch, Action{Kind: RejectTool, ToolID: value.ID}) })
		})
	})
}

func approvalButton(label string, primary bool, onClick func()) {
	var attrs []style.Attr
	var color style.Color
	if primary {
		attrs = []style.Attr{
			style.Height(24), style.Padding(0, 10), style.Radius(7),
			style.Background(style.Palette.Accent),
			style.Hover(style.Background(style.Palette.AccentHover)),
		}
		color = style.Palette.AccentText
	} else {
		attrs = []style.Attr{
			style.Height(24), style.Padding(0, 10), style.Radius(7),
			style.Background(style.Palette.Background),
			style.BorderWidth(1), style.BorderColor(style.Palette.Border),
			style.Hover(style.Background(style.Palette.SurfaceHover)),
		}
		color = style.Palette.Text
	}
	b := ui.ButtonBase().Style(attrs...).Label(label).Description(label)
	b.OnClick(onClick).Children(func() {
		ui.Text(label).Style(style.FontSize(10.5), style.TextColor(color))
	})
}

func composer(state *state, model View, dispatch func(Action)) {
	ui.Column().Style(style.NoShrink(true), style.Padding(2, 10, 10, 10), style.Gap(5)).Children(func() {
		var card ui.Element
		card = ui.Column().Style(
			style.Width(style.Fill), style.Radius(12), style.Background(style.Palette.Surface), style.Padding(6, 6, 6, 10),
			style.BorderWidth(1),
			style.Dynamic(func() style.Attr {
				if card.FocusWithin() {
					return style.BorderColor(style.Palette.Accent)
				}
				return style.BorderColor(style.Palette.Border)
			}),
		)
		card.Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.End)).Children(func() {
				ui.TextAreaBase(state.draft).
					Placeholder(i18n.AiPromptPlaceholder()).
					Lines(1, 7).
					OnChange(func() { emit(dispatch, Action{Kind: DraftChanged, Text: state.Draft()}) }).
					Style(style.Grow(1), style.FontSize(12.5), style.Padding(4, 2), style.LineHeight(1.5)).
					OnShortcut(ui.Cmd, ui.KeyEnter, func() {
						if !model.Busy {
							emit(dispatch, Action{Kind: Send, Text: strings.TrimSpace(state.Draft())})
						}
					})
				if model.Busy {
					button(i18n.CommonStop(), func() { emit(dispatch, Action{Kind: Stop}) })
				} else {
					button(i18n.CommonSend(), func() {
						if text := strings.TrimSpace(state.Draft()); text != "" {
							emit(dispatch, Action{Kind: Send, Text: text})
						}
					})
				}
			})
		})
	})
}

func button(label string, onClick func()) {
	b := ui.ButtonBase().Style(
		style.Height(24), style.Padding(0, 9), style.Radius(6),
		style.Hover(style.Background(style.Palette.SurfaceHover)),
	).Label(label)
	b.OnClick(onClick).Children(func() { ui.Text(label).Style(style.FontSize(10.5), style.TextColor(style.Palette.TextMuted)) })
}

func emit(dispatch func(Action), action Action) {
	if dispatch != nil {
		dispatch(action)
	}
}
