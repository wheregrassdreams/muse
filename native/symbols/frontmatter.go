package symbols

import (
	"bytes"
	"errors"
	"fmt"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"muse/document/frontmatter"
)

var (
	errNoFrontmatter = errors.New("no frontmatter")
	errUnparseable   = errors.New("unparseable frontmatter")
)

// scalarField is one top-level mapping entry. Start/End delimit the authored
// scalar content (inside quotes for quoted styles), or are zero when the value
// is absent or too odd to rewrite.
type scalarField struct {
	Key    string
	Value  string
	Style  yaml.Style
	Start  int
	End    int
	Ranged bool
	Null   bool
	Reason string
}

func (f scalarField) text(src []byte) string {
	if !f.Ranged {
		return ""
	}
	return string(src[f.Start:f.End])
}

type frontmatterDoc struct {
	Fields     []scalarField
	Duplicates map[string]int
	BodyStart  int
}

func (d frontmatterDoc) first(key string) (scalarField, bool) {
	for _, f := range d.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return scalarField{}, false
}

type fmBounds struct {
	start, end, body int
}

// frontmatterBounds finds the YAML block, not including the `---` lines. The
// delimiters, the BOM and the empty pair are decided by
// document/frontmatter.SpanOf; this function only returns the content range it
// needs for byte-exact splicing.
func frontmatterBounds(src []byte) (fmBounds, error) {
	text := string(src)
	span := frontmatter.SpanOf(text)
	if !span.Has {
		if frontmatter.Opens(text) {
			return fmBounds{}, fmt.Errorf("%w: opening delimiter has no closing delimiter", errUnparseable)
		}
		return fmBounds{}, errNoFrontmatter
	}
	start, end := span.YAMLRange(text)
	return fmBounds{start: start, end: end, body: span.BodyStart}, nil
}

// parseFrontmatter validates the whole block with yaml.v3, then locates each
// scalar's authored bytes with a line scan. yaml.v3 supplies the parse and the
// 1-based line/code-point column; it has no byte offsets, so the scan is what
// makes a byte-exact splice possible.
func parseFrontmatter(src []byte) (frontmatterDoc, error) {
	doc := frontmatterDoc{Duplicates: make(map[string]int)}
	bounds, err := frontmatterBounds(src)
	if err != nil {
		return doc, err
	}
	doc.BodyStart = bounds.body
	block := src[bounds.start:bounds.end]

	var root yaml.Node
	if err := yaml.Unmarshal(block, &root); err != nil {
		return doc, fmt.Errorf("%w: %v", errUnparseable, err)
	}
	if len(root.Content) == 0 {
		return doc, nil
	}
	mapping := root.Content[0]
	if mapping.Kind != yaml.MappingNode {
		return doc, fmt.Errorf("%w: root is not a mapping", errUnparseable)
	}

	starts := lineOffsets(block)
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		keyNode, valueNode := mapping.Content[i], mapping.Content[i+1]
		if keyNode.Kind != yaml.ScalarNode {
			return doc, fmt.Errorf("%w: non-scalar mapping key", errUnparseable)
		}
		key := keyNode.Value
		doc.Duplicates[key]++

		field := scalarField{Key: key, Value: valueNode.Value, Style: valueNode.Style}
		switch {
		case valueNode.Kind != yaml.ScalarNode:
			field.Reason = "value is not a scalar"
		case valueNode.Tag == "!!null":
			field.Null = true
		case valueNode.Anchor != "":
			field.Reason = "anchored scalar"
		case valueNode.Style&yaml.TaggedStyle != 0:
			field.Reason = "tagged scalar"
		case valueNode.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0:
			field.Reason = "block scalar"
		case valueNode.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0:
			start, ok := positionOffset(block, starts, valueNode.Line, valueNode.Column)
			if !ok {
				field.Reason = "value position is outside the frontmatter"
				break
			}
			lineEnd, ok := lineEndAt(block, starts, valueNode.Line)
			if !ok {
				field.Reason = "value line is outside the frontmatter"
				break
			}
			end, reason := quotedEnd(block, start, lineEnd, valueNode.Style)
			if reason != "" {
				field.Reason = reason
				break
			}
			field.Start, field.End, field.Ranged = start+1, end, true
		default:
			start, ok := positionOffset(block, starts, valueNode.Line, valueNode.Column)
			if !ok {
				field.Reason = "value position is outside the frontmatter"
				break
			}
			lineEnd, ok := lineEndAt(block, starts, valueNode.Line)
			if !ok {
				field.Reason = "value line is outside the frontmatter"
				break
			}
			end := plainEnd(block, start, lineEnd)
			if string(block[start:end]) != valueNode.Value {
				field.Reason = "multiline or escaped plain scalar"
				break
			}
			field.Start, field.End, field.Ranged = start, end, true
		}
		// Field offsets are relative to the block; make them absolute once so
		// every later splice is against the file the caller read.
		field.Start += bounds.start
		field.End += bounds.start
		doc.Fields = append(doc.Fields, field)
	}
	return doc, nil
}

func lineOffsets(block []byte) []int {
	starts := []int{0}
	for i, b := range block {
		if b == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// positionOffset converts yaml.v3's 1-based line and column to a byte offset.
// Column counts code points, not bytes, so advance by decoded runes.
func positionOffset(block []byte, starts []int, line, column int) (int, bool) {
	start, end, ok := lineAt(block, starts, line)
	if !ok {
		return 0, false
	}
	off := start
	for c := 1; c < column; c++ {
		if off >= end {
			return 0, false
		}
		_, size := utf8.DecodeRune(block[off:end])
		if size == 0 {
			return 0, false
		}
		off += size
	}
	return off, off <= end
}

func lineAt(block []byte, starts []int, line int) (int, int, bool) {
	if line < 1 || line > len(starts) {
		return 0, 0, false
	}
	start := starts[line-1]
	end := len(block)
	if n := bytes.IndexByte(block[start:], '\n'); n >= 0 {
		end = start + n
	}
	for end > start && block[end-1] == '\r' {
		end--
	}
	return start, end, true
}

func lineEndAt(block []byte, starts []int, line int) (int, bool) {
	_, end, ok := lineAt(block, starts, line)
	return end, ok
}

// quotedEnd returns the offset of the closing quote, excluding it from the
// value. A newline before the close makes the scalar multiline; refusing it is
// safer than guessing at YAML's folding rules.
func quotedEnd(block []byte, start, lineEnd int, style yaml.Style) (int, string) {
	if start >= lineEnd {
		return 0, "quoted scalar starts after its line"
	}
	double := style&yaml.DoubleQuotedStyle != 0
	quote := byte('\'')
	if double {
		quote = '"'
	}
	if block[start] != quote {
		return 0, "quoted scalar does not start with its quote"
	}
	for i := start + 1; i < lineEnd; i++ {
		switch {
		case double && block[i] == '\\':
			i++ // the escaped byte cannot be the closing quote
		case block[i] == quote && !double:
			if i+1 < lineEnd && block[i+1] == '\'' {
				i++ // '' is the single-quoted escape for one quote
				continue
			}
			return i, ""
		case block[i] == quote:
			return i, ""
		}
	}
	return 0, "unterminated quoted scalar"
}

// plainEnd finds the end of a single-line plain scalar, dropping a trailing
// comment. A '#' only starts a comment after whitespace, so `C#` stays a value.
func plainEnd(block []byte, start, lineEnd int) int {
	end := lineEnd
	for i := start; i < lineEnd; i++ {
		if block[i] == '#' && (i == start || block[i-1] == ' ' || block[i-1] == '\t') {
			end = i
			break
		}
	}
	for end > start && (block[end-1] == ' ' || block[end-1] == '\t') {
		end--
	}
	return end
}

func trimCR(line []byte) []byte {
	if len(line) > 0 && line[len(line)-1] == '\r' {
		return line[:len(line)-1]
	}
	return line
}

// spliceBytes replaces [start,end) and copies every other byte unchanged.
func spliceBytes(src []byte, start, end int, replacement string) []byte {
	out := make([]byte, 0, len(src)-(end-start)+len(replacement))
	out = append(out, src[:start]...)
	out = append(out, replacement...)
	out = append(out, src[end:]...)
	return out
}
