package editor

import (
	"github.com/egoist/mygo/ui"
	uieditor "github.com/egoist/mygo/ui/editor"
)

// SourceOptions configures a Source, a code or plain-text editor backed by
// MyGo's code editor (Buffer, State and View).
type SourceOptions struct {
	// Language is a MyGo language name, as MyGo's LanguageNamed knows it
	// (for example "go", "json" or "markdown"). When empty, Path chooses
	// the language by file name.
	Language string
	// Path is a file name or path used to choose the syntax language when
	// Language is empty.
	Path string
	// Bindings adds key bindings or replaces MyGo's default bindings for
	// their keys. Bind a key to uieditor.NoCommand to take it away.
	Bindings []uieditor.Binding
	// Theme overrides MyGo's code theme when non-nil.
	Theme *uieditor.Theme
	// Font overrides MyGo's default monospaced font when non-zero.
	Font uieditor.Font
	// LineHeight is a multiple of the font size (1.5 when 0); TabSize is
	// the width of a tab and an indentation level (the language's, else 4,
	// when 0).
	LineHeight float32
	TabSize    int
	// SoftWrap wraps long lines at the editor's width.
	SoftWrap bool
	// NoLineNumbers hides the gutter's line numbers and NoFolding hides
	// fold markers and turns folding off.
	NoLineNumbers bool
	NoFolding     bool
	// ReadOnly makes the text selectable and copyable, not editable.
	ReadOnly bool
	// Placeholder shows while the text is empty; Label names the editor
	// for assistive technology.
	Placeholder string
	Label       string
	// RenderFindBar replaces MyGo's default find bar when non-nil; nil
	// keeps MyGo's built-in find bar (uieditor.DefaultFindBar), opened with
	// Source.Find or MyGo's find binding (Cmd/Ctrl+F).
	RenderFindBar func(bar ui.Element, f *uieditor.FindBar)
}

// Source is a retained code/text editor backed by MyGo's State and Buffer.
// It is intended for source mode and code files, not Markdown WYSIWYG.
type Source struct {
	state  *uieditor.State
	closed bool
}

// NewSource returns a source editor of text configured by opts. The zero
// SourceOptions value is valid: plain text with MyGo's default key bindings
// and built-in find bar.
func NewSource(text string, opts SourceOptions) *Source {
	buf := uieditor.NewBuffer(text)
	switch {
	case opts.Language != "":
		if lang := uieditor.LanguageNamed(opts.Language); lang != nil {
			buf.SetLanguage(lang)
		}
	case opts.Path != "":
		if lang := uieditor.LanguageFor(opts.Path); lang != nil {
			buf.SetLanguage(lang)
		}
	}
	st := &uieditor.State{
		Buffer:        buf,
		Font:          opts.Font,
		LineHeight:    opts.LineHeight,
		TabSize:       opts.TabSize,
		SoftWrap:      opts.SoftWrap,
		ReadOnly:      opts.ReadOnly,
		Placeholder:   opts.Placeholder,
		Label:         opts.Label,
		Theme:         opts.Theme,
		Bindings:      opts.Bindings,
		NoFolding:     opts.NoFolding,
		RenderFindBar: opts.RenderFindBar,
	}
	if opts.NoLineNumbers {
		st.LineNumbers = uieditor.LineNumbersOff
	}
	return &Source{state: st}
}

// View returns the source editor as a MyGo element. Give it a size, as
// style.Width(style.Fill) and style.Height(style.Fill). A nil or closed
// Source returns the zero element.
func (s *Source) View() ui.Element {
	if s == nil || s.closed || s.state == nil {
		return ui.Element{}
	}
	return uieditor.View(s.state)
}

// Text returns the current text. A nil or closed Source returns "".
func (s *Source) Text() string {
	if s == nil || s.closed || s.state == nil || s.state.Buffer == nil {
		return ""
	}
	return s.state.Buffer.String()
}

// SetText replaces the text and resets the undo history, as opening another
// file does. A nil or closed Source does nothing.
func (s *Source) SetText(text string) {
	if s == nil || s.closed || s.state == nil || s.state.Buffer == nil {
		return
	}
	s.state.Buffer.Reset(text)
	s.state.Refresh()
}

// Find opens MyGo's built-in find bar with query and selects its first
// match after the caret.
func (s *Source) Find(query string) {
	if s == nil || s.closed || s.state == nil {
		return
	}
	s.state.Find(query)
}

// FindMatches returns how many matches the open find bar has and which is
// selected, from 0.
func (s *Source) FindMatches() (count, current int) {
	if s == nil || s.closed || s.state == nil {
		return 0, 0
	}
	return s.state.FindMatches()
}

// Fold folds the lines under line, as the gutter's marker does, and Unfold
// unfolds them. Folded returns the lines folds start at.
func (s *Source) Fold(line int) {
	if s == nil || s.closed || s.state == nil {
		return
	}
	s.state.Fold(line)
}

func (s *Source) Unfold(line int) {
	if s == nil || s.closed || s.state == nil {
		return
	}
	s.state.Unfold(line)
}

func (s *Source) Folded() []int {
	if s == nil || s.closed || s.state == nil {
		return nil
	}
	return s.state.Folded()
}

// Close releases the source editor's references to its state. It is safe
// to call more than once and safe on a nil Source.
func (s *Source) Close() {
	if s == nil || s.closed {
		return
	}
	s.closed = true
	s.state = nil
}
