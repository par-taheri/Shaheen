// Package ir lowers a validated .heen *ast.Schema into a normalized Intermediate
// Representation with resolved protocol defaults, Go scalar/nullable types,
// deduplicated relation lookups, and the pre-compiled Simurgh v1.6.0 manifest.
package ir

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode"

	"github.com/par-taheri/shaheen/internal/ast"
)

// Program is the normalized schema representation consumed by code generators.
type Program struct {
	Package             string
	APIPrefix           string
	ValidationSchemaURL string
	SQLDialect          string
	System              *SystemMeta
	Resources           []*Resource
	SchemaJSON          []byte
}

// Localized holds a plain or locale-mapped UI label with deterministic key order.
type Localized struct {
	IsMap       bool
	Plain       string
	Locales     map[string]string
	LocaleOrder []string
}

// MarshalJSON encodes Localized either as a JSON string or an ordered JSON object.
func (l *Localized) MarshalJSON() ([]byte, error) {
	if l == nil {
		return []byte("null"), nil
	}
	if !l.IsMap {
		return json.Marshal(l.Plain)
	}
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, k := range l.LocaleOrder {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, err := json.Marshal(k)
		if err != nil {
			return nil, err
		}
		vb, err := json.Marshal(l.Locales[k])
		if err != nil {
			return nil, err
		}
		buf.Write(kb)
		buf.WriteByte(':')
		buf.Write(vb)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// PlainOrEnglish returns a single string suitable for Go doc comments or fallback messages.
func (l *Localized) PlainOrEnglish() string {
	if l == nil {
		return ""
	}
	if !l.IsMap {
		return l.Plain
	}
	if v, ok := l.Locales["en"]; ok && v != "" {
		return v
	}
	for _, k := range l.LocaleOrder {
		if v := l.Locales[k]; v != "" {
			return v
		}
	}
	return ""
}

// SystemMeta mirrors Simurgh Protocol v1.6.0 SystemMeta.
type SystemMeta struct {
	Title            *Localized      `json:"title"`
	Subtitle         *Localized      `json:"subtitle,omitempty"`
	Description      *Localized      `json:"description,omitempty"`
	LogoURL          string          `json:"logo_url"`
	DefaultLocale    string          `json:"default_locale"`
	SupportedLocales []string        `json:"supported_locales"`
	Direction        string          `json:"direction"`
	Endpoints        *SystemEndpoint `json:"endpoints,omitempty"`
	Auth             *AuthMeta       `json:"auth,omitempty"`
	CustomFonts      []*FontMeta     `json:"custom_fonts,omitempty"`
	CustomFontSizes  []*FontSizeMeta `json:"custom_font_sizes,omitempty"`
}

// SystemEndpoint mirrors Simurgh SystemEndpointsMeta.
type SystemEndpoint struct {
	Upload string `json:"upload,omitempty"`
}

// AuthMeta mirrors Simurgh AuthMeta.
type AuthMeta struct {
	Strategy            string        `json:"strategy"`
	LoginURL            string        `json:"login_url"`
	MeURL               string        `json:"me_url"`
	LogoutURL           string        `json:"logout_url"`
	SSORedirectURL      string        `json:"sso_redirect_url,omitempty"`
	LoginFields         []*LoginField `json:"login_fields,omitempty"`
	ShowDemoCredentials *bool         `json:"show_demo_credentials,omitempty"`
	Title               *Localized    `json:"title,omitempty"`
	Subtitle            *Localized    `json:"subtitle,omitempty"`
	Description         *Localized    `json:"description,omitempty"`
}

// LoginField mirrors Simurgh AuthFieldMeta.
type LoginField struct {
	Name        string     `json:"name"`
	Label       *Localized `json:"label"`
	Placeholder *Localized `json:"placeholder,omitempty"`
	Type        string     `json:"type"`
	Required    bool       `json:"required,omitempty"`
}

// FontMeta mirrors Simurgh CustomFontMeta.
type FontMeta struct {
	Name   string     `json:"name"`
	URL    string     `json:"url"`
	Format string     `json:"format,omitempty"`
	Label  *Localized `json:"label"`
}

// FontSizeMeta mirrors Simurgh CustomFontSizeMeta.
type FontSizeMeta struct {
	Size  string     `json:"size"`
	Label *Localized `json:"label"`
}

// Resource is a normalized Simurgh resource ready for Go/SQL code generation.
type Resource struct {
	Name              string
	GoName            string
	Plural            string
	Table             string
	APIPath           string
	Title             *Localized
	Icon              string
	Group             *Localized
	Order             *int
	DisplayInSidebar  bool
	DefaultSort       string
	PerPage           int
	Searchable        []string
	Sortable          []string
	Filterable        []string
	ConcurrencyField  *Field
	Audit             AuditConfig
	Permissions       PermissionsConfig
	PK                *Field
	Fields            []*Field
	FieldsByName      map[string]*Field
	Relations         []*Field
	ReferencedLookups []LookupSpec
}

// AuditConfig maps optional audit roles to resolved resource fields.
type AuditConfig struct {
	CreatedBy *Field
	UpdatedBy *Field
	CreatedAt *Field
	UpdatedAt *Field
}

// HasAny reports whether at least one audit role is configured.
func (a AuditConfig) HasAny() bool {
	return a.CreatedBy != nil || a.UpdatedBy != nil || a.CreatedAt != nil || a.UpdatedAt != nil
}

// PermissionsConfig mirrors Simurgh PermissionsMeta with boolean defaults resolved.
type PermissionsConfig struct {
	CanView   bool `json:"can_view"`
	CanInsert bool `json:"can_insert"`
	CanEdit   bool `json:"can_edit"`
	CanDelete bool `json:"can_delete"`
	CanExport bool `json:"can_export"`
}

// LookupSpec defines a deduplicated batch display lookup method on a target Store.
type LookupSpec struct {
	MethodName string
	ValueField *Field
	LabelField *Field
}

// Field is a normalized field with resolved Simurgh metadata and Go types.
type Field struct {
	Name          string
	GoName        string
	Column        string
	Type          string
	Form          string
	Display       string
	Calendar      string
	Label         *Localized
	PrimaryKey    bool
	Required      bool
	ReadOnly      bool
	Nullable      bool
	Unique        bool
	Accordion     bool
	HiddenInTable bool
	HiddenInForm  bool
	ColWidth      *int
	Order         *int
	Rows          *int
	Default       *ast.Literal
	Options       []*OptionItem
	Relation      *Relation
	Upload        *Upload
	DependsOn     *DependsOn
	Validation    *Validation

	ExplicitGoType string
	BaseGoType     string
	ElemGoType     string
	ModelGoType    string
	InputValueType string
	IsSlice        bool
	NeedsTime      bool
	NeedsJSON      bool
	IsAutoPK       bool
}

// OptionItem mirrors Simurgh SelectOption.
type OptionItem struct {
	Label *Localized `json:"label"`
	Value any        `json:"value"`
	Color string     `json:"color,omitempty"`
}

// Relation stores resolved cross-resource relation metadata and Go lookup names.
type Relation struct {
	TargetName       string
	TargetResource   *Resource
	Cardinality      string
	ValueFieldName   string
	LabelFieldName   string
	ValueField       *Field
	LabelField       *Field
	DisplayKey       string
	DisplayGoName    string
	FetchEndpoint    string
	SearchParam      string
	DebounceMS       *int
	PerPage          *int
	LookupMethodName string
	IsMulti          bool
}

// Upload mirrors Simurgh UploadConfig.
type Upload struct {
	AllowedExtensions []string `json:"allowed_extensions"`
	MaxSizeMB         float64  `json:"max_size_mb"`
}

// DependsOn mirrors Simurgh DependsOnCondition.
type DependsOn struct {
	Field      string          `json:"field"`
	Value      any             `json:"value"`
	Logic      string          `json:"logic,omitempty"`
	Conditions []DependsOnItem `json:"conditions,omitempty"`
}

// DependsOnItem represents one entry inside DependsOnCondition.conditions.
type DependsOnItem struct {
	Field    string `json:"field"`
	Operator string `json:"operator,omitempty"`
	Value    any    `json:"value"`
}

// Validation mirrors Simurgh ValidationMeta.
type Validation struct {
	MinLength     *int       `json:"min_length,omitempty"`
	MaxLength     *int       `json:"max_length,omitempty"`
	Min           *float64   `json:"min,omitempty"`
	Max           *float64   `json:"max,omitempty"`
	Pattern       string     `json:"pattern,omitempty"`
	Unique        bool       `json:"unique,omitempty"`
	MinDate       string     `json:"min_date,omitempty"`
	MaxDate       *string    `json:"max_date,omitempty"`
	HasMaxDate    bool       `json:"-"`
	CustomMessage *Localized `json:"custom_message,omitempty"`
}

var goInitialisms = map[string]string{
	"id":   "ID",
	"url":  "URL",
	"api":  "API",
	"sku":  "SKU",
	"json": "JSON",
	"ip":   "IP",
	"http": "HTTP",
	"uuid": "UUID",
	"html": "HTML",
	"sso":  "SSO",
	"jwt":  "JWT",
}

// ToPascalCase converts a snake_case or kebab-case identifier to idiomatic Go
// PascalCase, honoring common Go initialisms such as ID, URL, and API.
func ToPascalCase(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == '_' || r == '-' || unicode.IsSpace(r)
	})
	if len(parts) == 0 {
		return s
	}
	var b strings.Builder
	for _, part := range parts {
		lower := strings.ToLower(part)
		if init, ok := goInitialisms[lower]; ok {
			b.WriteString(init)
			continue
		}
		runes := []rune(lower)
		runes[0] = unicode.ToUpper(runes[0])
		b.WriteString(string(runes))
	}
	return b.String()
}

// TitleCase converts snake_case names into a readable English fallback label.
func TitleCase(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == '_' || r == '-'
	})
	for i, part := range parts {
		if part == "" {
			continue
		}
		runes := []rune(strings.ToLower(part))
		runes[0] = unicode.ToUpper(runes[0])
		parts[i] = string(runes)
	}
	return strings.Join(parts, " ")
}
