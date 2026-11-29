// Package linkfmt writes what a drop leaves behind: a link for a note, an
// embed for an image. The shape follows the vault's own links — paths from the
// vault root, an alias when the title differs — and a global preference picks
// between wiki links and Markdown links, as Obsidian's "Use [[Wikilinks]]"
// does.
package linkfmt

import (
	"path"
	"strings"

	doctypes "muse/document/types"
	"muse/nativeui/workbench/framework/dnd"
)

// Format is how a link is written.
type Format uint8

const (
	// Wiki writes the vault's own links: [[path|title]], and ![[path]] for an
	// embed. The extension of an image stays, so the embed names the file as
	// it is on disk.
	Wiki Format = iota
	// Markdown writes [title](path), and ![alt](path) for an image.
	Markdown
)

// Link is what inserting item into a document writes. An image embeds, so it
// shows in place; anything else links. A folder, or an empty path, writes
// nothing: there is no link to a place.
func Link(item dnd.Item, format Format) string {
	id := strings.TrimSpace(item.ID)
	if id == "" || item.Kind == dnd.Folder {
		return ""
	}
	title := strings.TrimSpace(item.Label)
	if title == "" {
		title = stem(id)
	}
	image := item.Kind == dnd.File && doctypes.IsImagePath(id)
	switch format {
	case Markdown:
		if image {
			return "![" + title + "](" + id + ")"
		}
		return "[" + title + "](" + id + ")"
	default:
		if image {
			return "![[" + id + "]]"
		}
		// Only a note drops its Markdown extension: an attachment is named as
		// it is on disk.
		target := id
		if item.Kind == dnd.Note && strings.EqualFold(path.Ext(id), ".md") {
			target = strings.TrimSuffix(id, path.Ext(id))
		}
		if title == "" || title == path.Base(target) {
			return "[[" + target + "]]"
		}
		return "[[" + target + "|" + title + "]]"
	}
}

// stem is a path's name without its extension, for a link without a title.
func stem(id string) string {
	base := path.Base(id)
	return strings.TrimSuffix(base, path.Ext(base))
}
