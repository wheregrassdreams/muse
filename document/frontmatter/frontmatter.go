// Package frontmatter projects YAML properties without rewriting unrelated source.
//
// It owns the one definition of where a note's frontmatter begins and ends:
// SpanOf, documented on Span. Every layer that has to know where the body
// starts asks this package; no other package re-derives the delimiters. The
// edge cases, decided here and nowhere else:
//
//   - with frontmatter (an opening "---", YAML, a closing "---" or "..."):
//     Has is true, Start is 0, End is the offset of the closing line's line
//     break, and BodyStart is the first byte after it;
//   - without frontmatter: Has is false, every offset is 0, and the note is
//     body from byte 0;
//   - the empty pair ("---" immediately followed by "---"): frontmatter with
//     no YAML; BodyStart is the first byte after the closing delimiter line;
//   - a UTF-8 BOM: tolerated, inside the span, and never part of the YAML
//     text; when a block is created it is written after the BOM;
//   - an opening "---" with no closing line: not frontmatter. Opens reports
//     it, Parse reports the missing delimiter as an error for the properties
//     panel, but the line stays Markdown: nothing is hidden or truncated;
//   - CRLF: the same rules; the closing line's CR is inside [Start, End) and
//     BodyStart is after the LF.
package frontmatter

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/wheregrassdreams/tarn/document/date"
	"github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"

	"gopkg.in/yaml.v3"
)

type Field struct {
	Key, Value, Kind string
	Editable         bool
}
type Parsed struct {
	Fields     []Field
	Start, End int
	Err        error
	root       *yaml.Node
	body       string
	offset     int
}

// Metadata projects the core semantic values retained by document.Record. Query
// interpretation remains the responsibility of the search module.
func (d Parsed) Metadata() types.Metadata {
	metadata := types.Metadata{Type: types.DefaultNoteType}
	if d.Err != nil || d.root == nil || d.root.Kind != yaml.MappingNode {
		return metadata
	}
	for at := 0; at+1 < len(d.root.Content); at += 2 {
		key, value := d.root.Content[at].Value, d.root.Content[at+1]
		switch key {
		case "type":
			if value.Kind == yaml.ScalarNode && strings.TrimSpace(value.Value) != "" {
				metadata.Type = types.NoteType(strings.TrimSpace(value.Value))
			}
		case "created_at":
			metadata.CreatedAt = strings.TrimSpace(value.Value)
		case "updated_at":
			metadata.UpdatedAt = strings.TrimSpace(value.Value)
		case "aliases":
			metadata.Aliases = metadataList(value)
		case "tags":
			metadata.Tags = metadataList(value)
		}
	}
	return metadata
}

func metadataList(node *yaml.Node) []string {
	if node.Kind == yaml.SequenceNode {
		values := make([]string, 0, len(node.Content))
		for _, item := range node.Content {
			if item.Kind == yaml.ScalarNode && strings.TrimSpace(item.Value) != "" {
				values = append(values, strings.TrimSpace(item.Value))
			}
		}
		return values
	}
	if node.Kind == yaml.ScalarNode && strings.TrimSpace(node.Value) != "" {
		return []string{strings.TrimSpace(node.Value)}
	}
	return nil
}

func Parse(src string) Parsed {
	d := Parsed{}
	span := SpanOf(src)
	if !span.Has {
		if Opens(src) {
			d.Err = newError(ErrorDelimiterMissing, i18n.FrontmatterDelimiterMissing())
		}
		return d
	}
	d.Start, d.End = span.Start, span.BodyStart
	bodyStart, bodyEnd := span.YAMLRange(src)
	d.offset = bodyStart
	d.body = src[bodyStart:bodyEnd]
	var n yaml.Node
	if err := yaml.Unmarshal([]byte(d.body), &n); err != nil {
		d.Err = newError(ErrorYAMLParse, i18n.PropertyYAMLParseError(err.Error()))
		return d
	}
	if len(n.Content) == 0 {
		n.Content = []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}
	}
	d.root = n.Content[0]
	if d.root.Kind != yaml.MappingNode {
		d.Err = newError(ErrorNotMapping, i18n.FrontmatterMustBeMap())
		return d
	}
	seen := map[string]bool{}
	for i := 0; i < len(d.root.Content); i += 2 {
		k, v := d.root.Content[i], d.root.Content[i+1]
		if k.Kind != yaml.ScalarNode || seen[k.Value] {
			d.Err = newError(ErrorInvalidKey, i18n.FrontmatterInvalidKey(k.Value))
			return d
		}
		seen[k.Value] = true
		f := Field{Key: k.Value, Value: v.Value, Kind: "text", Editable: v.Kind == yaml.ScalarNode && v.Style&(yaml.LiteralStyle|yaml.FoldedStyle) == 0}
		switch v.Tag {
		case "!!bool":
			f.Kind = "bool"
		case "!!int", "!!float":
			f.Kind = "number"
		case "!!timestamp":
			f.Kind = "date"
		}
		if v.Kind == yaml.SequenceNode {
			f.Kind = "list"
			f.Editable = k.LineComment == "" && v.HeadComment == ""
			var a []string
			for _, item := range v.Content {
				if item.Kind != yaml.ScalarNode || item.HeadComment != "" || item.LineComment != "" {
					f.Editable = false
				}
				a = append(a, item.Value)
			}
			f.Value = strings.Join(a, ", ")
		}
		if v.Kind == yaml.MappingNode || v.Kind == yaml.AliasNode {
			f.Kind = "structure"
			f.Value = ""
			f.Editable = false
		}
		if v.Kind == yaml.SequenceNode && v.Style&yaml.FlowStyle != 0 {
			endLine := lineEnd(d.body, lineOffset(d.body, v.Line, v.Column))
			if !strings.Contains(d.body[lineOffset(d.body, v.Line, v.Column):endLine], "]") {
				f.Editable = false
			}
		}
		if v.Kind == yaml.ScalarNode {
			nextLine := len(strings.Split(d.body, "\n"))
			if i+2 < len(d.root.Content) {
				nextLine = d.root.Content[i+2].Line
			}
			lines := strings.Split(d.body, "\n")
			for j := v.Line; j < nextLine-1 && j < len(lines); j++ {
				t := strings.TrimSpace(lines[j])
				if t != "" && !strings.HasPrefix(t, "#") {
					f.Editable = false
				}
			}
		}
		if v.Anchor != "" || k.Tag != "!!str" {
			f.Editable = false
		}
		d.Fields = append(d.Fields, f)
	}
	return d
}
func Title(src, path string) string {
	// A note's display title is derived from its first body line, not from
	// legacy YAML `title` properties. Only a leading ATX H1 is canonical.
	doc := Parse(src)
	body := src
	if doc.End > 0 && doc.Err == nil {
		body = src[doc.End:]
	}
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if title, ok := leadingATXTitle(line); ok {
			return title
		}
		break
	}
	if path == "" {
		return i18n.FrontmatterUntitled()
	}
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

func leadingATXTitle(line string) (string, bool) {
	indent := len(line) - len(strings.TrimLeft(line, " "))
	if indent > 3 {
		return "", false
	}
	text := line[indent:]
	if !strings.HasPrefix(text, "#") {
		return "", false
	}
	marks := 0
	for marks < len(text) && text[marks] == '#' {
		marks++
	}
	if marks != 1 || marks == len(text) || (text[marks] != ' ' && text[marks] != '\t') {
		return "", false
	}
	title := strings.TrimSpace(text[marks:])
	closing := len(title)
	for closing > 0 && title[closing-1] == '#' {
		closing--
	}
	if closing < len(title) && closing > 0 && (title[closing-1] == ' ' || title[closing-1] == '\t') {
		title = strings.TrimSpace(title[:closing])
	}
	if title == "" {
		return "", false
	}
	return title, true
}

// EnsureCore adds missing core keys without dropping or rewriting existing
// frontmatter. Empty user lists are represented as [] and unavailable times
// as empty strings; type defaults to note. Existing values are preserved.
func EnsureCore(src string) (string, error) {
	d := Parse(src)
	if d.Err != nil {
		return src, d.Err
	}
	defaults := []struct{ key, value string }{
		{"type", `"note"`}, {"tags", `[]`}, {"aliases", `[]`},
		{"created_at", `""`}, {"updated_at", `""`},
	}
	missing := make([]string, 0, len(defaults))
	for _, item := range defaults {
		found := false
		for _, field := range d.Fields {
			if field.Key == item.key {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, item.key+": "+item.value)
		}
	}
	if len(missing) == 0 {
		return src, nil
	}
	bom, rest := splitBOM(src)
	newline := newlineOf(rest)
	if d.End == 0 {
		return bom + "---" + newline + strings.Join(missing, newline) + newline + "---" + newline + newline + rest, nil
	}
	pos := d.offset + len(d.body)
	sep := newline
	if strings.HasSuffix(d.body, "\n") {
		sep = ""
	}
	return src[:pos] + sep + strings.Join(missing, newline) + newline + src[pos:], nil
}

// splitBOM separates a leading UTF-8 byte order mark from the note. A BOM is
// tolerated before frontmatter and must stay the first bytes of the file, so a
// block created for a note that has none goes after it.
func splitBOM(src string) (bom, rest string) {
	if strings.HasPrefix(src, "\ufeff") {
		return "\ufeff", src[len("\ufeff"):]
	}
	return "", src
}

// newlineOf returns the line ending the note uses, from its first line break.
func newlineOf(src string) string {
	if i := strings.IndexByte(src, '\n'); i > 0 && src[i-1] == '\r' {
		return "\r\n"
	}
	return "\n"
}

func lineOffset(s string, line, col int) int {
	off := 0
	for i := 1; i < line; i++ {
		j := strings.IndexByte(s[off:], '\n')
		if j < 0 {
			return len(s)
		}
		off += j + 1
	}
	r := []rune(s[off:])
	for i := 1; i < col && i <= len(r); i++ {
		off += len(string(r[i-1]))
	}
	return off
}
func lineEnd(s string, off int) int {
	if j := strings.IndexByte(s[off:], '\n'); j >= 0 {
		return off + j
	}
	return len(s)
}
func encoded(value, kind string) (string, error) {
	switch kind {
	case "date":
		if _, _, err := notedate.Parse(value); err != nil {
			return "", newError(ErrorDateInvalid, i18n.FrontmatterDateInvalid())
		}
		return value, nil
	case "list":
		var values []string
		if strings.HasPrefix(strings.TrimSpace(value), "[") {
			if err := yaml.Unmarshal([]byte(value), &values); err != nil {
				return "", err
			}
		} else {
			for _, v := range strings.Split(value, ",") {
				if v = strings.TrimSpace(v); v != "" {
					values = append(values, v)
				}
			}
		}
		var a []string
		for _, v := range values {
			a = append(a, strconv.Quote(v))
		}
		return "[" + strings.Join(a, ", ") + "]", nil
	case "bool":
		if value != "true" && value != "false" {
			return "", newError(ErrorBooleanInvalid, i18n.FrontmatterBooleanInvalid())
		}
		return value, nil
	case "number":
		var n yaml.Node
		if err := yaml.Unmarshal([]byte(value), &n); err != nil {
			return "", err
		}
		if len(n.Content) == 0 || (n.Content[0].Tag != "!!int" && n.Content[0].Tag != "!!float") {
			return "", newError(ErrorNumberInvalid, i18n.FrontmatterNumberInvalid())
		}
		return value, nil
	default:
		return strconv.Quote(value), nil
	}
}
func Set(src, key, value string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return src, newError(ErrorKeyEmpty, i18n.FrontmatterKeyEmpty())
	}
	d := Parse(src)
	if d.Err != nil {
		return src, d.Err
	}
	for i, f := range d.Fields {
		if f.Key != key {
			continue
		}
		if !f.Editable {
			return src, newError(ErrorStructureOnly, i18n.FrontmatterStructureSourceOnly())
		}
		kind := f.Kind
		if key == "title" {
			kind = "text"
		}
		text, err := encoded(value, kind)
		if err != nil {
			return src, err
		}
		v := d.root.Content[i*2+1]
		start := lineOffset(d.body, v.Line, v.Column)
		end := lineEnd(d.body, start)
		if v.Kind == yaml.SequenceNode && v.Style&yaml.FlowStyle == 0 {
			k := d.root.Content[i*2]
			start = lineOffset(d.body, k.Line, k.Column)
			colon := strings.LastIndexByte(d.body[start:lineEnd(d.body, start)], ':')
			start += colon + 1
			for start < len(d.body) && (d.body[start] == ' ' || d.body[start] == '\t') {
				start++
			}
			last := v.Content[len(v.Content)-1]
			end = lineEnd(d.body, lineOffset(d.body, last.Line, last.Column))
			text = " " + text
		} else if v.LineComment != "" {
			if p := strings.LastIndex(d.body[start:end], v.LineComment); p >= 0 {
				tail := start + p
				for tail > start && (d.body[tail-1] == ' ' || d.body[tail-1] == '\t') {
					tail--
				}
				end = tail
			}
		}
		if end > start && d.body[end-1] == '\r' {
			end--
		}
		return src[:d.offset+start] + text + src[d.offset+end:], nil
	}
	kind := "text"
	if key == "tags" || key == "aliases" {
		kind = "list"
	}
	text, err := encoded(value, kind)
	if err != nil {
		return src, err
	}
	return insert(src, key, text, d), nil
}

// SetTyped assigns a type when creating a property; existing types are retained.
func SetTyped(src, key, value, kind string) (string, error) {
	d := Parse(src)
	if d.Err != nil {
		return src, d.Err
	}
	for _, f := range d.Fields {
		if f.Key == key {
			return Set(src, key, value)
		}
	}
	if strings.TrimSpace(key) == "" {
		return src, newError(ErrorKeyEmpty, i18n.FrontmatterKeyEmpty())
	}
	text, err := encoded(value, kind)
	if err != nil {
		return src, err
	}
	return insert(src, key, text, d), nil
}
func insert(src, key, text string, d Parsed) string {
	bom, rest := splitBOM(src)
	newline := newlineOf(rest)
	keyBytes, _ := yaml.Marshal(key)
	entry := strings.TrimSpace(string(keyBytes)) + ": " + text + newline
	if d.End == 0 {
		return bom + "---" + newline + entry + "---" + newline + newline + rest
	}
	return src[:d.offset] + d.body + entry + src[d.offset+len(d.body):]
}
func Delete(src, key string) (string, error) {
	d := Parse(src)
	if d.Err != nil {
		return src, d.Err
	}
	for i, f := range d.Fields {
		if f.Key != key {
			continue
		}
		k, v := d.root.Content[i*2], d.root.Content[i*2+1]
		start := lineOffset(d.body, k.Line, 1)
		end := lineEnd(d.body, lineOffset(d.body, v.Line, v.Column))
		if i+1 < len(d.Fields) {
			end = lineOffset(d.body, d.root.Content[(i+1)*2].Line, 1) - 1
		} else {
			end = len(d.body) - 1
		}
		if end < len(d.body) {
			end++
		}
		// Preserve standalone comments and spacing belonging to following fields.
		for end > start {
			segment := strings.TrimSuffix(d.body[start:end], "\n")
			pos := strings.LastIndexByte(segment, '\n') + 1
			last := strings.TrimSpace(segment[pos:])
			if last != "" && !strings.HasPrefix(last, "#") {
				break
			}
			end = start + pos
		}
		return src[:d.offset+start] + src[d.offset+end:], nil
	}
	return src, nil
}
