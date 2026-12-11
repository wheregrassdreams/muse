// Package menu is the one description of the editor's user-visible command
// menus. The in-editor context menu and the platform's native menu both read
// these items and call the same editor command; only the toolkit shell differs.
package menu

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
)

// ID names one menu command. It is stable across menus, shortcuts and the
// native edit menu.
type ID string

const (
	Copy       ID = "edit.copy"
	Cut        ID = "edit.cut"
	Paste      ID = "edit.paste"
	PastePlain ID = "edit.paste-plain"

	Bold      ID = "format.bold"
	Italic    ID = "format.italic"
	Underline ID = "format.underline"
	Strike    ID = "format.strike"
	Code      ID = "format.code"
	Highlight ID = "format.highlight"
	Link      ID = "format.link"

	Quote         ID = "paragraph.quote"
	OrderedList   ID = "paragraph.ordered-list"
	UnorderedList ID = "paragraph.unordered-list"
	TaskList      ID = "paragraph.task-list"
	CodeBlock     ID = "paragraph.code-block"
	MathBlock     ID = "paragraph.math-block"
	Table         ID = "paragraph.table"
	Rule          ID = "paragraph.rule"
	Heading1      ID = "paragraph.heading-1"
	Heading2      ID = "paragraph.heading-2"
	Heading3      ID = "paragraph.heading-3"
	Heading4      ID = "paragraph.heading-4"
	Heading5      ID = "paragraph.heading-5"
	Heading6      ID = "paragraph.heading-6"
	Body          ID = "paragraph.body"
)

// Item is one menu row. Level is the heading level for heading/body rows.
type Item struct {
	ID          ID
	Level       int
	Label       func() string
	Mods        ui.Modifiers
	Key         ui.Key
	HasShortcut bool
	Separator   bool
}

// Clipboard is the selection clipboard group.
func Clipboard() []Item {
	return []Item{
		{ID: Cut, Label: i18n.CommonCutAction, Mods: ui.Cmd, Key: ui.KeyX, HasShortcut: true},
		{ID: Copy, Label: i18n.CommonCopyAction, Mods: ui.Cmd, Key: ui.KeyC, HasShortcut: true},
		{ID: Paste, Label: i18n.CommonPasteAction, Mods: ui.Cmd, Key: ui.KeyV, HasShortcut: true},
		{ID: PastePlain, Label: i18n.CommonPastePlainText, Mods: ui.Cmd | ui.Shift, Key: ui.KeyV, HasShortcut: true},
	}
}

// Format is the inline formatting submenu.
func Format() []Item {
	return []Item{
		{ID: Bold, Label: i18n.FormatBold, Mods: ui.Cmd, Key: ui.KeyB, HasShortcut: true},
		{ID: Italic, Label: i18n.FormatItalic, Mods: ui.Cmd, Key: ui.KeyI, HasShortcut: true},
		{ID: Underline, Label: i18n.FormatUnderline, Mods: ui.Cmd, Key: ui.KeyU, HasShortcut: true},
		{ID: Strike, Label: i18n.FormatStrike, Mods: ui.Cmd | ui.Shift, Key: ui.KeyX, HasShortcut: true},
		{ID: Code, Label: i18n.FormatInlineCode, Mods: ui.Cmd, Key: ui.KeyE, HasShortcut: true},
		{ID: Highlight, Label: i18n.FormatHighlight, Mods: ui.Cmd | ui.Shift, Key: ui.KeyH, HasShortcut: true},
		{ID: Link, Label: i18n.FormatLink, Mods: ui.Cmd, Key: ui.KeyK, HasShortcut: true},
	}
}

// Paragraph is the paragraph submenu, in display order. Separators are part
// of the model so both menus keep the same groups.
func Paragraph() []Item {
	return []Item{
		{ID: Heading1, Level: 1, Label: i18n.ParagraphHeading1},
		{ID: Heading2, Level: 2, Label: i18n.ParagraphHeading2},
		{ID: Heading3, Level: 3, Label: i18n.ParagraphHeading3},
		{ID: Heading4, Level: 4, Label: i18n.ParagraphHeading4},
		{ID: Heading5, Level: 5, Label: i18n.ParagraphHeading5},
		{ID: Heading6, Level: 6, Label: i18n.ParagraphHeading6},
		{ID: Body, Label: i18n.ParagraphBody},
		{Separator: true},
		{ID: Quote, Label: i18n.ParagraphQuote, Mods: ui.Cmd | ui.Shift, Key: ui.KeyQ, HasShortcut: true},
		{ID: OrderedList, Label: i18n.ParagraphOrderedList, Mods: ui.Cmd | ui.Shift, Key: ui.KeyBracketLeft, HasShortcut: true},
		{ID: UnorderedList, Label: i18n.ParagraphUnorderedList, Mods: ui.Cmd | ui.Shift, Key: ui.KeyBracketRight, HasShortcut: true},
		{ID: TaskList, Label: i18n.ParagraphTaskList},
		{Separator: true},
		{ID: CodeBlock, Label: i18n.ParagraphCodeBlock, Mods: ui.Cmd | ui.Shift, Key: ui.KeyK, HasShortcut: true},
		{ID: MathBlock, Label: i18n.ParagraphMathBlock, Mods: ui.Cmd | ui.Shift, Key: ui.KeyM, HasShortcut: true},
		{ID: Table, Label: i18n.ParagraphTable, Mods: ui.Cmd | ui.Alt, Key: ui.KeyT, HasShortcut: true},
		{ID: Rule, Label: i18n.ParagraphRule},
	}
}
