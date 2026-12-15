// Package commands provides standard editing commands for text.Session.
package commands

import (
	"errors"
	"unicode/utf8"

	"github.com/wheregrassdreams/tarn/editor/core/text"
)

const (
	Insert        = "text.insert"
	Backspace     = "text.backspace"
	Delete        = "text.delete"
	MoveLeft      = "text.move-left"
	MoveRight     = "text.move-right"
	MoveLineStart = "text.line-start"
	MoveLineEnd   = "text.line-end"
	Undo          = "text.undo"
	Redo          = "text.redo"
)

// RegisterStandard adds the basic character editing and caret commands.
// Higher-level navigation, word motions, and modal behavior remain opt-in.
func RegisterStandard(registry *text.Commands) error {
	for _, c := range []text.Command{
		text.CommandFunc{ID: Insert, Do: insert},
		text.CommandFunc{ID: Backspace, Do: backspace},
		text.CommandFunc{ID: Delete, Do: deleteForward},
		text.CommandFunc{ID: MoveLeft, Do: moveLeft},
		text.CommandFunc{ID: MoveRight, Do: moveRight},
		text.CommandFunc{ID: MoveLineStart, Do: lineStart},
		text.CommandFunc{ID: MoveLineEnd, Do: lineEnd},
		text.CommandFunc{ID: Undo, Do: undo},
		text.CommandFunc{ID: Redo, Do: redo},
	} {
		if err := registry.Register(c); err != nil {
			return err
		}
	}
	return nil
}

func insert(s *text.Session, in text.Intent) error {
	if in.Text == "" || !utf8.ValidString(in.Text) {
		return errors.New("text: insert command requires valid UTF-8 text")
	}
	state := s.Snapshot()
	sel := state.Selection()
	tx := state.Transaction()
	tx.Replace(sel.Range(), in.Text)
	tx.Group = "typing"
	_, err := s.Apply(tx)
	return err
}

func backspace(s *text.Session, _ text.Intent) error     { return deleteRange(s, true) }
func deleteForward(s *text.Session, _ text.Intent) error { return deleteRange(s, false) }

func deleteRange(s *text.Session, backward bool) error {
	state := s.Snapshot()
	src := state.View()
	sel := state.Selection()
	r := sel.Range()
	if r.Empty() {
		if backward {
			if r.From == 0 {
				return nil
			}
			r.From = previousRune(src, r.From)
		} else {
			if int(r.To) >= src.Len() {
				return nil
			}
			r.To = nextRune(src, r.To)
		}
	}
	tx := state.Transaction()
	tx.Replace(r, "")
	tx.SetSelection(text.Cursor(r.From))
	tx.Group = "delete"
	_, err := s.Apply(tx)
	return err
}

func moveLeft(s *text.Session, _ text.Intent) error {
	state := s.Snapshot()
	src := state.View()
	pos := state.Selection().Head
	if !state.Selection().Empty() {
		pos = state.Selection().Range().From
	} else if pos > 0 {
		pos = previousRune(src, pos)
	}
	return s.SetSelection(text.Cursor(pos))
}

func moveRight(s *text.Session, _ text.Intent) error {
	state := s.Snapshot()
	src := state.View()
	pos := state.Selection().Head
	if !state.Selection().Empty() {
		pos = state.Selection().Range().To
	} else if int(pos) < src.Len() {
		pos = nextRune(src, pos)
	}
	return s.SetSelection(text.Cursor(pos))
}

func lineStart(s *text.Session, _ text.Intent) error {
	state := s.Snapshot()
	src := state.View()
	pos := state.Selection().Head
	if i := src.LastIndexByte('\n', pos); i >= 0 {
		pos = text.Offset(i + 1)
	} else {
		pos = 0
	}
	return s.SetSelection(text.Cursor(pos))
}

func lineEnd(s *text.Session, _ text.Intent) error {
	state := s.Snapshot()
	src := state.View()
	pos := state.Selection().Head
	if i := src.IndexByte('\n', pos); i >= 0 {
		pos = i
	} else {
		pos = text.Offset(src.Len())
	}
	return s.SetSelection(text.Cursor(pos))
}

func undo(s *text.Session, _ text.Intent) error { s.Undo(); return nil }
func redo(s *text.Session, _ text.Intent) error { s.Redo(); return nil }

func previousRune(src text.View, pos text.Offset) text.Offset {
	return src.PreviousGrapheme(pos)
}

func nextRune(src text.View, pos text.Offset) text.Offset {
	return src.NextGrapheme(pos)
}
