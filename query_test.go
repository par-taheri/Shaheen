package shaheen_test

import (
	"errors"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"

	"github.com/par-taheri/shaheen"
)

func TestParseListValues(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		rawQuery    string
		defPerPage  int
		maxPerPage  int
		defaultSort string
		want        shaheen.ListParams
		wantErr     bool
	}{
		{
			name:        "defaults",
			rawQuery:    "",
			defPerPage:  20,
			maxPerPage:  100,
			defaultSort: "-created_at",
			want: shaheen.ListParams{
				Page:    1,
				PerPage: 20,
				Sort:    shaheen.SortSpec{Field: "created_at", Desc: true},
			},
		},
		{
			name:        "pagination clamped and asc sort",
			rawQuery:    "page=3&per_page=500&search=%20hello%20&sort=title",
			defPerPage:  15,
			maxPerPage:  50,
			defaultSort: "id",
			want: shaheen.ListParams{
				Page:    3,
				PerPage: 50,
				Search:  "hello",
				Sort:    shaheen.SortSpec{Field: "title", Desc: false},
			},
		},
		{
			name:        "filters exact, IN, operators, and deterministic order",
			rawQuery:    "filter[status]=open,in_progress&filter[author_id]=7&filter[price][gte]=100&filter[price][lte]=500&filter[ignored]=",
			defPerPage:  15,
			maxPerPage:  100,
			defaultSort: "id",
			want: shaheen.ListParams{
				Page:    1,
				PerPage: 15,
				Sort:    shaheen.SortSpec{Field: "id", Desc: false},
				Filters: []shaheen.FilterCondition{
					{Field: "author_id", Op: shaheen.OpEq, Value: "7"},
					{Field: "price", Op: shaheen.OpGte, Value: "100"},
					{Field: "price", Op: shaheen.OpLte, Value: "500"},
					{Field: "status", Op: shaheen.OpIn, Values: []string{"open", "in_progress"}},
				},
			},
		},
		{
			name:     "invalid page",
			rawQuery: "page=0",
			wantErr:  true,
		},
		{
			name:     "invalid per_page",
			rawQuery: "per_page=abc",
			wantErr:  true,
		},
		{
			name:     "unsupported operator",
			rawQuery: "filter[title][like]=foo",
			wantErr:  true,
		},
		{
			name:     "empty filter key",
			rawQuery: "filter[]=foo",
			wantErr:  true,
		},
		{
			name:     "nested brackets rejected",
			rawQuery: "filter[a][b][c]=foo",
			wantErr:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			vals, err := url.ParseQuery(tc.rawQuery)
			if err != nil {
				t.Fatalf("url.ParseQuery error: %v", err)
			}
			got, err := shaheen.ParseListValues(vals, tc.defPerPage, tc.maxPerPage, tc.defaultSort)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected validation error, got nil")
				}
				if !errors.Is(err, shaheen.ErrValidation) {
					t.Fatalf("expected ErrValidation, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestParseListParamsRequest(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest("GET", "/api/admin/users?page=2&sort=-id", nil)
	got, err := shaheen.ParseListParams(req, 10, 50, "id")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Page != 2 || !got.Sort.Desc || got.Sort.Field != "id" {
		t.Fatalf("unexpected ListParams: %+v", got)
	}
}
