// Package commandpalette renders an application-projected command list and
// translates search, selection, execution, and dismissal input into actions.
// Command availability and effects remain with the caller.
package commandpalette

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/palette"
	"github.com/wheregrassdreams/tarn/search/quickopen"
)

type CommandID string

type Command struct {
	ID   CommandID
	Name string
	Hint string
}

// filter ranks registered commands for the panel query.
func filter(query string, commands []Command) []Command {
	query = strings.TrimSpace(query)
	if query == "" {
		return append([]Command(nil), commands...)
	}
	candidates := make([]quickopen.Candidate, len(commands))
	byID := make(map[CommandID]Command, len(commands))
	for i, command := range commands {
		candidates[i] = quickopen.Candidate{Path: string(command.ID), PathText: command.Name, Title: command.Name}
		byID[command.ID] = command
	}
	matches := quickopen.Rank(query, candidates)
	filtered := make([]Command, 0, len(matches))
	for _, match := range matches {
		if command, ok := byID[CommandID(match.Path)]; ok {
			filtered = append(filtered, command)
		}
	}
	return filtered
}

type ViewModel struct {
	Query    string
	Selected int
	Commands []Command
}

type ActionKind uint8

const (
	QueryChanged ActionKind = iota + 1
	MoveSelection
	Execute
	Dismiss
)

type Action struct {
	Kind  ActionKind
	Query string
	Index int
	ID    CommandID
}

// state owns the command palette's transient presentation state. The root
// application supplies command data and handles the resulting use cases.
type state struct {
	open     bool
	query    string
	selected int
}

// Handle keeps transient command-palette state inside this panel package.
// The composition root may route events through it without retaining the
// panel's concrete state object.
type Handle struct{ state *state }

func NewHandle() Handle { return Handle{state: &state{}} }

func (h *Handle) ensureState() *state {
	if h.state == nil {
		h.state = &state{}
	}
	return h.state
}

func (h *Handle) Open()          { h.ensureState().Open() }
func (h *Handle) Close()         { h.ensureState().Close() }
func (h Handle) IsOpen() bool    { return h.state != nil && h.state.IsOpen() }
func (h *Handle) Apply(a Action) { h.ensureState().Apply(a) }
func (h Handle) ViewModel(c []Command) ViewModel {
	if h.state == nil {
		return ViewModel{Commands: filter("", c)}
	}
	return h.state.ViewModel(c)
}

func (s *state) Open() {
	s.open = true
	s.query = ""
	s.selected = 0
}

func (s *state) Close() { s.open = false }

func (s state) IsOpen() bool { return s.open }

// Apply consumes stateful panel actions. Execute and Dismiss are left to the
// composition root because they trigger application workflows.
func (s *state) Apply(action Action) {
	switch action.Kind {
	case QueryChanged:
		s.query = action.Query
		s.selected = 0
	case MoveSelection:
		s.selected = max(0, action.Index)
	}
}

func (s state) ViewModel(commands []Command) ViewModel {
	commands = filter(s.query, commands)
	return ViewModel{Query: s.query, Selected: clamp(s.selected, len(commands)), Commands: commands}
}

func Render(model ViewModel, dispatch func(Action)) {
	c := ui.Current()
	// TODO(mygo 1.0):  (left as it is: the if has an init, an else, or leaves the function)
	// TODO(mygo 1.0): c.Shortcut(mods, key) is gone: use ui.Shortcut(mods, key, func() { … })
	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	if c.Shortcut(0, ui.KeyEscape) {
		dispatchAction(dispatch, Action{Kind: Dismiss})
		return
	}
	selected := clamp(model.Selected, len(model.Commands))
	ui.Shortcut(0, ui.KeyUp, func() {
		if selected > 0 {
			dispatchAction(dispatch, Action{Kind: MoveSelection, Index: selected - 1})
		}
	})
	ui.Shortcut(0, ui.KeyDown, func() {
		if selected < len(model.Commands)-1 {
			dispatchAction(dispatch, Action{Kind: MoveSelection, Index: selected + 1})
		}
	})

	palette.Render(palette.Shell{
		Query:       model.Query,
		Placeholder: i18n.CommandPalettePlaceholder(),
		Label:       i18n.CommandPaletteTitle(),
		CountText:   i18n.CommandPaletteCount(len(model.Commands)),
		EmptyText:   i18n.CommandPaletteNoMatch(),
		RowCount:    len(model.Commands),
		Limit:       12,
		Selected:    selected,
		RowHeight:   30,
		RowGap:      8,
		OnQuery: func(query string) {
			dispatchAction(dispatch, Action{Kind: QueryChanged, Query: query})
		},
		OnSubmit: func() { dispatchAction(dispatch, executeSelected(model.Commands, selected)) },
		OnRowClick: func(index int) {
			dispatchAction(dispatch, Action{Kind: Execute, ID: model.Commands[index].ID})
		},
		Row: func(index int, _ bool) {
			command := model.Commands[index]
			ui.Text(command.Name).Style(style.FontSize(12.5), style.TextColor(style.Palette.Text), style.SingleLine(true), style.Ellipsis("…"))
			if command.Hint != "" {
				ui.Spacer()
				ui.Text(command.Hint).Style(style.FontSize(10.5), style.TextColor(style.Palette.TextMuted))
			}
		},
	})
}

func executeSelected(commands []Command, selected int) Action {
	if len(commands) == 0 {
		return Action{Kind: Dismiss}
	}
	return Action{Kind: Execute, ID: commands[clamp(selected, len(commands))].ID}
}

func clamp(index, count int) int {
	if count == 0 {
		return 0
	}
	return max(0, min(index, count-1))
}

func dispatchAction(dispatch func(Action), action Action) {
	if dispatch != nil {
		dispatch(action)
	}
}
