package shaheen

import (
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// UIOptions configures how NewUIHandler serves the Simurgh Panel frontend
// bundle and embeds the compiled .heen schema manifest.
type UIOptions struct {
	// BaseURL sets window.APP_CONFIG.baseURL (empty uses same-origin relative API paths).
	BaseURL string
	// MountPath sets an optional URL prefix (e.g. "/panel") when the UI is not
	// hosted at the domain root, rewriting asset links and stripping the prefix.
	MountPath string
	// Title overrides the HTML <title> tag when non-empty.
	Title string
}

// NewUIHandler builds a stdlib http.Handler that serves static Simurgh Panel
// assets from distFS and renders index.html with schemaScriptTag and
// window.APP_CONFIG injected for all SPA routes.
func NewUIHandler(distFS fs.FS, schemaScriptTag string, opts UIOptions) (http.Handler, error) {
	if distFS == nil {
		return nil, fmt.Errorf("distFS cannot be nil")
	}

	rawHTML, err := fs.ReadFile(distFS, "index.html")
	if err != nil {
		return nil, fmt.Errorf("read index.html from distFS: %w", err)
	}

	mountPrefix := strings.TrimRight(opts.MountPath, "/")
	if mountPrefix != "" && !strings.HasPrefix(mountPrefix, "/") {
		mountPrefix = "/" + mountPrefix
	}

	doc := string(rawHTML)

	// Rewrite asset links before injecting schemaScriptTag so JSON values inside
	// the embedded schema remain untouched.
	if mountPrefix != "" {
		doc = strings.ReplaceAll(doc, `"/assets/`, `"`+mountPrefix+`/assets/`)
		doc = strings.ReplaceAll(doc, `"/simurgh-logo.svg"`, `"`+mountPrefix+`/simurgh-logo.svg"`)
	}

	if opts.Title != "" {
		doc = replaceHTMLTag(doc, "<title>", "</title>", "<title>"+html.EscapeString(opts.Title)+"</title>")
	}

	baseURLJSON, err := json.Marshal(opts.BaseURL)
	if err != nil {
		return nil, fmt.Errorf("marshal BaseURL: %w", err)
	}
	appConfigScript := "<script>window.APP_CONFIG = { baseURL: " + string(baseURLJSON) + " };</script>"
	doc = injectOrReplaceScript(doc, "window.APP_CONFIG", appConfigScript, "</head>")

	if strings.TrimSpace(schemaScriptTag) != "" {
		doc = injectOrReplaceSchema(doc, schemaScriptTag)
	}

	rendered := []byte(doc)
	fileServer := http.FileServerFS(distFS)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqPath := r.URL.Path
		if mountPrefix != "" {
			if reqPath != mountPrefix && !strings.HasPrefix(reqPath, mountPrefix+"/") {
				http.NotFound(w, r)
				return
			}
			reqPath = strings.TrimPrefix(reqPath, mountPrefix)
		}

		clean := strings.TrimPrefix(path.Clean("/"+reqPath), "/")
		if clean != "" && clean != "index.html" {
			if info, statErr := fs.Stat(distFS, clean); statErr == nil && !info.IsDir() {
				if strings.HasPrefix(clean, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				rCopy := r.Clone(r.Context())
				rCopy.URL.Path = "/" + clean
				fileServer.ServeHTTP(w, rCopy)
				return
			}
			if strings.HasPrefix(clean, "assets/") || hasStaticAssetExt(clean) {
				http.NotFound(w, r)
				return
			}
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(rendered)
	}), nil
}

func replaceHTMLTag(doc, openTag, closeTag, replacement string) string {
	start := strings.Index(doc, openTag)
	if start == -1 {
		return doc
	}
	endRel := strings.Index(doc[start:], closeTag)
	if endRel == -1 {
		return doc
	}
	end := start + endRel + len(closeTag)
	return doc[:start] + replacement + doc[end:]
}

func injectOrReplaceScript(doc, marker, replacement, fallbackAnchor string) string {
	if idx := strings.Index(doc, marker); idx != -1 {
		start := strings.LastIndex(doc[:idx], "<script")
		endRel := strings.Index(doc[idx:], "</script>")
		if start != -1 && endRel != -1 {
			end := idx + endRel + len("</script>")
			return doc[:start] + replacement + doc[end:]
		}
	}
	if anchor := strings.Index(doc, fallbackAnchor); anchor != -1 {
		return doc[:anchor] + replacement + "\n" + doc[anchor:]
	}
	return doc + "\n" + replacement
}

func injectOrReplaceSchema(doc, schemaScriptTag string) string {
	for _, needle := range []string{`<script id="simurgh-schema"`, `<script id='simurgh-schema'`} {
		if start := strings.Index(doc, needle); start != -1 {
			if endRel := strings.Index(doc[start:], "</script>"); endRel != -1 {
				end := start + endRel + len("</script>")
				return doc[:start] + schemaScriptTag + doc[end:]
			}
		}
	}
	if appIdx := strings.Index(doc, `<div id="app">`); appIdx != -1 {
		return doc[:appIdx] + schemaScriptTag + "\n" + doc[appIdx:]
	}
	if bodyIdx := strings.Index(doc, "</body>"); bodyIdx != -1 {
		return doc[:bodyIdx] + schemaScriptTag + "\n" + doc[bodyIdx:]
	}
	return doc + "\n" + schemaScriptTag
}

func hasStaticAssetExt(clean string) bool {
	switch strings.ToLower(path.Ext(clean)) {
	case ".js", ".mjs", ".css", ".svg", ".png", ".jpg", ".jpeg", ".webp", ".gif", ".ico", ".woff", ".woff2", ".ttf", ".map":
		return true
	default:
		return false
	}
}
