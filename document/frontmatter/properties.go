package frontmatter

import (
	"fmt"
	"strings"

	"github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

// CanonicalKey maps accepted user spellings to the semantic property key.
// The authored key itself is preserved when updating existing frontmatter.
// Key semantics live in document/types so projection and editing share one
// definition without a reverse import.
func CanonicalKey(key string) string {
	return types.CanonicalPropertyKey(key)
}

// IsCoreKey reports fields with schema-managed deletion and edit behavior.
func IsCoreKey(key string) bool {
	return types.IsCoreProperty(key)
}

func IsManagedKey(key string) bool {
	return types.IsManagedProperty(key)
}

// OmitFromPropertySummary lists metadata keys that remain available in YAML
// but are intentionally not rendered in the compact document header.
func OmitFromPropertySummary(key string) bool {
	return types.OmitFromSummary(key)
}

// IsSecondaryProperty groups infrequently used timestamps in the collapsed
// hidden section while retaining their authored frontmatter values.
func IsSecondaryProperty(key string) bool {
	return types.IsSecondaryProperty(key)
}

// SetProperty applies the editor's typed-property rules. Empty title removes
// the legacy override; tags and aliases default to list when added. Existing
// authored key spelling and type are retained. Managed timestamps cannot be
// edited through the properties inspector.
func SetProperty(source, key, value, kind string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return source, fmt.Errorf("%s", i18n.FrontmatterKeyEmpty())
	}
	if strings.EqualFold(key, "title") && strings.TrimSpace(value) == "" {
		return DeleteProperty(source, key)
	}
	if IsManagedKey(key) {
		return source, fmt.Errorf("managed property %q is read-only", key)
	}
	d := Parse(source)
	if d.Err != nil {
		return source, d.Err
	}
	canonical := CanonicalKey(key)
	for _, field := range d.Fields {
		if CanonicalKey(field.Key) == canonical {
			return Set(source, field.Key, value)
		}
	}
	if kind == "" {
		kind = "text"
	}
	if canonical == "tags" || canonical == "aliases" {
		kind = "list"
	}
	return SetTyped(source, key, value, kind)
}

// DeleteProperty prevents removing the inspector's core keys. A legacy title
// override remains removable because it is not a core metadata field.
func DeleteProperty(source, key string) (string, error) {
	if IsCoreKey(key) {
		return source, fmt.Errorf("%s", i18n.PropertyCoreCannotDelete(key))
	}
	return Delete(source, key)
}

// YAMLSource returns only the authored frontmatter block, or an empty block
// that can be edited when the document currently has no frontmatter.
func YAMLSource(source string) string {
	if span := SpanOf(source); span.Has {
		return source[:span.BodyStart]
	}
	return "---\n---\n"
}

// ReplaceYAMLSource validates a frontmatter-only draft and merges it back into
// the original body. Body text in the draft is always rejected.
func ReplaceYAMLSource(source, draft string) (string, error) {
	span := SpanOf(source)
	if Opens(source) && !span.Has {
		return source, fmt.Errorf("%s", i18n.PropertyYAMLEndDelimiterMissing())
	}
	doc := Parse(draft)
	if doc.Err != nil || doc.End == 0 {
		return source, fmt.Errorf("%s", i18n.PropertyYAMLCompleteRequired())
	}
	if strings.TrimSpace(draft[doc.End:]) != "" {
		return source, fmt.Errorf("%s", i18n.PropertyYAMLOnly())
	}
	prefix := draft[:doc.End]
	if !strings.HasSuffix(prefix, "\n") {
		prefix += "\n"
	}
	if !span.Has {
		bom, rest := splitBOM(source)
		prefix = strings.TrimPrefix(prefix, "\ufeff")
		if !strings.HasSuffix(prefix, "\n\n") {
			prefix = strings.TrimRight(prefix, "\r\n") + "\n\n"
		}
		return bom + prefix + rest, nil
	}
	return prefix + source[span.BodyStart:], nil
}
