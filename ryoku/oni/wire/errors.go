package wire

import "errors"

// Error codes a reply may carry.
const (
	CodeDisabled    = "disabled"
	CodeLocked      = "locked"
	CodeDenied      = "denied"
	CodeNotFound    = "not_found"
	CodeInvalid     = "invalid"
	CodeBusy        = "busy"
	CodeUnavailable = "unavailable"
	CodeTimeout     = "timeout"
	CodeTooLarge    = "too_large"
	CodeCancelled   = "cancelled"
	CodeUnsupported = "unsupported"
	CodeInternal    = "internal"
)

var codes = map[string]bool{
	CodeDisabled: true, CodeLocked: true, CodeDenied: true, CodeNotFound: true,
	CodeInvalid: true, CodeBusy: true, CodeUnavailable: true, CodeTimeout: true,
	CodeTooLarge: true, CodeCancelled: true, CodeUnsupported: true, CodeInternal: true,
}

// ValidCode reports whether code is one the protocol defines.
func ValidCode(code string) bool { return codes[code] }

// Error is a failure the other side reported, or one this side refuses with.
// Wait is set when the refusal is a wait: the seconds until the same request
// may be tried again, so a client counts down without reading the sentence.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Wait    int    `json:"wait,omitempty"`
}

// NewError builds an Error with a sentence for people.
func NewError(code, message string) *Error {
	return &Error{Code: code, Message: message}
}

func (e *Error) Error() string {
	if e.Message == "" {
		return e.Code
	}
	return e.Message
}

// CodeOf returns the protocol code err carries, or "" when it carries none.
func CodeOf(err error) string {
	var we *Error
	if errors.As(err, &we) {
		return we.Code
	}
	return ""
}
