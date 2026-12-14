package validator_test

import (
	"strings"
	"testing"

	"github.com/par-taheri/shaheen/internal/ast"
	"github.com/par-taheri/shaheen/internal/parser"
	"github.com/par-taheri/shaheen/internal/validator"
)

func mustSchema(files ...*ast.File) *ast.Schema {
	return &ast.Schema{Files: files}
}

func TestValidateValidMultiResourceSchema(t *testing.T) {
	t.Parallel()

	src := `
schema {
  package "admin"
  api_prefix "/api/admin"
  sql postgres
}

system {
  title en: "Admin", fa: "مدیریت"
  default_locale "fa"
  supported_locales ["fa", "en"]
  direction rtl
  auth {
    strategy session
    login_url "/api/admin/auth/login"
    me_url "/api/admin/auth/me"
    logout_url "/api/admin/auth/logout"
  }
}

resource user {
  searchable [full_name, email]
  sortable [id, full_name]
  filterable [role]
  concurrency updated_at
  default_sort "-id"
  field id number @pk @readonly
  field full_name string @required @min_len(2) @max_len(100)
  field email string @required @unique @pattern("^[^@]+@[^@]+$")
  field role string @required {
    form select
    options [{ value: "admin", label: "Admin" }]
  }
  field updated_at datetime @readonly
}

resource post {
  audit {
    created_by created_by
  }
  field id number @pk
  field author_id relation {
    relation {
      resource user
      cardinality many_to_one
      value_field id
      label_field full_name
    }
  }
  field cover file {
    form image_single
    upload {
      extensions ["jpg", "png"]
      max_size_mb 2
    }
  }
  field published boolean
  field publish_date datetime {
    calendar jalali
    depends_on published == true && author_id != 0
  }
  field created_by number @readonly
}
`
	f, parseDiags := parser.ParseFile("valid.heen", src)
	if parseDiags.HasErrors() {
		t.Fatalf("parse errors: %s", parseDiags.Error())
	}
	schema := mustSchema(f)
	if diags := validator.Validate(schema); diags.HasErrors() {
		t.Fatalf("expected zero validation diagnostics, got:\n%s", diags.Error())
	}
}

func TestValidateNegativeDiagnostics(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		src      string
		wantText string
	}{
		{
			name:     "missing primary key",
			src:      `resource user { field email string }`,
			wantText: "primary key field with @pk",
		},
		{
			name:     "multiple primary keys",
			src:      `resource user { field id number @pk field code string @pk }`,
			wantText: "declares 2 @pk fields",
		},
		{
			name:     "unknown sortable field",
			src:      `resource user { sortable [missing] field id number @pk }`,
			wantText: `sortable references unknown field "missing"`,
		},
		{
			name:     "unknown concurrency field",
			src:      `resource user { concurrency updated_at field id number @pk }`,
			wantText: `concurrency references unknown field "updated_at"`,
		},
		{
			name:     "unknown audit field",
			src:      `resource user { audit { created_by actor_id } field id number @pk }`,
			wantText: `audit.created_by references unknown field "actor_id"`,
		},
		{
			name:     "self referencing depends_on",
			src:      `resource user { field id number @pk field a string { depends_on a == "x" } }`,
			wantText: `cannot reference itself`,
		},
		{
			name:     "mixed AND and OR in depends_on",
			src:      `resource user { field id number @pk field a boolean field b boolean field c string { depends_on a == true && b == false || a == false } }`,
			wantText: "cannot mix '&&' and '||'",
		},
		{
			name:     "dangling relation resource",
			src:      `resource post { field id number @pk field u relation { relation { resource ghost label_field name } } }`,
			wantText: `unknown resource "ghost"`,
		},
		{
			name:     "dangling relation label_field",
			src:      `resource user { field id number @pk } resource post { field id number @pk field u relation { relation { resource user value_field id label_field nope } } }`,
			wantText: `label_field "nope" does not exist`,
		},
		{
			name:     "invalid regex pattern",
			src:      `resource user { field id number @pk field s string @pattern("[unclosed") }`,
			wantText: "invalid regex in @pattern",
		},
		{
			name:     "min_len greater than max_len",
			src:      `resource user { field id number @pk field s string @min_len(10) @max_len(3) }`,
			wantText: "min_length (10) cannot exceed max_length (3)",
		},
		{
			name:     "col_width out of bounds",
			src:      `resource user { field id number @pk field s string { col_width 13 } }`,
			wantText: "col_width must be between 1 and 12",
		},
		{
			name:     "select without options",
			src:      `resource user { field id number @pk field role string { form select } }`,
			wantText: "must define at least one item in options",
		},
		{
			name:     "invalid upload block",
			src:      `resource user { field id number @pk field f file { upload { extensions [] max_size_mb 0 } } }`,
			wantText: "non-empty extensions",
		},
		{
			name:     "invalid sql dialect",
			src:      `schema { sql oracle } resource user { field id number @pk }`,
			wantText: `unsupported sql dialect "oracle"`,
		},
		{
			name:     "Go keyword as package",
			src:      `schema { package "func" } resource user { field id number @pk }`,
			wantText: `invalid Go package identifier "func"`,
		},
		{
			name:     "invalid SQL column",
			src:      `resource user { field id number @pk field bad string @column("bad-col") }`,
			wantText: `invalid SQL column identifier "bad-col"`,
		},
		{
			name:     "unknown field attribute",
			src:      `resource user { field id number @pk field bad string @mystery }`,
			wantText: `unknown field attribute @mystery`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f, parseDiags := parser.ParseFile("neg.heen", tc.src)
			if parseDiags.HasErrors() {
				t.Fatalf("unexpected parse errors: %s", parseDiags.Error())
			}
			diags := validator.Validate(mustSchema(f))
			if !diags.HasErrors() {
				t.Fatalf("expected validation diagnostic containing %q, got none", tc.wantText)
			}
			msg := diags.Error()
			if !strings.Contains(msg, "neg.heen:") || !strings.Contains(msg, tc.wantText) {
				t.Fatalf("diagnostics = %q, want file:line:col and %q", msg, tc.wantText)
			}
		})
	}
}
