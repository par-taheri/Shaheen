package shaheen_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/par-taheri/shaheen"
)

func TestAPIErrorMatchingAndUnwrap(t *testing.T) {
	t.Parallel()

	cause := errors.New("sql: no rows")

	tests := []struct {
		name     string
		err      error
		sentinel error
		wantCode shaheen.ErrorCode
		wantHTTP int
	}{
		{"validation", shaheen.NewValidationError("", nil), shaheen.ErrValidation, shaheen.CodeValidationError, http.StatusUnprocessableEntity},
		{"invalid_old_password", shaheen.NewAPIError(0, shaheen.CodeInvalidOldPassword, "bad pass"), shaheen.ErrInvalidOldPassword, shaheen.CodeInvalidOldPassword, http.StatusUnprocessableEntity},
		{"file_too_large", shaheen.NewFileTooLargeError(""), shaheen.ErrFileTooLarge, shaheen.CodeFileTooLarge, http.StatusRequestEntityTooLarge},
		{"invalid_file_type", shaheen.NewInvalidFileTypeError(""), shaheen.ErrInvalidFileType, shaheen.CodeInvalidFileType, http.StatusUnprocessableEntity},
		{"unauthorized", shaheen.NewUnauthorizedError(""), shaheen.ErrUnauthorized, shaheen.CodeUnauthorized, http.StatusUnauthorized},
		{"forbidden", shaheen.NewForbiddenError(""), shaheen.ErrForbidden, shaheen.CodeForbidden, http.StatusForbidden},
		{"not_found", shaheen.NewNotFoundError(""), shaheen.ErrNotFound, shaheen.CodeNotFound, http.StatusNotFound},
		{"conflict", shaheen.NewConflictError(""), shaheen.ErrConflict, shaheen.CodeConflict, http.StatusConflict},
		{"concurrency_conflict", shaheen.NewConcurrencyConflictError("", map[string]any{"id": 1}), shaheen.ErrConcurrencyConflict, shaheen.CodeConcurrencyConflict, http.StatusConflict},
		{"rate_limit", shaheen.NewRateLimitError(""), shaheen.ErrRateLimitExceeded, shaheen.CodeRateLimitExceeded, http.StatusTooManyRequests},
		{"server", shaheen.NewServerError("", cause), shaheen.ErrServer, shaheen.CodeServerError, http.StatusInternalServerError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if !errors.Is(tc.err, tc.sentinel) {
				t.Fatalf("errors.Is(%v, %v) = false", tc.err, tc.sentinel)
			}
			var apiErr *shaheen.APIError
			if !errors.As(tc.err, &apiErr) {
				t.Fatalf("errors.As failed for %T", tc.err)
			}
			if apiErr.Code != tc.wantCode {
				t.Fatalf("Code = %s, want %s", apiErr.Code, tc.wantCode)
			}
			if apiErr.Status != tc.wantHTTP {
				t.Fatalf("Status = %d, want %d", apiErr.Status, tc.wantHTTP)
			}
			if !errors.Is(tc.err, shaheen.NewAPIError(0, tc.wantCode, "other message")) {
				t.Fatalf("errors.Is same ErrorCode = false")
			}
		})
	}

	srvErr := shaheen.NewServerError("boom", cause)
	if !errors.Is(srvErr, cause) {
		t.Fatal("expected NewServerError to unwrap to cause")
	}
}

func TestFieldErrors(t *testing.T) {
	t.Parallel()

	var fe shaheen.FieldErrors
	if fe.HasErrors() {
		t.Fatal("empty FieldErrors should return HasErrors() == false")
	}
	fe.Add("email", "Invalid email")
	fe.Add("email", "Already taken")
	if !fe.HasErrors() {
		t.Fatal("populated FieldErrors should return HasErrors() == true")
	}
	if len(fe["email"]) != 2 {
		t.Fatalf("len(fe[email]) = %d, want 2", len(fe["email"]))
	}
}
