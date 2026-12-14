package shaheen_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/par-taheri/shaheen"
)

func BenchmarkOptionalUnmarshalJSON(b *testing.B) {
	payload := []byte(`{"title":"Simurgh Panel","published":true,"count":42}`)
	type sample struct {
		Title     shaheen.Optional[string] `json:"title,omitzero"`
		Published shaheen.Optional[bool]   `json:"published,omitzero"`
		Count     shaheen.Optional[int64]  `json:"count,omitzero"`
	}
	b.ReportAllocs()
	for b.Loop() {
		var s sample
		if err := json.Unmarshal(payload, &s); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptionalMarshalOmitzero(b *testing.B) {
	type sample struct {
		Title     shaheen.Optional[string] `json:"title,omitzero"`
		Published shaheen.Optional[bool]   `json:"published,omitzero"`
		Count     shaheen.Optional[int64]  `json:"count,omitzero"`
	}
	s := sample{
		Title:     shaheen.Some("Simurgh"),
		Published: shaheen.NullValue[bool](),
		Count:     shaheen.Unset[int64](),
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := json.Marshal(s); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseListValues(b *testing.B) {
	vals, err := url.ParseQuery("page=2&per_page=25&search=simurgh&sort=-created_at&filter[status]=open,in_progress&filter[author_id]=7&filter[price][gte]=100&filter[price][lte]=500")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := shaheen.ParseListValues(vals, 15, 100, "-id"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSQLWhereBuilder(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		wb := shaheen.NewSQLWhereBuilder(shaheen.DialectPostgres)
		wb.AddCond("published", "=", true)
		wb.AddIn("status", []any{"open", "in_progress", "replied"})
		wb.AddSearch([]string{"title", "content"}, "simurgh_100%")
		_ = wb.WhereSQL()
		_ = wb.Args()
	}
}

func BenchmarkCompareOCC(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if !shaheen.CompareOCC("2026-03-15T14:30:00+03:30", "2026-03-15T11:00:00Z") {
			b.Fatal("expected match")
		}
	}
}
