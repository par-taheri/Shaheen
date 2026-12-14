package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBlogMuxRoutesAndUI(t *testing.T) {
	t.Parallel()

	h := newMux()

	tests := []struct {
		name     string
		path     string
		wantCode int
		wantBody string
	}{
		{
			name:     "root serves Simurgh UI with embedded schema",
			path:     "/",
			wantCode: http.StatusOK,
			wantBody: `<script id="simurgh-schema" type="application/json">`,
		},
		{
			name:     "admin SPA route serves Simurgh HTML and scripts",
			path:     "/admin",
			wantCode: http.StatusOK,
			wantBody: `/assets/scripts.js`,
		},
		{
			name:     "admin resource SPA route serves Simurgh HTML",
			path:     "/admin/news",
			wantCode: http.StatusOK,
			wantBody: `Shaheen Blog Admin`,
		},
		{
			name:     "static JS bundle is served",
			path:     "/assets/scripts.js",
			wantCode: http.StatusOK,
			wantBody: "",
		},
		{
			name:     "schema json endpoint",
			path:     "/api/admin/schema",
			wantCode: http.StatusOK,
			wantBody: `"$schema_version"`,
		},
		{
			name:     "list news hydrates author display",
			path:     "/api/admin/news",
			wantCode: http.StatusOK,
			wantBody: `"author_id_display":"Parham Taheri"`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("GET %s status = %d, want %d (body: %s)", tc.path, rec.Code, tc.wantCode, rec.Body.String())
			}
			if tc.wantBody != "" && !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Fatalf("GET %s body missing %q", tc.path, tc.wantBody)
			}
		})
	}

	// Verify demo session login -> /auth/me flow.
	loginReq := httptest.NewRequest(http.MethodPost, "/api/admin/auth/login", strings.NewReader(`{"email":"parham@example.com","password":"demo"}`))
	loginRec := httptest.NewRecorder()
	h.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("POST /api/admin/auth/login status = %d", loginRec.Code)
	}
	cookies := loginRec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie on login")
	}

	meReq := httptest.NewRequest(http.MethodGet, "/api/admin/auth/me", nil)
	meReq.AddCookie(cookies[0])
	meRec := httptest.NewRecorder()
	h.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK || !strings.Contains(meRec.Body.String(), `"Parham Taheri"`) {
		t.Fatalf("GET /api/admin/auth/me failed: code=%d body=%s", meRec.Code, meRec.Body.String())
	}
}
