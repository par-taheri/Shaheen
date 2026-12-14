package shaheen

// ListMeta holds pagination metadata matching Simurgh Protocol v1.6.0.
type ListMeta struct {
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PerPage  int   `json:"per_page"`
	LastPage int   `json:"last_page"`
}

// NewListMeta computes pagination metadata, clamping invalid inputs safely and
// ensuring LastPage is always at least 1 even for empty datasets.
func NewListMeta(total int64, page, perPage int) ListMeta {
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 15
	}
	if total < 0 {
		total = 0
	}
	lastPage := 1
	if total > 0 {
		lastPage = int((total + int64(perPage) - 1) / int64(perPage))
	}
	return ListMeta{
		Total:    total,
		Page:     page,
		PerPage:  perPage,
		LastPage: lastPage,
	}
}

// ListResponse is the standard paginated collection envelope for Simurgh v1.6.0.
type ListResponse[T any] struct {
	Success bool     `json:"success"`
	Data    []T      `json:"data"`
	Meta    ListMeta `json:"meta"`
}

// NewListResponse builds a ListResponse, normalizing a nil slice to an empty
// slice so JSON serialization always emits `[]` instead of `null`.
func NewListResponse[T any](data []T, meta ListMeta) ListResponse[T] {
	if data == nil {
		data = []T{}
	}
	return ListResponse[T]{
		Success: true,
		Data:    data,
		Meta:    meta,
	}
}

// SingleResponse is the standard single-record response envelope for Simurgh v1.6.0.
type SingleResponse[T any] struct {
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
	Data    T      `json:"data"`
}

// NewSingleResponse builds a successful SingleResponse envelope.
func NewSingleResponse[T any](data T, message string) SingleResponse[T] {
	return SingleResponse[T]{
		Success: true,
		Message: message,
		Data:    data,
	}
}

// MessageResponse represents a simple status/message envelope such as DELETE confirmation.
type MessageResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
}

// ErrorPayload matches Simurgh Protocol v1.6.0 ErrorPayload, extended with
// ServerData for HTTP 409 CONCURRENCY_CONFLICT modal diff rendering.
type ErrorPayload struct {
	Code       ErrorCode   `json:"code"`
	Message    string      `json:"message"`
	Fields     FieldErrors `json:"fields,omitempty"`
	ServerData any         `json:"server_data,omitempty"`
}

// ErrorResponse is the standard error envelope returned by Simurgh endpoints.
// Top-level Data mirrors Error.ServerData on OCC conflicts so frontend handlers
// checking either `err.payload.server_data` or `err.data` both succeed.
type ErrorResponse struct {
	Success bool         `json:"success"`
	Data    any          `json:"data,omitempty"`
	Error   ErrorPayload `json:"error"`
}

// UploadData describes an uploaded file returned inside UploadResponse.
type UploadData struct {
	URL      string `json:"url"`
	FileName string `json:"file_name"`
	Size     int64  `json:"size"`
	MIMEType string `json:"mime_type"`
}

// UploadResponse is the standard file-upload response envelope for Simurgh v1.6.0.
type UploadResponse struct {
	Success bool       `json:"success"`
	Message string     `json:"message"`
	Data    UploadData `json:"data"`
}
