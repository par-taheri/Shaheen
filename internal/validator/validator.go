// Package validator performs semantic, relational, and Simurgh Protocol v1.6.0
// validation over a parsed *ast.Schema before intermediate lowering or codegen.
package validator

import (
	"fmt"
	"go/token"
	"regexp"
	"slices"
	"strings"

	"github.com/par-taheri/shaheen/internal/ast"
	"github.com/par-taheri/shaheen/internal/lexer"
)

var sqlIdentRe = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

var validFieldTypes = map[string]bool{
	"string": true, "number": true, "boolean": true,
	"date": true, "datetime": true, "file": true,
	"json": true, "array": true, "relation": true,
}

var validFormTypes = map[string]bool{
	"text": true, "textarea": true, "number": true, "wysiwyg": true,
	"checkbox": true, "switch": true, "select": true, "multiselect": true,
	"relation_select": true, "date": true, "datetime": true,
	"image_single": true, "image_multi": true, "json_editor": true, "file": true,
}

var validDisplayAs = map[string]bool{
	"text": true, "badge": true, "thumbnail": true, "link": true, "boolean_icon": true,
}

var validCardinalities = map[string]bool{
	"one_to_one": true, "one_to_many": true, "many_to_one": true, "many_to_many": true,
}

var validSQLDialects = map[string]bool{
	"none": true, "postgres": true, "mysql": true, "sqlite": true,
}

var validGoTypes = map[string]bool{
	"int": true, "int64": true, "uint64": true, "float64": true, "string": true,
}

// Validate checks singleton constraints, protocol enums, field references,
// regexes, SQL identifiers, and cross-resource relation integrity.
func Validate(schema *ast.Schema) ast.Diagnostics {
	var diags ast.Diagnostics
	if schema == nil || len(schema.Files) == 0 {
		return ast.Diagnostics{{Message: "schema contains no parsed files"}}
	}

	var schemaBlk *ast.SchemaBlock
	var systemBlk *ast.SystemBlock
	var resources []*ast.ResourceBlock

	for _, f := range schema.Files {
		if f.Schema != nil {
			if schemaBlk != nil {
				diags = append(diags, ast.Diagnostic{
					Pos:     f.Schema.Pos,
					Message: fmt.Sprintf("duplicate schema block (previous declared at %s)", schemaBlk.Pos.String()),
				})
			} else {
				schemaBlk = f.Schema
			}
		}
		if f.System != nil {
			if systemBlk != nil {
				diags = append(diags, ast.Diagnostic{
					Pos:     f.System.Pos,
					Message: fmt.Sprintf("duplicate system block (previous declared at %s)", systemBlk.Pos.String()),
				})
			} else {
				systemBlk = f.System
			}
		}
		resources = append(resources, f.Resources...)
	}

	if len(resources) == 0 {
		diags = append(diags, ast.Diagnostic{Message: "at least one resource block is required"})
		return diags
	}

	apiPrefix := "/api/admin"
	if schemaBlk != nil {
		if schemaBlk.Package != "" && (!token.IsIdentifier(schemaBlk.Package) || token.IsKeyword(schemaBlk.Package)) {
			diags = append(diags, ast.Diagnostic{
				Pos:     schemaBlk.Pos,
				Message: fmt.Sprintf("invalid Go package identifier %q", schemaBlk.Package),
			})
		}
		if schemaBlk.SQL != "" && !validSQLDialects[schemaBlk.SQL] {
			diags = append(diags, ast.Diagnostic{
				Pos:     schemaBlk.Pos,
				Message: fmt.Sprintf("unsupported sql dialect %q (expected none, postgres, mysql, or sqlite)", schemaBlk.SQL),
			})
		}
		if schemaBlk.APIPrefix != "" {
			apiPrefix = strings.TrimRight(schemaBlk.APIPrefix, "/")
		}
	}

	if systemBlk != nil {
		if systemBlk.Direction != "" && systemBlk.Direction != "ltr" && systemBlk.Direction != "rtl" {
			diags = append(diags, ast.Diagnostic{
				Pos:     systemBlk.DirectionPos,
				Message: fmt.Sprintf("invalid direction %q (expected ltr or rtl)", systemBlk.Direction),
			})
		}
		if systemBlk.Auth != nil && systemBlk.Auth.Strategy != "" {
			switch systemBlk.Auth.Strategy {
			case "session", "jwt", "sso":
			default:
				diags = append(diags, ast.Diagnostic{
					Pos:     systemBlk.Auth.StrategyPos,
					Message: fmt.Sprintf("invalid auth strategy %q (expected session, jwt, or sso)", systemBlk.Auth.Strategy),
				})
			}
		}
		if systemBlk.DefaultLocale != "" && len(systemBlk.SupportedLocales) > 0 {
			if !slices.Contains(systemBlk.SupportedLocales, systemBlk.DefaultLocale) {
				diags = append(diags, ast.Diagnostic{
					Pos:     systemBlk.DefaultLocalePos,
					Message: fmt.Sprintf("default_locale %q must be listed in supported_locales", systemBlk.DefaultLocale),
				})
			}
		}
	}

	// Index all resources and their fields before cross-resource checks.
	resByName := make(map[string]*ast.ResourceBlock, len(resources))
	fieldsByRes := make(map[string]map[string]*ast.FieldDecl, len(resources))
	pluralSeen := make(map[string]lexer.Pos, len(resources))
	apiPathSeen := make(map[string]lexer.Pos, len(resources))

	for _, res := range resources {
		if prev, exists := resByName[res.Name]; exists {
			diags = append(diags, ast.Diagnostic{
				Pos:     res.Pos,
				Message: fmt.Sprintf("duplicate resource %q (previous declared at %s)", res.Name, prev.Pos.String()),
			})
			continue
		}
		resByName[res.Name] = res

		plural := res.Plural
		if plural == "" {
			plural = res.Name + "s"
		}
		if prevPos, exists := pluralSeen[plural]; exists {
			diags = append(diags, ast.Diagnostic{
				Pos:     res.Pos,
				Message: fmt.Sprintf("duplicate plural name %q (previous at %s)", plural, prevPos.String()),
			})
		} else {
			pluralSeen[plural] = res.Pos
		}

		apiPath := res.APIPath
		if apiPath == "" {
			apiPath = apiPrefix + "/" + plural
		}
		if prevPos, exists := apiPathSeen[apiPath]; exists {
			diags = append(diags, ast.Diagnostic{
				Pos:     res.Pos,
				Message: fmt.Sprintf("duplicate api_path %q (previous at %s)", apiPath, prevPos.String()),
			})
		} else {
			apiPathSeen[apiPath] = res.Pos
		}

		tableName := res.Table
		tablePos := res.TablePos
		if tableName == "" {
			tableName = plural
			tablePos = res.Pos
		}
		if !sqlIdentRe.MatchString(tableName) {
			diags = append(diags, ast.Diagnostic{
				Pos:     tablePos,
				Message: fmt.Sprintf("invalid SQL table identifier %q", tableName),
			})
		}

		if res.PerPage != nil && *res.PerPage < 1 {
			diags = append(diags, ast.Diagnostic{
				Pos:     res.PerPagePos,
				Message: fmt.Sprintf("per_page must be >= 1, got %d", *res.PerPage),
			})
		}

		fMap := make(map[string]*ast.FieldDecl, len(res.Fields))
		for _, f := range res.Fields {
			if prev, exists := fMap[f.Name]; exists {
				diags = append(diags, ast.Diagnostic{
					Pos:     f.Pos,
					Message: fmt.Sprintf("duplicate field %q in resource %q (previous at %s)", f.Name, res.Name, prev.Pos.String()),
				})
				continue
			}
			fMap[f.Name] = f
		}
		fieldsByRes[res.Name] = fMap
	}

	// Validate each resource's fields, references, and cross-resource relations.
	for _, res := range resources {
		fMap := fieldsByRes[res.Name]
		pkCount := 0

		for _, f := range res.Fields {
			if !validFieldTypes[f.Type] {
				diags = append(diags, ast.Diagnostic{
					Pos:     f.TypePos,
					Message: fmt.Sprintf("unknown field type %q", f.Type),
				})
			}

			isPK, minLen, maxLen, minVal, maxVal := validateFieldAttrs(f, &diags)
			if isPK {
				pkCount++
			}

			if f.Form != "" && !validFormTypes[f.Form] {
				diags = append(diags, ast.Diagnostic{
					Pos:     f.FormPos,
					Message: fmt.Sprintf("unknown form type %q", f.Form),
				})
			}
			if f.Display != "" && !validDisplayAs[f.Display] {
				diags = append(diags, ast.Diagnostic{
					Pos:     f.DisplayPos,
					Message: fmt.Sprintf("unknown display_as value %q", f.Display),
				})
			}
			if f.Calendar != "" && f.Calendar != "jalali" && f.Calendar != "gregorian" {
				diags = append(diags, ast.Diagnostic{
					Pos:     f.CalendarPos,
					Message: fmt.Sprintf("invalid calendar %q (expected jalali or gregorian)", f.Calendar),
				})
			}
			if f.ColWidth != nil && (*f.ColWidth < 1 || *f.ColWidth > 12) {
				diags = append(diags, ast.Diagnostic{
					Pos:     f.ColWidthPos,
					Message: fmt.Sprintf("col_width must be between 1 and 12, got %d", *f.ColWidth),
				})
			}

			colName := f.Column
			colPos := f.ColumnPos
			if colName == "" {
				colName = f.Name
				colPos = f.Pos
			}
			if !sqlIdentRe.MatchString(colName) {
				diags = append(diags, ast.Diagnostic{
					Pos:     colPos,
					Message: fmt.Sprintf("invalid SQL column identifier %q", colName),
				})
			}

			if f.GoType != "" {
				validateGoType(f.GoType, f.Type, f.GoTypePos, &diags)
			}

			if f.Validate != nil {
				if f.Validate.MinLength != nil {
					minLen = f.Validate.MinLength
				}
				if f.Validate.MaxLength != nil {
					maxLen = f.Validate.MaxLength
				}
				if f.Validate.Min != nil {
					minVal = f.Validate.Min
				}
				if f.Validate.Max != nil {
					maxVal = f.Validate.Max
				}
				if f.Validate.Pattern != "" {
					if _, err := regexp.Compile(f.Validate.Pattern); err != nil {
						diags = append(diags, ast.Diagnostic{
							Pos:     f.Validate.PatternPos,
							Message: fmt.Sprintf("invalid regex pattern %q: %v", f.Validate.Pattern, err),
						})
					}
				}
			}

			if minLen != nil && maxLen != nil && *minLen > *maxLen {
				diags = append(diags, ast.Diagnostic{
					Pos:     f.Pos,
					Message: fmt.Sprintf("min_length (%d) cannot exceed max_length (%d)", *minLen, *maxLen),
				})
			}
			if minVal != nil && maxVal != nil && *minVal > *maxVal {
				diags = append(diags, ast.Diagnostic{
					Pos:     f.Pos,
					Message: fmt.Sprintf("min (%g) cannot exceed max (%g)", *minVal, *maxVal),
				})
			}

			if (f.Form == "select" || f.Form == "multiselect") && f.Type != "relation" && len(f.Options) == 0 {
				diags = append(diags, ast.Diagnostic{
					Pos:     f.FormPos,
					Message: fmt.Sprintf("field %q with form %q must define at least one item in options", f.Name, f.Form),
				})
			}

			if f.Upload != nil {
				if len(f.Upload.Extensions) == 0 {
					diags = append(diags, ast.Diagnostic{
						Pos:     f.Upload.Pos,
						Message: "upload block must specify non-empty extensions",
					})
				}
				if f.Upload.MaxSizeMB == nil || *f.Upload.MaxSizeMB <= 0 {
					diags = append(diags, ast.Diagnostic{
						Pos:     f.Upload.Pos,
						Message: "upload block must specify max_size_mb > 0",
					})
				}
			}

			if f.DependsOn != nil {
				validateCondExpr(f.Name, f.DependsOn, fMap, "", &diags)
			}

			if f.Type == "relation" && f.Relation == nil {
				diags = append(diags, ast.Diagnostic{
					Pos:     f.Pos,
					Message: fmt.Sprintf("relation field %q must define a relation { ... } block", f.Name),
				})
			}
			if f.Relation != nil {
				validateRelation(f.Relation, resByName, fieldsByRes, &diags)
			}
		}

		if pkCount == 0 {
			diags = append(diags, ast.Diagnostic{
				Pos:     res.Pos,
				Message: fmt.Sprintf("resource %q must declare a primary key field with @pk", res.Name),
			})
		} else if pkCount > 1 {
			diags = append(diags, ast.Diagnostic{
				Pos:     res.Pos,
				Message: fmt.Sprintf("resource %q declares %d @pk fields; only one primary key is supported", res.Name, pkCount),
			})
		}

		checkRefs := func(kind string, refs []ast.IdentRef) {
			for _, ref := range refs {
				if _, ok := fMap[ref.Name]; !ok {
					diags = append(diags, ast.Diagnostic{
						Pos:     ref.Pos,
						Message: fmt.Sprintf("%s references unknown field %q in resource %q", kind, ref.Name, res.Name),
					})
				}
			}
		}
		checkRefs("searchable", res.Searchable)
		checkRefs("sortable", res.Sortable)
		checkRefs("filterable", res.Filterable)

		if res.Concurrency != nil {
			if _, ok := fMap[res.Concurrency.Name]; !ok {
				diags = append(diags, ast.Diagnostic{
					Pos:     res.Concurrency.Pos,
					Message: fmt.Sprintf("concurrency references unknown field %q in resource %q", res.Concurrency.Name, res.Name),
				})
			}
		}
		if res.DefaultSort != "" {
			sortField := strings.TrimPrefix(res.DefaultSort, "-")
			if _, ok := fMap[sortField]; !ok {
				diags = append(diags, ast.Diagnostic{
					Pos:     res.DefaultSortPos,
					Message: fmt.Sprintf("default_sort references unknown field %q in resource %q", sortField, res.Name),
				})
			}
		}
		if res.Audit != nil {
			checkAuditRef := func(role string, ref *ast.IdentRef) {
				if ref == nil {
					return
				}
				if _, ok := fMap[ref.Name]; !ok {
					diags = append(diags, ast.Diagnostic{
						Pos:     ref.Pos,
						Message: fmt.Sprintf("audit.%s references unknown field %q in resource %q", role, ref.Name, res.Name),
					})
				}
			}
			checkAuditRef("created_by", res.Audit.CreatedBy)
			checkAuditRef("updated_by", res.Audit.UpdatedBy)
			checkAuditRef("created_at", res.Audit.CreatedAt)
			checkAuditRef("updated_at", res.Audit.UpdatedAt)
		}
	}

	return diags
}

func validateFieldAttrs(f *ast.FieldDecl, diags *ast.Diagnostics) (isPK bool, minLen, maxLen *int, minVal, maxVal *float64) {
	for _, attr := range f.Attrs {
		switch attr.Name {
		case "pk":
			isPK = true
			requireZeroArgs(attr, diags)
		case "required", "readonly", "nullable", "unique", "accordion":
			requireZeroArgs(attr, diags)
		case "hide":
			if len(attr.Args) < 1 || len(attr.Args) > 2 {
				*diags = append(*diags, ast.Diagnostic{Pos: attr.Pos, Message: "@hide expects 1 or 2 scope arguments (table, form, or all)"})
				continue
			}
			for _, arg := range attr.Args {
				if !arg.IsIdent || (arg.Ident != "table" && arg.Ident != "form" && arg.Ident != "all") {
					*diags = append(*diags, ast.Diagnostic{Pos: arg.Pos, Message: "@hide scope must be table, form, or all"})
				}
			}
		case "min_len":
			if n, ok := requireIntArg(attr, diags); ok {
				if n < 0 {
					*diags = append(*diags, ast.Diagnostic{Pos: attr.Pos, Message: "@min_len must be >= 0"})
				}
				minLen = &n
			}
		case "max_len":
			if n, ok := requireIntArg(attr, diags); ok {
				if n < 0 {
					*diags = append(*diags, ast.Diagnostic{Pos: attr.Pos, Message: "@max_len must be >= 0"})
				}
				maxLen = &n
			}
		case "min":
			if v, ok := requireFloatArg(attr, diags); ok {
				minVal = &v
			}
		case "max":
			if v, ok := requireFloatArg(attr, diags); ok {
				maxVal = &v
			}
		case "pattern":
			if s, ok := requireStringArg(attr, diags); ok {
				if _, err := regexp.Compile(s); err != nil {
					*diags = append(*diags, ast.Diagnostic{
						Pos:     attr.Pos,
						Message: fmt.Sprintf("invalid regex in @pattern: %v", err),
					})
				}
			}
		case "default":
			if len(attr.Args) != 1 || attr.Args[0].IsIdent || attr.Args[0].Lit == nil {
				*diags = append(*diags, ast.Diagnostic{Pos: attr.Pos, Message: "@default expects 1 literal argument"})
			}
		case "column":
			if s, ok := requireStringArg(attr, diags); ok {
				if !sqlIdentRe.MatchString(s) {
					*diags = append(*diags, ast.Diagnostic{Pos: attr.Pos, Message: fmt.Sprintf("invalid SQL column identifier %q in @column", s)})
				}
			}
		case "go_type":
			if s, ok := requireStringArg(attr, diags); ok {
				validateGoType(s, f.Type, attr.Pos, diags)
			}
		default:
			*diags = append(*diags, ast.Diagnostic{
				Pos:     attr.Pos,
				Message: fmt.Sprintf("unknown field attribute @%s", attr.Name),
			})
		}
	}
	return isPK, minLen, maxLen, minVal, maxVal
}

func validateGoType(goType, fieldType string, pos lexer.Pos, diags *ast.Diagnostics) {
	if !validGoTypes[goType] {
		*diags = append(*diags, ast.Diagnostic{
			Pos:     pos,
			Message: fmt.Sprintf("unsupported go_type %q (expected int, int64, uint64, float64, or string)", goType),
		})
		return
	}
	switch fieldType {
	case "string":
		if goType != "string" {
			*diags = append(*diags, ast.Diagnostic{Pos: pos, Message: fmt.Sprintf("go_type %q is incompatible with string field", goType)})
		}
	case "number":
		if goType == "string" {
			*diags = append(*diags, ast.Diagnostic{Pos: pos, Message: "go_type \"string\" is incompatible with number field"})
		}
	}
}

func validateCondExpr(ownerField string, expr ast.CondExpr, fMap map[string]*ast.FieldDecl, topOp string, diags *ast.Diagnostics) {
	switch node := expr.(type) {
	case *ast.CondAtom:
		if node.Field.Name == ownerField {
			*diags = append(*diags, ast.Diagnostic{
				Pos:     node.Field.Pos,
				Message: fmt.Sprintf("depends_on on field %q cannot reference itself", ownerField),
			})
		} else if _, ok := fMap[node.Field.Name]; !ok {
			*diags = append(*diags, ast.Diagnostic{
				Pos:     node.Field.Pos,
				Message: fmt.Sprintf("depends_on references unknown field %q", node.Field.Name),
			})
		}
	case *ast.CondBinary:
		if topOp != "" && node.Op != topOp {
			*diags = append(*diags, ast.Diagnostic{
				Pos:     node.Pos,
				Message: "depends_on cannot mix '&&' and '||' operators (Simurgh DependsOnCondition supports a single top-level AND/OR logic)",
			})
		}
		nextOp := topOp
		if nextOp == "" {
			nextOp = node.Op
		}
		validateCondExpr(ownerField, node.Left, fMap, nextOp, diags)
		validateCondExpr(ownerField, node.Right, fMap, nextOp, diags)
	}
}

func validateRelation(rel *ast.RelationBlock, resByName map[string]*ast.ResourceBlock, fieldsByRes map[string]map[string]*ast.FieldDecl, diags *ast.Diagnostics) {
	if rel.Cardinality != "" && !validCardinalities[rel.Cardinality] {
		*diags = append(*diags, ast.Diagnostic{
			Pos:     rel.CardinalityPos,
			Message: fmt.Sprintf("invalid relation cardinality %q", rel.Cardinality),
		})
	}
	targetRes, ok := resByName[rel.Resource.Name]
	if !ok {
		*diags = append(*diags, ast.Diagnostic{
			Pos:     rel.Resource.Pos,
			Message: fmt.Sprintf("relation references unknown resource %q", rel.Resource.Name),
		})
		return
	}
	targetFields := fieldsByRes[targetRes.Name]
	if rel.ValueField != nil {
		if _, ok := targetFields[rel.ValueField.Name]; !ok {
			*diags = append(*diags, ast.Diagnostic{
				Pos:     rel.ValueField.Pos,
				Message: fmt.Sprintf("relation value_field %q does not exist on resource %q", rel.ValueField.Name, targetRes.Name),
			})
		}
	}
	if rel.LabelField == nil {
		*diags = append(*diags, ast.Diagnostic{
			Pos:     rel.Pos,
			Message: fmt.Sprintf("relation to %q must specify label_field", targetRes.Name),
		})
	} else if _, ok := targetFields[rel.LabelField.Name]; !ok {
		*diags = append(*diags, ast.Diagnostic{
			Pos:     rel.LabelField.Pos,
			Message: fmt.Sprintf("relation label_field %q does not exist on resource %q", rel.LabelField.Name, targetRes.Name),
		})
	}
}

func requireZeroArgs(attr *ast.FieldAttr, diags *ast.Diagnostics) {
	if len(attr.Args) != 0 {
		*diags = append(*diags, ast.Diagnostic{Pos: attr.Pos, Message: fmt.Sprintf("@%s does not accept arguments", attr.Name)})
	}
}

func requireIntArg(attr *ast.FieldAttr, diags *ast.Diagnostics) (int, bool) {
	if len(attr.Args) != 1 || attr.Args[0].IsIdent || attr.Args[0].Lit == nil || attr.Args[0].Lit.Kind != ast.LitInt {
		*diags = append(*diags, ast.Diagnostic{Pos: attr.Pos, Message: fmt.Sprintf("@%s expects 1 integer argument", attr.Name)})
		return 0, false
	}
	return int(attr.Args[0].Lit.Int), true
}

func requireFloatArg(attr *ast.FieldAttr, diags *ast.Diagnostics) (float64, bool) {
	if len(attr.Args) != 1 || attr.Args[0].IsIdent || attr.Args[0].Lit == nil {
		*diags = append(*diags, ast.Diagnostic{Pos: attr.Pos, Message: fmt.Sprintf("@%s expects 1 numeric argument", attr.Name)})
		return 0, false
	}
	lit := attr.Args[0].Lit
	if lit.Kind != ast.LitInt && lit.Kind != ast.LitFloat {
		*diags = append(*diags, ast.Diagnostic{Pos: attr.Pos, Message: fmt.Sprintf("@%s expects 1 numeric argument", attr.Name)})
		return 0, false
	}
	return lit.Float, true
}

func requireStringArg(attr *ast.FieldAttr, diags *ast.Diagnostics) (string, bool) {
	if len(attr.Args) != 1 || attr.Args[0].IsIdent || attr.Args[0].Lit == nil || attr.Args[0].Lit.Kind != ast.LitString {
		*diags = append(*diags, ast.Diagnostic{Pos: attr.Pos, Message: fmt.Sprintf("@%s expects 1 string argument", attr.Name)})
		return "", false
	}
	return attr.Args[0].Lit.Str, true
}
