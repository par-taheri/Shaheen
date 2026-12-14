package ir

import (
	"fmt"
	"slices"
	"strings"

	"github.com/par-taheri/shaheen/internal/ast"
)

// Build lowers a validated *ast.Schema into a normalized *Program, resolving
// Simurgh defaults, Go types, deduplicated relation lookups, and SchemaJSON.
func Build(schema *ast.Schema, sqlOverride string) (*Program, error) {
	if schema == nil {
		return nil, fmt.Errorf("cannot build IR from nil schema")
	}

	prog := &Program{
		Package:             "admin",
		APIPrefix:           "/api/admin",
		ValidationSchemaURL: "/schemas/simurgh-protocol-1.6.0.json",
		SQLDialect:          "none",
	}

	var sysBlk *ast.SystemBlock
	var resBlks []*ast.ResourceBlock

	for _, f := range schema.Files {
		if f.Schema != nil {
			if f.Schema.Package != "" {
				prog.Package = f.Schema.Package
			}
			if f.Schema.APIPrefix != "" {
				prog.APIPrefix = strings.TrimRight(f.Schema.APIPrefix, "/")
				if prog.APIPrefix == "" {
					prog.APIPrefix = "/api/admin"
				}
			}
			if f.Schema.ValidationSchemaURL != "" {
				prog.ValidationSchemaURL = f.Schema.ValidationSchemaURL
			}
			if f.Schema.SQL != "" {
				prog.SQLDialect = f.Schema.SQL
			}
		}
		if f.System != nil {
			sysBlk = f.System
		}
		resBlks = append(resBlks, f.Resources...)
	}

	if sqlOverride != "" {
		prog.SQLDialect = sqlOverride
	}

	prog.System = lowerSystem(sysBlk, prog.APIPrefix)

	resByName := make(map[string]*Resource, len(resBlks))
	for _, rb := range resBlks {
		res := lowerResource(rb, prog.APIPrefix)
		prog.Resources = append(prog.Resources, res)
		resByName[res.Name] = res
	}

	// Second pass: resolve cross-resource relations, Go types, and deduplicated lookup methods.
	lookupSeen := make(map[*Resource]map[string]LookupSpec, len(prog.Resources))
	for _, res := range prog.Resources {
		for _, f := range res.Fields {
			if f.Relation == nil {
				resolveNonRelationGoType(f)
				continue
			}
			rel := f.Relation
			target := resByName[rel.TargetName]
			if target == nil {
				return nil, fmt.Errorf("unresolved relation target resource %q on %s.%s", rel.TargetName, res.Name, f.Name)
			}
			rel.TargetResource = target
			if rel.FetchEndpoint == "" {
				rel.FetchEndpoint = target.APIPath
			}
			if rel.ValueFieldName == "" && target.PK != nil {
				rel.ValueFieldName = target.PK.Name
			}
			rel.ValueField = target.FieldsByName[rel.ValueFieldName]
			rel.LabelField = target.FieldsByName[rel.LabelFieldName]
			if rel.ValueField == nil || rel.LabelField == nil {
				return nil, fmt.Errorf("unresolved relation fields on %s.%s", res.Name, f.Name)
			}

			// Ensure target value field Go type is resolved before computing relation field type.
			resolveNonRelationGoType(rel.ValueField)
			rel.IsMulti = rel.Cardinality == "many_to_many" || rel.Cardinality == "one_to_many"
			resolveRelationGoType(f, rel)

			methodName := "Lookup" + rel.LabelField.GoName + "By" + rel.ValueField.GoName
			rel.LookupMethodName = methodName

			if lookupSeen[target] == nil {
				lookupSeen[target] = make(map[string]LookupSpec)
			}
			if _, exists := lookupSeen[target][methodName]; !exists {
				lookupSeen[target][methodName] = LookupSpec{
					MethodName: methodName,
					ValueField: rel.ValueField,
					LabelField: rel.LabelField,
				}
			}
		}
	}

	for _, res := range prog.Resources {
		seen := lookupSeen[res]
		if len(seen) == 0 {
			continue
		}
		specs := make([]LookupSpec, 0, len(seen))
		for _, spec := range seen {
			specs = append(specs, spec)
		}
		slices.SortFunc(specs, func(a, b LookupSpec) int {
			return strings.Compare(a.MethodName, b.MethodName)
		})
		res.ReferencedLookups = specs
	}

	manifest, err := renderManifestJSON(prog)
	if err != nil {
		return nil, err
	}
	prog.SchemaJSON = manifest
	return prog, nil
}

func lowerSystem(sys *ast.SystemBlock, apiPrefix string) *SystemMeta {
	out := &SystemMeta{
		Title:            &Localized{Plain: "Simurgh Panel"},
		LogoURL:          "/simurgh-logo.svg",
		DefaultLocale:    "en",
		SupportedLocales: []string{"en", "fa"},
		Direction:        "ltr",
		Endpoints: &SystemEndpoint{
			Upload: apiPrefix + "/uploads",
		},
	}
	if sys == nil {
		return out
	}

	if sys.Title != nil {
		out.Title = lowerLocalized(sys.Title)
	}
	if sys.Subtitle != nil {
		out.Subtitle = lowerLocalized(sys.Subtitle)
	}
	if sys.Description != nil {
		out.Description = lowerLocalized(sys.Description)
	}
	if sys.LogoURL != "" {
		out.LogoURL = sys.LogoURL
	}
	if sys.DefaultLocale != "" {
		out.DefaultLocale = sys.DefaultLocale
	}
	if len(sys.SupportedLocales) > 0 {
		out.SupportedLocales = slices.Clone(sys.SupportedLocales)
	}
	if sys.Direction != "" {
		out.Direction = sys.Direction
	}
	if sys.Endpoints != nil && sys.Endpoints.Upload != "" {
		out.Endpoints = &SystemEndpoint{Upload: sys.Endpoints.Upload}
	}
	if sys.Auth != nil {
		strategy := sys.Auth.Strategy
		if strategy == "" {
			strategy = "session"
		}
		auth := &AuthMeta{
			Strategy:            strategy,
			LoginURL:            sys.Auth.LoginURL,
			MeURL:               sys.Auth.MeURL,
			LogoutURL:           sys.Auth.LogoutURL,
			SSORedirectURL:      sys.Auth.SSORedirectURL,
			ShowDemoCredentials: sys.Auth.ShowDemoCredentials,
			Title:               lowerLocalized(sys.Auth.Title),
			Subtitle:            lowerLocalized(sys.Auth.Subtitle),
			Description:         lowerLocalized(sys.Auth.Description),
		}
		for _, lf := range sys.Auth.LoginFields {
			req := false
			if lf.Required != nil {
				req = *lf.Required
			}
			typ := lf.Type
			if typ == "" {
				typ = "text"
			}
			lbl := lowerLocalized(lf.Label)
			if lbl == nil {
				lbl = &Localized{Plain: TitleCase(lf.Name)}
			}
			auth.LoginFields = append(auth.LoginFields, &LoginField{
				Name:        lf.Name,
				Label:       lbl,
				Placeholder: lowerLocalized(lf.Placeholder),
				Type:        typ,
				Required:    req,
			})
		}
		out.Auth = auth
	}
	for _, fn := range sys.Fonts {
		lbl := lowerLocalized(fn.Label)
		if lbl == nil {
			lbl = &Localized{Plain: fn.Name}
		}
		out.CustomFonts = append(out.CustomFonts, &FontMeta{
			Name:   fn.Name,
			URL:    fn.URL,
			Format: fn.Format,
			Label:  lbl,
		})
	}
	for _, fs := range sys.FontSizes {
		lbl := lowerLocalized(fs.Label)
		if lbl == nil {
			lbl = &Localized{Plain: fs.Size}
		}
		out.CustomFontSizes = append(out.CustomFontSizes, &FontSizeMeta{
			Size:  fs.Size,
			Label: lbl,
		})
	}

	return out
}

func lowerResource(rb *ast.ResourceBlock, apiPrefix string) *Resource {
	plural := rb.Plural
	if plural == "" {
		plural = rb.Name + "s"
	}
	table := rb.Table
	if table == "" {
		table = plural
	}
	apiPath := rb.APIPath
	if apiPath == "" {
		apiPath = apiPrefix + "/" + plural
	}
	icon := rb.Icon
	if icon == "" {
		icon = "Database"
	}
	title := lowerLocalized(rb.Title)
	if title == nil {
		title = &Localized{Plain: TitleCase(plural)}
	}
	displayInSidebar := true
	if rb.DisplayInSidebar != nil {
		displayInSidebar = *rb.DisplayInSidebar
	}
	perPage := 15
	if rb.PerPage != nil {
		perPage = *rb.PerPage
	}

	perms := PermissionsConfig{
		CanView:   true,
		CanInsert: true,
		CanEdit:   true,
		CanDelete: true,
		CanExport: true,
	}
	if rb.Permissions != nil {
		if rb.Permissions.View != nil {
			perms.CanView = *rb.Permissions.View
		}
		if rb.Permissions.Insert != nil {
			perms.CanInsert = *rb.Permissions.Insert
		}
		if rb.Permissions.Edit != nil {
			perms.CanEdit = *rb.Permissions.Edit
		}
		if rb.Permissions.Delete != nil {
			perms.CanDelete = *rb.Permissions.Delete
		}
		if rb.Permissions.Export != nil {
			perms.CanExport = *rb.Permissions.Export
		}
	}

	res := &Resource{
		Name:             rb.Name,
		GoName:           ToPascalCase(rb.Name),
		Plural:           plural,
		Table:            table,
		APIPath:          apiPath,
		Title:            title,
		Icon:             icon,
		Group:            lowerLocalized(rb.Group),
		Order:            rb.Order,
		DisplayInSidebar: displayInSidebar,
		DefaultSort:      rb.DefaultSort,
		PerPage:          perPage,
		Permissions:      perms,
		FieldsByName:     make(map[string]*Field, len(rb.Fields)),
	}

	for _, ref := range rb.Searchable {
		res.Searchable = append(res.Searchable, ref.Name)
	}
	for _, ref := range rb.Sortable {
		res.Sortable = append(res.Sortable, ref.Name)
	}
	for _, ref := range rb.Filterable {
		res.Filterable = append(res.Filterable, ref.Name)
	}

	for _, fb := range rb.Fields {
		f := lowerField(fb)
		res.Fields = append(res.Fields, f)
		res.FieldsByName[f.Name] = f
		if f.PrimaryKey {
			res.PK = f
		}
		if f.Relation != nil {
			res.Relations = append(res.Relations, f)
		}
	}

	if res.DefaultSort == "" && res.PK != nil {
		res.DefaultSort = res.PK.Name
	}
	if rb.Concurrency != nil {
		res.ConcurrencyField = res.FieldsByName[rb.Concurrency.Name]
	}
	if rb.Audit != nil {
		if rb.Audit.CreatedBy != nil {
			res.Audit.CreatedBy = res.FieldsByName[rb.Audit.CreatedBy.Name]
		}
		if rb.Audit.UpdatedBy != nil {
			res.Audit.UpdatedBy = res.FieldsByName[rb.Audit.UpdatedBy.Name]
		}
		if rb.Audit.CreatedAt != nil {
			res.Audit.CreatedAt = res.FieldsByName[rb.Audit.CreatedAt.Name]
		}
		if rb.Audit.UpdatedAt != nil {
			res.Audit.UpdatedAt = res.FieldsByName[rb.Audit.UpdatedAt.Name]
		}
	}

	return res
}

func lowerField(fb *ast.FieldDecl) *Field {
	f := &Field{
		Name:           fb.Name,
		GoName:         ToPascalCase(fb.Name),
		Column:         fb.Column,
		Type:           fb.Type,
		Form:           fb.Form,
		Display:        fb.Display,
		Calendar:       fb.Calendar,
		Label:          lowerLocalized(fb.Label),
		ColWidth:       fb.ColWidth,
		Order:          fb.Order,
		Rows:           fb.Rows,
		Default:        fb.Default,
		ExplicitGoType: fb.GoType,
	}
	if f.Column == "" {
		f.Column = f.Name
	}
	if f.Label == nil {
		f.Label = &Localized{Plain: TitleCase(f.Name)}
	}

	var val Validation
	hasVal := false

	for _, attr := range fb.Attrs {
		switch attr.Name {
		case "pk":
			f.PrimaryKey = true
		case "required":
			f.Required = true
		case "readonly":
			f.ReadOnly = true
		case "nullable":
			f.Nullable = true
		case "unique":
			f.Unique = true
			val.Unique = true
			hasVal = true
		case "accordion":
			f.Accordion = true
		case "hide":
			for _, arg := range attr.Args {
				switch arg.Ident {
				case "table":
					f.HiddenInTable = true
				case "form":
					f.HiddenInForm = true
				case "all":
					f.HiddenInTable = true
					f.HiddenInForm = true
				}
			}
		case "min_len":
			v := int(attr.Args[0].Lit.Int)
			val.MinLength = &v
			hasVal = true
		case "max_len":
			v := int(attr.Args[0].Lit.Int)
			val.MaxLength = &v
			hasVal = true
		case "min":
			v := attr.Args[0].Lit.Float
			val.Min = &v
			hasVal = true
		case "max":
			v := attr.Args[0].Lit.Float
			val.Max = &v
			hasVal = true
		case "pattern":
			val.Pattern = attr.Args[0].Lit.Str
			hasVal = true
		case "default":
			f.Default = attr.Args[0].Lit
		case "column":
			f.Column = attr.Args[0].Lit.Str
		case "go_type":
			f.ExplicitGoType = attr.Args[0].Lit.Str
		}
	}

	if fb.Validate != nil {
		hasVal = true
		if fb.Validate.MinLength != nil {
			val.MinLength = fb.Validate.MinLength
		}
		if fb.Validate.MaxLength != nil {
			val.MaxLength = fb.Validate.MaxLength
		}
		if fb.Validate.Min != nil {
			val.Min = fb.Validate.Min
		}
		if fb.Validate.Max != nil {
			val.Max = fb.Validate.Max
		}
		if fb.Validate.Pattern != "" {
			val.Pattern = fb.Validate.Pattern
		}
		if fb.Validate.Unique != nil {
			val.Unique = *fb.Validate.Unique
			f.Unique = *fb.Validate.Unique
		}
		if fb.Validate.MinDate != "" {
			val.MinDate = fb.Validate.MinDate
		}
		if fb.Validate.MaxDate != nil {
			val.MaxDate = fb.Validate.MaxDate
			val.HasMaxDate = true
		} else if fb.Validate.MaxDateNull {
			val.HasMaxDate = true
		}
		if fb.Validate.Message != nil {
			val.CustomMessage = lowerLocalized(fb.Validate.Message)
		}
	}
	if hasVal {
		f.Validation = &val
	}

	for _, opt := range fb.Options {
		f.Options = append(f.Options, &OptionItem{
			Label: lowerLocalized(&opt.Label),
			Value: literalValue(&opt.Value),
			Color: opt.Color,
		})
	}

	if fb.Upload != nil {
		maxMB := 0.0
		if fb.Upload.MaxSizeMB != nil {
			maxMB = *fb.Upload.MaxSizeMB
		}
		f.Upload = &Upload{
			AllowedExtensions: slices.Clone(fb.Upload.Extensions),
			MaxSizeMB:         maxMB,
		}
	}

	if fb.Relation != nil {
		card := fb.Relation.Cardinality
		if card == "" {
			card = "many_to_one"
		}
		displayKey := fb.Relation.DisplayKey
		if displayKey == "" {
			displayKey = f.Name + "_display"
		}
		valField := ""
		if fb.Relation.ValueField != nil {
			valField = fb.Relation.ValueField.Name
		}
		lblField := ""
		if fb.Relation.LabelField != nil {
			lblField = fb.Relation.LabelField.Name
		}
		f.Relation = &Relation{
			TargetName:     fb.Relation.Resource.Name,
			Cardinality:    card,
			ValueFieldName: valField,
			LabelFieldName: lblField,
			DisplayKey:     displayKey,
			DisplayGoName:  ToPascalCase(displayKey),
			FetchEndpoint:  fb.Relation.FetchEndpoint,
			SearchParam:    fb.Relation.SearchParam,
			DebounceMS:     fb.Relation.DebounceMS,
			PerPage:        fb.Relation.PerPage,
		}
	}

	if f.Form == "" {
		f.Form = defaultFormType(f)
	}

	if fb.DependsOn != nil {
		f.DependsOn = lowerDependsOn(fb.DependsOn)
	}

	return f
}

func defaultFormType(f *Field) string {
	switch f.Type {
	case "string":
		return "text"
	case "number":
		return "number"
	case "boolean":
		return "switch"
	case "date":
		return "date"
	case "datetime":
		return "datetime"
	case "file":
		return "file"
	case "json":
		return "json_editor"
	case "array":
		return "multiselect"
	case "relation":
		if f.Relation != nil && (f.Relation.Cardinality == "many_to_many" || f.Relation.Cardinality == "one_to_many") {
			return "multiselect"
		}
		return "relation_select"
	default:
		return "text"
	}
}

func resolveNonRelationGoType(f *Field) {
	if f.BaseGoType != "" {
		return
	}
	base := "string"
	switch f.Type {
	case "string":
		base = "string"
	case "number":
		base = "int64"
	case "boolean":
		base = "bool"
	case "date", "datetime":
		base = "time.Time"
		f.NeedsTime = true
	case "file":
		if f.Form == "image_multi" {
			base = "[]string"
			f.ElemGoType = "string"
			f.IsSlice = true
		} else {
			base = "string"
		}
	case "json":
		base = "json.RawMessage"
		f.NeedsJSON = true
	case "array":
		base = "[]string"
		f.ElemGoType = "string"
		f.IsSlice = true
	}

	if f.ExplicitGoType != "" && !f.IsSlice {
		base = f.ExplicitGoType
	}
	if f.ElemGoType == "" {
		f.ElemGoType = base
	}
	f.BaseGoType = base
	f.InputValueType = base
	if f.Nullable && !f.IsSlice && base != "json.RawMessage" {
		f.ModelGoType = "*" + base
	} else {
		f.ModelGoType = base
	}
	f.IsAutoPK = f.PrimaryKey && f.ReadOnly && (base == "int64" || base == "int" || base == "uint64")
}

func resolveRelationGoType(f *Field, rel *Relation) {
	valType := rel.ValueField.BaseGoType
	if f.ExplicitGoType != "" && !rel.IsMulti {
		valType = f.ExplicitGoType
	}
	f.ElemGoType = valType
	if rel.IsMulti {
		f.IsSlice = true
		f.BaseGoType = "[]" + valType
		f.ModelGoType = f.BaseGoType
		f.InputValueType = f.BaseGoType
	} else {
		f.BaseGoType = valType
		f.InputValueType = valType
		if f.Nullable {
			f.ModelGoType = "*" + valType
		} else {
			f.ModelGoType = valType
		}
	}
}

func lowerLocalized(loc *ast.LocalizedStr) *Localized {
	if loc == nil {
		return nil
	}
	if !loc.IsMap {
		return &Localized{
			IsMap: false,
			Plain: loc.Plain,
		}
	}
	copied := make(map[string]string, len(loc.Locales))
	for k, v := range loc.Locales {
		copied[k] = v
	}
	return &Localized{
		IsMap:       true,
		Locales:     copied,
		LocaleOrder: slices.Clone(loc.LocaleOrder),
	}
}

func lowerDependsOn(expr ast.CondExpr) *DependsOn {
	switch node := expr.(type) {
	case *ast.CondAtom:
		val := atomValue(node)
		d := &DependsOn{
			Field: node.Field.Name,
			Value: val,
		}
		if node.Op != "==" {
			d.Logic = "AND"
			d.Conditions = []DependsOnItem{{
				Field:    node.Field.Name,
				Operator: node.Op,
				Value:    val,
			}}
		}
		return d
	case *ast.CondBinary:
		var atoms []*ast.CondAtom
		collectCondAtoms(node, &atoms)
		if len(atoms) == 0 {
			return nil
		}
		items := make([]DependsOnItem, 0, len(atoms))
		for _, a := range atoms {
			items = append(items, DependsOnItem{
				Field:    a.Field.Name,
				Operator: a.Op,
				Value:    atomValue(a),
			})
		}
		return &DependsOn{
			Field:      atoms[0].Field.Name,
			Value:      atomValue(atoms[0]),
			Logic:      node.Op,
			Conditions: items,
		}
	default:
		return nil
	}
}

func collectCondAtoms(expr ast.CondExpr, out *[]*ast.CondAtom) {
	switch node := expr.(type) {
	case *ast.CondAtom:
		*out = append(*out, node)
	case *ast.CondBinary:
		collectCondAtoms(node.Left, out)
		collectCondAtoms(node.Right, out)
	}
}

func atomValue(a *ast.CondAtom) any {
	if len(a.Values) > 0 {
		out := make([]any, len(a.Values))
		for i := range a.Values {
			out[i] = literalValue(&a.Values[i])
		}
		return out
	}
	return literalValue(a.Value)
}

func literalValue(lit *ast.Literal) any {
	if lit == nil {
		return nil
	}
	switch lit.Kind {
	case ast.LitString:
		return lit.Str
	case ast.LitInt:
		return lit.Int
	case ast.LitFloat:
		return lit.Float
	case ast.LitBool:
		return lit.Bool
	default:
		return nil
	}
}
