package frontmatter

import (
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// ScanHeaders is a fast-path scanner for indexing that extracts title,
// aliases, and tags from a raw frontmatter block without building a full YAML
// AST. It preserves indexing throughput for large vaults.
func ScanHeaders(s string) (title string, aliases, tags []string) {
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	key := ""
	for _, line := range lines[1:] {
		t := strings.TrimSpace(line)
		if t == "---" || t == "..." {
			break
		}
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if strings.HasPrefix(t, "-") && (key == "aliases" || key == "tags") {
			v := scanYAMLScalar(strings.TrimSpace(strings.TrimPrefix(t, "-")))
			if v != "" {
				if key == "aliases" {
					aliases = append(aliases, v)
				} else {
					tags = append(tags, v)
				}
			}
			continue
		}
		k, v, ok := strings.Cut(t, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		switch key {
		case "title":
			title = scanYAMLScalar(v)
		case "aliases":
			aliases = append(aliases, scanYAMLList(v)...)
		case "tags":
			tags = append(tags, scanYAMLList(v)...)
		default:
			key = ""
		}
	}
	return
}

func scanYAMLList(s string) []string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = s[1 : len(s)-1]
	}
	var out []string
	for _, v := range strings.Split(s, ",") {
		if x := scanYAMLScalar(v); x != "" {
			out = append(out, x)
		}
	}
	return out
}

func scanYAMLScalar(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		if s[0] == '"' {
			s = strings.ReplaceAll(s[1:len(s)-1], `\"`, `"`)
		} else {
			s = s[1 : len(s)-1]
		}
	}
	return strings.TrimSpace(s)
}

// ParseYAMLMapping unmarshals a frontmatter YAML block into its root
// yaml.MappingNode (or nil if the block is empty). Callers that need source
// line/column positions or scalar style metadata (such as surgical rewriters)
// use this instead of invoking yaml.Unmarshal directly.
func ParseYAMLMapping(block []byte) (*yaml.Node, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(block, &root); err != nil {
		return nil, err
	}
	if len(root.Content) == 0 {
		return nil, nil
	}
	mapping := root.Content[0]
	if mapping.Kind != yaml.MappingNode {
		return nil, errors.New("root is not a mapping")
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Kind != yaml.ScalarNode {
			return nil, fmt.Errorf("non-scalar mapping key at line %d", mapping.Content[i].Line)
		}
	}
	return mapping, nil
}
