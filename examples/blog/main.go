// Command blog demonstrates a runnable Go service powered by code generated from
// .heen schemas and mounted on stdlib net/http for Simurgh Panel v1.6.0.
//
//go:generate go run ../../cmd/shaheen generate -in ./schemas -out ./admin
package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/par-taheri/shaheen"
	"github.com/par-taheri/shaheen/examples/blog/admin"
)

func main() {
	now := time.Now().UTC()
	users := &memoryUserStore{
		nextID: 2,
		rows: []admin.User{
			{
				ID:        1,
				FullName:  "Parham Taheri",
				Email:     "parham@example.com",
				Role:      "admin",
				IsActive:  true,
				CreatedAt: now,
				UpdatedAt: now,
			},
		},
	}

	content := "<p>Zero-reflection Simurgh backend generated from .heen schemas.</p>"
	news := &memoryNewsStore{
		nextID: 2,
		rows: []admin.NewsItem{
			{
				ID:          1,
				Title:       "Introducing Shaheen for Simurgh Protocol v1.6.0",
				AuthorID:    1,
				Content:     &content,
				Published:   true,
				PublishDate: &now,
				CreatedBy:   1,
				UpdatedBy:   1,
				CreatedAt:   now,
				UpdatedAt:   now,
			},
		},
	}

	adminHandler := admin.NewHandler(
		admin.Stores{
			User:     users,
			NewsItem: news,
		},
		admin.WithActorExtractor(func(r *http.Request) (shaheen.Actor, error) {
			// Replace with your session/JWT authentication middleware in production.
			return shaheen.Actor{ID: "1", Role: "admin"}, nil
		}),
		admin.WithNewsItemHooks(admin.NewsItemHooks{
			AfterCreate: func(_ context.Context, rec admin.NewsItem) error {
				log.Printf("created news item #%d (%s)", rec.ID, rec.Title)
				return nil
			},
		}),
		admin.WithUploadHandler(shaheen.UploadHandlerFunc(func(_ context.Context, req shaheen.UploadRequest) (shaheen.UploadData, error) {
			_, _ = io.Copy(io.Discard, req.Content)
			return shaheen.UploadData{
				URL:      "/uploads/" + req.Filename,
				FileName: req.Filename,
				Size:     req.Size,
				MIMEType: req.MIMEType,
			}, nil
		})),
	)

	mux := http.NewServeMux()
	mux.Handle("/api/admin/", adminHandler)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, "<!doctype html><html><head><title>Shaheen Blog Example</title></head><body>\n%s\n</body></html>\n", admin.SchemaScriptTag())
	})

	addr := ":8080"
	log.Printf("Shaheen blog example listening on http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

type memoryUserStore struct {
	mu     sync.RWMutex
	nextID int64
	rows   []admin.User
}

func (s *memoryUserStore) List(_ context.Context, p shaheen.ListParams) ([]admin.User, int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var filtered []admin.User
	q := strings.ToLower(p.Search)
	for _, r := range s.rows {
		if q != "" && !strings.Contains(strings.ToLower(r.FullName), q) && !strings.Contains(strings.ToLower(r.Email), q) {
			continue
		}
		filtered = append(filtered, r)
	}
	if p.Sort.Desc {
		slices.Reverse(filtered)
	}
	return paginateSlice(filtered, p.Page, p.PerPage), int64(len(filtered)), nil
}

func (s *memoryUserStore) Get(_ context.Context, id int64) (admin.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, r := range s.rows {
		if r.ID == id {
			return r, nil
		}
	}
	return admin.User{}, shaheen.NewNotFoundError("user not found")
}

func (s *memoryUserStore) Create(_ context.Context, rec admin.User) (admin.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec.ID = s.nextID
	s.nextID++
	now := time.Now().UTC()
	rec.CreatedAt = now
	rec.UpdatedAt = now
	s.rows = append(s.rows, rec)
	return rec, nil
}

func (s *memoryUserStore) Update(_ context.Context, id int64, rec admin.User) (admin.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.rows {
		if s.rows[i].ID == id {
			rec.ID = id
			rec.UpdatedAt = time.Now().UTC()
			s.rows[i] = rec
			return rec, nil
		}
	}
	return admin.User{}, shaheen.NewNotFoundError("user not found")
}

func (s *memoryUserStore) Delete(_ context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.rows {
		if s.rows[i].ID == id {
			s.rows = slices.Delete(s.rows, i, i+1)
			return nil
		}
	}
	return shaheen.NewNotFoundError("user not found")
}

func (s *memoryUserStore) Exists(_ context.Context, field string, value any, excludeID *int64) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	target, _ := value.(string)
	for _, r := range s.rows {
		if excludeID != nil && r.ID == *excludeID {
			continue
		}
		if field == "email" && strings.EqualFold(r.Email, target) {
			return true, nil
		}
	}
	return false, nil
}

func (s *memoryUserStore) LookupFullNameByID(_ context.Context, keys []int64) (map[int64]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[int64]string, len(keys))
	for _, k := range keys {
		for _, r := range s.rows {
			if r.ID == k {
				out[k] = r.FullName
				break
			}
		}
	}
	return out, nil
}

type memoryNewsStore struct {
	mu     sync.RWMutex
	nextID int64
	rows   []admin.NewsItem
}

func (s *memoryNewsStore) List(_ context.Context, p shaheen.ListParams) ([]admin.NewsItem, int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var filtered []admin.NewsItem
	q := strings.ToLower(p.Search)
	for _, r := range s.rows {
		if q != "" && !strings.Contains(strings.ToLower(r.Title), q) {
			continue
		}
		filtered = append(filtered, r)
	}
	if p.Sort.Desc {
		slices.Reverse(filtered)
	}
	return paginateSlice(filtered, p.Page, p.PerPage), int64(len(filtered)), nil
}

func (s *memoryNewsStore) Get(_ context.Context, id int64) (admin.NewsItem, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, r := range s.rows {
		if r.ID == id {
			return r, nil
		}
	}
	return admin.NewsItem{}, shaheen.NewNotFoundError("news_item not found")
}

func (s *memoryNewsStore) Create(_ context.Context, rec admin.NewsItem) (admin.NewsItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec.ID = s.nextID
	s.nextID++
	s.rows = append(s.rows, rec)
	return rec, nil
}

func (s *memoryNewsStore) Update(_ context.Context, id int64, rec admin.NewsItem) (admin.NewsItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.rows {
		if s.rows[i].ID == id {
			rec.ID = id
			s.rows[i] = rec
			return rec, nil
		}
	}
	return admin.NewsItem{}, shaheen.NewNotFoundError("news_item not found")
}

func (s *memoryNewsStore) Delete(_ context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.rows {
		if s.rows[i].ID == id {
			s.rows = slices.Delete(s.rows, i, i+1)
			return nil
		}
	}
	return shaheen.NewNotFoundError("news_item not found")
}

func (s *memoryNewsStore) Exists(_ context.Context, _ string, _ any, _ *int64) (bool, error) {
	return false, nil
}

func paginateSlice[T any](items []T, page, perPage int) []T {
	start := (page - 1) * perPage
	if start >= len(items) {
		return nil
	}
	end := start + perPage
	if end > len(items) {
		end = len(items)
	}
	return slices.Clone(items[start:end])
}
