package vim

import (
	"strings"
	"unicode"

	"github.com/wheregrassdreams/tarn/editor/core/text"
)

// SearchProvider supplies search matching without coupling the Vim keymap to
// a UI, document format, regexp engine, or match-highlighting implementation.
type SearchProvider interface {
	Find(view text.View, query string, from text.Offset, direction int, wrap bool) (text.Range, bool)
}

// Clipboard is the host port used by the system clipboard register (`+`). A
// platform adapter owns permission prompts and native clipboard failures.
type Clipboard interface {
	ReadText() string
	WriteText(string)
}

type literalSmartCaseSearch struct{}

func (literalSmartCaseSearch) Find(view text.View, query string, from text.Offset, direction int, wrap bool) (text.Range, bool) {
	if query == "" || view.Empty() {
		return text.Range{}, false
	}
	index := view.Graphemes()
	queryView := text.MustBuffer(query).View()
	queryClusters := queryView.GraphemeCount(text.Range{From: 0, To: text.Offset(queryView.Len())})
	if queryClusters == 0 {
		return text.Range{}, false
	}
	sensitive := false
	for _, r := range query {
		if unicode.IsUpper(r) {
			sensitive = true
			break
		}
	}
	match := func(start text.Offset) (text.Range, bool) {
		end := start
		for i := 0; i < queryClusters; i++ {
			next := index.Next(end)
			if next <= end {
				return text.Range{}, false
			}
			end = next
		}
		candidate := view.Slice(text.Range{From: start, To: end})
		if sensitive && candidate != query || !sensitive && !strings.EqualFold(candidate, query) {
			return text.Range{}, false
		}
		return text.Range{From: start, To: end}, true
	}
	findForward := func(begin, end text.Offset) (text.Range, bool) {
		for start := begin; start <= end && start < text.Offset(view.Len()); start = index.Next(start) {
			if r, ok := match(start); ok {
				return r, true
			}
		}
		return text.Range{}, false
	}
	findBackward := func(begin, end text.Offset) (text.Range, bool) {
		for start := end; start >= begin && start >= 0; start = index.Previous(start) {
			if r, ok := match(start); ok {
				return r, true
			}
			if start == 0 {
				break
			}
		}
		return text.Range{}, false
	}
	if direction >= 0 {
		begin := index.Next(from)
		if r, ok := findForward(begin, text.Offset(view.Len())); ok {
			return r, true
		}
		if wrap {
			return findForward(0, from)
		}
		return text.Range{}, false
	}
	end := index.Previous(from)
	if r, ok := findBackward(0, end); ok {
		return r, true
	}
	if wrap {
		return findBackward(from, text.Offset(view.Len()))
	}
	return text.Range{}, false
}
