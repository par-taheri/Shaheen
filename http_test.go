package shaheen_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/par-taheri/shaheen"
)

func TestDecodeJSON(t *testing.T) {
	t.Parallel()

	type body struct {
		Title string `json:"title"`
	}

	t.Run("valid payload", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"title":"hello"}`))
		rec := httptest.NewRecorder()
		var b body
		if err := shaheen.DecodeJSON(rec, req, &b, 1024); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if b.Title != "hello" {
			t.Fatalf("title = %q, want hello", b.Title)
		}
	})

	t.Run("trailing tokens rejected", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"title":"a"}{"title":"b"}`))
		rec := httptest.NewRecorder()
		var b body
		err := shaheen.DecodeJSON(rec, req, &b, 1024)
		if !errors.Is(err, shaheen.ErrValidation) {
			t.Fatalf("expected ErrValidation, got %v", err)
		}
	})

	t.Run("oversized payload returns 413", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"title":"0123456789abcdef"}`))
		rec := httptest.NewRecorder()
		var b body
		err := shaheen.DecodeJSON(rec, req, &b, 10)
		var apiErr *shaheen.APIError
		if !errors.As(err, &apiErr) || apiErr.Status != http.StatusRequestEntityTooLarge {
			t.Fatalf("expected 413 APIError, got %v", err)
		}
	})
}

func TestWriteError(t *testing.T) {
	t.Parallel()

	t.Run("OCC 409 includes data and error.server_data", func(t *testing.T) {
		t.Parallel()
		rec := httptest.NewRecorder()
		err := shaheen.NewConcurrencyConflictError("Stale version", map[string]any{"id": 9, "title": "Server"})
		shaheen.WriteError(rec, err)

		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d, want 409", rec.Code)
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("json unmarshal error: %v", err)
		}
		if out["data"] == nil {
			t.Fatal("expected top-level data on 409 response")
		}
		errMap := out["error"].(map[string]any)
		if errMap["code"] != string(shaheen.CodeConcurrencyConflict) || errMap["server_data"] == nil {
			t.Fatalf("unexpected error payload: %v", errMap)
		}
	})

	t.Run("unknown error does not leak internals", func(t *testing.T) {
		t.Parallel()
		rec := httptest.NewRecorder()
		shaheen.WriteError(rec, errors.New("db password=secret failed"))

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
		if strings.Contains(rec.Body.String(), "secret") {
			t.Fatalf("response leaked internal error message: %s", rec.Body.String())
		}
	})
}

func TestOCCMethods(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodPut, "/", nil)
	req.Header.Set("If-Match", `W/"2026-03-15T11:00:00Z"`)
	if got := shaheen.ExtractOCCToken(req, "fallback"); got != "2026-03-15T11:00:00Z" {
		t.Fatalf("ExtractOCCToken = %q", got)
	}

	reqNoHdr := httptest.NewRequest(http.MethodPut, "/", nil)
	if got := shaheen.ExtractOCCToken(reqNoHdr, " 2026-03-15T11:00:00Z "); got != "2026-03-15T11:00:00Z" {
		t.Fatalf("ExtractOCCToken fallback = %q", got)
	}

	if !shaheen.CompareOCC("2026-03-15T14:30:00+03:30", "2026-03-15T11:00:00Z") {
		t.Fatal("expected timezone-equivalent RFC3339 timestamps to match")
	}

	if err := shaheen.CheckOCC("v1", "v2", map[string]any{"id": 1}); !errors.Is(err, shaheen.ErrConcurrencyConflict) {
		t.Fatalf("expected ErrConcurrencyConflict, got %v", err)
	}
}

func TestUploadValidationAndMultipart(t *testing.T) {
	t.Parallel()

	cfg := shaheen.UploadConfig{
		AllowedExtensions: []string{"jpg", ".PNG"},
		MaxSizeMB:         1,
	}

	if err := shaheen.ValidateUpload("photo.JPG", 1024, cfg); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := shaheen.ValidateUpload("script.exe", 1024, cfg); !errors.Is(err, shaheen.ErrInvalidFileType) {
		t.Fatalf("expected ErrInvalidFileType, got %v", err)
	}
	if err := shaheen.ValidateUpload("big.png", 2*1024*1024, cfg); !errors.Is(err, shaheen.ErrFileTooLarge) {
		t.Fatalf("expected ErrFileTooLarge, got %v", err)
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "hello.txt")
	if err != nil {
		t.Fatalf("CreateFormFile error: %v", err)
	}
	if _, err := fw.Write([]byte("simurgh upload test")); err != nil {
		t.Fatalf("Write error: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("Close error: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/admin/uploads", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())

	upReq, cleanup, err := shaheen.ParseMultipartUpload(req, "file", 2)
	if err != nil {
		t.Fatalf("ParseMultipartUpload error: %v", err)
	}
	defer cleanup()

	data, err := io.ReadAll(upReq.Content)
	if err != nil {
		t.Fatalf("ReadAll error: %v", err)
	}
	if upReq.Filename != "hello.txt" || string(data) != "simurgh upload test" {
		t.Fatalf("unexpected UploadRequest: %+v data=%q", upReq, string(data))
	}

	handler := shaheen.UploadHandlerFunc(func(_ context.Context, r shaheen.UploadRequest) (shaheen.UploadData, error) {
		return shaheen.UploadData{
			URL:      "/uploads/" + r.Filename,
			FileName: r.Filename,
			Size:     r.Size,
			MIMEType: r.MIMEType,
		}, nil
	})
	res, err := handler.Upload(context.Background(), upReq)
	if err != nil || res.URL != "/uploads/hello.txt" {
		t.Fatalf("UploadHandlerFunc failed: res=%+v err=%v", res, err)
	}
}
