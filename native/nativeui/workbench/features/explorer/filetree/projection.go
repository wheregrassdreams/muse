package filetree

import (
	"path/filepath"
	"sort"
	"strings"
)

// CatalogEntry is a path and kind projected from the vault's directory
// catalog. The host owns catalog access; this panel owns which catalog
// entries become visible rows and their presentation order.
type CatalogEntry struct {
	Path string
	Kind CatalogKind
}

type CatalogKind uint8

const (
	CatalogFile CatalogKind = iota + 1
	CatalogDirectory
)

// SelectionSummary reports the number of dragged paths and whether the
// selection contains only files. The caller supplies catalog knowledge so the
// panel remains independent of vault discovery and filesystem access.
func SelectionSummary(paths []string, isDirectory func(string) bool) (count int, filesOnly bool) {
	if len(paths) == 0 {
		return 0, false
	}
	for _, path := range paths {
		if isDirectory == nil || isDirectory(path) {
			return len(paths), false
		}
	}
	return len(paths), true
}

// ProjectChildren filters and orders one directory's catalog snapshot. File
// type recognition stays with the host and is supplied as a narrow
// capability; hidden entries and directory-first name ordering belong to the
// file-tree projection.
func ProjectChildren(root string, entries []CatalogEntry, visibleFile func(string) bool) []string {
	rows := ProjectChildRows(root, entries, visibleFile)
	children := make([]string, 0, len(rows))
	for _, row := range rows {
		children = append(children, row.Path)
	}
	return children
}

// ProjectChildRows projects and orders one directory's immediate catalog
// entries while preserving their kinds for the flattened tree builder.
func ProjectChildRows(root string, entries []CatalogEntry, visibleFile func(string) bool) []Row {
	if root == "" || len(entries) == 0 {
		return nil
	}
	rows := make([]Row, 0, len(entries))
	for _, entry := range entries {
		rel := filepath.Clean(filepath.FromSlash(entry.Path))
		if rel == "." || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		name := filepath.Base(rel)
		if strings.HasPrefix(name, ".") || name == "node_modules" {
			continue
		}
		fullPath := filepath.Join(root, rel)
		switch entry.Kind {
		case CatalogDirectory:
			rows = append(rows, Row{Path: fullPath, Directory: true})
		case CatalogFile:
			if visibleFile == nil || visibleFile(fullPath) {
				rows = append(rows, Row{Path: fullPath})
			}
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Directory != rows[j].Directory {
			return rows[i].Directory
		}
		return strings.ToLower(filepath.Base(rows[i].Path)) < strings.ToLower(filepath.Base(rows[j].Path))
	})
	return rows
}
