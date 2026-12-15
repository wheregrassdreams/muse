// Package palette renders the Quick Open and command palettes. Search ranking
// and catalog construction are provided by the caller; this package owns only
// presentation and input translation.
//
// The whole feature lives here: the palette's row and view-model contract, the
// controller that owns the hosted surface lifecycle, the content that keeps
// query and selection private to the transient overlay, the vault-backed
// candidate source, and the workbench adapter that assembles them.
package palette

import (
	"errors"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	paletteui "github.com/wheregrassdreams/tarn/internal/ui/palette"
	hosting "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	searchquickopen "github.com/wheregrassdreams/tarn/search/quickopen"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
)

// The palette contract and the narrow capabilities it needs: the row shape a
// candidate source supplies, the revision that invalidates it, the typed
// actions the view dispatches, and the two host interfaces the feature talks
// through.

type Row struct {
	Path, Title               string
	PathText                  string
	TitleMatches, PathMatches []int
}

type Rows interface {
	Len() int
	At(int) Row
}

// Revision describes changes to the candidate catalog independent of the
// current query. The controller refreshes its row projection when either the
// query or this revision changes.
type Revision struct {
	Catalog uint64
	Index   uint64
}

// CandidateSource supplies pre-ranked rows from the application/search
// layers. Quick Open owns query presentation and selection, not matching.
type CandidateSource interface {
	Rows(query string) Rows
	Revision() Revision
}

type QuickOpenView struct {
	State    quickOpenState
	Rows     Rows
	FileIcon *ui.SVG
	IconTint style.Color
}

type quickOpenState struct {
	Open     bool
	Query    string
	Selected int
}

type QuickOpenActionKind uint8

const (
	QuickOpenQueryChanged QuickOpenActionKind = iota + 1
	QuickOpenMoveSelection
	QuickOpenOpenSelection
	QuickOpenDismiss
)

type QuickOpenAction struct {
	Kind  QuickOpenActionKind
	Query string
	Index int
}

// WindowHost is the narrow hosted-window capability used by Quick Open. The
// application supplies its workbench manager; this feature owns the content
// lifecycle and placement request but not the manager implementation.
type WindowHost interface {
	Open(hosting.Content, hosting.Placement) (hosting.Handle, error)
	Close(hosting.Handle) error
	Contains(hosting.Handle) bool
}

// VaultQuickOpen is the narrow application capability Quick Open needs. The
// vault owns candidate construction and matching; this feature adapts its
// ranked value results to the palette's row contract.
type VaultQuickOpen interface {
	QuickOpen(string) []searchquickopen.Match
	Snapshot() applicationvault.SessionSnapshot
}

// Controller and its options: the hosted surface lifecycle, driven by the
// workbench's window manager.

var ErrWindowHostUnavailable = errors.New("quick open window host is unavailable")

// ControllerOptions contains feature inputs and application callbacks. Rows
// are already ranked by the candidate source; this package never implements
// a second matcher.
type ControllerOptions struct {
	Candidates CandidateSource
	FileIcon   *ui.SVG
	IconTint   func(*ui.Theme) style.Color
	Windows    WindowHost
	Placement  hosting.Placement
	OnOpen     func(path string)
	OnClose    func()
}

// QuickOpenController owns Quick Open's hosted surface lifecycle. It does not retain
// App or any application/domain object.
type QuickOpenController struct {
	options ControllerOptions
	handle  hosting.Handle
	content *Content
}

// SetVault replaces the live vault behind this controller's candidate source.
// Workspace changes keep the same overlay host while switching candidate data.
func (c *QuickOpenController) SetVault(vault VaultQuickOpen) {
	if c == nil {
		return
	}
	source, ok := c.options.Candidates.(*VaultCandidates)
	if ok && source != nil {
		source.SetVault(vault)
	}
}

func NewQuickOpenController(options ControllerOptions) *QuickOpenController {
	return &QuickOpenController{options: options}
}

func (c *QuickOpenController) Open() error {
	if c == nil || c.options.Windows == nil {
		return ErrWindowHostUnavailable
	}
	if c.content != nil {
		if err := c.Close(); err != nil {
			return err
		}
	}
	opened := false
	var content *Content
	content = NewContent(SurfaceOptions{
		Candidates: c.options.Candidates,
		FileIcon:   c.options.FileIcon,
		IconTint:   c.options.IconTint,
		OnOpen:     c.options.OnOpen,
		OnClose: func() {
			if c.content == content {
				c.content = nil
				c.handle = hosting.Handle{}
			}
			if opened && c.options.OnClose != nil {
				c.options.OnClose()
			}
		},
	})
	handle, err := c.options.Windows.Open(content, c.options.Placement)
	if err != nil {
		content.Close()
		return err
	}
	opened = true
	c.content = content
	c.handle = handle
	return nil
}

func (c *QuickOpenController) Close() error {
	if c == nil || c.content == nil {
		return nil
	}
	if c.options.Windows != nil && !c.handle.IsZero() && c.options.Windows.Contains(c.handle) {
		return c.options.Windows.Close(c.handle)
	}
	c.content.Close()
	return nil
}

func (c *QuickOpenController) IsOpen() bool {
	return c != nil && c.options.Windows != nil && !c.handle.IsZero() && c.options.Windows.Contains(c.handle)
}

// Content: the transient surface itself. It keeps query and selection private,
// projects ranked candidates into rows, and forwards typed actions.

type SurfaceOptions struct {
	Candidates CandidateSource
	FileIcon   *ui.SVG
	IconTint   func(*ui.Theme) style.Color
	OnOpen     func(path string)
	OnClose    func()
}

// Content keeps query and selection private to the transient Quick Open
// surface. Candidate construction and ranking remain with the caller.
type Content struct {
	state    quickOpenState
	options  SurfaceOptions
	controls hosting.Controls
	closed   bool
	rows     Rows
	rowsKey  Revision
	rowsFor  string
	hasRows  bool
	// rev changes when the rows or their selection do: the retained
	// palette is made again from it.
	rev *ui.Signal[uint64]
}

func NewContent(options SurfaceOptions) *Content {
	return &Content{state: quickOpenState{Open: true}, options: options}
}

func (s *Content) Bind(controls hosting.Controls) { s.controls = controls }

func (s *Content) Render() {
	if s == nil || s.closed {
		return
	}
	if s.rev == nil {
		s.rev = ui.NewSignal(uint64(0))
	}
	// The candidate source is a live value, not a signal: a frame loop
	// notices a new revision and rebuilds the rows, as the old per-frame
	// render did.
	ui.OnFrame(func(ui.Frame) bool {
		if s == nil || s.closed || s.options.Candidates == nil {
			return false
		}
		if s.options.Candidates.Revision() != s.rowsKey {
			// Leave rowsKey to the build below: it is what notices the
			// new revision and asks the source for its rows.
			s.rev.Set(s.rev.Peek() + 1)
		}
		return true
	})
	ui.Dynamic(func() {
		s.rev.Get()
		c := ui.Current()
		rowsKey := Revision{}
		if s.options.Candidates != nil {
			rowsKey = s.options.Candidates.Revision()
		}
		if !s.hasRows || s.rowsFor != s.state.Query || s.rowsKey != rowsKey {
			s.rowsFor, s.rowsKey, s.hasRows = s.state.Query, rowsKey, true
			s.rows = nil
			if s.options.Candidates != nil {
				s.rows = s.options.Candidates.Rows(s.state.Query)
			}
		}
		rows := s.rows
		tint := style.Color{}
		if s.options.IconTint != nil {
			tint = s.options.IconTint(c.Theme())
		}
		RenderQuickOpen(QuickOpenView{State: s.state, Rows: rows, FileIcon: s.options.FileIcon, IconTint: tint}, func(action QuickOpenAction) {
			switch action.Kind {
			case QuickOpenQueryChanged:
				s.state.Query = action.Query
				s.state.Selected = 0
			case QuickOpenMoveSelection:
				s.state.Selected = action.Index
			case QuickOpenOpenSelection:
				if rows != nil && action.Index >= 0 && action.Index < rows.Len() && s.options.OnOpen != nil {
					if s.controls != nil {
						s.controls.CloseSelf()
					}
					s.options.OnOpen(rows.At(action.Index).Path)
				}
			case QuickOpenDismiss:
				if s.controls != nil {
					s.controls.CloseSelf()
				}
			}
			s.rev.Set(s.rev.Peek() + 1)
		})
	})
}

func (s *Content) Close() {
	if s == nil || s.closed {
		return
	}
	s.closed = true
	s.state = quickOpenState{}
	s.rows = nil
	s.hasRows = false
	if s.options.OnClose != nil {
		s.options.OnClose()
	}
}

func (s *Content) Focused() {}
func (s *Content) Blurred() {}

var _ hosting.Content = (*Content)(nil)
var _ hosting.Bindable = (*Content)(nil)
var _ hosting.FocusLifecycle = (*Content)(nil)

// Vault candidates: a live candidate source over the application vault. It can
// swap the vault behind it when the workspace changes.

// VaultCandidates is a live candidate source whose session can be replaced
// when the active vault changes. It retains no NativeUI root or view state.
type VaultCandidates struct {
	mu    sync.RWMutex
	vault VaultQuickOpen
}

func NewVaultCandidates(vault VaultQuickOpen) *VaultCandidates {
	return &VaultCandidates{vault: vault}
}

func (s *VaultCandidates) SetVault(vault VaultQuickOpen) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.vault = vault
	s.mu.Unlock()
}

func (s *VaultCandidates) Rows(query string) Rows {
	vault := s.currentVault()
	if vault == nil {
		return vaultRows(nil)
	}
	snapshot := vault.Snapshot()
	if !snapshot.Ready {
		return vaultRows(nil)
	}
	matches := vault.QuickOpen(query)
	rows := make(vaultRows, 0, len(matches))
	for _, match := range matches {
		rows = append(rows, Row{
			Path: match.Path, Title: match.Title, PathText: match.PathText,
			TitleMatches: append([]int(nil), match.TitleMatches...),
			PathMatches:  append([]int(nil), match.PathMatches...),
		})
	}
	return rows
}

func (s *VaultCandidates) Revision() Revision {
	vault := s.currentVault()
	if vault == nil {
		return Revision{}
	}
	snapshot := vault.Snapshot()
	return Revision{Catalog: snapshot.FilesRevision, Index: snapshot.IndexRevision}
}

func (s *VaultCandidates) currentVault() VaultQuickOpen {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	vault := s.vault
	s.mu.RUnlock()
	return vault
}

type vaultRows []Row

func (rows vaultRows) Len() int     { return len(rows) }
func (rows vaultRows) At(i int) Row { return rows[i] }

var _ CandidateSource = (*VaultCandidates)(nil)

// Native adapter: the workbench-facing constructor that wires vault
// candidates, the shared file icon, and modal overlay placement.

// NativePorts are the workbench capabilities needed to present Quick Open.
// Vault candidate construction, shared icon choice and overlay placement are
// adapted here so the composition root only routes a selected path.
type NativePorts struct {
	Vault   VaultQuickOpen
	Windows WindowHost
	OnOpen  func(path string)
	OnClose func()
}

func NewNativeHost(ports NativePorts) *QuickOpenController {
	return NewQuickOpenController(ControllerOptions{
		Candidates: NewVaultCandidates(ports.Vault),
		FileIcon:   componenticons.File(),
		IconTint:   func(theme *ui.Theme) style.Color { return theme.TextMuted },
		Windows:    ports.Windows,
		Placement:  hosting.Placement{Host: "main", Layer: hosting.ModalOverlay},
		OnOpen:     ports.OnOpen,
		OnClose:    ports.OnClose,
	})
}

// View: rows rendered through the shared palette shell, plus the run-based
// highlight that washes matched characters.

func RenderQuickOpen(model QuickOpenView, dispatch func(QuickOpenAction)) {
	count := 0
	if model.Rows != nil {
		count = model.Rows.Len()
	}
	list := paletteui.NewList(count, model.State.Selected)
	selected := model.State.Selected
	// Shift is not part of either binding: Ctrl-N/Ctrl-P match only with
	// exactly Ctrl, as they did before the key map was shared.
	keymap := paletteui.Keymap{
		Up:      paletteui.Binding{Mods: ui.Ctrl, Key: ui.KeyP},
		Down:    paletteui.Binding{Mods: ui.Ctrl, Key: ui.KeyN},
		Confirm: paletteui.Binding{Key: ui.KeyEnter},
		Dismiss: paletteui.Binding{Key: ui.KeyEscape},
	}
	keymap.Bind(func(verb paletteui.Verb) {
		if verb == paletteui.VerbDismiss {
			dispatch(QuickOpenAction{Kind: QuickOpenDismiss})
		}
	}, paletteui.VerbDismiss)

	paletteui.Render(paletteui.Shell{
		Query:       model.State.Query,
		Placeholder: i18n.QuickOpenPlaceholder(),
		Label:       i18n.QuickOpenTitle(),
		CountText:   i18n.QuickOpenCount(count),
		EmptyText:   i18n.QuickOpenNoMatch(),
		RowCount:    count,
		Limit:       12,
		Selected:    selected,
		RowHeight:   42,
		RowGap:      9,
		OnQuery:     func(query string) { dispatch(QuickOpenAction{Kind: QuickOpenQueryChanged, Query: query}) },
		OnSubmit: func() {
			dispatch(QuickOpenAction{Kind: QuickOpenOpenSelection, Index: selected})
		},
		OnTextKey: func(k ui.TextKey) bool {
			step := keymap.ResolveText(k).Step()
			if step == 0 || count == 0 {
				return false
			}
			// A step past either end keeps the selection and still consumes
			// the key, as it did before the list was shared.
			selected, _ = list.Move(step)
			dispatch(QuickOpenAction{Kind: QuickOpenMoveSelection, Index: selected})
			return true
		},
		OnRowClick: func(index int) {
			selected = list.Select(index)
			dispatch(QuickOpenAction{Kind: QuickOpenOpenSelection, Index: index})
		},
		OnDismiss: func() {
			dispatch(QuickOpenAction{Kind: QuickOpenDismiss})
		},
		Row: func(index int, _ bool) {
			row := model.Rows.At(index)
			// TODO(mygo 1.0): .TextColor(model.IconTint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(model.FileIcon).Style(style.Width(13), style.Height(13), style.TextColor(model.IconTint))
			ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
				highlight(row.Title, row.TitleMatches, style.Palette.Text, style.Palette.Accent, 12.5)
				highlight(row.PathText, row.PathMatches, style.Palette.TextMuted, style.Palette.Accent, 10.5)
			})
		},
	})
}

func highlight(text string, matches []int, color, accent style.Color, size float32) ui.Element {
	runes := []rune(text)
	if len(matches) == 0 {
		return ui.RichText(func() { ui.Text(text) }).Style(style.FontSize(size), style.TextColor(color), style.SingleLine(true), style.Ellipsis("…"))
	}
	spans := make([]ui.Span, 0, len(matches)*2+1)
	start := 0
	for i := 0; i < len(matches); {
		first := matches[i]
		if first > start {
			spans = append(spans, ui.Span{Text: string(runes[start:first])})
		}
		end := first + 1
		i++
		for i < len(matches) && matches[i] == end {
			end++
			i++
		}
		spans = append(spans, ui.Span{Text: string(runes[first:end]), Style: style.Of(style.TextColor(accent), style.Background(style.RGBA(accent.R, accent.G, accent.B, 0.18)), style.Radius(2))})
		start = end
	}
	if start < len(runes) {
		spans = append(spans, ui.Span{Text: string(runes[start:])})
	}
	return ui.Spans(spans).Style(style.FontSize(size), style.TextColor(color), style.SingleLine(true), style.Ellipsis("…"))
}
