package palette

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	paletteui "github.com/wheregrassdreams/tarn/internal/ui/palette"
	"github.com/wheregrassdreams/tarn/search/quickopen"
	"strings"
)

// The command palette renders an application-projected command list and
// translates search, selection, execution, and dismissal input into actions.
// Command availability and effects remain with the caller.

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

type CommandPaletteView struct {
	Query    string
	Selected int
	Commands []Command
}

type CommandPaletteActionKind uint8

const (
	CommandPaletteQueryChanged CommandPaletteActionKind = iota + 1
	CommandPaletteMoveSelection
	CommandPaletteExecute
	CommandPaletteDismiss
)

type CommandPaletteAction struct {
	Kind  CommandPaletteActionKind
	Query string
	Index int
	ID    CommandID
}

// commandPaletteState owns the command palette's transient presentation commandPaletteState. The root
// application supplies command data and handles the resulting use cases.
type commandPaletteState struct {
	open     bool
	query    string
	selected int
}

// Handle keeps transient command-palette state inside this panel package.
// The composition root may route events through it without retaining the
// panel's concrete state object.
type Handle struct{ state *commandPaletteState }

func NewHandle() Handle { return Handle{state: &commandPaletteState{}} }

func (h *Handle) ensureState() *commandPaletteState {
	if h.state == nil {
		h.state = &commandPaletteState{}
	}
	return h.state
}

func (h *Handle) Open()                        { h.ensureState().Open() }
func (h *Handle) Close()                       { h.ensureState().Close() }
func (h Handle) IsOpen() bool                  { return h.state != nil && h.state.IsOpen() }
func (h *Handle) Apply(a CommandPaletteAction) { h.ensureState().Apply(a) }
func (h Handle) ViewModel(c []Command) CommandPaletteView {
	if h.state == nil {
		return CommandPaletteView{Commands: filter("", c)}
	}
	return h.state.ViewModel(c)
}

func (s *commandPaletteState) Open() {
	s.open = true
	s.query = ""
	s.selected = 0
}

func (s *commandPaletteState) Close() { s.open = false }

func (s commandPaletteState) IsOpen() bool { return s.open }

// Apply consumes stateful panel actions. Execute and Dismiss are left to the
// composition root because they trigger application workflows.
func (s *commandPaletteState) Apply(action CommandPaletteAction) {
	switch action.Kind {
	case CommandPaletteQueryChanged:
		s.query = action.Query
		s.selected = 0
	case CommandPaletteMoveSelection:
		s.selected = max(0, action.Index)
	}
}

func (s commandPaletteState) ViewModel(commands []Command) CommandPaletteView {
	commands = filter(s.query, commands)
	return CommandPaletteView{Query: s.query, Selected: paletteui.NewList(len(commands), s.selected).Clamp(), Commands: commands}
}

func RenderCommandPalette(model CommandPaletteView, dispatch func(CommandPaletteAction)) {
	selected := paletteui.NewList(len(model.Commands), model.Selected).Clamp()
	keymap := paletteui.Keymap{
		Up:      paletteui.Binding{Key: ui.KeyUp},
		Down:    paletteui.Binding{Key: ui.KeyDown},
		Confirm: paletteui.Binding{Key: ui.KeyEnter},
		Dismiss: paletteui.Binding{Key: ui.KeyEscape},
	}
	keymap.Bind(func(verb paletteui.Verb) {
		switch verb {
		case paletteui.VerbUp, paletteui.VerbDown:
			// The command palette moves from the selection its model
			// rendered, not from a row an earlier key moved within the same
			// frame: the filtered model is what the arrows read.
			if next, moved := paletteui.NewList(len(model.Commands), selected).Move(verb.Step()); moved {
				dispatchAction(dispatch, CommandPaletteAction{Kind: CommandPaletteMoveSelection, Index: next})
			}
		case paletteui.VerbDismiss:
			dispatchAction(dispatch, CommandPaletteAction{Kind: CommandPaletteDismiss})
		}
	}, paletteui.VerbUp, paletteui.VerbDown, paletteui.VerbDismiss)

	paletteui.Render(paletteui.Shell{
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
			dispatchAction(dispatch, CommandPaletteAction{Kind: CommandPaletteQueryChanged, Query: query})
		},
		OnSubmit: func() { dispatchAction(dispatch, executeSelected(model.Commands, selected)) },
		OnRowClick: func(index int) {
			dispatchAction(dispatch, CommandPaletteAction{Kind: CommandPaletteExecute, ID: model.Commands[index].ID})
		},
		OnDismiss: func() {
			dispatchAction(dispatch, CommandPaletteAction{Kind: CommandPaletteDismiss})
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

// executeSelected is the Enter intent for the clamped row Render read; an
// empty list dismisses.
func executeSelected(commands []Command, selected int) CommandPaletteAction {
	if len(commands) == 0 {
		return CommandPaletteAction{Kind: CommandPaletteDismiss}
	}
	return CommandPaletteAction{Kind: CommandPaletteExecute, ID: commands[selected].ID}
}

func dispatchAction(dispatch func(CommandPaletteAction), action CommandPaletteAction) {
	if dispatch != nil {
		dispatch(action)
	}
}

const (
	DocumentNew         CommandID = "document.new"
	DocumentSave        CommandID = "document.save"
	DocumentSaveAs      CommandID = "document.save-as"
	WorkspaceSearch     CommandID = "workspace.search"
	WorkspaceQuickOpen  CommandID = "workspace.quick-open"
	DocumentOpenFile    CommandID = "document.open-file"
	WorkspaceOpenFolder CommandID = "workspace.open-folder"
	WorkspaceNewFile    CommandID = "workspace.new-file"
	WorkspaceNewFolder  CommandID = "workspace.new-folder"
	PanelFiles          CommandID = "panel.files"
	PanelOutline        CommandID = "panel.outline"
	WorkspaceSearchAll  CommandID = "workspace.search-all"
	AppSettings         CommandID = "app.settings"
	PanelAssistant      CommandID = "panel.ai-assistant"
	// UndoTypeRename reverses the last vault-wide type rename. The root adds
	// it only while an undoable run exists, since it is not a capability the
	// catalog can decide on its own.
	UndoTypeRename CommandID = "vault.undo-type-rename"
)

// Catalog returns the commands available in the current workbench state.
// Availability and localized labels are owned by the command-palette feature;
// the caller only supplies cross-feature capability facts.
func Catalog(assistantEnabled bool) []Command {
	commands := []Command{
		{ID: DocumentNew, Name: i18n.DocumentNew(), Hint: "⌘N"},
		{ID: DocumentSave, Name: i18n.MenuSave(), Hint: "⌘S"},
		{ID: DocumentSaveAs, Name: i18n.CommonSaveAs(), Hint: "⇧⌘S"},
		{ID: WorkspaceSearch, Name: i18n.MenuWorkspaceSearch(), Hint: "⌘O"},
		{ID: WorkspaceQuickOpen, Name: i18n.WorkspaceQuickOpenPath()},
		{ID: DocumentOpenFile, Name: i18n.CommonOpenFile()},
		{ID: WorkspaceOpenFolder, Name: i18n.CommonOpenFolder(), Hint: "⇧⌘O"},
		{ID: WorkspaceNewFile, Name: i18n.PaletteNewFile()},
		{ID: WorkspaceNewFolder, Name: i18n.PaletteNewFolder()},
		{ID: PanelFiles, Name: i18n.WorkspaceFilePanel()},
		{ID: PanelOutline, Name: i18n.WorkspaceOutlinePanel()},
		{ID: WorkspaceSearchAll, Name: i18n.MenuSearchWorkspace(), Hint: "⇧⌘F"},
		{ID: AppSettings, Name: i18n.MenuSettings()},
	}
	if assistantEnabled {
		commands = append(commands, Command{ID: PanelAssistant, Name: i18n.AiAssistantPanel()})
	}
	return commands
}

// CommandPaletteController owns the command palette's transient interaction state and the command
// candidates supplied by the composition root. It projects candidates for the
// view and returns typed intent; it never owns command availability or effects.
type CommandPaletteController struct {
	state    Handle
	commands []Command
}

func NewCommandPaletteController() *CommandPaletteController {
	return &CommandPaletteController{state: NewHandle()}
}

// Open replaces the candidate snapshot and opens a fresh query session.
func (h *CommandPaletteController) Open(commands []Command) {
	h.SetCommands(commands)
	h.state.Open()
}

// SetCommands refreshes candidates without changing query or selection state.
func (h *CommandPaletteController) SetCommands(commands []Command) {
	h.ensureState()
	h.commands = append(h.commands[:0], commands...)
}

func (h *CommandPaletteController) Close() {
	h.ensureState()
	h.state.Close()
}

func (h *CommandPaletteController) IsOpen() bool { return h != nil && h.state.IsOpen() }

// ViewModel returns the current filtered and selected command projection.
func (h *CommandPaletteController) ViewModel() CommandPaletteView {
	if h == nil {
		return CommandPaletteView{}
	}
	return h.state.ViewModel(h.commands)
}

// Apply consumes presentation actions and returns only intents that the root
// must route. Query and selection changes remain inside this feature. Execute
// is accepted only for a currently visible candidate and carries its stable ID.
func (h *CommandPaletteController) Apply(action CommandPaletteAction) CommandPaletteAction {
	if h == nil {
		return CommandPaletteAction{}
	}
	switch action.Kind {
	case CommandPaletteQueryChanged, CommandPaletteMoveSelection:
		h.state.Apply(action)
		return CommandPaletteAction{}
	case CommandPaletteDismiss:
		h.Close()
		return CommandPaletteAction{Kind: CommandPaletteDismiss}
	case CommandPaletteExecute:
		for _, command := range h.ViewModel().Commands {
			if action.ID != "" && command.ID == action.ID {
				h.Close()
				return CommandPaletteAction{Kind: CommandPaletteExecute, ID: command.ID}
			}
		}
	}
	return CommandPaletteAction{}
}

// Render renders the current projection and dispatches typed root intents when
// the user selects a command or dismisses the palette. The callback carries no
// app-specific behavior and may only route the resulting action.
func (h *CommandPaletteController) Render(dispatch func(CommandPaletteAction)) {
	if h == nil || !h.IsOpen() {
		return
	}
	RenderCommandPalette(h.ViewModel(), func(action CommandPaletteAction) {
		if routed := h.Apply(action); routed.Kind != 0 {
			if dispatch != nil {
				dispatch(routed)
			}
		}
	})
}

func (h *CommandPaletteController) ensureState() {
	if h.state.state == nil {
		h.state = NewHandle()
	}
}
