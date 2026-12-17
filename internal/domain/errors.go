package domain

import "errors"

// ErrorCode is a stable machine-readable code emitted in structured JSON errors.
type ErrorCode string

const (
	ErrCodeNotFound             ErrorCode = "not_found"
	ErrCodeInvalidInput         ErrorCode = "invalid_input"
	ErrCodeAlreadyArchived      ErrorCode = "already_archived"
	ErrCodeNotArchived          ErrorCode = "not_archived"
	ErrCodeUnboundDirectory     ErrorCode = "unbound_directory"
	ErrCodeAgentModeForbidden   ErrorCode = "agent_mode_forbidden"
	ErrCodeNoTerminal           ErrorCode = "no_terminal"
	ErrCodeConfirmationRequired ErrorCode = "confirmation_required"
	ErrCodeStorage              ErrorCode = "storage_error"
	ErrCodeSync                 ErrorCode = "sync_error"
	ErrCodeUnsupportedSchema    ErrorCode = "unsupported_schema"
)

// Error carries a stable code and optional hint for CLI JSON errors and UI toasts.
type Error struct {
	Code    ErrorCode
	Message string
	Hint    string
	Err     error
}

func (e *Error) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return string(e.Code)
}

func (e *Error) Unwrap() error { return e.Err }

func NewError(code ErrorCode, message, hint string) *Error {
	return &Error{Code: code, Message: message, Hint: hint}
}

func WrapError(code ErrorCode, message, hint string, err error) *Error {
	return &Error{Code: code, Message: message, Hint: hint, Err: err}
}

func AsError(err error) (*Error, bool) {
	var target *Error
	if errors.As(err, &target) {
		return target, true
	}
	return nil, false
}

func ErrorCodeOf(err error) ErrorCode {
	if e, ok := AsError(err); ok {
		return e.Code
	}
	return ""
}
