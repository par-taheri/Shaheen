package ir_test

import (
	"encoding/json"
	"testing"

	"github.com/par-taheri/shaheen/internal/ast"
	"github.com/par-taheri/shaheen/internal/ir"
	"github.com/par-taheri/shaheen/internal/parser"
	"github.com/par-taheri/shaheen/internal/validator"
)

func parserMustSchema(f *ast.File) *ast.Schema {
	return &ast.Schema{Files: []*ast.File{f}}
}

func TestBuildLoweringAndManifestContract(t *testing.T) {
	t.Parallel()

	src := `
schema {
  package "admin"
  api_prefix "/api/admin"
  sql postgres
}

system {
  title en: "Simurgh", fa: "سیمرغ"
  default_locale "fa"
  supported_locales ["fa", "en"]
  direction rtl
}

resource user {
  field id number @pk @readonly
  field full_name string @required
}

resource post {
  concurrency updated_at
  field id number @pk @readonly
  field author_id relation @required {
    relation {
      resource user
      cardinality many_to_one
      label_field full_name
    }
  }
  field reviewer_id relation @nullable {
    relation {
      resource user
      cardinality many_to_one
      label_field full_name
    }
  }
  field tag_ids relation @nullable {
    relation {
      resource user
      cardinality many_to_many
      label_field full_name
    }
  }
  field summary string @nullable
  field published boolean @default(false)
  field publish_date datetime @nullable {
    calendar jalali
    depends_on published == true && author_id != 0
  }
  field updated_at datetime @readonly
}
`

	f, pDiags := parser.ParseFile("ir.heen", src)
	if pDiags.HasErrors() {
		t.Fatalf("parse errors: %s", pDiags.Error())
	}
	astSchema := parserMustSchema(f)
	if vDiags := validator.Validate(astSchema); vDiags.HasErrors() {
		t.Fatalf("validation errors: %s", vDiags.Error())
	}

	prog, err := ir.Build(astSchema, "")
	if err != nil {
		t.Fatalf("ir.Build error: %v", err)
	}

	userRes := prog.Resources[0]
	if userRes.GoName != "User" || userRes.APIPath != "/api/admin/users" {
		t.Fatalf("unexpected user IR: %+v", userRes)
	}
	if len(userRes.ReferencedLookups) != 1 || userRes.ReferencedLookups[0].MethodName != "LookupFullNameByID" {
		t.Fatalf("expected deduplicated LookupFullNameByID, got %+v", userRes.ReferencedLookups)
	}

	postRes := prog.Resources[1]
	if postRes.FieldsByName["author_id"].ModelGoType != "int64" {
		t.Fatalf("author_id ModelGoType = %q, want int64", postRes.FieldsByName["author_id"].ModelGoType)
	}
	if postRes.FieldsByName["reviewer_id"].ModelGoType != "*int64" {
		t.Fatalf("reviewer_id ModelGoType = %q, want *int64", postRes.FieldsByName["reviewer_id"].ModelGoType)
	}
	if postRes.FieldsByName["tag_ids"].ModelGoType != "[]int64" {
		t.Fatalf("tag_ids ModelGoType = %q, want []int64", postRes.FieldsByName["tag_ids"].ModelGoType)
	}
	if postRes.FieldsByName["summary"].ModelGoType != "*string" {
		t.Fatalf("summary ModelGoType = %q, want *string", postRes.FieldsByName["summary"].ModelGoType)
	}

	var manifest map[string]any
	if err := json.Unmarshal(prog.SchemaJSON, &manifest); err != nil {
		t.Fatalf("unmarshal SchemaJSON: %v", err)
	}
	if manifest["$schema_version"] != "1.6.0" {
		t.Fatalf("$schema_version = %v, want 1.6.0", manifest["$schema_version"])
	}
	resources := manifest["resources"].([]any)
	postManifest := resources[1].(map[string]any)
	if postManifest["concurrency_field"] != "updated_at" {
		t.Fatalf("concurrency_field = %v", postManifest["concurrency_field"])
	}
	fields := postManifest["fields"].([]any)
	authorManifest := fields[1].(map[string]any)
	rel := authorManifest["relation"].(map[string]any)
	if rel["fetch_endpoint"] != "/api/admin/users" || rel["display_key"] != "author_id_display" || rel["value_field"] != "id" {
		t.Fatalf("unexpected relation manifest: %+v", rel)
	}
}
