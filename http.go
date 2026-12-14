package shaheen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

// DefaultMaxJSONBodyBytes caps JSON request bodies at 10 MiB when no explicit limit is given.
const DefaultMaxJSONBodyBytes int64 = 10 << 20

// DecodeJSON reads a single JSON object into dst, enforcing maxBytes via
// http.MaxBytesReader and returning structured *APIError values on failure.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	if r == nil || r.Body == nil {
		return NewValidationError("Request body is required", nil)
	}
	if maxBytes <= 0 {
		maxBytes = DefaultMaxJSONBodyBytes
	}

	body := http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(body)
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return NewAPIError(http.StatusRequestEntityTooLarge, CodeValidationError, "Request body exceeds maximum allowed size")
		}
		return NewValidationError("Invalid JSON request body", nil)
	}

	// Reject trailing tokens after the primary JSON payload to prevent request smuggling.
	var trailing struct{}
	if err := dec.Decode(&trailing); err != io.EOF {
		return NewValidationError("Request body must contain a single JSON payload", nil)
	}
	return nil
}

// WriteJSON serializes payload into an in-memory buffer first so serialization
// failures cannot leave partial headers or truncated JSON on the wire.
func WriteJSON(w http.ResponseWriter, status int, payload any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, err := w.Write(buf.Bytes())
	return err
}

// WriteError writes a canonical Simurgh Protocol v1.6.0 ErrorResponse.
// Non-APIError values are mapped to HTTP 500 SERVER_ERROR without leaking
// internal error details to clients.
func WriteError(w http.ResponseWriter, err error) {
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr != nil {
		status := apiErr.Status
		if status <= 0 {
			status = HTTPStatusForCode(apiErr.Code)
		}
		resp := ErrorResponse{
			Success: false,
			Data:    apiErr.ServerData,
			Error: ErrorPayload{
				Code:       apiErr.Code,
				Message:    apiErr.Message,
				Fields:     apiErr.Fields,
				ServerData: apiErr.ServerData,
			},
		}
		_ = WriteJSON(w, status, resp)
		return
	}

	_ = WriteJSON(w, http.StatusInternalServerError, ErrorResponse{
		Success: false,
		Error: ErrorPayload{
			Code:    CodeServerError,
			Message: "Internal server error",
		},
	})
}

// ExtractOCCToken resolves the client's Optimistic Concurrency Control token,
// preferring the HTTP If-Match header (stripping optional weak W/ and quotes)
// and falling back to the request body's concurrency field value.
func ExtractOCCToken(r *http.Request, bodyToken string) string {
	if r != nil {
		if ifMatch := strings.TrimSpace(r.Header.Get("If-Match")); ifMatch != "" {
			ifMatch = strings.TrimPrefix(ifMatch, "W/")
			ifMatch = strings.TrimSpace(ifMatch)
			if len(ifMatch) >= 2 && strings.HasPrefix(ifMatch, `"`) && strings.HasSuffix(ifMatch, `"`) {
				ifMatch = ifMatch[1 : len(ifMatch)-1]
			}
			if ifMatch = strings.TrimSpace(ifMatch); ifMatch != "" {
				return ifMatch
			}
		}
	}
	return strings.TrimSpace(bodyToken)
}

// CompareOCC checks whether clientToken matches serverToken directly or as
// equivalent RFC3339/RFC3339Nano instants across timezone representations.
func CompareOCC(clientToken, serverToken string) bool {
	c := strings.TrimSpace(clientToken)
	s := strings.TrimSpace(serverToken)
	if c == s {
		return true
	}
	tc, errC := time.Parse(time.RFC3339Nano, c)
	ts, errS := time.Parse(time.RFC3339Nano, s)
	if errC == nil && errS == nil {
		return tc.Equal(ts)
	}
	return false
}

// CheckOCC verifies clientToken against serverToken when both are non-empty,
// returning a 409 CONCURRENCY_CONFLICT *APIError with serverData on mismatch.
func CheckOCC(clientToken, serverToken string, serverData any) error {
	if strings.TrimSpace(clientToken) == "" || strings.TrimSpace(serverToken) == "" {
		return nil
	}
	if !CompareOCC(clientToken, serverToken) {
		return NewConcurrencyConflictError("Record has been modified by another user.", serverData)
	}
	return nil
}

// UploadConfig mirrors Simurgh Protocol v1.6.0 UploadConfig constraints.
type UploadConfig struct {
	AllowedExtensions []string
	MaxSizeMB         float64
}

// UploadRequest describes a parsed multipart file ready for application storage.
type UploadRequest struct {
	Filename string
	Size     int64
	MIMEType string
	Content  io.Reader
}

// UploadHandler persists uploaded files and returns metadata formatted for Simurgh.
type UploadHandler interface {
	Upload(ctx context.Context, req UploadRequest) (UploadData, error)
}

// UploadHandlerFunc adapts a function to the UploadHandler interface.
type UploadHandlerFunc func(ctx context.Context, req UploadRequest) (UploadData, error)

// Upload delegates to f.
func (f UploadHandlerFunc) Upload(ctx context.Context, req UploadRequest) (UploadData, error) {
	return f(ctx, req)
}

// ValidateUpload enforces file size and extension rules from UploadConfig,
// returning FILE_TOO_LARGE or INVALID_FILE_TYPE errors per Simurgh Protocol v1.6.0.
func ValidateUpload(filename string, size int64, cfg UploadConfig) error {
	if cfg.MaxSizeMB > 0 {
		maxBytes := int64(cfg.MaxSizeMB * 1024 * 1024)
		if size > maxBytes {
			return NewFileTooLargeError(fmt.Sprintf("File exceeds maximum size of %.2g MB", cfg.MaxSizeMB))
		}
	}
	if len(cfg.AllowedExtensions) > 0 {
		ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))
		if ext == "" {
			return NewInvalidFileTypeError("File extension is required")
		}
		allowed := false
		for _, candidate := range cfg.AllowedExtensions {
			normalized := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(candidate), "."))
			if normalized != "" && ext == normalized {
				allowed = true
				break
			}
		}
		if !allowed {
			return NewInvalidFileTypeError("File type ." + ext + " is not allowed")
		}
	}
	return nil
}

// ParseMultipartUpload extracts an uploaded file from a multipart/form-data request,
// sniffing its MIME type if the part header omits it and returning a cleanup
// function to close the underlying multipart file handle.
func ParseMultipartUpload(r *http.Request, fieldName string, maxSizeMB float64) (UploadRequest, func(), error) {
	if r == nil {
		return UploadRequest{}, func() {}, NewValidationError("Request is required", nil)
	}
	if fieldName == "" {
		fieldName = "file"
	}
	if maxSizeMB <= 0 {
		maxSizeMB = 10
	}

	const maxMemory = 8 << 20
	if err := r.ParseMultipartForm(maxMemory); err != nil {
		return UploadRequest{}, func() {}, NewValidationError("Invalid multipart upload payload", nil)
	}

	file, header, err := r.FormFile(fieldName)
	if err != nil {
		return UploadRequest{}, func() {}, NewValidationError("Missing uploaded file field: "+fieldName, nil)
	}

	cleanup := func() {
		_ = file.Close()
	}

	maxBytes := int64(maxSizeMB * 1024 * 1024)
	if header.Size > maxBytes {
		cleanup()
		return UploadRequest{}, func() {}, NewFileTooLargeError(fmt.Sprintf("File exceeds maximum size of %.2g MB", maxSizeMB))
	}

	mimeType := strings.TrimSpace(header.Header.Get("Content-Type"))
	if mimeType == "" || mimeType == "application/octet-stream" {
		var head [512]byte
		n, readErr := file.Read(head[:])
		if readErr != nil && readErr != io.EOF {
			cleanup()
			return UploadRequest{}, func() {}, NewServerError("Failed to inspect uploaded file", readErr)
		}
		if _, seekErr := file.Seek(0, io.SeekStart); seekErr != nil {
			cleanup()
			return UploadRequest{}, func() {}, NewServerError("Failed to reset uploaded file stream", seekErr)
		}
		if n > 0 {
			mimeType = http.DetectContentType(head[:n])
		} else {
			mimeType = "application/octet-stream"
		}
	}

	return UploadRequest{
		Filename: header.Filename,
		Size:     header.Size,
		MIMEType: mimeType,
		Content:  file,
	}, cleanup, nil
}
