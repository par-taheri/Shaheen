package shaheen_test

import (
	"encoding/json"
	"testing"

	"github.com/par-taheri/shaheen"
)

func TestNewListMeta(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		total    int64
		page     int
		perPage  int
		wantMeta shaheen.ListMeta
	}{
		{"empty dataset", 0, 1, 15, shaheen.ListMeta{Total: 0, Page: 1, PerPage: 15, LastPage: 1}},
		{"exact division", 30, 2, 15, shaheen.ListMeta{Total: 30, Page: 2, PerPage: 15, LastPage: 2}},
		{"remainder", 31, 3, 15, shaheen.ListMeta{Total: 31, Page: 3, PerPage: 15, LastPage: 3}},
		{"clamps invalid page and perPage", -5, 0, 0, shaheen.ListMeta{Total: 0, Page: 1, PerPage: 15, LastPage: 1}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := shaheen.NewListMeta(tc.total, tc.page, tc.perPage)
			if got != tc.wantMeta {
				t.Fatalf("NewListMeta = %+v, want %+v", got, tc.wantMeta)
			}
		})
	}
}

func TestNewListResponseNilSliceEncodesEmptyArray(t *testing.T) {
	t.Parallel()

	var rows []map[string]any
	resp := shaheen.NewListResponse(rows, shaheen.NewListMeta(0, 1, 10))
	b, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	want := `{"success":true,"data":[],"meta":{"total":0,"page":1,"per_page":10,"last_page":1}}`
	if string(b) != want {
		t.Fatalf("json = %s, want %s", string(b), want)
	}
}

func TestErrorResponseContract(t *testing.T) {
	t.Parallel()

	serverRec := map[string]any{"id": 7, "updated_at": "2026-03-15T11:00:00Z"}
	resp := shaheen.ErrorResponse{
		Success: false,
		Data:    serverRec,
		Error: shaheen.ErrorPayload{
			Code:       shaheen.CodeConcurrencyConflict,
			Message:    "Conflict",
			ServerData: serverRec,
		},
	}

	b, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if decoded["success"] != false {
		t.Fatalf("success = %v, want false", decoded["success"])
	}
	if decoded["data"] == nil {
		t.Fatal("expected top-level data field on OCC error response")
	}
	errObj, ok := decoded["error"].(map[string]any)
	if !ok || errObj["server_data"] == nil {
		t.Fatalf("expected error.server_data, got %v", decoded["error"])
	}
}
