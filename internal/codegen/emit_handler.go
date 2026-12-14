package codegen

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/par-taheri/shaheen/internal/ir"
)

func emitHandlerFile(prog *ir.Program) (string, error) {
	needsStrconv := false
	needsTime := false

	for _, res := range prog.Resources {
		if res.PK != nil && (res.Permissions.CanView || res.Permissions.CanEdit || res.Permissions.CanDelete) {
			switch res.PK.BaseGoType {
			case "int64", "int", "uint64", "float64":
				needsStrconv = true
			}
		}
		if (res.Permissions.CanInsert && (res.Audit.CreatedAt != nil || res.Audit.UpdatedAt != nil)) ||
			(res.Permissions.CanEdit && res.Audit.UpdatedAt != nil) {
			needsTime = true
		}
		if res.Permissions.CanInsert && res.Audit.CreatedBy != nil &&
			(res.Audit.CreatedBy.BaseGoType == "int64" || res.Audit.CreatedBy.BaseGoType == "int" || res.Audit.CreatedBy.BaseGoType == "uint64") {
			needsStrconv = true
		}
		if (res.Permissions.CanInsert || res.Permissions.CanEdit) && res.Audit.UpdatedBy != nil &&
			(res.Audit.UpdatedBy.BaseGoType == "int64" || res.Audit.UpdatedBy.BaseGoType == "int" || res.Audit.UpdatedBy.BaseGoType == "uint64") {
			needsStrconv = true
		}
	}

	imports := []string{"context", "net/http"}
	if needsStrconv {
		imports = append(imports, "strconv")
	}
	if needsTime {
		imports = append(imports, "time")
	}
	slices.Sort(imports)
	imports = append(imports, "github.com/par-taheri/shaheen")

	var b strings.Builder
	writeHeader(&b, prog.Package, imports)

	b.WriteString("type handlerConfig struct {\n")
	b.WriteString("\tactorExtractor shaheen.ActorExtractor\n")
	b.WriteString("\tuploadHandler  shaheen.UploadHandler\n")
	b.WriteString("\tmaxPerPage     int\n")
	b.WriteString("\tschemaEndpoint bool\n")
	for _, res := range prog.Resources {
		fmt.Fprintf(&b, "\thooks%s %sHooks\n", res.GoName, res.GoName)
	}
	b.WriteString("}\n\n")

	b.WriteString("// HandlerOption configures NewHandler.\n")
	b.WriteString("type HandlerOption func(*handlerConfig)\n\n")

	b.WriteString("// WithActorExtractor configures request-to-Actor extraction for audit fields and hooks.\n")
	b.WriteString("func WithActorExtractor(fn shaheen.ActorExtractor) HandlerOption {\n")
	b.WriteString("\treturn func(c *handlerConfig) { c.actorExtractor = fn }\n")
	b.WriteString("}\n\n")

	b.WriteString("// WithUploadHandler configures the multipart upload endpoint.\n")
	b.WriteString("func WithUploadHandler(h shaheen.UploadHandler) HandlerOption {\n")
	b.WriteString("\treturn func(c *handlerConfig) { c.uploadHandler = h }\n")
	b.WriteString("}\n\n")

	b.WriteString("// WithMaxPerPage overrides the maximum page size accepted by list endpoints (default 100).\n")
	b.WriteString("func WithMaxPerPage(n int) HandlerOption {\n")
	b.WriteString("\treturn func(c *handlerConfig) {\n\t\tif n > 0 {\n\t\t\tc.maxPerPage = n\n\t\t}\n\t}\n")
	b.WriteString("}\n\n")

	b.WriteString("// WithSchemaEndpoint toggles the GET schema manifest route.\n")
	b.WriteString("func WithSchemaEndpoint(enabled bool) HandlerOption {\n")
	b.WriteString("\treturn func(c *handlerConfig) { c.schemaEndpoint = enabled }\n")
	b.WriteString("}\n\n")

	for _, res := range prog.Resources {
		fmt.Fprintf(&b, "// With%sHooks registers lifecycle hooks for %s.\n", res.GoName, res.Name)
		fmt.Fprintf(&b, "func With%sHooks(h %sHooks) HandlerOption {\n", res.GoName, res.GoName)
		fmt.Fprintf(&b, "\treturn func(c *handlerConfig) { c.hooks%s = h }\n", res.GoName)
		b.WriteString("}\n\n")
	}

	b.WriteString("type server struct {\n")
	b.WriteString("\tstores Stores\n")
	b.WriteString("\tcfg    handlerConfig\n")
	b.WriteString("}\n\n")

	b.WriteString("// NewHandler returns a universal stdlib net/http http.Handler implementing\n")
	b.WriteString("// Simurgh Protocol v1.6.0 endpoints for all compiled .heen resources.\n")
	b.WriteString("func NewHandler(stores Stores, opts ...HandlerOption) http.Handler {\n")
	b.WriteString("\tcfg := handlerConfig{\n\t\tmaxPerPage:     100,\n\t\tschemaEndpoint: true,\n\t}\n")
	b.WriteString("\tfor _, opt := range opts {\n\t\tif opt != nil {\n\t\t\topt(&cfg)\n\t\t}\n\t}\n")
	b.WriteString("\ts := &server{stores: stores, cfg: cfg}\n")
	b.WriteString("\tmux := http.NewServeMux()\n")

	schemaPath := prog.APIPrefix + "/schema"
	fmt.Fprintf(&b, "\tif cfg.schemaEndpoint {\n")
	fmt.Fprintf(&b, "\t\tmux.HandleFunc(\"GET %s\", s.handleSchema)\n", schemaPath)
	b.WriteString("\t}\n")

	if prog.System != nil && prog.System.Endpoints != nil && prog.System.Endpoints.Upload != "" {
		fmt.Fprintf(&b, "\tmux.HandleFunc(\"POST %s\", s.handleUpload)\n", prog.System.Endpoints.Upload)
	}

	for _, res := range prog.Resources {
		fmt.Fprintf(&b, "\tmux.HandleFunc(\"GET %s\", s.handleList%s)\n", res.APIPath, res.GoName)
		fmt.Fprintf(&b, "\tmux.HandleFunc(\"POST %s\", s.handleCreate%s)\n", res.APIPath, res.GoName)
		fmt.Fprintf(&b, "\tmux.HandleFunc(\"GET %s/{id}\", s.handleGet%s)\n", res.APIPath, res.GoName)
		fmt.Fprintf(&b, "\tmux.HandleFunc(\"PUT %s/{id}\", s.handleUpdate%s)\n", res.APIPath, res.GoName)
		fmt.Fprintf(&b, "\tmux.HandleFunc(\"PATCH %s/{id}\", s.handleUpdate%s)\n", res.APIPath, res.GoName)
		fmt.Fprintf(&b, "\tmux.HandleFunc(\"DELETE %s/{id}\", s.handleDelete%s)\n", res.APIPath, res.GoName)
	}

	b.WriteString("\treturn mux\n")
	b.WriteString("}\n\n")

	// Shared actor resolution helper.
	b.WriteString("func (s *server) resolveActor(r *http.Request) (context.Context, shaheen.Actor, bool, error) {\n")
	b.WriteString("\tctx := r.Context()\n")
	b.WriteString("\tif s.cfg.actorExtractor != nil {\n")
	b.WriteString("\t\tactor, err := s.cfg.actorExtractor(r)\n")
	b.WriteString("\t\tif err != nil {\n")
	b.WriteString("\t\t\treturn ctx, shaheen.Actor{}, false, err\n")
	b.WriteString("\t\t}\n")
	b.WriteString("\t\treturn shaheen.WithActor(ctx, actor), actor, true, nil\n")
	b.WriteString("\t}\n")
	b.WriteString("\tactor, ok := shaheen.ActorFromContext(ctx)\n")
	b.WriteString("\treturn ctx, actor, ok, nil\n")
	b.WriteString("}\n\n")

	b.WriteString("func (s *server) handleSchema(w http.ResponseWriter, _ *http.Request) {\n")
	b.WriteString("\tw.Header().Set(\"Content-Type\", \"application/json; charset=utf-8\")\n")
	b.WriteString("\tw.WriteHeader(http.StatusOK)\n")
	b.WriteString("\t_, _ = w.Write(SchemaJSON)\n")
	b.WriteString("}\n\n")

	if prog.System != nil && prog.System.Endpoints != nil && prog.System.Endpoints.Upload != "" {
		b.WriteString("func (s *server) handleUpload(w http.ResponseWriter, r *http.Request) {\n")
		b.WriteString("\tif s.cfg.uploadHandler == nil {\n")
		b.WriteString("\t\tshaheen.WriteError(w, shaheen.NewServerError(\"Upload handler is not configured\", nil))\n")
		b.WriteString("\t\treturn\n")
		b.WriteString("\t}\n")
		b.WriteString("\tctx, _, _, err := s.resolveActor(r)\n")
		b.WriteString("\tif err != nil {\n")
		b.WriteString("\t\tshaheen.WriteError(w, err)\n")
		b.WriteString("\t\treturn\n")
		b.WriteString("\t}\n")
		b.WriteString("\treq, cleanup, err := shaheen.ParseMultipartUpload(r, \"file\", 0)\n")
		b.WriteString("\tif err != nil {\n")
		b.WriteString("\t\tshaheen.WriteError(w, err)\n")
		b.WriteString("\t\treturn\n")
		b.WriteString("\t}\n")
		b.WriteString("\tdefer cleanup()\n")
		b.WriteString("\tdata, err := s.cfg.uploadHandler.Upload(ctx, req)\n")
		b.WriteString("\tif err != nil {\n")
		b.WriteString("\t\tshaheen.WriteError(w, err)\n")
		b.WriteString("\t\treturn\n")
		b.WriteString("\t}\n")
		b.WriteString("\t_ = shaheen.WriteJSON(w, http.StatusOK, shaheen.UploadResponse{\n")
		b.WriteString("\t\tSuccess: true,\n")
		b.WriteString("\t\tMessage: \"File uploaded successfully\",\n")
		b.WriteString("\t\tData:    data,\n")
		b.WriteString("\t})\n")
		b.WriteString("}\n\n")
	}

	for _, res := range prog.Resources {
		emitAllowlists(&b, res)
		emitIDParser(&b, res)
		emitHydrator(&b, res)
		emitResourceHandlers(&b, res)
	}

	return b.String(), nil
}

func emitAllowlists(b *strings.Builder, res *ir.Resource) {
	defaultSortField := strings.TrimPrefix(res.DefaultSort, "-")
	fmt.Fprintf(b, "var sortable%s = map[string]bool{\n", res.GoName)
	seen := make(map[string]bool)
	if defaultSortField != "" {
		seen[defaultSortField] = true
		fmt.Fprintf(b, "\t%q: true,\n", defaultSortField)
	}
	for _, s := range res.Sortable {
		if !seen[s] {
			seen[s] = true
			fmt.Fprintf(b, "\t%q: true,\n", s)
		}
	}
	b.WriteString("}\n\n")

	fmt.Fprintf(b, "var filterable%s = map[string]bool{\n", res.GoName)
	for _, f := range res.Filterable {
		fmt.Fprintf(b, "\t%q: true,\n", f)
	}
	b.WriteString("}\n\n")
}

func emitIDParser(b *strings.Builder, res *ir.Resource) {
	pk := res.PK
	fmt.Fprintf(b, "func parse%sID(raw string) (%s, error) {\n", res.GoName, pk.BaseGoType)
	switch pk.BaseGoType {
	case "int64":
		b.WriteString("\tv, err := strconv.ParseInt(raw, 10, 64)\n")
		b.WriteString("\tif err != nil {\n\t\treturn 0, shaheen.NewValidationError(\"Invalid resource ID\", nil)\n\t}\n")
		b.WriteString("\treturn v, nil\n")
	case "int":
		b.WriteString("\tv, err := strconv.Atoi(raw)\n")
		b.WriteString("\tif err != nil {\n\t\treturn 0, shaheen.NewValidationError(\"Invalid resource ID\", nil)\n\t}\n")
		b.WriteString("\treturn v, nil\n")
	case "uint64":
		b.WriteString("\tv, err := strconv.ParseUint(raw, 10, 64)\n")
		b.WriteString("\tif err != nil {\n\t\treturn 0, shaheen.NewValidationError(\"Invalid resource ID\", nil)\n\t}\n")
		b.WriteString("\treturn v, nil\n")
	case "float64":
		b.WriteString("\tv, err := strconv.ParseFloat(raw, 64)\n")
		b.WriteString("\tif err != nil {\n\t\treturn 0, shaheen.NewValidationError(\"Invalid resource ID\", nil)\n\t}\n")
		b.WriteString("\treturn v, nil\n")
	default:
		b.WriteString("\tif raw == \"\" {\n\t\treturn \"\", shaheen.NewValidationError(\"Invalid resource ID\", nil)\n\t}\n")
		b.WriteString("\treturn raw, nil\n")
	}
	b.WriteString("}\n\n")
}

func emitHydrator(b *strings.Builder, res *ir.Resource) {
	fmt.Fprintf(b, "func (s *server) hydrate%sList(ctx context.Context, items []%s) ([]%sRecord, error) {\n", res.GoName, res.GoName, res.GoName)
	fmt.Fprintf(b, "\tout := make([]%sRecord, len(items))\n", res.GoName)
	b.WriteString("\tif len(items) == 0 {\n\t\treturn out, nil\n\t}\n")
	b.WriteString("\tfor i := range items {\n\t\tout[i]." + res.GoName + " = items[i]\n\t}\n")

	for _, f := range res.Relations {
		rel := f.Relation
		targetStore := "s.stores." + rel.TargetResource.GoName
		valType := rel.ValueField.BaseGoType

		fmt.Fprintf(b, "\tif %s != nil {\n", targetStore)
		fmt.Fprintf(b, "\t\tseen%s := make(map[%s]struct{}, len(items))\n", f.GoName, valType)
		fmt.Fprintf(b, "\t\tkeys%s := make([]%s, 0, len(items))\n", f.GoName, valType)

		if rel.IsMulti {
			fmt.Fprintf(b, "\t\tfor i := range items {\n\t\t\tfor _, k := range items[i].%s {\n", f.GoName)
			fmt.Fprintf(b, "\t\t\t\tif _, ok := seen%s[k]; !ok {\n\t\t\t\t\tseen%s[k] = struct{}{}\n\t\t\t\t\tkeys%s = append(keys%s, k)\n\t\t\t\t}\n", f.GoName, f.GoName, f.GoName, f.GoName)
			b.WriteString("\t\t\t}\n\t\t}\n")
		} else if f.Nullable {
			fmt.Fprintf(b, "\t\tfor i := range items {\n\t\t\tif items[i].%s != nil {\n", f.GoName)
			fmt.Fprintf(b, "\t\t\t\tk := *items[i].%s\n", f.GoName)
			fmt.Fprintf(b, "\t\t\t\tif _, ok := seen%s[k]; !ok {\n\t\t\t\t\tseen%s[k] = struct{}{}\n\t\t\t\t\tkeys%s = append(keys%s, k)\n\t\t\t\t}\n", f.GoName, f.GoName, f.GoName, f.GoName)
			b.WriteString("\t\t\t}\n\t\t}\n")
		} else {
			fmt.Fprintf(b, "\t\tfor i := range items {\n\t\t\tk := items[i].%s\n", f.GoName)
			fmt.Fprintf(b, "\t\t\tvar zero %s\n\t\t\tif k != zero {\n", valType)
			fmt.Fprintf(b, "\t\t\t\tif _, ok := seen%s[k]; !ok {\n\t\t\t\t\tseen%s[k] = struct{}{}\n\t\t\t\t\tkeys%s = append(keys%s, k)\n\t\t\t\t}\n", f.GoName, f.GoName, f.GoName, f.GoName)
			b.WriteString("\t\t\t}\n\t\t}\n")
		}

		fmt.Fprintf(b, "\t\tif len(keys%s) > 0 {\n", f.GoName)
		fmt.Fprintf(b, "\t\t\tlabels, err := %s.%s(ctx, keys%s)\n", targetStore, rel.LookupMethodName, f.GoName)
		b.WriteString("\t\t\tif err != nil {\n\t\t\t\treturn nil, err\n\t\t\t}\n")
		if rel.IsMulti {
			fmt.Fprintf(b, "\t\t\tfor i := range items {\n\t\t\t\tfor _, k := range items[i].%s {\n", f.GoName)
			fmt.Fprintf(b, "\t\t\t\t\tif lbl, ok := labels[k]; ok {\n\t\t\t\t\t\tout[i].%s = append(out[i].%s, lbl)\n\t\t\t\t\t}\n", rel.DisplayGoName, rel.DisplayGoName)
			b.WriteString("\t\t\t\t}\n\t\t\t}\n")
		} else if f.Nullable {
			fmt.Fprintf(b, "\t\t\tfor i := range items {\n\t\t\t\tif items[i].%s != nil {\n", f.GoName)
			fmt.Fprintf(b, "\t\t\t\t\tout[i].%s = labels[*items[i].%s]\n", rel.DisplayGoName, f.GoName)
			b.WriteString("\t\t\t\t}\n\t\t\t}\n")
		} else {
			fmt.Fprintf(b, "\t\t\tfor i := range items {\n\t\t\t\tout[i].%s = labels[items[i].%s]\n\t\t\t}\n", rel.DisplayGoName, f.GoName)
		}
		b.WriteString("\t\t}\n\t}\n")
	}

	b.WriteString("\treturn out, nil\n")
	b.WriteString("}\n\n")
}

func emitResourceHandlers(b *strings.Builder, res *ir.Resource) {
	storeExpr := "s.stores." + res.GoName
	hooksExpr := "s.cfg.hooks" + res.GoName

	// List
	fmt.Fprintf(b, "func (s *server) handleList%s(w http.ResponseWriter, r *http.Request) {\n", res.GoName)
	if !res.Permissions.CanView {
		b.WriteString("\tshaheen.WriteError(w, shaheen.NewForbiddenError(\"Viewing " + res.Plural + " is not permitted\"))\n")
		b.WriteString("}\n\n")
	} else {
		fmt.Fprintf(b, "\tif %s == nil {\n\t\tshaheen.WriteError(w, shaheen.NewServerError(\"%s store is not configured\", nil))\n\t\treturn\n\t}\n", storeExpr, res.GoName)
		b.WriteString("\tctx, _, _, err := s.resolveActor(r)\n\tif err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n")
		fmt.Fprintf(b, "\tparams, err := shaheen.ParseListParams(r, %d, s.cfg.maxPerPage, %s)\n", res.PerPage, strconv.Quote(res.DefaultSort))
		b.WriteString("\tif err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n")
		fmt.Fprintf(b, "\tif params.Sort.Field != \"\" && !sortable%s[params.Sort.Field] {\n", res.GoName)
		b.WriteString("\t\tvar fe shaheen.FieldErrors\n\t\tfe.Add(\"sort\", \"unsupported sort field: \"+params.Sort.Field)\n\t\tshaheen.WriteError(w, shaheen.NewValidationError(\"Invalid sort field\", fe))\n\t\treturn\n\t}\n")
		fmt.Fprintf(b, "\tfor _, flt := range params.Filters {\n\t\tif !filterable%s[flt.Field] {\n", res.GoName)
		b.WriteString("\t\t\tvar fe shaheen.FieldErrors\n\t\t\tfe.Add(\"filter[\"+flt.Field+\"]\", \"unsupported filter field: \"+flt.Field)\n\t\t\tshaheen.WriteError(w, shaheen.NewValidationError(\"Invalid filter field\", fe))\n\t\t\treturn\n\t\t}\n\t}\n")
		fmt.Fprintf(b, "\titems, total, err := %s.List(ctx, params)\n\tif err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n", storeExpr)
		fmt.Fprintf(b, "\trecords, err := s.hydrate%sList(ctx, items)\n\tif err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n", res.GoName)
		b.WriteString("\t_ = shaheen.WriteJSON(w, http.StatusOK, shaheen.NewListResponse(records, shaheen.NewListMeta(total, params.Page, params.PerPage)))\n")
		b.WriteString("}\n\n")
	}

	// Get
	fmt.Fprintf(b, "func (s *server) handleGet%s(w http.ResponseWriter, r *http.Request) {\n", res.GoName)
	if !res.Permissions.CanView {
		b.WriteString("\tshaheen.WriteError(w, shaheen.NewForbiddenError(\"Viewing " + res.Name + " is not permitted\"))\n")
		b.WriteString("}\n\n")
	} else {
		fmt.Fprintf(b, "\tif %s == nil {\n\t\tshaheen.WriteError(w, shaheen.NewServerError(\"%s store is not configured\", nil))\n\t\treturn\n\t}\n", storeExpr, res.GoName)
		b.WriteString("\tctx, _, _, err := s.resolveActor(r)\n\tif err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n")
		fmt.Fprintf(b, "\tid, err := parse%sID(r.PathValue(\"id\"))\n\tif err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n", res.GoName)
		fmt.Fprintf(b, "\titem, err := %s.Get(ctx, id)\n\tif err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n", storeExpr)
		fmt.Fprintf(b, "\trecords, err := s.hydrate%sList(ctx, []%s{item})\n\tif err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n", res.GoName, res.GoName)
		b.WriteString("\t_ = shaheen.WriteJSON(w, http.StatusOK, shaheen.NewSingleResponse(records[0], \"\"))\n")
		b.WriteString("}\n\n")
	}

	// Create
	fmt.Fprintf(b, "func (s *server) handleCreate%s(w http.ResponseWriter, r *http.Request) {\n", res.GoName)
	if !res.Permissions.CanInsert {
		b.WriteString("\tshaheen.WriteError(w, shaheen.NewForbiddenError(\"Creating " + res.Plural + " is not permitted\"))\n")
		b.WriteString("}\n\n")
	} else {
		fmt.Fprintf(b, "\tif %s == nil {\n\t\tshaheen.WriteError(w, shaheen.NewServerError(\"%s store is not configured\", nil))\n\t\treturn\n\t}\n", storeExpr, res.GoName)
		b.WriteString("\tctx, actor, hasActor, err := s.resolveActor(r)\n\tif err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n")
		fmt.Fprintf(b, "\tvar in %sCreateInput\n", res.GoName)
		b.WriteString("\tif err := shaheen.DecodeJSON(w, r, &in, 0); err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n")
		fmt.Fprintf(b, "\tif %s.BeforeCreate != nil {\n\t\tif err := %s.BeforeCreate(ctx, &in); err != nil {\n\t\t\tshaheen.WriteError(w, err)\n\t\t\treturn\n\t\t}\n\t}\n", hooksExpr, hooksExpr)
		b.WriteString("\tif errs := in.Validate(); errs.HasErrors() {\n\t\tshaheen.WriteError(w, shaheen.NewValidationError(\"The submitted data is invalid\", errs))\n\t\treturn\n\t}\n")
		b.WriteString("\trec := in.ToModel()\n")
		emitUniqueChecks(b, res, storeExpr, "nil", false)
		emitAuditCreate(b, res)
		fmt.Fprintf(b, "\tcreated, err := %s.Create(ctx, rec)\n\tif err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n", storeExpr)
		fmt.Fprintf(b, "\tif %s.AfterCreate != nil {\n\t\tif err := %s.AfterCreate(ctx, created); err != nil {\n\t\t\tshaheen.WriteError(w, err)\n\t\t\treturn\n\t\t}\n\t}\n", hooksExpr, hooksExpr)
		fmt.Fprintf(b, "\trecords, err := s.hydrate%sList(ctx, []%s{created})\n\tif err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n", res.GoName, res.GoName)
		b.WriteString("\t_ = shaheen.WriteJSON(w, http.StatusCreated, shaheen.NewSingleResponse(records[0], \"Created successfully\"))\n")
		b.WriteString("}\n\n")
	}

	// Update
	fmt.Fprintf(b, "func (s *server) handleUpdate%s(w http.ResponseWriter, r *http.Request) {\n", res.GoName)
	if !res.Permissions.CanEdit {
		b.WriteString("\tshaheen.WriteError(w, shaheen.NewForbiddenError(\"Updating " + res.Plural + " is not permitted\"))\n")
		b.WriteString("}\n\n")
	} else {
		fmt.Fprintf(b, "\tif %s == nil {\n\t\tshaheen.WriteError(w, shaheen.NewServerError(\"%s store is not configured\", nil))\n\t\treturn\n\t}\n", storeExpr, res.GoName)
		b.WriteString("\tctx, actor, hasActor, err := s.resolveActor(r)\n\tif err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n")
		fmt.Fprintf(b, "\tid, err := parse%sID(r.PathValue(\"id\"))\n\tif err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n", res.GoName)
		fmt.Fprintf(b, "\tcurrent, err := %s.Get(ctx, id)\n\tif err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n", storeExpr)
		fmt.Fprintf(b, "\tvar in %sUpdateInput\n", res.GoName)
		b.WriteString("\tif err := shaheen.DecodeJSON(w, r, &in, 0); err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n")
		if res.ConcurrencyField != nil {
			b.WriteString("\tclientOCC := shaheen.ExtractOCCToken(r, in.ConcurrencyValue())\n")
			fmt.Fprintf(b, "\tserverOCC := Format%sOCC(current)\n", res.GoName)
			b.WriteString("\tif clientOCC != \"\" && serverOCC != \"\" && !shaheen.CompareOCC(clientOCC, serverOCC) {\n")
			fmt.Fprintf(b, "\t\tconflictRecs, _ := s.hydrate%sList(ctx, []%s{current})\n", res.GoName, res.GoName)
			b.WriteString("\t\tvar serverData any = current\n\t\tif len(conflictRecs) > 0 {\n\t\t\tserverData = conflictRecs[0]\n\t\t}\n")
			b.WriteString("\t\tshaheen.WriteError(w, shaheen.NewConcurrencyConflictError(\"Record has been modified by another user.\", serverData))\n\t\treturn\n\t}\n")
		}
		fmt.Fprintf(b, "\tif %s.BeforeUpdate != nil {\n\t\tif err := %s.BeforeUpdate(ctx, id, &in); err != nil {\n\t\t\tshaheen.WriteError(w, err)\n\t\t\treturn\n\t\t}\n\t}\n", hooksExpr, hooksExpr)
		b.WriteString("\tif errs := in.Validate(); errs.HasErrors() {\n\t\tshaheen.WriteError(w, shaheen.NewValidationError(\"The submitted data is invalid\", errs))\n\t\treturn\n\t}\n")
		emitUniqueChecks(b, res, storeExpr, "&id", true)
		b.WriteString("\tin.ApplyTo(&current)\n")
		emitAuditUpdate(b, res)
		fmt.Fprintf(b, "\tupdated, err := %s.Update(ctx, id, current)\n\tif err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n", storeExpr)
		fmt.Fprintf(b, "\tif %s.AfterUpdate != nil {\n\t\tif err := %s.AfterUpdate(ctx, updated); err != nil {\n\t\t\tshaheen.WriteError(w, err)\n\t\t\treturn\n\t\t}\n\t}\n", hooksExpr, hooksExpr)
		fmt.Fprintf(b, "\trecords, err := s.hydrate%sList(ctx, []%s{updated})\n\tif err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n", res.GoName, res.GoName)
		b.WriteString("\t_ = shaheen.WriteJSON(w, http.StatusOK, shaheen.NewSingleResponse(records[0], \"Updated successfully\"))\n")
		b.WriteString("}\n\n")
	}

	// Delete
	fmt.Fprintf(b, "func (s *server) handleDelete%s(w http.ResponseWriter, r *http.Request) {\n", res.GoName)
	if !res.Permissions.CanDelete {
		b.WriteString("\tshaheen.WriteError(w, shaheen.NewForbiddenError(\"Deleting " + res.Plural + " is not permitted\"))\n")
		b.WriteString("}\n\n")
	} else {
		fmt.Fprintf(b, "\tif %s == nil {\n\t\tshaheen.WriteError(w, shaheen.NewServerError(\"%s store is not configured\", nil))\n\t\treturn\n\t}\n", storeExpr, res.GoName)
		b.WriteString("\tctx, _, _, err := s.resolveActor(r)\n\tif err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n")
		fmt.Fprintf(b, "\tid, err := parse%sID(r.PathValue(\"id\"))\n\tif err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n", res.GoName)
		fmt.Fprintf(b, "\tif %s.BeforeDelete != nil {\n\t\tif err := %s.BeforeDelete(ctx, id); err != nil {\n\t\t\tshaheen.WriteError(w, err)\n\t\t\treturn\n\t\t}\n\t}\n", hooksExpr, hooksExpr)
		fmt.Fprintf(b, "\tif err := %s.Delete(ctx, id); err != nil {\n\t\tshaheen.WriteError(w, err)\n\t\treturn\n\t}\n", storeExpr)
		fmt.Fprintf(b, "\tif %s.AfterDelete != nil {\n\t\tif err := %s.AfterDelete(ctx, id); err != nil {\n\t\t\tshaheen.WriteError(w, err)\n\t\t\treturn\n\t\t}\n\t}\n", hooksExpr, hooksExpr)
		b.WriteString("\t_ = shaheen.WriteJSON(w, http.StatusOK, shaheen.MessageResponse{Success: true, Message: \"Deleted successfully\"})\n")
		b.WriteString("}\n\n")
	}
}

func emitUniqueChecks(b *strings.Builder, res *ir.Resource, storeExpr, excludeArg string, isUpdate bool) {
	hasUnique := false
	for _, f := range res.Fields {
		if f.Unique && !f.ReadOnly {
			hasUnique = true
			break
		}
	}
	if !hasUnique {
		return
	}

	b.WriteString("\tvar uniqErrs shaheen.FieldErrors\n")
	for _, f := range res.Fields {
		if !f.Unique || f.ReadOnly {
			continue
		}
		if isUpdate {
			fmt.Fprintf(b, "\tif in.%s.Set && !in.%s.Null {\n", f.GoName, f.GoName)
			fmt.Fprintf(b, "\t\texists, err := %s.Exists(ctx, %q, in.%s.Value, %s)\n", storeExpr, f.Name, f.GoName, excludeArg)
		} else if f.Nullable && !f.IsSlice && f.BaseGoType != "json.RawMessage" {
			fmt.Fprintf(b, "\tif rec.%s != nil {\n", f.GoName)
			fmt.Fprintf(b, "\t\texists, err := %s.Exists(ctx, %q, *rec.%s, %s)\n", storeExpr, f.Name, f.GoName, excludeArg)
		} else {
			fmt.Fprintf(b, "\t{\n")
			fmt.Fprintf(b, "\t\texists, err := %s.Exists(ctx, %q, rec.%s, %s)\n", storeExpr, f.Name, f.GoName, excludeArg)
		}
		b.WriteString("\t\tif err != nil {\n\t\t\tshaheen.WriteError(w, err)\n\t\t\treturn\n\t\t}\n")
		fmt.Fprintf(b, "\t\tif exists {\n\t\t\tuniqErrs.Add(%q, %q)\n\t\t}\n", f.Name, fieldErrMessage(f, f.Name+" must be unique"))
		b.WriteString("\t}\n")
	}
	b.WriteString("\tif uniqErrs.HasErrors() {\n\t\tshaheen.WriteError(w, shaheen.NewValidationError(\"The submitted data is invalid\", uniqErrs))\n\t\treturn\n\t}\n")
}

func emitAuditCreate(b *strings.Builder, res *ir.Resource) {
	if !res.Audit.HasAny() {
		b.WriteString("\t_, _ = actor, hasActor\n")
		return
	}
	if res.Audit.CreatedAt != nil || res.Audit.UpdatedAt != nil {
		b.WriteString("\tnow := time.Now().UTC()\n")
		if res.Audit.CreatedAt != nil {
			assignTimeAudit(b, "rec", res.Audit.CreatedAt, "now")
		}
		if res.Audit.UpdatedAt != nil {
			assignTimeAudit(b, "rec", res.Audit.UpdatedAt, "now")
		}
	}
	if res.Audit.CreatedBy != nil || res.Audit.UpdatedBy != nil {
		b.WriteString("\tif hasActor && actor.ID != \"\" {\n")
		if res.Audit.CreatedBy != nil {
			assignActorAudit(b, "rec", res.Audit.CreatedBy)
		}
		if res.Audit.UpdatedBy != nil {
			assignActorAudit(b, "rec", res.Audit.UpdatedBy)
		}
		b.WriteString("\t}\n")
	} else {
		b.WriteString("\t_, _ = actor, hasActor\n")
	}
}

func emitAuditUpdate(b *strings.Builder, res *ir.Resource) {
	if res.Audit.UpdatedAt == nil && res.Audit.UpdatedBy == nil {
		b.WriteString("\t_, _ = actor, hasActor\n")
		return
	}
	if res.Audit.UpdatedAt != nil {
		b.WriteString("\tnow := time.Now().UTC()\n")
		assignTimeAudit(b, "current", res.Audit.UpdatedAt, "now")
	}
	if res.Audit.UpdatedBy != nil {
		b.WriteString("\tif hasActor && actor.ID != \"\" {\n")
		assignActorAudit(b, "current", res.Audit.UpdatedBy)
		b.WriteString("\t}\n")
	} else {
		b.WriteString("\t_, _ = actor, hasActor\n")
	}
}

func assignTimeAudit(b *strings.Builder, target string, f *ir.Field, nowVar string) {
	if f.Nullable {
		fmt.Fprintf(b, "\tt%s := %s\n\t%s.%s = &t%s\n", f.GoName, nowVar, target, f.GoName, f.GoName)
	} else {
		fmt.Fprintf(b, "\t%s.%s = %s\n", target, f.GoName, nowVar)
	}
}

func assignActorAudit(b *strings.Builder, target string, f *ir.Field) {
	switch f.BaseGoType {
	case "int64":
		b.WriteString("\t\tif uid, parseErr := strconv.ParseInt(actor.ID, 10, 64); parseErr == nil {\n")
		if f.Nullable {
			fmt.Fprintf(b, "\t\t\t%s.%s = &uid\n", target, f.GoName)
		} else {
			fmt.Fprintf(b, "\t\t\t%s.%s = uid\n", target, f.GoName)
		}
		b.WriteString("\t\t}\n")
	case "int":
		b.WriteString("\t\tif uid, parseErr := strconv.Atoi(actor.ID); parseErr == nil {\n")
		if f.Nullable {
			fmt.Fprintf(b, "\t\t\t%s.%s = &uid\n", target, f.GoName)
		} else {
			fmt.Fprintf(b, "\t\t\t%s.%s = uid\n", target, f.GoName)
		}
		b.WriteString("\t\t}\n")
	case "uint64":
		b.WriteString("\t\tif uid, parseErr := strconv.ParseUint(actor.ID, 10, 64); parseErr == nil {\n")
		if f.Nullable {
			fmt.Fprintf(b, "\t\t\t%s.%s = &uid\n", target, f.GoName)
		} else {
			fmt.Fprintf(b, "\t\t\t%s.%s = uid\n", target, f.GoName)
		}
		b.WriteString("\t\t}\n")
	default:
		if f.Nullable {
			b.WriteString("\t\tuid := actor.ID\n")
			fmt.Fprintf(b, "\t\t%s.%s = &uid\n", target, f.GoName)
		} else {
			fmt.Fprintf(b, "\t\t%s.%s = actor.ID\n", target, f.GoName)
		}
	}
}
