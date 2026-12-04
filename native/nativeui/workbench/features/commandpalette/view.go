// Package commandpalette shows the application's commands in MyGo's command
// palette. Command availability and effects remain with the caller, which
// supplies the catalog and runs the chosen command.
package commandpalette

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
	"muse/theme"
)

type CommandID string

// Command is one entry of the application's catalog. Hint is the shortcut the
// catalog documents, in the form ("⇧⌘F") the palette draws on the row's end.
type Command struct {
	ID   CommandID
	Name string
	Hint string
}

// item is the palette's view of a command.
func (c Command) item() command.Item {
	return command.Item{ID: string(c.ID), Title: c.Name, Shortcut: shortcutOf(c.Hint)}
}

// shortcutOf reads a catalog hint such as "⌘S" or "⇧⌘F". A hint the palette
// does not know keeps no shortcut, rather than drawing something wrong.
func shortcutOf(hint string) command.Shortcut {
	var mods ui.Modifiers
	var key ui.Key
	for _, r := range hint {
		switch r {
		case '⌘':
			mods |= ui.Cmd
		case '⇧':
			mods |= ui.Shift
		case '⌥':
			mods |= ui.Alt
		case '⌃':
			mods |= ui.Ctrl
		case ' ':
		default:
			if key == 0 {
				key = keyOf(r)
			}
		}
	}
	if key == 0 {
		return command.Shortcut{}
	}
	return command.Shortcut{Mods: mods, Key: key}
}

// keyOf maps the letter or digit a hint names to its key.
func keyOf(r rune) ui.Key {
	switch {
	case r >= 'A' && r <= 'Z':
		return ui.KeyA + ui.Key(r-'A')
	case r >= 'a' && r <= 'z':
		return ui.KeyA + ui.Key(r-'a')
	case r >= '0' && r <= '9':
		return ui.Key0 + ui.Key(r-'0')
	}
	return 0
}

// paletteTheme keeps the palette in Muse's tokens: the chosen row takes the
// app's selected-row tone rather than the accent chip, and the panel keeps the
// window's surface, border and hover.
func paletteTheme(t *ui.Theme) ui.Theme {
	pal := *t
	pal.Accent = theme.RowSelected(t.Dark)
	pal.AccentText = t.Text
	pal.SurfaceHover = theme.RowHover(t.SurfaceHover)
	return pal
}
