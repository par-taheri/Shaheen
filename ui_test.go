package shaheen_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/par-taheri/shaheen"
)

func sampleSimurghFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html": {
			Data: []byte(`<!doctype html>
<html>
<head>
  <title>Default Simurgh</title>
  <script type="module" src="/assets/scripts.js"></script>
  <link rel="stylesheet" href="/assets/style.css">
</head>
<body>
  <script>
    window.APP_CONFIG = { baseURL: 'http://old.example' };
  </script>
  <script id="simurgh-schema" type="application/json">{"old":true}</script>
  <div id="app"></div>
</body>
</html>`),
		},
		"simurgh-logo.svg": {Data: []byte(`<svg></svg>`)},
		"assets/scripts.js": {
			Data: []byte(`console.log("simurgh");`),
		},
		"assets/style.css": {
			Data: []byte(`body{margin:0}`),
		},
	}
}

func TestNewUIHandler(t *testing.T) {
	t.Parallel()

	schemaTag := `<script id="simurgh-schema" type="application/json">{"$schema_version":"1.6.0"}</script>`
	h, err := shaheen.NewUIHandler(sampleSimurghFS(), schemaTag, shaheen.UIOptions{
		BaseURL: "https://api.example.com",
		Title:   "Shaheen Admin",
	})
	if err != nil {
		t.Fatalf("NewUIHandler error: %v", err)
	}

	for _, spaPath := range []string{"/", "/admin", "/admin/news", "/admin/users"} {
		req := httptest.NewRequest(http.MethodGet, spaPath, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", spaPath, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `"$schema_version":"1.6.0"`) || strings.Contains(body, `"old":true`) {
			t.Fatalf("GET %s did not replace schema script: %s", spaPath, body)
		}
		if !strings.Contains(body, `baseURL: "https://api.example.com"`) {
			t.Fatalf("GET %s missing updated BaseURL: %s", spaPath, body)
		}
		if !strings.Contains(body, `<title>Shaheen Admin</title>`) {
			t.Fatalf("GET %s missing updated title: %s", spaPath, body)
		}
	}

	// Asset exists -> immutable cache header
	reqJS := httptest.NewRequest(http.MethodGet, "/assets/scripts.js", nil)
	recJS := httptest.NewRecorder()
	h.ServeHTTP(recJS, reqJS)
	if recJS.Code != http.StatusOK || !strings.Contains(recJS.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("GET /assets/scripts.js failed: code=%d cache=%q", recJS.Code, recJS.Header().Get("Cache-Control"))
	}

	// Missing asset -> 404 (not SPA fallback)
	reqMissing := httptest.NewRequest(http.MethodGet, "/assets/missing.js", nil)
	recMissing := httptest.NewRecorder()
	h.ServeHTTP(recMissing, reqMissing)
	if recMissing.Code != http.StatusNotFound {
		t.Fatalf("GET /assets/missing.js status = %d, want 404", recMissing.Code)
	}
}

func TestNewUIHandlerMountPath(t *testing.T) {
	t.Parallel()

	schemaTag := `<script id="simurgh-schema" type="application/json">{"system":{"logo_url":"/simurgh-logo.svg"}}</script>`
	h, err := shaheen.NewUIHandler(sampleSimurghFS(), schemaTag, shaheen.UIOptions{
		MountPath: "/panel",
	})
	if err != nil {
		t.Fatalf("NewUIHandler error: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/panel/admin/news", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /panel/admin/news status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `src="/panel/assets/scripts.js"`) {
		t.Fatalf("asset src not prefixed: %s", body)
	}
	if !strings.Contains(body, `"logo_url":"/simurgh-logo.svg"`) {
		t.Fatalf("schema JSON should not be modified by asset rewriting: %s", body)
	}

	reqAsset := httptest.NewRequest(http.MethodGet, "/panel/assets/style.css", nil)
	recAsset := httptest.NewRecorder()
	h.ServeHTTP(recAsset, reqAsset)
	if recAsset.Code != http.StatusOK {
		t.Fatalf("GET /panel/assets/style.css status = %d", recAsset.Code)
	}
}
