package blockcopy

import (
	"path/filepath"
	"strings"
)

// LinkBlock is a link or a wiki link. Markdown overrides the generated
// [title](target) when the app writes its links another way, as [[target]].
type LinkBlock struct {
	Title    string
	Target   string
	Markdown string
	// FileURL asks for a file flavour; Path is the local file it names.
	FileURL bool
	Path    string
}

func (l LinkBlock) Flavours(ctx CopyContext) []Flavour {
	plain := l.Title
	if plain == "" {
		plain = l.Target
	}
	out := []Flavour{withKind(Plain, Flavour{Text: plain})}
	md := l.Markdown
	if md == "" && l.Target != "" {
		md = "[" + l.Title + "](" + l.Target + ")"
	}
	if md != "" {
		out = append(out, withKind(Markdown, Flavour{Text: md}))
	}
	path := l.Path
	if path == "" {
		path = l.Target
	}
	if path != "" && !filepath.IsAbs(path) && ctx.AbsolutePath != nil {
		path = ctx.AbsolutePath(path)
	}
	if l.FileURL && filepath.IsAbs(path) && !strings.ContainsAny(path, "\r\n") {
		out = append(out, withKind(FileURL, Flavour{Path: path}))
	}
	return out
}

func (LinkBlock) CopyLabel() string { return "Copied link" }
