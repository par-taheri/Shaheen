package shaheen

import (
	"errors"
	"net/http"
)

// ErrorCode identifies canonical Simurgh Protocol v1.6.0 error codes.
type ErrorCode string

const (
	// CodeValidationError indicates request payload or query validation failure.
	CodeValidationError ErrorCode = "VALIDATION_ERROR"
	// CodeInvalidOldPassword indicates an incorrect current password on password change.
	CodeInvalidOldPassword ErrorCode = "INVALID_OLD_PASSWORD"
	// CodeFileTooLarge indicates an uploaded file exceeds the configured limit.
	CodeFileTooLarge ErrorCode = "FILE_TOO_LARGE"
	// CodeInvalidFileType indicates an uploaded file extension is not permitted.
	CodeInvalidFileType ErrorCode = "INVALID_FILE_TYPE"
	// CodeUnauthorized indicates missing or invalid authentication credentials.
	CodeUnauthorized ErrorCode = "UNAUTHORIZED"
	// CodeForbidden indicates the authenticated actor lacks required permissions.
	CodeForbidden ErrorCode = "FORBIDDEN"
	// CodeNotFound indicates the requested resource or record does not exist.
	CodeNotFound ErrorCode = "NOT_FOUND"
	// CodeConflict indicates a domain uniqueness or state conflict.
	CodeConflict ErrorCode = "CONFLICT"
	// CodeConcurrencyConflict indicates an Optimistic Concurrency Control mismatch.
	CodeConcurrencyConflict ErrorCode = "CONCURRENCY_CONFLICT"
	// CodeRateLimitExceeded indicates the client exceeded allowed request rates.
	CodeRateLimitExceeded ErrorCode = "RATE_LIMIT_EXCEEDED"
	// CodeServerError indicates an unexpected internal server failure.
	CodeServerError ErrorCode = "SERVER_ERROR"
)

// Sentinel errors for idiomatic matching with errors.Is.
var (
	ErrValidation          = errors.New("validation failed")
	ErrInvalidOldPassword  = errors.New("invalid old password")
	ErrFileTooLarge        = errors.New("file too large")
	ErrInvalidFileType     = errors.New("invalid file type")
	ErrUnauthorized        = errors.New("unauthorized")
	ErrForbidden           = errors.New("forbidden")
	ErrNotFound            = errors.New("not found")
	ErrConflict            = errors.New("conflict")
	ErrConcurrencyConflict = errors.New("concurrency conflict")
	ErrRateLimitExceeded   = errors.New("rate limit exceeded")
	ErrServer              = errors.New("internal server error")
)

// FieldErrors maps field names to one or more localized or plain error messages.
type FieldErrors map[string][]string

// Add appends an error message for the given field, initializing the map when nil.
func (f *FieldErrors) Add(field, message string) {
	if *f == nil {
		*f = make(FieldErrors)
	}
	(*f)[field] = append((*f)[field], message)
}

// HasErrors reports whether any field validation errors have been recorded.
func (f FieldErrors) HasErrors() bool {
	return len(f) > 0
}

// APIError represents a Simurgh Protocol v1.6.0 error along with its HTTP status
// and optional underlying cause for internal diagnostics.
type APIError struct {
	Status     int
	Code       ErrorCode
	Message    string
	Fields     FieldErrors
	ServerData any
	Cause      error
}

// Error implements the error interface.
func (e *APIError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return string(e.Code)
}

// Unwrap returns the underlying internal error, if any, without exposing it in
// serialized JSON responses.
func (e *APIError) Unwrap() error {
	return e.Cause
}

// Is supports matching *APIError against both protocol sentinel errors and
// another *APIError carrying the same ErrorCode.
func (e *APIError) Is(target error) bool {
	if other, ok := target.(*APIError); ok && other != nil {
		return e.Code == other.Code
	}
	switch e.Code {
	case CodeValidationError:
		return target == ErrValidation
	case CodeInvalidOldPassword:
		return target == ErrInvalidOldPassword
	case CodeFileTooLarge:
		return target == ErrFileTooLarge
	case CodeInvalidFileType:
		return target == ErrInvalidFileType
	case CodeUnauthorized:
		return target == ErrUnauthorized
	case CodeForbidden:
		return target == ErrForbidden
	case CodeNotFound:
		return target == ErrNotFound
	case CodeConflict:
		return target == ErrConflict
	case CodeConcurrencyConflict:
		return target == ErrConcurrencyConflict
	case CodeRateLimitExceeded:
		return target == ErrRateLimitExceeded
	case CodeServerError:
		return target == ErrServer
	default:
		return false
	}
}

// HTTPStatusForCode returns the canonical HTTP status code for a Simurgh ErrorCode.
func HTTPStatusForCode(code ErrorCode) int {
	switch code {
	case CodeValidationError, CodeInvalidOldPassword, CodeInvalidFileType:
		return http.StatusUnprocessableEntity
	case CodeFileTooLarge:
		return http.StatusRequestEntityTooLarge
	case CodeUnauthorized:
		return http.StatusUnauthorized
	case CodeForbidden:
		return http.StatusForbidden
	case CodeNotFound:
		return http.StatusNotFound
	case CodeConflict, CodeConcurrencyConflict:
		return http.StatusConflict
	case CodeRateLimitExceeded:
		return http.StatusTooManyRequests
	default:
		return http.StatusInternalServerError
	}
}

// NewAPIError constructs an *APIError with an explicit HTTP status and ErrorCode.
func NewAPIError(status int, code ErrorCode, message string) *APIError {
	if status <= 0 {
		status = HTTPStatusForCode(code)
	}
	return &APIError{
		Status:  status,
		Code:    code,
		Message: message,
	}
}

// NewValidationError constructs a 422 VALIDATION_ERROR with optional field-level messages.
func NewValidationError(message string, fields FieldErrors) *APIError {
	if message == "" {
		message = "The submitted data is invalid"
	}
	return &APIError{
		Status:  http.StatusUnprocessableEntity,
		Code:    CodeValidationError,
		Message: message,
		Fields:  fields,
	}
}

// NewNotFoundError constructs a 404 NOT_FOUND error.
func NewNotFoundError(message string) *APIError {
	if message == "" {
		message = "Resource not found"
	}
	return NewAPIError(http.StatusNotFound, CodeNotFound, message)
}

// NewUnauthorizedError constructs a 401 UNAUTHORIZED error.
func NewUnauthorizedError(message string) *APIError {
	if message == "" {
		message = "Authentication required"
	}
	return NewAPIError(http.StatusUnauthorized, CodeUnauthorized, message)
}

// NewForbiddenError constructs a 403 FORBIDDEN error.
func NewForbiddenError(message string) *APIError {
	if message == "" {
		message = "Access denied"
	}
	return NewAPIError(http.StatusForbidden, CodeForbidden, message)
}

// NewConflictError constructs a 409 CONFLICT error.
func NewConflictError(message string) *APIError {
	if message == "" {
		message = "Resource conflict"
	}
	return NewAPIError(http.StatusConflict, CodeConflict, message)
}

// NewConcurrencyConflictError constructs a 409 CONCURRENCY_CONFLICT error carrying
// the current server record so Simurgh can render its side-by-side diff modal.
func NewConcurrencyConflictError(message string, serverData any) *APIError {
	if message == "" {
		message = "Record has been modified by another user."
	}
	return &APIError{
		Status:     http.StatusConflict,
		Code:       CodeConcurrencyConflict,
		Message:    message,
		ServerData: serverData,
	}
}

// NewFileTooLargeError constructs a 413 FILE_TOO_LARGE error.
func NewFileTooLargeError(message string) *APIError {
	if message == "" {
		message = "Uploaded file exceeds maximum allowed size"
	}
	return NewAPIError(http.StatusRequestEntityTooLarge, CodeFileTooLarge, message)
}

// NewInvalidFileTypeError constructs a 422 INVALID_FILE_TYPE error.
func NewInvalidFileTypeError(message string) *APIError {
	if message == "" {
		message = "Uploaded file type is not allowed"
	}
	return NewAPIError(http.StatusUnprocessableEntity, CodeInvalidFileType, message)
}

// NewRateLimitError constructs a 429 RATE_LIMIT_EXCEEDED error.
func NewRateLimitError(message string) *APIError {
	if message == "" {
		message = "Rate limit exceeded"
	}
	return NewAPIError(http.StatusTooManyRequests, CodeRateLimitExceeded, message)
}

// NewServerError constructs a 500 SERVER_ERROR wrapping an internal cause.
func NewServerError(message string, cause error) *APIError {
	if message == "" {
		message = "Internal server error"
	}
	return &APIError{
		Status:  http.StatusInternalServerError,
		Code:    CodeServerError,
		Message: message,
		Cause:   cause,
	}
}
