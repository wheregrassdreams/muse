package text

import "fmt"

// HistoryMetadata carries detached, feature-owned snapshots alongside a text
// transaction. Keys identify a statically bound HistoryParticipant. Values are
// typed at the API boundary; participants must return immutable snapshots.
type HistoryMetadata struct {
	values map[string]any
}

// SetHistoryValue stores a typed snapshot in metadata. A key may be written
// once; duplicate writes usually indicate two features sharing an identifier.
func SetHistoryValue[T any](metadata *HistoryMetadata, key string, value T) error {
	if metadata == nil {
		return fmt.Errorf("text: nil history metadata")
	}
	if key == "" {
		return fmt.Errorf("text: empty history participant key")
	}
	if metadata.values == nil {
		metadata.values = make(map[string]any)
	}
	if _, exists := metadata.values[key]; exists {
		return fmt.Errorf("text: duplicate history metadata key %q", key)
	}
	metadata.values[key] = value
	return nil
}

// HistoryValue retrieves a participant snapshot using its declared type.
func HistoryValue[T any](metadata HistoryMetadata, key string) (T, bool) {
	var zero T
	v, ok := metadata.values[key]
	if !ok {
		return zero, false
	}
	value, ok := v.(T)
	if !ok {
		return zero, false
	}
	return value, true
}

func (m HistoryMetadata) clone() map[string]any {
	if len(m.values) == 0 {
		return nil
	}
	result := make(map[string]any, len(m.values))
	for key, value := range m.values {
		result[key] = value
	}
	return result
}
