package edit

import (
	"fmt"
	"strings"

	textengine "github.com/wheregrassdreams/tarn/editor/core/text"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	goldtext "github.com/yuin/goldmark/text"
)

var markdownParser = goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote))

// Snapshot is an immutable view of one text.State. It owns no editable copy;
// edits returned from its methods are bound back to the supplied State.
type Snapshot struct {
	state  textengine.State
	source string
	root   ast.Node
	body   []byte
	bound  bool
}

// Parse builds a standard CommonMark + GFM syntax view from the text engine's
// immutable state. Muse-specific syntax remains opaque and can be handled by
// additional planners without changing the standard behavior here.
func Parse(state textengine.State) *Snapshot {
	source := state.Text()
	body := []byte(source)
	return &Snapshot{state: state, source: source, body: body, root: markdownParser.Parser().Parse(goldtext.NewReader(body)), bound: true}
}

// ParseSource builds read-only syntax context when an existing source editor
// already owns the writable document/session. This avoids creating a second
// text.Session merely to plan edits. Such a snapshot can plan operations but
// must be bound with Bind before creating a transaction.
func ParseSource(source string) *Snapshot {
	body := []byte(source)
	return &Snapshot{source: source, body: body, root: markdownParser.Parser().Parse(goldtext.NewReader(body))}
}

// Bind returns the same syntax snapshot bound to the current text state. The
// state source must match exactly; Session.Apply still rejects stale commits.
func (s *Snapshot) Bind(state textengine.State) (*Snapshot, error) {
	if state.Text() != s.source {
		return nil, fmt.Errorf("markdown edit: cannot bind syntax snapshot to different source")
	}
	copy := *s
	copy.state, copy.bound = state, true
	return &copy, nil
}

// Source returns the source snapshot used for all offsets in this view.
func (s *Snapshot) Source() string { return s.source }

// Revision is the text.State revision that produced this syntax view. Keep a
// Snapshot per revision and reuse it for keyboard commands; parsing belongs
// on source changes, not on every key event.
func (s *Snapshot) Revision() uint64 { return s.state.Revision() }

// Transaction converts a planned edit group into the text engine's
// transaction. Session.Apply rejects stale snapshots atomically.
func (s *Snapshot) Transaction(plan Plan) (textengine.Transaction, error) {
	if !s.bound {
		return textengine.Transaction{}, fmt.Errorf("markdown edit: syntax snapshot is not bound to text.State")
	}
	if err := validatePlan(s.source, plan); err != nil {
		return textengine.Transaction{}, err
	}
	return transactionForState(s.state, plan)
}

// EOL returns the document's first line ending, defaulting to LF.
func (s *Snapshot) EOL() string {
	if strings.Contains(s.source, "\r\n") {
		return "\r\n"
	}
	return "\n"
}

// AST exposes the parser tree as read-only syntax context. Nodes refer to
// this snapshot's source bytes and must not outlive its source.
func (s *Snapshot) AST() ast.Node { return s.root }

func sourceBounds(n ast.Node) (int, int, bool) {
	if n == nil {
		return 0, 0, false
	}
	if value, ok := n.(*ast.Text); ok {
		segment := value.Segment
		return segment.Start, segment.Stop, true
	}
	if n.Type() != ast.TypeInline {
		if lineBlock, ok := n.(interface{ Lines() *goldtext.Segments }); ok && lineBlock.Lines().Len() > 0 {
			segments := lineBlock.Lines()
			return segments.At(0).Start, segments.At(segments.Len() - 1).Stop, true
		}
	}
	first, last := -1, -1
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		start, end, ok := sourceBounds(child)
		if !ok {
			continue
		}
		if first < 0 || start < first {
			first = start
		}
		if end > last {
			last = end
		}
	}
	return first, last, first >= 0
}

func (s *Snapshot) nodeAt(at int, match func(ast.Node) bool) ast.Node {
	if at < 0 || at > len(s.source) {
		return nil
	}
	var found ast.Node
	var visit func(ast.Node)
	visit = func(parent ast.Node) {
		for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
			start, end, ok := sourceBounds(n)
			if ok && start <= at && at <= end {
				if match(n) {
					found = n
				}
				visit(n)
			}
		}
	}
	visit(s.root)
	return found
}
