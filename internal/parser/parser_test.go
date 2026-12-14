package parser_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/par-taheri/shaheen/internal/ast"
	"github.com/par-taheri/shaheen/internal/parser"
)

const fullSpecSchema = `
schema {
  package "admin"
  api_prefix "/api/admin"
  validation_schema_url "/schemas/simurgh-protocol-1.6.0.json"
  sql postgres
}

system {
  title en: "Simurgh Panel", fa: "پنل مدیریت سیمرغ"
  subtitle en: "Content & Data Management", fa: "سامانه مدیریت محتوا و داده‌ها"
  logo_url "/simurgh-logo.svg"
  default_locale "fa"
  supported_locales ["fa", "en"]
  direction rtl

  endpoints {
    upload "/api/admin/uploads"
  }

  auth {
    strategy session
    login_url "/api/admin/auth/login"
    me_url "/api/admin/auth/me"
    logout_url "/api/admin/auth/logout"
    show_demo_credentials false
    subtitle en: "Sign in to Admin Panel", fa: "ورود به پنل ادمین سیمرغ"

    login_field email {
      label en: "Email", fa: "ایمیل"
      placeholder en: "Enter your email...", fa: "ایمیل خود را وارد کنید..."
      type "text"
      required true
    }
  }

  font "Sahel" {
    url "https://cdn.example.com/Sahel.woff2"
    format "woff2"
    label en: "Sahel", fa: "ساحل"
  }

  font_size "15px" {
    label en: "Medium (15px)", fa: "متوسط (۱۵px)"
  }
}

resource user {
  plural users
  table users
  title en: "Users", fa: "مدیریت کاربران"
  icon "Users"
  group en: "Access & System", fa: "دسترسی‌ها و سیستم"
  order 1
  display_in_sidebar true
  default_sort "-id"
  per_page 20
  searchable [full_name, email]
  sortable [id, full_name, created_at]
  filterable [role, is_active]
  concurrency updated_at

  permissions {
    view true
    insert true
    edit true
    delete false
    export true
  }

  field id number @pk @readonly @hide(form) {
    label en: "ID", fa: "شناسه"
  }

  field full_name string @required @min_len(2) @max_len(120) {
    label en: "Full Name", fa: "نام و نام خانوادگی"
    col_width 6
  }

  field email string @required @unique {
    label en: "Email", fa: "ایمیل"
    validate {
      pattern "^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$"
      message en: "Invalid email", fa: "فرمت ایمیل نامعتبر است"
    }
  }

  field role string @required @default("user") {
    label en: "Role", fa: "نقش"
    form select
    display badge
    options [
      { value: "admin",  label: en: "Admin",  fa: "مدیر",    color: "purple" },
      { value: "editor", label: "Editor",                    color: "blue"   }
    ]
  }

  field created_at datetime @readonly @hide(form) {
    label en: "Created At", fa: "تاریخ ایجاد"
    calendar jalali
  }

  field updated_at datetime @readonly @hide(form) {
    label en: "Updated At", fa: "آخرین ویرایش"
    calendar jalali
  }
}

resource news_item {
  plural news
  table news_items
  title en: "News", fa: "اخبار"
  concurrency updated_at

  audit {
    created_by created_by
    updated_by updated_by
    created_at created_at
    updated_at updated_at
  }

  field id number @pk @readonly @hide(form)
  field title string @required
  field author_id relation @required {
    label en: "Author", fa: "نویسنده"
    form relation_select
    relation {
      resource user
      cardinality many_to_one
      value_field id
      label_field full_name
      search_param "search"
      debounce_ms 250
      per_page 20
    }
  }
  field cover_image file @nullable {
    form image_single
    display thumbnail
    upload {
      extensions ["jpg", "png"]
      max_size_mb 5
    }
  }
  field content string @nullable @accordion @hide(table) {
    form wysiwyg
  }
  field published boolean @default(false) {
    form switch
  }
  field publish_date datetime @nullable {
    calendar jalali
    depends_on published == true && title != ""
  }
  field created_by number @readonly @hide(table, form)
  field updated_by number @readonly @hide(table, form)
  field created_at datetime @readonly @hide(form)
  field updated_at datetime @readonly @hide(form)
}
`

func TestParseFileFullSpec(t *testing.T) {
	t.Parallel()

	f, diags := parser.ParseFile("spec.heen", fullSpecSchema)
	if diags.HasErrors() {
		t.Fatalf("unexpected diagnostics:\n%s", diags.Error())
	}
	if f.Schema == nil || f.Schema.Package != "admin" || f.Schema.SQL != "postgres" {
		t.Fatalf("unexpected schema block: %+v", f.Schema)
	}
	if f.System == nil || f.System.Direction != "rtl" || len(f.System.Auth.LoginFields) != 1 {
		t.Fatalf("unexpected system block: %+v", f.System)
	}
	if len(f.Resources) != 2 {
		t.Fatalf("len(Resources) = %d, want 2", len(f.Resources))
	}

	userRes := f.Resources[0]
	if userRes.Name != "user" || *userRes.PerPage != 20 || userRes.Permissions == nil || *userRes.Permissions.Delete {
		t.Fatalf("unexpected user resource: %+v", userRes)
	}
	roleField := userRes.Fields[3]
	if len(roleField.Options) != 2 {
		t.Fatalf("len(roleField.Options) = %d, want 2", len(roleField.Options))
	}
	if roleField.Options[0].Label.Locales["fa"] != "مدیر" || roleField.Options[0].Color != "purple" {
		t.Fatalf("unexpected role option 0: %+v", roleField.Options[0])
	}
	if roleField.Options[1].Label.Plain != "Editor" || roleField.Options[1].Color != "blue" {
		t.Fatalf("unexpected role option 1: %+v", roleField.Options[1])
	}

	newsRes := f.Resources[1]
	pubDate := newsRes.Fields[6]
	bin, ok := pubDate.DependsOn.(*ast.CondBinary)
	if !ok || bin.Op != "AND" {
		t.Fatalf("expected CondBinary AND on publish_date, got %#v", pubDate.DependsOn)
	}
}

func TestParseContextualFieldNamesAndInExpr(t *testing.T) {
	t.Parallel()

	src := `
resource item {
  field id number @pk
  field order number
  field type string
  field status string
  field note string {
    depends_on (status in ["open", "pending"] || order > 0)
  }
}
`
	f, diags := parser.ParseFile("ctx.heen", src)
	if diags.HasErrors() {
		t.Fatalf("unexpected diagnostics: %s", diags.Error())
	}
	note := f.Resources[0].Fields[4]
	bin, ok := note.DependsOn.(*ast.CondBinary)
	if !ok || bin.Op != "OR" {
		t.Fatalf("expected CondBinary OR, got %#v", note.DependsOn)
	}
	left, ok := bin.Left.(*ast.CondAtom)
	if !ok || left.Op != "in" || len(left.Values) != 2 {
		t.Fatalf("expected 'in' atom with 2 values, got %#v", bin.Left)
	}
}

func TestParseDirMultiFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	files := map[string]string{
		"01_system.heen": `schema { package "panel" } system { title "Panel" logo_url "/logo.svg" default_locale "en" supported_locales ["en"] direction ltr }`,
		"02_users.heen":  `resource user { field id number @pk }`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	schema, diags := parser.ParsePath(dir)
	if diags.HasErrors() {
		t.Fatalf("unexpected diagnostics: %s", diags.Error())
	}
	if len(schema.Files) != 2 {
		t.Fatalf("len(Files) = %d, want 2", len(schema.Files))
	}
}

func TestParseSyntaxErrorsReportFileLineCol(t *testing.T) {
	t.Parallel()

	src := "resource user {\n  field id\n}\n"
	_, diags := parser.ParseFile("bad.heen", src)
	if !diags.HasErrors() {
		t.Fatal("expected syntax diagnostics, got none")
	}
	msg := diags.Error()
	if !strings.Contains(msg, "bad.heen:3:1:") {
		t.Fatalf("expected bad.heen:3:1 position in error, got: %s", msg)
	}
}
