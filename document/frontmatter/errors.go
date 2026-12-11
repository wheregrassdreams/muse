package frontmatter

// ErrorCode identifies a frontmatter failure without parsing localized text.
type ErrorCode string

const (
	ErrorDelimiterMissing ErrorCode = "delimiter-missing"
	ErrorYAMLParse        ErrorCode = "yaml-parse"
	ErrorNotMapping       ErrorCode = "not-mapping"
	ErrorInvalidKey       ErrorCode = "invalid-key"
	ErrorDateInvalid      ErrorCode = "date-invalid"
	ErrorBooleanInvalid   ErrorCode = "boolean-invalid"
	ErrorNumberInvalid    ErrorCode = "number-invalid"
	ErrorKeyEmpty         ErrorCode = "key-empty"
	ErrorStructureOnly    ErrorCode = "structure-source-only"
)

// Error carries a stable code plus the localized message callers already
// display. Error() returns the message unchanged, so behavior stays identical.
type Error struct {
	Code    ErrorCode
	Message string
}

func (e *Error) Error() string { return e.Message }

func newError(code ErrorCode, message string) error {
	return &Error{Code: code, Message: message}
}
