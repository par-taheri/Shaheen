package codegen

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/par-taheri/shaheen/internal/ast"
	"github.com/par-taheri/shaheen/internal/ir"
)

func emitTypesFile(prog *ir.Program) (string, error) {
	needsJSON := false
	needsRegexp := false
	needsStrconv := false
	needsStrings := false
	needsTime := false
	needsUTF8 := false

	for _, res := range prog.Resources {
		if res.ConcurrencyField != nil && res.ConcurrencyField.BaseGoType != "time.Time" {
			needsStrconv = true
		}
		for _, f := range res.Fields {
			if f.NeedsJSON {
				needsJSON = true
			}
			if f.NeedsTime {
				needsTime = true
			}
			if !f.ReadOnly {
				if f.Required && f.Type == "string" {
					needsStrings = true
				}
				if f.Validation != nil {
					if f.Validation.Pattern != "" {
						needsRegexp = true
					}
					if f.Validation.MinLength != nil || f.Validation.MaxLength != nil {
						needsUTF8 = true
					}
				}
			}
		}
	}

	imports := []string{"context"}
	if needsJSON {
		imports = append(imports, "encoding/json")
	}
	if needsRegexp {
		imports = append(imports, "regexp")
	}
	if needsStrconv {
		imports = append(imports, "strconv")
	}
	if needsStrings {
		imports = append(imports, "strings")
	}
	if needsTime {
		imports = append(imports, "time")
	}
	if needsUTF8 {
		imports = append(imports, "unicode/utf8")
	}
	slices.Sort(imports)
	imports = append(imports, "github.com/par-taheri/shaheen")

	var b strings.Builder
	writeHeader(&b, prog.Package, imports)

	// Pre-compile validation regexes once at package initialization.
	for _, res := range prog.Resources {
		for _, f := range res.Fields {
			if !f.ReadOnly && f.Validation != nil && f.Validation.Pattern != "" {
				fmt.Fprintf(&b, "var re%s%s = regexp.MustCompile(%s)\n", res.GoName, f.GoName, strconv.Quote(f.Validation.Pattern))
			}
		}
	}
	b.WriteByte('\n')

	for _, res := range prog.Resources {
		emitResourceModel(&b, res)
		emitResourceRecord(&b, res)
		emitResourceInputs(&b, res)
		emitResourceHooks(&b, res)
		emitResourceValidation(&b, res)
		emitResourceMutations(&b, res)
		emitResourceOCC(&b, res)
	}

	return b.String(), nil
}

func emitResourceModel(b *strings.Builder, res *ir.Resource) {
	fmt.Fprintf(b, "// %s represents a persisted %s record.\n", res.GoName, res.Name)
	fmt.Fprintf(b, "type %s struct {\n", res.GoName)
	for _, f := range res.Fields {
		fmt.Fprintf(b, "\t%s %s `json:%q`\n", f.GoName, f.ModelGoType, f.Name)
	}
	b.WriteString("}\n\n")
}

func emitResourceRecord(b *strings.Builder, res *ir.Resource) {
	fmt.Fprintf(b, "// %sRecord represents a hydrated %s returned to Simurgh Panel.\n", res.GoName, res.Name)
	fmt.Fprintf(b, "type %sRecord struct {\n", res.GoName)
	fmt.Fprintf(b, "\t%s\n", res.GoName)
	for _, f := range res.Relations {
		dispType := "string"
		if f.Relation.IsMulti {
			dispType = "[]string"
		}
		fmt.Fprintf(b, "\t%s %s `json:%q`\n", f.Relation.DisplayGoName, dispType, f.Relation.DisplayKey+",omitempty")
	}
	b.WriteString("}\n\n")
}

func emitResourceInputs(b *strings.Builder, res *ir.Resource) {
	fmt.Fprintf(b, "// %sCreateInput holds validated fields for creating a %s.\n", res.GoName, res.Name)
	fmt.Fprintf(b, "type %sCreateInput struct {\n", res.GoName)
	for _, f := range res.Fields {
		if f.ReadOnly {
			continue
		}
		fmt.Fprintf(b, "\t%s shaheen.Optional[%s] `json:%q`\n", f.GoName, f.InputValueType, f.Name)
	}
	b.WriteString("}\n\n")

	fmt.Fprintf(b, "// %sUpdateInput holds partial-update fields for updating a %s.\n", res.GoName, res.Name)
	fmt.Fprintf(b, "type %sUpdateInput struct {\n", res.GoName)
	for _, f := range res.Fields {
		if f.ReadOnly {
			continue
		}
		fmt.Fprintf(b, "\t%s shaheen.Optional[%s] `json:%q`\n", f.GoName, f.InputValueType, f.Name)
	}
	b.WriteString("\tConcurrencyToken string `json:\"__concurrency_token,omitempty\"`\n")
	if res.ConcurrencyField != nil && res.ConcurrencyField.ReadOnly {
		fmt.Fprintf(b, "\tOCCFieldValue shaheen.Optional[%s] `json:%q`\n", res.ConcurrencyField.InputValueType, res.ConcurrencyField.Name)
	}
	b.WriteString("}\n\n")
}

func emitResourceHooks(b *strings.Builder, res *ir.Resource) {
	fmt.Fprintf(b, "// %sHooks defines optional lifecycle callbacks for %s mutations.\n", res.GoName, res.Name)
	fmt.Fprintf(b, "type %sHooks struct {\n", res.GoName)
	fmt.Fprintf(b, "\tBeforeCreate func(ctx context.Context, in *%sCreateInput) error\n", res.GoName)
	fmt.Fprintf(b, "\tAfterCreate  func(ctx context.Context, rec %s) error\n", res.GoName)
	fmt.Fprintf(b, "\tBeforeUpdate func(ctx context.Context, id %s, in *%sUpdateInput) error\n", res.PK.BaseGoType, res.GoName)
	fmt.Fprintf(b, "\tAfterUpdate  func(ctx context.Context, rec %s) error\n", res.GoName)
	fmt.Fprintf(b, "\tBeforeDelete func(ctx context.Context, id %s) error\n", res.PK.BaseGoType)
	fmt.Fprintf(b, "\tAfterDelete  func(ctx context.Context, id %s) error\n", res.PK.BaseGoType)
	b.WriteString("}\n\n")
}

func emitResourceValidation(b *strings.Builder, res *ir.Resource) {
	fmt.Fprintf(b, "// Validate checks %s creation rules without reflection.\n", res.Name)
	fmt.Fprintf(b, "func (in *%sCreateInput) Validate() shaheen.FieldErrors {\n", res.GoName)
	b.WriteString("\tvar errs shaheen.FieldErrors\n")
	for _, f := range res.Fields {
		if f.ReadOnly {
			continue
		}
		if f.Required {
			_, hasDef := goDefaultExpr(f)
			if hasDef {
				// Fields with @default(...) satisfy @required via fallback when omitted,
				// but explicit null or blank strings still fail validation.
				fmt.Fprintf(b, "\tif in.%s.Set {\n", f.GoName)
				fmt.Fprintf(b, "\t\tif in.%s.Null {\n", f.GoName)
				fmt.Fprintf(b, "\t\t\terrs.Add(%q, %q)\n", f.Name, fieldErrMessage(f, f.Name+" is required"))
				if f.Type == "string" {
					fmt.Fprintf(b, "\t\t} else if strings.TrimSpace(in.%s.Value) == \"\" {\n", f.GoName)
					fmt.Fprintf(b, "\t\t\terrs.Add(%q, %q)\n", f.Name, fieldErrMessage(f, f.Name+" is required"))
				}
				b.WriteString("\t\t}\n")
				b.WriteString("\t}\n")
			} else {
				fmt.Fprintf(b, "\tif !in.%s.Set || in.%s.Null {\n", f.GoName, f.GoName)
				fmt.Fprintf(b, "\t\terrs.Add(%q, %q)\n", f.Name, fieldErrMessage(f, f.Name+" is required"))
				if f.Type == "string" {
					fmt.Fprintf(b, "\t} else if strings.TrimSpace(in.%s.Value) == \"\" {\n", f.GoName)
					fmt.Fprintf(b, "\t\terrs.Add(%q, %q)\n", f.Name, fieldErrMessage(f, f.Name+" is required"))
				}
				b.WriteString("\t}\n")
			}
		}
		if hasValueConstraints(f) {
			fmt.Fprintf(b, "\tif in.%s.Set && !in.%s.Null {\n", f.GoName, f.GoName)
			emitValueConstraints(b, res, f)
			b.WriteString("\t}\n")
		}
	}
	b.WriteString("\treturn errs\n")
	b.WriteString("}\n\n")

	fmt.Fprintf(b, "// Validate checks %s update rules only for fields present in the payload.\n", res.Name)
	fmt.Fprintf(b, "func (in *%sUpdateInput) Validate() shaheen.FieldErrors {\n", res.GoName)
	b.WriteString("\tvar errs shaheen.FieldErrors\n")
	for _, f := range res.Fields {
		if f.ReadOnly {
			continue
		}
		needNullCheck := !f.Nullable || f.Required
		needConstraints := hasValueConstraints(f) || (f.Required && f.Type == "string")
		if !needNullCheck && !needConstraints {
			continue
		}
		fmt.Fprintf(b, "\tif in.%s.Set {\n", f.GoName)
		fmt.Fprintf(b, "\t\tif in.%s.Null {\n", f.GoName)
		if needNullCheck {
			fmt.Fprintf(b, "\t\t\terrs.Add(%q, %q)\n", f.Name, fieldErrMessage(f, f.Name+" cannot be null"))
		}
		if needConstraints {
			b.WriteString("\t\t} else {\n")
			if f.Required && f.Type == "string" {
				fmt.Fprintf(b, "\t\t\tif strings.TrimSpace(in.%s.Value) == \"\" {\n", f.GoName)
				fmt.Fprintf(b, "\t\t\t\terrs.Add(%q, %q)\n", f.Name, fieldErrMessage(f, f.Name+" is required"))
				b.WriteString("\t\t\t}\n")
			}
			if hasValueConstraints(f) {
				emitValueConstraints(b, res, f)
			}
			b.WriteString("\t\t}\n")
		} else {
			b.WriteString("\t\t}\n")
		}
		b.WriteString("\t}\n")
	}
	b.WriteString("\treturn errs\n")
	b.WriteString("}\n\n")
}

func hasValueConstraints(f *ir.Field) bool {
	if f.Validation != nil {
		v := f.Validation
		if v.MinLength != nil || v.MaxLength != nil || v.Min != nil || v.Max != nil || v.Pattern != "" {
			return true
		}
	}
	if f.Form == "select" && len(f.Options) > 0 && !f.IsSlice {
		return true
	}
	return false
}

func emitValueConstraints(b *strings.Builder, res *ir.Resource, f *ir.Field) {
	v := f.Validation
	if v != nil {
		if v.MinLength != nil && f.Type == "string" {
			fmt.Fprintf(b, "\t\tif utf8.RuneCountInString(in.%s.Value) < %d {\n", f.GoName, *v.MinLength)
			fmt.Fprintf(b, "\t\t\terrs.Add(%q, %q)\n", f.Name, fieldErrMessage(f, fmt.Sprintf("%s must be at least %d characters", f.Name, *v.MinLength)))
			b.WriteString("\t\t}\n")
		}
		if v.MaxLength != nil && f.Type == "string" {
			fmt.Fprintf(b, "\t\tif utf8.RuneCountInString(in.%s.Value) > %d {\n", f.GoName, *v.MaxLength)
			fmt.Fprintf(b, "\t\t\terrs.Add(%q, %q)\n", f.Name, fieldErrMessage(f, fmt.Sprintf("%s must be at most %d characters", f.Name, *v.MaxLength)))
			b.WriteString("\t\t}\n")
		}
		if v.Min != nil && f.Type == "number" {
			fmt.Fprintf(b, "\t\tif float64(in.%s.Value) < %s {\n", f.GoName, strconv.FormatFloat(*v.Min, 'g', -1, 64))
			fmt.Fprintf(b, "\t\t\terrs.Add(%q, %q)\n", f.Name, fieldErrMessage(f, fmt.Sprintf("%s must be >= %s", f.Name, strconv.FormatFloat(*v.Min, 'g', -1, 64))))
			b.WriteString("\t\t}\n")
		}
		if v.Max != nil && f.Type == "number" {
			fmt.Fprintf(b, "\t\tif float64(in.%s.Value) > %s {\n", f.GoName, strconv.FormatFloat(*v.Max, 'g', -1, 64))
			fmt.Fprintf(b, "\t\t\terrs.Add(%q, %q)\n", f.Name, fieldErrMessage(f, fmt.Sprintf("%s must be <= %s", f.Name, strconv.FormatFloat(*v.Max, 'g', -1, 64))))
			b.WriteString("\t\t}\n")
		}
		if v.Pattern != "" && f.Type == "string" {
			fmt.Fprintf(b, "\t\tif !re%s%s.MatchString(in.%s.Value) {\n", res.GoName, f.GoName, f.GoName)
			fmt.Fprintf(b, "\t\t\terrs.Add(%q, %q)\n", f.Name, fieldErrMessage(f, f.Name+" format is invalid"))
			b.WriteString("\t\t}\n")
		}
	}

	if f.Form == "select" && len(f.Options) > 0 && !f.IsSlice {
		var cases []string
		for _, opt := range f.Options {
			if lit, ok := goLiteralForType(opt.Value, f.BaseGoType); ok {
				cases = append(cases, lit)
			}
		}
		if len(cases) > 0 {
			fmt.Fprintf(b, "\t\tswitch in.%s.Value {\n", f.GoName)
			fmt.Fprintf(b, "\t\tcase %s:\n", strings.Join(cases, ", "))
			b.WriteString("\t\tdefault:\n")
			fmt.Fprintf(b, "\t\t\terrs.Add(%q, %q)\n", f.Name, fieldErrMessage(f, f.Name+" has an invalid option"))
			b.WriteString("\t\t}\n")
		}
	}
}

func emitResourceMutations(b *strings.Builder, res *ir.Resource) {
	fmt.Fprintf(b, "// ToModel converts %sCreateInput into a %s applying schema defaults.\n", res.GoName, res.GoName)
	fmt.Fprintf(b, "func (in *%sCreateInput) ToModel() %s {\n", res.GoName, res.GoName)
	fmt.Fprintf(b, "\tvar out %s\n", res.GoName)
	for _, f := range res.Fields {
		if f.ReadOnly {
			continue
		}
		fmt.Fprintf(b, "\tif in.%s.Set {\n", f.GoName)
		fmt.Fprintf(b, "\t\tif !in.%s.Null {\n", f.GoName)
		if f.Nullable && !f.IsSlice && f.BaseGoType != "json.RawMessage" {
			fmt.Fprintf(b, "\t\t\tv := in.%s.Value\n", f.GoName)
			fmt.Fprintf(b, "\t\t\tout.%s = &v\n", f.GoName)
		} else {
			fmt.Fprintf(b, "\t\t\tout.%s = in.%s.Value\n", f.GoName, f.GoName)
		}
		b.WriteString("\t\t}\n")
		if defExpr, ok := goDefaultExpr(f); ok {
			b.WriteString("\t} else {\n")
			fmt.Fprintf(b, "\t\t%s\n", defExpr)
		}
		b.WriteString("\t}\n")
	}
	b.WriteString("\treturn out\n")
	b.WriteString("}\n\n")

	fmt.Fprintf(b, "// ApplyTo merges explicitly set fields from %sUpdateInput onto dst.\n", res.GoName)
	fmt.Fprintf(b, "func (in *%sUpdateInput) ApplyTo(dst *%s) {\n", res.GoName, res.GoName)
	for _, f := range res.Fields {
		if f.ReadOnly {
			continue
		}
		fmt.Fprintf(b, "\tif in.%s.Set {\n", f.GoName)
		fmt.Fprintf(b, "\t\tif in.%s.Null {\n", f.GoName)
		if f.Nullable || f.IsSlice || f.BaseGoType == "json.RawMessage" {
			fmt.Fprintf(b, "\t\t\tdst.%s = nil\n", f.GoName)
		} else {
			fmt.Fprintf(b, "\t\t\tvar zero %s\n", f.ModelGoType)
			fmt.Fprintf(b, "\t\t\tdst.%s = zero\n", f.GoName)
		}
		b.WriteString("\t\t} else {\n")
		if f.Nullable && !f.IsSlice && f.BaseGoType != "json.RawMessage" {
			fmt.Fprintf(b, "\t\t\tv := in.%s.Value\n", f.GoName)
			fmt.Fprintf(b, "\t\t\tdst.%s = &v\n", f.GoName)
		} else {
			fmt.Fprintf(b, "\t\t\tdst.%s = in.%s.Value\n", f.GoName, f.GoName)
		}
		b.WriteString("\t\t}\n")
		b.WriteString("\t}\n")
	}
	b.WriteString("}\n\n")
}

func emitResourceOCC(b *strings.Builder, res *ir.Resource) {
	if res.ConcurrencyField == nil {
		return
	}
	cf := res.ConcurrencyField

	fmt.Fprintf(b, "// ConcurrencyValue returns the client concurrency token from the update body.\n")
	fmt.Fprintf(b, "func (in *%sUpdateInput) ConcurrencyValue() string {\n", res.GoName)
	if cf.ReadOnly {
		b.WriteString("\tif in.OCCFieldValue.Set && !in.OCCFieldValue.Null {\n")
		b.WriteString("\t\treturn " + formatScalarExpr(cf.BaseGoType, "in.OCCFieldValue.Value") + "\n")
		b.WriteString("\t}\n")
	} else {
		fmt.Fprintf(b, "\tif in.%s.Set && !in.%s.Null {\n", cf.GoName, cf.GoName)
		b.WriteString("\t\treturn " + formatScalarExpr(cf.BaseGoType, "in."+cf.GoName+".Value") + "\n")
		b.WriteString("\t}\n")
	}
	b.WriteString("\treturn in.ConcurrencyToken\n")
	b.WriteString("}\n\n")

	fmt.Fprintf(b, "// Format%sOCC formats %s's concurrency_field for If-Match comparison.\n", res.GoName, res.Name)
	fmt.Fprintf(b, "func Format%sOCC(rec %s) string {\n", res.GoName, res.GoName)
	if cf.Nullable && !cf.IsSlice && cf.BaseGoType != "json.RawMessage" {
		fmt.Fprintf(b, "\tif rec.%s == nil {\n\t\treturn \"\"\n\t}\n", cf.GoName)
		b.WriteString("\treturn " + formatScalarExpr(cf.BaseGoType, "*rec."+cf.GoName) + "\n")
	} else {
		b.WriteString("\treturn " + formatScalarExpr(cf.BaseGoType, "rec."+cf.GoName) + "\n")
	}
	b.WriteString("}\n\n")
}

func formatScalarExpr(baseGoType, expr string) string {
	switch baseGoType {
	case "time.Time":
		return fmt.Sprintf("func() string { if %s.IsZero() { return \"\" }; return %s.UTC().Format(time.RFC3339Nano) }()", expr, expr)
	case "int64":
		return fmt.Sprintf("strconv.FormatInt(%s, 10)", expr)
	case "int":
		return fmt.Sprintf("strconv.Itoa(%s)", expr)
	case "uint64":
		return fmt.Sprintf("strconv.FormatUint(%s, 10)", expr)
	case "float64":
		return fmt.Sprintf("strconv.FormatFloat(%s, 'g', -1, 64)", expr)
	case "bool":
		return fmt.Sprintf("strconv.FormatBool(%s)", expr)
	default:
		return expr
	}
}

func fieldErrMessage(f *ir.Field, fallback string) string {
	if f.Validation != nil && f.Validation.CustomMessage != nil {
		if msg := f.Validation.CustomMessage.PlainOrEnglish(); msg != "" {
			return msg
		}
	}
	return fallback
}

func goLiteralForType(val any, goType string) (string, bool) {
	switch goType {
	case "string":
		if s, ok := val.(string); ok {
			return strconv.Quote(s), true
		}
	case "int64", "int", "uint64":
		if n, ok := val.(int64); ok {
			return strconv.FormatInt(n, 10), true
		}
	case "float64":
		switch v := val.(type) {
		case float64:
			return strconv.FormatFloat(v, 'g', -1, 64), true
		case int64:
			return strconv.FormatInt(v, 10), true
		}
	case "bool":
		if b, ok := val.(bool); ok {
			return strconv.FormatBool(b), true
		}
	}
	return "", false
}

func goDefaultExpr(f *ir.Field) (string, bool) {
	if f.Default == nil || f.Default.Kind == ast.LitNull {
		return "", false
	}
	var litExpr string
	switch f.Default.Kind {
	case ast.LitString:
		if f.BaseGoType != "string" {
			return "", false
		}
		litExpr = strconv.Quote(f.Default.Str)
	case ast.LitInt:
		if f.BaseGoType != "int64" && f.BaseGoType != "int" && f.BaseGoType != "uint64" && f.BaseGoType != "float64" {
			return "", false
		}
		litExpr = strconv.FormatInt(f.Default.Int, 10)
	case ast.LitFloat:
		if f.BaseGoType != "float64" {
			return "", false
		}
		litExpr = strconv.FormatFloat(f.Default.Float, 'g', -1, 64)
	case ast.LitBool:
		if f.BaseGoType != "bool" {
			return "", false
		}
		litExpr = strconv.FormatBool(f.Default.Bool)
	default:
		return "", false
	}

	if f.Nullable && !f.IsSlice && f.BaseGoType != "json.RawMessage" {
		return fmt.Sprintf("v := %s(%s); out.%s = &v", f.BaseGoType, litExpr, f.GoName), true
	}
	return fmt.Sprintf("out.%s = %s", f.GoName, litExpr), true
}
