// Package linkfmt writes what a drop leaves behind: a link for a note, an
// embed for an image. The shape follows the vault's own links — paths from the
// vault root, an alias when the title differs — and a global preference picks
// between wiki links and Markdown links, as Obsidian's "Use [[Wikilinks]]"
// does.
package linkfmt

import (
	"path"
	"strings"

	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/dnd"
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
//
// from is the directory the link is written in, vault-relative: a wiki link
// resolves by target wherever it sits, while a Markdown link is a path the
// reader walks from the note holding it.
func Link(item dnd.Item, format Format, from string) string {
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
		target := relativeTo(from, id)
		if image {
			return "![" + title + "](" + target + ")"
		}
		return "[" + title + "](" + target + ")"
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
			return "[[" + wikiEscape(target) + "]]"
		}
		return "[[" + wikiEscape(target) + "|" + wikiEscape(title) + "]]"
	}
}

// stem is a path's name without its extension, for a link without a title.
func stem(id string) string {
	base := path.Base(id)
	return strings.TrimSuffix(base, path.Ext(base))
}

// wikiEscape protects the two characters a wiki link cannot carry raw: a pipe
// would start an alias, a bracket would close the link.
func wikiEscape(value string) string {
	value = strings.ReplaceAll(value, "|", `\|`)
	return strings.ReplaceAll(value, "]", `\]`)
}

// relativeTo walks from the directory a link is written in to the target, both
// vault-relative. A Markdown destination is a path the reader follows, so it
// cannot start at the vault root unless the note does. A destination with a
// space is wrapped in angle brackets, which is how CommonMark spells one.
func relativeTo(from, target string) string {
	from, target = strings.Trim(from, "/"), strings.Trim(target, "/")
	if from == "" {
		return bracketSpaces(target)
	}
	up := strings.Split(from, "/")
	down := strings.Split(target, "/")
	common := 0
	for common < len(up) && common < len(down)-1 && up[common] == down[common] {
		common++
	}
	parts := make([]string, 0, len(up)-common+len(down)-common)
	for range up[common:] {
		parts = append(parts, "..")
	}
	parts = append(parts, down[common:]...)
	return bracketSpaces(strings.Join(parts, "/"))
}

// bracketSpaces spells a destination with a space the way CommonMark does.
func bracketSpaces(target string) string {
	if strings.ContainsAny(target, " \t") {
		return "<" + target + ">"
	}
	return target
}
