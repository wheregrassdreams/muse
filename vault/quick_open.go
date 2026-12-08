package vault

import (
	"path/filepath"
	"strings"
	"sync"

	"github.com/wheregrassdreams/tarn/search"
	"github.com/wheregrassdreams/tarn/search/quickopen"
)

// QuickOpen builds the source-agnostic candidate projection from the vault's
// path catalog and metadata index, then delegates matching and bounded query
// caching to search. It is scoped to one vault runtime.
type QuickOpen struct {
	mu          sync.Mutex
	root        string
	files       CatalogPort
	index       IndexPort
	service     *quickopen.Service
	filesRev    uint64
	indexRev    uint64
	generation  uint64
	hasSnapshot bool
}

func NewQuickOpen(root string, files CatalogPort, index IndexPort) *QuickOpen {
	return &QuickOpen{
		root:    filepath.Clean(root),
		files:   files,
		index:   index,
		service: quickopen.NewService(32),
	}
}

func (q *QuickOpen) Search(query string) []quickopen.Match {
	if q == nil {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	var filesRevision, indexRevision uint64
	if q.files != nil {
		filesRevision = q.files.Revision()
	}
	if q.index != nil {
		indexRevision = q.index.Revision()
	}
	if !q.hasSnapshot || filesRevision != q.filesRev || indexRevision != q.indexRev {
		q.generation++
		q.service.ReplaceSnapshot(q.generation, q.candidates())
		q.filesRev, q.indexRev, q.hasSnapshot = filesRevision, indexRevision, true
	}
	return q.service.Search(query)
}

func quickOpenPathText(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		rel = path
	}
	return filepath.ToSlash(rel)
}

func (q *QuickOpen) candidates() []quickopen.Candidate {
	paths := []string(nil)
	if q.files != nil {
		paths = q.files.Paths()
	} else if q.index != nil {
		for _, doc := range q.index.SearchDocuments() {
			paths = append(paths, doc.Path)
		}
	}
	metadata := make(map[string]search.Document)
	if q.index != nil {
		for _, doc := range q.index.SearchDocuments() {
			metadata[filepath.ToSlash(filepath.Clean(doc.Path))] = doc
		}
	}
	items := make([]quickopen.Candidate, 0, len(paths))
	for _, path := range paths {
		path = filepath.ToSlash(filepath.Clean(path))
		doc := metadata[path]
		title := strings.TrimSpace(doc.Title)
		if title == "" {
			title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		}
		items = append(items, quickopen.Candidate{
			Path:     filepath.Join(q.root, filepath.FromSlash(path)),
			PathText: path,
			Title:    title,
			Aliases:  append([]string(nil), doc.Metadata.Aliases...),
		})
	}
	return items
}
