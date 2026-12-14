# `.heen` Language Grammar & Zero-Reflection Codegen Specification

> **Status:** Draft Specification v1.0 (Pre-Implementation)
> **Target Toolchain:** Go 1.27+ (Pure Go standard library; zero third-party dependencies; zero runtime `reflect`)
> **Protocol Source of Truth:** Simurgh Protocol v1.6.0 (`C:/Projects/Simurgh/src/types/schema.ts`, `src/services/api.ts`, and Vue frontend components)

---

## 1. Overview & Design Goals

**`.heen`** is a declarative, domain-specific schema language compiled by **Shaheen** (`go tool shaheen generate`) into deterministic, `gofmt`-formatted, zero-reflection Go code and a pre-compiled Simurgh Protocol v1.6.0 JSON manifest.

### Architectural Guarantees
- **Zero Runtime Reflection:** The `reflect` package is strictly prohibited in both the `shaheen` runtime package and all generated `.go` files. Validation rules, column allowlists, JSON manifest bytes, relation hydrators, and field bindings are emitted statically at code-generation time.
- **Pure-Go Stdlib-Only Core:** The `.heen` lexer, recursive-descent parser, semantic validator, code generator, and thin `shaheen` runtime depend exclusively on the Go 1.27+ standard library.
- **Multi-File Schema Compilation:** A project may organize schemas across multiple `.heen` files in a directory (e.g., `schemas/system.heen`, `schemas/users.heen`, `schemas/news.heen`). All `.heen` files in the input directory are parsed into a single unified schema graph before cross-resource validation.
- **Universal HTTP Compatibility (Option A):** Generated handlers emit a standard `net/http` `http.Handler` (Go 1.22+ method/path routing) with framework-agnostic actor extraction (`context.Context` / `ActorFromRequest`), mounting cleanly on stdlib `net/http`, Chi, Gin (`gin.WrapH`), Echo (`echo.WrapHandler`), and Fiber (`adaptor.HTTPHandler`).
- **Typed Persistence Generation (Decision 2-1):** Every resource generates a strongly-typed `Store` interface (for `sqlc`, `pgx`, `GORM`, `Ent`, or custom repositories), plus optional generated pure `database/sql` implementations for `postgres`, `mysql`, and `sqlite` dialects with compile-time allowlisted identifiers and strictly parameterized queries.

---

## 2. Lexical Specification

### 2.1 Encoding & Whitespace
- Source files must be valid **UTF-8** (supporting Persian/Farsi and English string literals).
- Line endings `\r\n` (CRLF) and `\n` (LF) are normalized transparently; line numbers advance on every `\n`.
- Spaces (`' '`), tabs (`'\t'`), carriage returns (`'\r'`), and newlines (`'\n'`) are skipped as whitespace between tokens (newlines are insignificant; statements inside blocks do not require semicolons, though optional commas inside arrays/attribute lists are supported).

### 2.2 Comments
- **Line comments:** `//` through end of line.
- **Block comments:** `/* ... */` (non-nested).

### 2.3 Identifiers & Keywords
- **Identifier:** `[a-zA-Z_][a-zA-Z0-9_]*`
- **Reserved Keywords:**
  `schema`, `system`, `endpoints`, `auth`, `login_field`, `font`, `font_size`, `resource`, `audit`, `permissions`, `field`, `options`, `relation`, `upload`, `depends_on`, `validate`, `true`, `false`, `null`, `in`, `contains`

> **Note:** Inside key/value contexts (such as locale keys `en:`, `fa:` or option fields), identifiers are resolved unambiguously by the recursive-descent parser.

### 2.4 Literals
- **String literal:** Double-quoted `"..."` supporting standard escape sequences: `\"`, `\\`, `\n`, `\r`, `\t`, `\uXXXX`. Unterminated strings or raw unescaped newlines inside `"..."` are lexical errors.
- **Number literal:** Optional leading `-`, digits `[0-9]+`, optional fractional part `.[0-9]+` (e.g., `1`, `-10`, `3.14`, `0.5`).
- **Boolean literal:** `true` | `false`.
- **Null literal:** `null`.

### 2.5 Operators, Punctuation & Attributes
- **Delimiters:** `{`, `}`, `(`, `)`, `[`, `]`, `:`, `,`, `.`, `->`
- **Condition operators:** `==`, `!=`, `>`, `<`, `&&`, `||`, `in`, `contains`
- **Inline attribute prefix:** `@` followed immediately by an identifier (e.g., `@pk`, `@min_len(5)`).

### 2.6 Source Position Tracking
Every token carries `(File string, Line int, Col int)` (1-based line and column). All lexer, parser, and semantic errors format as:
```text
<file>:<line>:<col>: <message>
```

---

## 3. Formal EBNF Grammar

```ebnf
SchemaFile       = { TopLevelDecl } EOF ;
TopLevelDecl     = SchemaBlock | SystemBlock | ResourceBlock ;

(* At most one `schema` block across all compiled .heen files *)
SchemaBlock      = "schema" "{" { SchemaStmt } "}" ;
SchemaStmt       = "package" StringLit
                 | "api_prefix" StringLit
                 | "validation_schema_url" StringLit
                 | "sql" Ident ;                     (* none | postgres | mysql | sqlite *)

(* At most one `system` block across all compiled .heen files *)
SystemBlock      = "system" "{" { SystemStmt } "}" ;
SystemStmt       = "title" LocalizedStr
                 | "subtitle" LocalizedStr
                 | "description" LocalizedStr
                 | "logo_url" StringLit
                 | "default_locale" StringLit
                 | "supported_locales" StringArray
                 | "direction" Ident                 (* ltr | rtl *)
                 | "endpoints" "{" { EndpointStmt } "}"
                 | "auth" "{" { AuthStmt } "}"
                 | "font" StringLit "{" { FontStmt } "}"
                 | "font_size" StringLit "{" { FontSizeStmt } "}" ;

EndpointStmt     = "upload" StringLit ;

AuthStmt         = "strategy" Ident                  (* session | jwt | sso *)
                 | "login_url" StringLit
                 | "me_url" StringLit
                 | "logout_url" StringLit
                 | "sso_redirect_url" StringLit
                 | "show_demo_credentials" BoolLit
                 | "title" LocalizedStr
                 | "subtitle" LocalizedStr
                 | "description" LocalizedStr
                 | "login_field" Ident "{" { LoginFieldStmt } "}" ;

LoginFieldStmt   = "label" LocalizedStr
                 | "placeholder" LocalizedStr
                 | "type" StringLit
                 | "required" BoolLit ;

FontStmt         = "url" StringLit
                 | "format" StringLit
                 | "label" LocalizedStr ;

FontSizeStmt     = "label" LocalizedStr ;

(* One or more `resource` blocks across compiled .heen files *)
ResourceBlock    = "resource" Ident "{" { ResourceStmt } "}" ;
ResourceStmt     = "plural" Ident
                 | "table" Ident
                 | "title" LocalizedStr
                 | "icon" StringLit
                 | "api_path" StringLit
                 | "group" LocalizedStr
                 | "order" NumberLit
                 | "display_in_sidebar" BoolLit
                 | "default_sort" StringLit
                 | "per_page" NumberLit
                 | "searchable" IdentArray
                 | "sortable" IdentArray
                 | "filterable" IdentArray
                 | "concurrency" Ident
                 | "audit" "{" { AuditStmt } "}"
                 | "permissions" "{" { PermStmt } "}"
                 | FieldDecl ;

AuditStmt        = ( "created_by" | "updated_by" | "created_at" | "updated_at" ) Ident ;
PermStmt         = ( "view" | "insert" | "edit" | "delete" | "export" ) BoolLit ;

FieldDecl        = "field" Ident FieldType { FieldAttr } [ "{" { FieldStmt } "}" ] ;
FieldType        = "string" | "number" | "boolean" | "date" | "datetime"
                 | "file" | "json" | "array" | "relation" ;

FieldAttr        = "@" Ident [ "(" AttrArgList ")" ] ;
AttrArgList      = AttrArg { "," AttrArg } ;
AttrArg          = Literal | Ident ;

FieldStmt        = "label" LocalizedStr
                 | "form" Ident                      (* Simurgh FormType *)
                 | "display" Ident                   (* Simurgh DisplayAs *)
                 | "calendar" Ident                  (* jalali | gregorian *)
                 | "col_width" NumberLit             (* 1..12 *)
                 | "order" NumberLit
                 | "rows" NumberLit
                 | "default" Literal
                 | "column" StringLit
                 | "go_type" StringLit
                 | "options" "[" [ OptionItem { "," OptionItem } [ "," ] ] "]"
                 | "relation" "{" { RelationStmt } "}"
                 | "upload" "{" { UploadStmt } "}"
                 | "depends_on" CondExpr
                 | "validate" "{" { ValidateStmt } "}" ;

OptionItem       = "{" OptionProp { [ "," ] OptionProp } "}" ;
OptionProp       = "value" ":" ScalarLit
                 | "label" ":" LocalizedStr
                 | "color" ":" StringLit ;

RelationStmt     = "resource" Ident
                 | "cardinality" Ident               (* one_to_one | one_to_many | many_to_one | many_to_many *)
                 | "value_field" Ident
                 | "label_field" Ident
                 | "display_key" StringLit
                 | "fetch_endpoint" StringLit
                 | "search_param" StringLit
                 | "debounce_ms" NumberLit
                 | "per_page" NumberLit ;

UploadStmt       = "extensions" StringArray
                 | "max_size_mb" NumberLit ;

ValidateStmt     = "min_length" NumberLit
                 | "max_length" NumberLit
                 | "min" NumberLit
                 | "max" NumberLit
                 | "pattern" StringLit
                 | "unique" BoolLit
                 | "min_date" StringLit
                 | "max_date" ( StringLit | "null" )
                 | "message" LocalizedStr ;

(* Conditional visibility expression mapping directly to DependsOnCondition *)
CondExpr         = CondOr ;
CondOr           = CondAnd { "||" CondAnd } ;
CondAnd          = CondAtom { "&&" CondAtom } ;
CondAtom         = Ident CondOp ( Literal | ArrayLit )
                 | "(" CondExpr ")" ;
CondOp           = "==" | "!=" | ">" | "<" | "in" | "contains" ;

(* Shared value productions *)
LocalizedStr     = StringLit
                 | LocaleEntry { "," LocaleEntry } ;
LocaleEntry      = Ident ":" StringLit ;
StringArray      = "[" [ StringLit { "," StringLit } [ "," ] ] "]" ;
IdentArray       = "[" [ Ident { "," Ident } [ "," ] ] "]" ;
ArrayLit         = "[" [ Literal { "," Literal } [ "," ] ] "]" ;
ScalarLit        = StringLit | NumberLit | BoolLit ;
Literal          = ScalarLit | "null" ;
```

### Supported Inline Field Attributes (`@attr`)
| Attribute | Equivalent Body Directive | Notes |
| :--- | :--- | :--- |
| `@pk` | — | Marks field as primary key (`primary_key: true`) |
| `@required` | — | Marks field as required (`required: true`) |
| `@readonly` | — | Marks field as read-only (`readonly: true`); omitted from `CreateInput`/`UpdateInput` |
| `@nullable` | — | Marks field as nullable (`nullable: true`); uses `*T` in model struct |
| `@unique` | `validate { unique true }` | Emits `unique: true` in manifest and calls `Store.Exists` before insert/update |
| `@accordion` | — | Emits `accordion: true` in manifest |
| `@hide(scope)` | — | `table` -> `hidden_in_table: true`; `form` -> `hidden_in_form: true`; `all` -> both; `@hide(table, form)` also accepted |
| `@min_len(n)` | `validate { min_length n }` | String rune-length minimum (`utf8.RuneCountInString`) |
| `@max_len(n)` | `validate { max_length n }` | String rune-length maximum (`utf8.RuneCountInString`) |
| `@min(n)` | `validate { min n }` | Numeric minimum |
| `@max(n)` | `validate { max n }` | Numeric maximum |
| `@pattern("...")` | `validate { pattern "..." }` | Compiled via `regexp.MustCompile` at package init in generated code |
| `@default(lit)` | `default lit` | Default value in JSON manifest and create fallback |
| `@column("col")` | `column "col"` | Overrides DB column name when it differs from `field` name |
| `@go_type("t")` | `go_type "t"` | Overrides default Go scalar type (`int`, `int64`, `uint64`, `float64`, `string`) |

### `depends_on` Lowering Rule
- A single `CondAtom` (e.g., `depends_on status == "published"`) lowers to:
  ```json
  { "field": "status", "value": "published" }
  ```
  (with `"conditions"` omitted when operator is `==`, or populated when operator is `!=`, `>`, `<`, `in`, `contains`).
- Compound `&&` / `||` expressions (homogeneous top-level operator) lower to:
  ```json
  {
    "field": "<first_field>",
    "value": "<first_value>",
    "logic": "AND",
    "conditions": [
      { "field": "...", "operator": "==", "value": "..." }
    ]
  }
  ```
- Mixing `&&` and `||` without explicit nesting is rejected at semantic validation time because `DependsOnCondition` in `schema.ts` supports a single top-level `logic: 'AND' | 'OR'` array.

---

## 4. Complete Example `.heen` Schema

```heen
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

    login_field password {
      label en: "Password", fa: "کلمه عبور"
      placeholder en: "••••••••", fa: "••••••••"
      type "password"
      required true
    }
  }

  font "Sahel" {
    url "https://cdn.jsdelivr.net/gh/rastikerdar/sahel-font@v3.4.0/dist/Sahel.woff2"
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
    col_width 6
    validate {
      pattern "^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$"
      message en: "Invalid email address", fa: "فرمت ایمیل نامعتبر است"
    }
  }

  field role string @required @default("user") {
    label en: "Role", fa: "نقش"
    form select
    display badge
    options [
      { value: "admin",  label: en: "Admin",  fa: "مدیر",    color: "purple" },
      { value: "editor", label: "Editor",                    color: "blue"   },
      { value: "user",   label: en: "User",   fa: "کاربر",   color: "slate"  }
    ]
  }

  field is_active boolean @default(true) {
    label en: "Active", fa: "فعال"
    form switch
    display boolean_icon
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
  title en: "News & Announcements", fa: "اخبار و اطلاعیه‌ها"
  icon "Newspaper"
  group en: "Content Management", fa: "مدیریت محتوا"
  order 2
  default_sort "-publish_date"
  per_page 15
  searchable [title, content]
  sortable [id, title, publish_date, updated_at]
  filterable [published, author_id, publish_date]
  concurrency updated_at

  audit {
    created_by created_by
    updated_by updated_by
    created_at created_at
    updated_at updated_at
  }

  permissions {
    view true
    insert true
    edit true
    delete true
    export true
  }

  field id number @pk @readonly @hide(form) {
    label en: "ID", fa: "شناسه"
  }

  field title string @required @min_len(5) @max_len(200) {
    label en: "Title", fa: "عنوان خبر"
  }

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
    label en: "Cover Image", fa: "تصویر شاخص"
    form image_single
    display thumbnail
    upload {
      extensions ["jpg", "jpeg", "png", "webp"]
      max_size_mb 5
    }
  }

  field content string @nullable @accordion {
    label en: "Content", fa: "متن خبر"
    form wysiwyg
    @hide(table)
  }

  field published boolean @default(false) {
    label en: "Published", fa: "منتشر شده"
    form switch
    display boolean_icon
  }

  field publish_date datetime @nullable {
    label en: "Publish Date", fa: "تاریخ انتشار"
    form datetime
    calendar jalali
    depends_on published == true
  }

  field created_by number @readonly @hide(table, form) {
    label en: "Created By", fa: "ایجادکننده"
  }

  field updated_by number @readonly @hide(table, form) {
    label en: "Updated By", fa: "ویرایشگر"
  }

  field created_at datetime @readonly @hide(form) {
    label en: "Created At", fa: "زمان ایجاد"
  }

  field updated_at datetime @readonly @hide(form) {
    label en: "Updated At", fa: "آخرین به‌روزرسانی"
  }
}
```

> **Note on `@hide(table)` in body vs header:** `@hide(...)` is a `FieldAttr` placed after `FieldType` and before `{ ... }`:
> `field content string @nullable @accordion @hide(table) { label ... }`

---

## 5. Simurgh Protocol v1.6.0 Mapping & Go Type Resolution

### 5.1 Root & Resource Protocol Mapping
Every generated JSON manifest sets `"$schema_version": "1.6.0"` matching `RootSchemaPayload` in `C:/Projects/Simurgh/src/types/schema.ts`.

| `.heen` Directive | `schema.ts` JSON Key | Smart Default if Omitted |
| :--- | :--- | :--- |
| `resource <name>` | `ResourceMeta.name` | Required identifier |
| `plural <ident>` | `ResourceMeta.plural_name` | `<name> + "s"` |
| `table <ident>` | *(SQL/Store table name)* | `plural_name` |
| `title <loc>` | `ResourceMeta.title` | Title-cased `plural_name` |
| `icon "..."` | `ResourceMeta.icon` | `"Database"` |
| `api_path "..."` | `ResourceMeta.api_path` | `<api_prefix>/<plural_name>` |
| `display_in_sidebar` | `ResourceMeta.display_in_sidebar` | `true` |
| `group <loc>` | `ResourceMeta.group` | Omitted |
| `order <n>` | `ResourceMeta.order` | Declaration order |
| `default_sort "..."` | `ResourceMeta.default_sort` | Primary key field name |
| `per_page <n>` | `ResourceMeta.per_page_default` | `15` |
| `searchable [...]` | `ResourceMeta.searchable_fields` | Empty |
| `sortable [...]` | `ResourceMeta.sortable_fields` | Empty |
| `filterable [...]` | `ResourceMeta.filterable_fields` | Empty |
| `concurrency <ident>` | `ResourceMeta.concurrency_field` | Omitted (OCC disabled) |
| `audit { ... }` | `ResourceMeta.audit_fields` | Omitted |
| `permissions { ... }` | `ResourceMeta.permissions` | All `true` except explicit overrides |

> **Frontend Alignment Note:** In `C:/Projects/Simurgh/src/types/schema.ts`, `ResourceMeta.group` is typed as `string`, whereas `test/mockSchema.ts` also uses localized labels. `.heen` accepts `LocalizedStr` (a plain string `"..."` emits a JSON string; a locale map `en: "...", fa: "..."` emits a JSON `LocalizedLabel` object).

### 5.2 Field Type & Form Type Resolution

| `.heen` `FieldType` | Default `FormType` | Default Go Type (Non-Null) | Nullable Go Model Type | `UpdateInput` Type |
| :--- | :--- | :--- | :--- | :--- |
| `string` | `text` | `string` | `*string` | `shaheen.Optional[string]` |
| `number` | `number` | `int64` (or `@go_type`: `int`, `uint64`, `float64`) | `*int64` / `*float64` | `shaheen.Optional[T]` |
| `boolean` | `switch` | `bool` | `*bool` | `shaheen.Optional[bool]` |
| `date` | `date` | `time.Time` | `*time.Time` | `shaheen.Optional[time.Time]` |
| `datetime` | `datetime` | `time.Time` | `*time.Time` | `shaheen.Optional[time.Time]` |
| `file` | `file` | `string` (`[]string` if `form image_multi`) | `*string` / `[]string` | `shaheen.Optional[T]` |
| `json` | `json_editor` | `json.RawMessage` | `json.RawMessage` | `shaheen.Optional[json.RawMessage]` |
| `array` | `multiselect` | `[]string` | `[]string` | `shaheen.Optional[[]string]` |
| `relation` | `relation_select` (`multiselect` for `*_to_many`) | Target `value_field` Go type (or `[]TargetType` for `many_to_many`/`one_to_many`) | `*TargetType` / `[]TargetType` | `shaheen.Optional[T]` |

- **Virtual Display Fields:** For every `relation` field, JSON serialization of `Model` (via generated `ToRecord` / custom `MarshalJSON` helper, zero `reflect`) automatically emits `<display_key>` (default `<field>_display`) populated by generated batch relation hydration (`string` for `many_to_one`/`one_to_one`, `[]string` for `many_to_many`/`one_to_many`).
- **Date/Datetime Wire Format:** Generated JSON responses format `date` as `YYYY-MM-DD` (or RFC3339 when `time.Time` carries time) and `datetime` as RFC3339 (`time.RFC3339`, matching `2026-03-15T11:00:00Z` in `Simurgh`).
- **Partial Updates (`Optional[T]`):** `shaheen.Optional[T]` tracks `Set bool`, `Null bool`, and `Value T` via `UnmarshalJSON`, cleanly distinguishing an omitted field (`Set == false`), an explicit JSON `null` (`Set == true, Null == true`), and a concrete value—eliminating Go zero-value ambiguity on `PUT`/`PATCH` without reflection.

### 5.3 Default Relation Values
When `relation { ... }` is declared on a field:
- `display_key` defaults to `"<field_name>_display"`.
- `fetch_endpoint` defaults to the target resource's resolved `api_path`.
- `value_field` defaults to the target resource's primary key field if omitted.
- `cardinality` defaults to `many_to_one`.

---

## 6. Semantic Validation Rules & Diagnostics

All semantic checks run before code emission and report `<file>:<line>:<col>: <message>`:

1. **Singleton Blocks:** At most one `schema { ... }` and one `system { ... }` block across all `.heen` files.
2. **Unique Identifiers:** No duplicate resource `name`, `plural_name`, `api_path`, or duplicate `field` name within a resource.
3. **Primary Key Invariant:** Every resource must declare exactly one `@pk` field.
4. **Field Reference Integrity:** Every field name referenced in `searchable`, `sortable`, `filterable`, `concurrency`, `default_sort` (ignoring optional `-` prefix), `audit.*`, and `depends_on` must exist in the same resource.
5. **Cross-Resource Relation Integrity:** Every `relation.resource` must exist in the compiled schema; `relation.value_field` and `relation.label_field` must exist on the target resource; `one_to_one`/`many_to_one` targets must match compatible scalar Go types.
6. **Constraint & Range Checks:**
   - `col_width` must be within `1..12`.
   - `per_page` must be `>= 1`.
   - `@min_len <= @max_len`, `@min <= @max`.
   - `@pattern` must compile cleanly with Go's `regexp.Compile`.
   - `form select` / `form multiselect` (non-relation) must define at least one item in `options`.
   - `upload.max_size_mb > 0` and non-empty `upload.extensions` when `upload` is declared.
   - `system.direction` must be `ltr` or `rtl`; `system.auth.strategy` must be `session`, `jwt`, or `sso`; `system.default_locale` must appear in `system.supported_locales`.
7. **SQL Identifier Safety:** Resolved `table` and `@column` names must match `^[a-zA-Z_][a-zA-Z0-9_]*$` so generated SQL builders only ever emit validated static identifiers.
8. **Go Identifier Safety:** Package name (`schema.package`) and resolved Go symbol names must not collide with Go keywords or produce duplicate exported names.

---

## 7. HTTP Wire Contract & OCC Behavior

Generated HTTP handlers use Go 1.22+ enhanced `net/http.ServeMux` routing patterns (`GET`, `POST`, `PUT`, `PATCH`, `DELETE`) and adhere strictly to `C:/Projects/Simurgh/src/services/api.ts` and `src/components/*.vue`:

### 7.1 Endpoints Emitted by `NewHandler(...)`
| Method & Path | Purpose | Success Status & Envelope |
| :--- | :--- | :--- |
| `GET {api_prefix}/schema` | Serves pre-compiled `SchemaJSON` | `200 OK` (`RootSchemaPayload`) |
| `POST {system.endpoints.upload}` | Delegates to `UploadHandler` when configured | `200 OK` (`UploadResponse`) |
| `GET {api_path}` | Paginated list with search, sort, filters & batch hydration | `200 OK` (`ListResponse`) |
| `GET {api_path}/{id}` | Single hydrated record lookup | `200 OK` (`SingleResponse`) |
| `POST {api_path}` | Hook -> Validate -> Uniqueness -> Audit -> Store Create -> Hook | `201 Created` (`SingleResponse`) |
| `PUT {api_path}/{id}` | Full/partial update with OCC check | `200 OK` (`SingleResponse`) |
| `PATCH {api_path}/{id}` | Partial update with OCC check | `200 OK` (`SingleResponse`) |
| `DELETE {api_path}/{id}` | Hook -> Store Delete -> Hook | `200 OK` (`{ "success": true, "message": "..." }`) |

### 7.2 Query Parameter Contract (`GET {api_path}`)
- `page`: 1-based integer (default `1`).
- `per_page`: bounded positive integer (defaults to resource `per_page_default`, capped by configurable `MaxPerPage`, default `100`).
- `search`: string matched case-insensitively across `searchable_fields` only.
- `sort`: field name with optional `-` prefix (`-created_at`). Rejected with `422 VALIDATION_ERROR` (or ignored via strict config) if not in `sortable_fields`.
- `filter[<field>]=val`: exact match (`eq`), or comma-separated `IN` list (`filter[status]=open,in_progress`) when multiple values are passed; field must be in `filterable_fields`.
- `filter[<field>][<op>]=val`: range/comparison filter where `<op>` is one of `eq`, `neq`, `gt`, `gte`, `lt`, `lte`; field must be in `filterable_fields`.

### 7.3 Optimistic Concurrency Control (OCC) & `409 CONCURRENCY_CONFLICT`
Verified against `C:/Projects/Simurgh/src/services/api.ts` (`updateRecord`) and `src/components/ConcurrencyConflictModal.vue`:
1. On `PUT` / `PATCH`, if the resource defines `concurrency <field>`:
   - Extract the client concurrency token from the **`If-Match`** HTTP header first (trimming optional quotes/weak `W/` prefix); if absent, fall back to the `<concurrency_field>` value in the JSON request body (or `__concurrency_token` if supplied).
   - Fetch the current record from `Store.Get`.
   - Compare the client token against the stored value (normalizing `time.Time` via `UTC().Format(time.RFC3339Nano)` / timestamp equality).
   - On mismatch, abort before `BeforeUpdate`/`Store.Update` and respond with **HTTP `409 Conflict`**:
     ```json
     {
       "success": false,
       "data": { /* current server record (hydrated) */ },
       "error": {
         "code": "CONCURRENCY_CONFLICT",
         "message": "Record has been modified by another user.",
         "server_data": { /* current server record (hydrated) */ }
       }
     }
     ```
   - Including both `error.server_data` and top-level `data` guarantees compatibility with both `ConcurrencyConflictModal.vue` (`err.payload.server_data || err.data`) and typed `ErrorResponse` consumers.

### 7.4 Universal Framework Mounting (Option A)
```go
h := admin.NewHandler(stores,
    admin.WithActorExtractor(func(r *http.Request) (shaheen.Actor, error) {
        // Extract authenticated user from request context / cookie / JWT
        return actorFromCtx(r.Context())
    }),
)

// stdlib net/http: mux.Handle("/api/admin/", h)
// Chi:            r.Mount("/api/admin", h)
// Gin:            r.Any("/api/admin/*path", gin.WrapH(h))
// Echo:           e.Any("/api/admin/*", echo.WrapHandler(h))
// Fiber:          app.All("/api/admin/*", adaptor.HTTPHandler(h))
```

---

## 8. Repository Package Layout & Generated File Matrix

### 8.1 Shaheen Repository Layout
```text
Shaheen/
├── go.mod                      # module github.com/par-taheri/shaheen, go 1.27 (zero external deps)
├── cmd/shaheen/main.go         # CLI entry point (`go tool shaheen ...`)
├── docs/HEEN_SPEC.md           # This specification
├── optional.go                 # shaheen.Optional[T] for zero-reflection PATCH/nullable fields
├── errors.go                   # Typed *APIError, protocol ErrorCode constants, sentinel errors
├── envelopes.go                # ListResponse[T], SingleResponse[T], ErrorResponse, UploadResponse
├── context.go                  # Actor, WithActor / ActorFromContext helpers
├── query.go                    # ListQuery, FilterOp, FilterCondition, pure-Go URL query parser
├── http.go                     # JSON decode/encode helpers, status mapping, upload validation helpers
├── sqlutil.go                  # Dialect placeholder helpers & defensive copy helpers
└── internal/
    ├── lexer/                  # UTF-8 .heen tokenizer with file:line:col positions
    ├── ast/                    # Typed syntax tree nodes with source spans
    ├── parser/                 # Hand-written recursive-descent parser
    ├── validator/              # Semantic validator & protocol rule checker
    ├── ir/                     # Normalized Intermediate Representation (resolved types, defaults, SQL)
    ├── codegen/                # Deterministic gofmt-formatted Go & SQL templates/emitters
    └── cli/                    # `generate`, `check`, `version` subcommands
```

### 8.2 Generated File Matrix (in Target Output Package)
Every emitted file begins with `// Code generated by shaheen. DO NOT EDIT.` and runs through `go/format.Source`:

| Generated File | Contents |
| :--- | :--- |
| `schema_gen.go` | Pre-compiled `SchemaJSON []byte` (`$schema_version: "1.6.0"`), `SchemaScriptTag() string` (`<script id="simurgh-schema" type="application/json">...`) |
| `types_gen.go` | Per resource: `<Res>` model struct, `<Res>Record` (with `<field>_display` JSON fields), `<Res>CreateInput`, `<Res>UpdateInput` (`Optional[T]`), `<Res>Filter`, `<Res>Sort`, `<Res>Hooks`, static `ValidateCreate`, `ValidateUpdate`, `CheckOCC`, compiled `regexp.Regexp` vars |
| `store_gen.go` | Per resource: `<Res>Store` typed interface (`List`, `Get`, `Create`, `Update`, `Delete`, `Exists`, batch `Lookup<Target>Display` if referenced by relations) + aggregate `Stores` struct |
| `handler_gen.go` | `NewHandler(stores Stores, opts ...HandlerOption) http.Handler`, route registration, typed request binding, batch relation hydration calls, audit injection, OCC check, upload endpoint wiring |
| `sql_gen.go` *(optional)* | Generated only when `sql != none` (`postgres` / `mysql` / `sqlite`): pure `database/sql` `<Res>SQLStore` implementations with static allowlisted column switches and dialect-specific placeholders (`$1` vs `?`) |

### 8.3 CLI Interface
```bash
go tool shaheen generate -in ./schemas -out ./internal/admin [-sql postgres|mysql|sqlite|none]
go tool shaheen check -in ./schemas
go tool shaheen version
```
- `-sql` flag overrides the `schema { sql ... }` directive if provided; otherwise uses the `.heen` directive (default `none`).
- `check` runs lexer, parser, and semantic validator without writing output files (suitable for CI).
