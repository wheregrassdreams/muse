// Package text implements Muse's independent, headless text editing engine.
//
// Text owns a UTF-8 buffer, a directional selection, transactions, position
// mapping, undo/redo, and toolkit-neutral command/keymap contracts. It does not
// import the block editor, a UI toolkit, Markdown, persistence, or a sync
// implementation. The package can be used on its own for raw-text editing.
package text
