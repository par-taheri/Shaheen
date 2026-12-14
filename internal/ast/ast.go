// Package ast defines typed Abstract Syntax Tree nodes and source-positioned
// diagnostics produced by the .heen parser and consumed by the semantic validator.
package ast

import (
	"fmt"
	"strings"

	"github.com/par-taheri/shaheen/internal/lexer"
)

// Diagnostic represents a single compile-time syntax or semantic error anchored
// to a source file, line, and column.
type Diagnostic struct {
	Pos     lexer.Pos
	Message string
}

// Error formats the diagnostic as `<file>:<line>:<col>: <message>`.
func (d Diagnostic) Error() string {
	if d.Pos.Line <= 0 {
		return d.Message
	}
	return fmt.Sprintf("%s: %s", d.Pos.String(), d.Message)
}

// Diagnostics is an ordered collection of compile-time Diagnostics.
type Diagnostics []Diagnostic

// Error joins all diagnostics with newlines, or returns an empty string when empty.
func (ds Diagnostics) Error() string {
	if len(ds) == 0 {
		return ""
	}
	lines := make([]string, len(ds))
	for i, d := range ds {
		lines[i] = d.Error()
	}
	return strings.Join(lines, "\n")
}

// HasErrors reports whether any diagnostic was recorded.
func (ds Diagnostics) HasErrors() bool {
	return len(ds) > 0
}

// Schema aggregates one or more parsed .heen source files into a unified AST.
type Schema struct {
	Files []*File
}

// File represents the parsed top-level blocks from a single .heen file.
type File struct {
	Path      string
	Schema    *SchemaBlock
	System    *SystemBlock
	Resources []*ResourceBlock
}

// SchemaBlock captures global codegen and protocol settings.
type SchemaBlock struct {
	Pos                 lexer.Pos
	Package             string
	APIPrefix           string
	ValidationSchemaURL string
	SQL                 string
}

// LocalizedStr represents either a plain label string or an ordered map of
// locale codes (e.g. "en", "fa") to localized strings.
type LocalizedStr struct {
	Pos         lexer.Pos
	IsMap       bool
	Plain       string
	Locales     map[string]string
	LocaleOrder []string
}

// LiteralKind identifies the scalar type of a parsed Literal.
type LiteralKind int

const (
	LitString LiteralKind = iota
	LitInt
	LitFloat
	LitBool
	LitNull
)

// Literal represents a parsed scalar literal in attributes, defaults, or conditions.
type Literal struct {
	Pos   lexer.Pos
	Kind  LiteralKind
	Raw   string
	Str   string
	Int   int64
	Float float64
	Bool  bool
}

// IdentRef preserves an identifier's source position for semantic reference checks.
type IdentRef struct {
	Pos  lexer.Pos
	Name string
}

// SystemBlock captures Simurgh SystemMeta configuration.
type SystemBlock struct {
	Pos              lexer.Pos
	Title            *LocalizedStr
	Subtitle         *LocalizedStr
	Description      *LocalizedStr
	LogoURL          string
	DefaultLocale    string
	DefaultLocalePos lexer.Pos
	SupportedLocales []string
	Direction        string
	DirectionPos     lexer.Pos
	Endpoints        *EndpointsBlock
	Auth             *AuthBlock
	Fonts            []*FontDecl
	FontSizes        []*FontSizeDecl
}

// EndpointsBlock captures system-level API endpoints such as upload.
type EndpointsBlock struct {
	Pos    lexer.Pos
	Upload string
}

// AuthBlock captures Simurgh AuthMeta configuration.
type AuthBlock struct {
	Pos                 lexer.Pos
	Strategy            string
	StrategyPos         lexer.Pos
	LoginURL            string
	MeURL               string
	LogoutURL           string
	SSORedirectURL      string
	ShowDemoCredentials *bool
	Title               *LocalizedStr
	Subtitle            *LocalizedStr
	Description         *LocalizedStr
	LoginFields         []*LoginFieldDecl
}

// LoginFieldDecl describes one login form input field in system.auth.
type LoginFieldDecl struct {
	Pos         lexer.Pos
	Name        string
	Label       *LocalizedStr
	Placeholder *LocalizedStr
	Type        string
	Required    *bool
}

// FontDecl describes a custom webfont entry in system.custom_fonts.
type FontDecl struct {
	Pos    lexer.Pos
	Name   string
	URL    string
	Format string
	Label  *LocalizedStr
}

// FontSizeDecl describes a custom font size preset in system.custom_font_sizes.
type FontSizeDecl struct {
	Pos   lexer.Pos
	Size  string
	Label *LocalizedStr
}

// ResourceBlock defines a Simurgh ResourceMeta and its fields.
type ResourceBlock struct {
	Pos              lexer.Pos
	Name             string
	Plural           string
	PluralPos        lexer.Pos
	Table            string
	TablePos         lexer.Pos
	Title            *LocalizedStr
	Icon             string
	APIPath          string
	APIPathPos       lexer.Pos
	Group            *LocalizedStr
	Order            *int
	DisplayInSidebar *bool
	DefaultSort      string
	DefaultSortPos   lexer.Pos
	PerPage          *int
	PerPagePos       lexer.Pos
	Searchable       []IdentRef
	Sortable         []IdentRef
	Filterable       []IdentRef
	Concurrency      *IdentRef
	Audit            *AuditBlock
	Permissions      *PermissionsBlock
	Fields           []*FieldDecl
}

// AuditBlock maps Simurgh audit_fields roles to resource field names.
type AuditBlock struct {
	Pos       lexer.Pos
	CreatedBy *IdentRef
	UpdatedBy *IdentRef
	CreatedAt *IdentRef
	UpdatedAt *IdentRef
}

// PermissionsBlock configures CRUD/export capability flags on a resource.
type PermissionsBlock struct {
	Pos    lexer.Pos
	View   *bool
	Insert *bool
	Edit   *bool
	Delete *bool
	Export *bool
}

// FieldDecl defines a single field inside a resource.
type FieldDecl struct {
	Pos         lexer.Pos
	Name        string
	Type        string
	TypePos     lexer.Pos
	Attrs       []*FieldAttr
	Label       *LocalizedStr
	Form        string
	FormPos     lexer.Pos
	Display     string
	DisplayPos  lexer.Pos
	Calendar    string
	CalendarPos lexer.Pos
	ColWidth    *int
	ColWidthPos lexer.Pos
	Order       *int
	Rows        *int
	Default     *Literal
	Column      string
	ColumnPos   lexer.Pos
	GoType      string
	GoTypePos   lexer.Pos
	Options     []*OptionItem
	Relation    *RelationBlock
	Upload      *UploadBlock
	DependsOn   CondExpr
	Validate    *ValidateBlock
}

// FieldAttr represents an inline `@attr` or `@attr(arg1, arg2)` modifier.
type FieldAttr struct {
	Pos  lexer.Pos
	Name string
	Args []*AttrArg
}

// AttrArg holds one argument passed to an inline `@attr(...)` modifier.
type AttrArg struct {
	Pos     lexer.Pos
	IsIdent bool
	Ident   string
	Lit     *Literal
}

// OptionItem defines one selectable option in a select/multiselect field.
type OptionItem struct {
	Pos   lexer.Pos
	Value Literal
	Label LocalizedStr
	Color string
}

// RelationBlock configures foreign-key / many-to-many relation metadata.
type RelationBlock struct {
	Pos            lexer.Pos
	Resource       IdentRef
	Cardinality    string
	CardinalityPos lexer.Pos
	ValueField     *IdentRef
	LabelField     *IdentRef
	DisplayKey     string
	FetchEndpoint  string
	SearchParam    string
	DebounceMS     *int
	PerPage        *int
}

// UploadBlock configures file upload validation constraints on a field.
type UploadBlock struct {
	Pos        lexer.Pos
	Extensions []string
	MaxSizeMB  *float64
}

// ValidateBlock configures explicit field validation rules.
type ValidateBlock struct {
	Pos         lexer.Pos
	MinLength   *int
	MaxLength   *int
	Min         *float64
	Max         *float64
	Pattern     string
	PatternPos  lexer.Pos
	Unique      *bool
	MinDate     string
	MaxDate     *string
	MaxDateNull bool
	Message     *LocalizedStr
}

// CondExpr is implemented by conditional visibility AST nodes (`depends_on`).
type CondExpr interface {
	condNode()
	Span() lexer.Pos
}

// CondAtom represents a single predicate (`field op value` or `field in [...]`).
type CondAtom struct {
	Pos    lexer.Pos
	Field  IdentRef
	Op     string
	Value  *Literal
	Values []Literal
}

func (*CondAtom) condNode()         {}
func (a *CondAtom) Span() lexer.Pos { return a.Pos }

// CondBinary represents a logical `&&` or `||` combination of two CondExprs.
type CondBinary struct {
	Pos   lexer.Pos
	Op    string
	Left  CondExpr
	Right CondExpr
}

func (*CondBinary) condNode()         {}
func (b *CondBinary) Span() lexer.Pos { return b.Pos }
