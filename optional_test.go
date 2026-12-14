package shaheen_test

import (
	"encoding/json"
	"testing"

	"github.com/par-taheri/shaheen"
)

type patchPayload struct {
	Title     shaheen.Optional[string] `json:"title,omitzero"`
	Published shaheen.Optional[bool]   `json:"published,omitzero"`
	Count     shaheen.Optional[int64]  `json:"count,omitzero"`
}

func TestOptionalUnmarshalJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		raw          string
		wantTitle    shaheen.Optional[string]
		wantPub      shaheen.Optional[bool]
		wantCountSet bool
	}{
		{
			name:      "omitted fields stay unset",
			raw:       `{}`,
			wantTitle: shaheen.Unset[string](),
			wantPub:   shaheen.Unset[bool](),
		},
		{
			name:      "explicit null sets Null=true",
			raw:       `{"title": null, "published": false}`,
			wantTitle: shaheen.NullValue[string](),
			wantPub:   shaheen.Some(false),
		},
		{
			name:      "whitespace around null",
			raw:       `{"title":   null  }`,
			wantTitle: shaheen.NullValue[string](),
			wantPub:   shaheen.Unset[bool](),
		},
		{
			name:         "zero values remain concrete Set=true Null=false",
			raw:          `{"title": "", "published": false, "count": 0}`,
			wantTitle:    shaheen.Some(""),
			wantPub:      shaheen.Some(false),
			wantCountSet: true,
		},
		{
			name:      "non-zero concrete values",
			raw:       `{"title": "Simurgh", "published": true}`,
			wantTitle: shaheen.Some("Simurgh"),
			wantPub:   shaheen.Some(true),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var got patchPayload
			if err := json.Unmarshal([]byte(tc.raw), &got); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Title != tc.wantTitle {
				t.Fatalf("title = %+v, want %+v", got.Title, tc.wantTitle)
			}
			if got.Published != tc.wantPub {
				t.Fatalf("published = %+v, want %+v", got.Published, tc.wantPub)
			}
			if tc.wantCountSet && (!got.Count.Set || got.Count.Null || got.Count.Value != 0) {
				t.Fatalf("count = %+v, want Set=true Null=false Value=0", got.Count)
			}
		})
	}
}

func TestOptionalUnmarshalError(t *testing.T) {
	t.Parallel()
	var opt shaheen.Optional[int64]
	if err := json.Unmarshal([]byte(`"not-a-number"`), &opt); err == nil {
		t.Fatal("expected JSON unmarshal error, got nil")
	}
}

func TestOptionalMarshalOmitzero(t *testing.T) {
	t.Parallel()

	p := patchPayload{
		Title:     shaheen.NullValue[string](),
		Published: shaheen.Some(false),
		Count:     shaheen.Unset[int64](),
	}

	b, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	want := `{"title":null,"published":false}`
	if string(b) != want {
		t.Fatalf("json = %s, want %s", string(b), want)
	}
}
