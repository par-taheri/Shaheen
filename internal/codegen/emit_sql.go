package codegen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/par-taheri/shaheen/internal/ir"
)

func emitSQLFile(prog *ir.Program) (string, error) {
	dialectExpr := "shaheen.DialectPostgres"
	switch prog.SQLDialect {
	case "mysql":
		dialectExpr = "shaheen.DialectMySQL"
	case "sqlite":
		dialectExpr = "shaheen.DialectSQLite"
	}

	needsJSON := false
	needsStrconv := false
	needsStrings := false
	needsTime := false
	needsFilterOp := false

	for _, res := range prog.Resources {
		if len(res.ReferencedLookups) > 0 {
			needsStrings = true
		}
		if len(res.Filterable) > 0 {
			needsFilterOp = true
		}
		for _, f := range res.Fields {
			if f.IsSlice || f.NeedsJSON {
				needsJSON = true
			}
		}
		for _, fn := range res.Filterable {
			if f := res.FieldsByName[fn]; f != nil {
				switch f.BaseGoType {
				case "int64", "int", "uint64", "float64", "bool":
					needsStrconv = true
				case "time.Time":
					needsTime = true
				}
			}
		}
	}

	imports := []string{"context", "database/sql"}
	if needsJSON {
		imports = append(imports, "encoding/json")
	}
	imports = append(imports, "errors")
	if needsStrconv {
		imports = append(imports, "strconv")
	}
	if needsStrings {
		imports = append(imports, "strings")
	}
	if needsTime {
		imports = append(imports, "time")
	}
	slices.Sort(imports)
	imports = append(imports, "github.com/par-taheri/shaheen")

	var b strings.Builder
	writeHeader(&b, prog.Package, imports)

	fmt.Fprintf(&b, "const sqlDialect = %s\n\n", dialectExpr)
	b.WriteString("type rowScanner interface {\n\tScan(dest ...any) error\n}\n\n")

	if needsFilterOp {
		b.WriteString("func sqlFilterOp(op shaheen.FilterOp) (string, bool) {\n")
		b.WriteString("\tswitch op {\n")
		b.WriteString("\tcase shaheen.OpEq:\n\t\treturn \"=\", true\n")
		b.WriteString("\tcase shaheen.OpNeq:\n\t\treturn \"!=\", true\n")
		b.WriteString("\tcase shaheen.OpGt:\n\t\treturn \">\", true\n")
		b.WriteString("\tcase shaheen.OpGte:\n\t\treturn \">=\", true\n")
		b.WriteString("\tcase shaheen.OpLt:\n\t\treturn \"<\", true\n")
		b.WriteString("\tcase shaheen.OpLte:\n\t\treturn \"<=\", true\n")
		b.WriteString("\tdefault:\n\t\treturn \"\", false\n")
		b.WriteString("\t}\n}\n\n")
	}

	b.WriteString("// NewSQLStores constructs pure database/sql Store implementations for all resources.\n")
	b.WriteString("func NewSQLStores(db *sql.DB) Stores {\n")
	b.WriteString("\treturn Stores{\n")
	for _, res := range prog.Resources {
		fmt.Fprintf(&b, "\t\t%s: New%sSQLStore(db),\n", res.GoName, res.GoName)
	}
	b.WriteString("\t}\n")
	b.WriteString("}\n\n")

	for _, res := range prog.Resources {
		emitSQLStore(&b, prog.SQLDialect, res)
	}

	return b.String(), nil
}

func emitSQLStore(b *strings.Builder, dialect string, res *ir.Resource) {
	storeName := res.GoName + "SQLStore"
	fmt.Fprintf(b, "// %s implements %sStore using parameterized database/sql queries.\n", storeName, res.GoName)
	fmt.Fprintf(b, "type %s struct {\n\tdb *sql.DB\n}\n\n", storeName)
	fmt.Fprintf(b, "var _ %sStore = (*%s)(nil)\n\n", res.GoName, storeName)
	fmt.Fprintf(b, "// New%s creates a %s backed by db.\n", storeName, storeName)
	fmt.Fprintf(b, "func New%s(db *sql.DB) *%s {\n\treturn &%s{db: db}\n}\n\n", storeName, storeName, storeName)

	tableQ := quoteSQLIdent(dialect, res.Table)
	pkColQ := quoteSQLIdent(dialect, res.PK.Column)

	selectCols := make([]string, len(res.Fields))
	for i, f := range res.Fields {
		selectCols[i] = quoteSQLIdent(dialect, f.Column)
	}
	selectList := strings.Join(selectCols, ", ")

	// List
	fmt.Fprintf(b, "func (s *%s) List(ctx context.Context, params shaheen.ListParams) ([]%s, int64, error) {\n", storeName, res.GoName)
	b.WriteString("\twb := shaheen.NewSQLWhereBuilder(sqlDialect)\n")
	if len(res.Searchable) > 0 {
		searchCols := make([]string, len(res.Searchable))
		for i, name := range res.Searchable {
			searchCols[i] = fmt.Sprintf("%q", res.FieldsByName[name].Column)
		}
		b.WriteString("\tif params.Search != \"\" {\n")
		fmt.Fprintf(b, "\t\twb.AddSearch([]string{%s}, params.Search)\n", strings.Join(searchCols, ", "))
		b.WriteString("\t}\n")
	}
	if len(res.Filterable) > 0 {
		b.WriteString("\tfor _, flt := range params.Filters {\n")
		b.WriteString("\t\tswitch flt.Field {\n")
		for _, name := range res.Filterable {
			f := res.FieldsByName[name]
			fmt.Fprintf(b, "\t\tcase %q:\n", f.Name)
			b.WriteString("\t\t\tif flt.Op == shaheen.OpIn {\n")
			b.WriteString("\t\t\t\tinArgs := make([]any, 0, len(flt.Values))\n")
			b.WriteString("\t\t\t\tfor _, raw := range flt.Values {\n")
			fmt.Fprintf(b, "\t\t\t\t\tif v, ok := parse%sFilterVal(raw, %q); ok {\n\t\t\t\t\t\tinArgs = append(inArgs, v)\n\t\t\t\t\t}\n", res.GoName, f.Name)
			b.WriteString("\t\t\t\t}\n")
			fmt.Fprintf(b, "\t\t\t\twb.AddIn(%q, inArgs)\n", f.Column)
			b.WriteString("\t\t\t} else if sqlOp, ok := sqlFilterOp(flt.Op); ok {\n")
			fmt.Fprintf(b, "\t\t\t\tif v, ok := parse%sFilterVal(flt.Value, %q); ok {\n\t\t\t\t\twb.AddCond(%q, sqlOp, v)\n\t\t\t\t}\n", res.GoName, f.Name, f.Column)
			b.WriteString("\t\t\t}\n")
		}
		b.WriteString("\t\t}\n\t}\n")
	}
	b.WriteString("\twhereSQL := wb.WhereSQL()\n")
	b.WriteString("\twhereArgs := wb.Args()\n\n")
	fmt.Fprintf(b, "\tcountSQL := \"SELECT COUNT(*) FROM %s\" + whereSQL\n", escapeQuotes(tableQ))
	b.WriteString("\tvar total int64\n")
	b.WriteString("\tif err := s.db.QueryRowContext(ctx, countSQL, whereArgs...).Scan(&total); err != nil {\n\t\treturn nil, 0, err\n\t}\n\n")

	fmt.Fprintf(b, "\torderCol := %q\n", quoteSQLIdent(dialect, res.PK.Column))
	b.WriteString("\tswitch params.Sort.Field {\n")
	sortSeen := make(map[string]bool)
	defSort := strings.TrimPrefix(res.DefaultSort, "-")
	if defSort != "" {
		if df := res.FieldsByName[defSort]; df != nil {
			sortSeen[defSort] = true
			fmt.Fprintf(b, "\tcase %q:\n\t\torderCol = %q\n", df.Name, quoteSQLIdent(dialect, df.Column))
		}
	}
	for _, s := range res.Sortable {
		if !sortSeen[s] {
			sortSeen[s] = true
			sf := res.FieldsByName[s]
			fmt.Fprintf(b, "\tcase %q:\n\t\torderCol = %q\n", sf.Name, quoteSQLIdent(dialect, sf.Column))
		}
	}
	b.WriteString("\t}\n")
	b.WriteString("\torderDir := \"ASC\"\n\tif params.Sort.Desc {\n\t\torderDir = \"DESC\"\n\t}\n\n")

	b.WriteString("\toffset := (params.Page - 1) * params.PerPage\n")
	b.WriteString("\tp1 := sqlDialect.Placeholder(wb.NextPos())\n")
	b.WriteString("\tp2 := sqlDialect.Placeholder(wb.NextPos() + 1)\n")
	fmt.Fprintf(b, "\tquerySQL := \"SELECT %s FROM %s\" + whereSQL + \" ORDER BY \" + orderCol + \" \" + orderDir + \" LIMIT \" + p1 + \" OFFSET \" + p2\n", escapeQuotes(selectList), escapeQuotes(tableQ))
	b.WriteString("\tqueryArgs := append(whereArgs, params.PerPage, offset)\n")
	b.WriteString("\trows, err := s.db.QueryContext(ctx, querySQL, queryArgs...)\n")
	b.WriteString("\tif err != nil {\n\t\treturn nil, 0, err\n\t}\n\tdefer rows.Close()\n\n")
	fmt.Fprintf(b, "\tvar items []%s\n", res.GoName)
	b.WriteString("\tfor rows.Next() {\n")
	fmt.Fprintf(b, "\t\titem, err := scan%s(rows)\n\t\tif err != nil {\n\t\t\treturn nil, 0, err\n\t\t}\n", res.GoName)
	b.WriteString("\t\titems = append(items, item)\n\t}\n")
	b.WriteString("\tif err := rows.Err(); err != nil {\n\t\treturn nil, 0, err\n\t}\n")
	b.WriteString("\treturn items, total, nil\n")
	b.WriteString("}\n\n")

	// Get
	fmt.Fprintf(b, "func (s *%s) Get(ctx context.Context, id %s) (%s, error) {\n", storeName, res.PK.BaseGoType, res.GoName)
	fmt.Fprintf(b, "\tq := \"SELECT %s FROM %s WHERE %s = \" + sqlDialect.Placeholder(1)\n", escapeQuotes(selectList), escapeQuotes(tableQ), escapeQuotes(pkColQ))
	fmt.Fprintf(b, "\trec, err := scan%s(s.db.QueryRowContext(ctx, q, id))\n", res.GoName)
	b.WriteString("\tif errors.Is(err, sql.ErrNoRows) {\n")
	fmt.Fprintf(b, "\t\treturn %s{}, shaheen.NewNotFoundError(%q)\n", res.GoName, res.Name+" not found")
	b.WriteString("\t}\n\treturn rec, err\n}\n\n")

	// Create
	fmt.Fprintf(b, "func (s *%s) Create(ctx context.Context, rec %s) (%s, error) {\n", storeName, res.GoName, res.GoName)
	var insertFields []*ir.Field
	for _, f := range res.Fields {
		if f.IsAutoPK {
			continue
		}
		insertFields = append(insertFields, f)
	}
	if len(insertFields) == 0 {
		fmt.Fprintf(b, "\tq := \"INSERT INTO %s DEFAULT VALUES\"\n", escapeQuotes(tableQ))
		if res.PK.IsAutoPK && dialect == "postgres" {
			fmt.Fprintf(b, "\tq += \" RETURNING %s\"\n", escapeQuotes(pkColQ))
			fmt.Fprintf(b, "\tif err := s.db.QueryRowContext(ctx, q).Scan(&rec.%s); err != nil {\n\t\treturn %s{}, err\n\t}\n", res.PK.GoName, res.GoName)
		} else {
			fmt.Fprintf(b, "\tresSQL, err := s.db.ExecContext(ctx, q)\n\tif err != nil {\n\t\treturn %s{}, err\n\t}\n", res.GoName)
			if res.PK.IsAutoPK {
				fmt.Fprintf(b, "\tif lastID, idErr := resSQL.LastInsertId(); idErr == nil {\n\t\trec.%s = %s(lastID)\n\t}\n", res.PK.GoName, res.PK.BaseGoType)
			}
		}
		b.WriteString("\treturn rec, nil\n}\n\n")
	} else {
		cols := make([]string, len(insertFields))
		phs := make([]string, len(insertFields))
		argList := make([]string, len(insertFields))
		for i, f := range insertFields {
			cols[i] = quoteSQLIdent(dialect, f.Column)
			phs[i] = sqlPlaceholder(dialect, i+1)
			varName := fmt.Sprintf("arg%d", i+1)
			argList[i] = varName
			emitSQLBindArg(b, res.GoName, f, varName, "rec."+f.GoName)
		}
		insSQL := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", tableQ, strings.Join(cols, ", "), strings.Join(phs, ", "))
		if res.PK.IsAutoPK && dialect == "postgres" {
			insSQL += " RETURNING " + pkColQ
			fmt.Fprintf(b, "\tq := %q\n", insSQL)
			fmt.Fprintf(b, "\tif err := s.db.QueryRowContext(ctx, q, %s).Scan(&rec.%s); err != nil {\n\t\treturn %s{}, err\n\t}\n", strings.Join(argList, ", "), res.PK.GoName, res.GoName)
		} else {
			fmt.Fprintf(b, "\tq := %q\n", insSQL)
			fmt.Fprintf(b, "\tresSQL, err := s.db.ExecContext(ctx, q, %s)\n\tif err != nil {\n\t\treturn %s{}, err\n\t}\n", strings.Join(argList, ", "), res.GoName)
			if res.PK.IsAutoPK {
				fmt.Fprintf(b, "\tif lastID, idErr := resSQL.LastInsertId(); idErr == nil {\n\t\trec.%s = %s(lastID)\n\t}\n", res.PK.GoName, res.PK.BaseGoType)
			}
		}
		b.WriteString("\treturn rec, nil\n}\n\n")
	}

	// Update
	fmt.Fprintf(b, "func (s *%s) Update(ctx context.Context, id %s, rec %s) (%s, error) {\n", storeName, res.PK.BaseGoType, res.GoName, res.GoName)
	var updateFields []*ir.Field
	for _, f := range res.Fields {
		if f.PrimaryKey {
			continue
		}
		updateFields = append(updateFields, f)
	}
	if len(updateFields) == 0 {
		fmt.Fprintf(b, "\treturn s.Get(ctx, id)\n}\n\n")
	} else {
		sets := make([]string, len(updateFields))
		argList := make([]string, 0, len(updateFields)+1)
		for i, f := range updateFields {
			sets[i] = quoteSQLIdent(dialect, f.Column) + " = " + sqlPlaceholder(dialect, i+1)
			varName := fmt.Sprintf("arg%d", i+1)
			emitSQLBindArg(b, res.GoName, f, varName, "rec."+f.GoName)
			argList = append(argList, varName)
		}
		argList = append(argList, "id")
		updSQL := fmt.Sprintf("UPDATE %s SET %s WHERE %s = %s", tableQ, strings.Join(sets, ", "), pkColQ, sqlPlaceholder(dialect, len(updateFields)+1))
		fmt.Fprintf(b, "\tq := %q\n", updSQL)
		fmt.Fprintf(b, "\tresSQL, err := s.db.ExecContext(ctx, q, %s)\n\tif err != nil {\n\t\treturn %s{}, err\n\t}\n", strings.Join(argList, ", "), res.GoName)
		b.WriteString("\tif affected, err := resSQL.RowsAffected(); err == nil && affected == 0 {\n")
		fmt.Fprintf(b, "\t\treturn %s{}, shaheen.NewNotFoundError(%q)\n", res.GoName, res.Name+" not found")
		b.WriteString("\t}\n")
		fmt.Fprintf(b, "\trec.%s = id\n\treturn rec, nil\n}\n\n", res.PK.GoName)
	}

	// Delete
	fmt.Fprintf(b, "func (s *%s) Delete(ctx context.Context, id %s) error {\n", storeName, res.PK.BaseGoType)
	fmt.Fprintf(b, "\tq := \"DELETE FROM %s WHERE %s = \" + sqlDialect.Placeholder(1)\n", escapeQuotes(tableQ), escapeQuotes(pkColQ))
	b.WriteString("\tresSQL, err := s.db.ExecContext(ctx, q, id)\n\tif err != nil {\n\t\treturn err\n\t}\n")
	b.WriteString("\tif affected, err := resSQL.RowsAffected(); err == nil && affected == 0 {\n")
	fmt.Fprintf(b, "\t\treturn shaheen.NewNotFoundError(%q)\n", res.Name+" not found")
	b.WriteString("\t}\n\treturn nil\n}\n\n")

	// Exists
	fmt.Fprintf(b, "func (s *%s) Exists(ctx context.Context, field string, value any, excludeID *%s) (bool, error) {\n", storeName, res.PK.BaseGoType)
	b.WriteString("\tvar col string\n\tswitch field {\n")
	for _, f := range res.Fields {
		fmt.Fprintf(b, "\tcase %q:\n\t\tcol = %q\n", f.Name, f.Column)
	}
	b.WriteString("\tdefault:\n\t\treturn false, shaheen.NewValidationError(\"Unknown field: \"+field, nil)\n\t}\n")
	b.WriteString("\twb := shaheen.NewSQLWhereBuilder(sqlDialect)\n")
	b.WriteString("\twb.AddCond(col, \"=\", value)\n")
	b.WriteString("\tif excludeID != nil {\n")
	fmt.Fprintf(b, "\t\twb.AddCond(%q, \"!=\", *excludeID)\n", res.PK.Column)
	b.WriteString("\t}\n")
	fmt.Fprintf(b, "\tq := \"SELECT 1 FROM %s\" + wb.WhereSQL() + \" LIMIT 1\"\n", escapeQuotes(tableQ))
	b.WriteString("\tvar one int\n")
	b.WriteString("\terr := s.db.QueryRowContext(ctx, q, wb.Args()...).Scan(&one)\n")
	b.WriteString("\tif errors.Is(err, sql.ErrNoRows) {\n\t\treturn false, nil\n\t}\n")
	b.WriteString("\tif err != nil {\n\t\treturn false, err\n\t}\n\treturn true, nil\n}\n\n")

	// Batch relation lookups
	for _, lk := range res.ReferencedLookups {
		valType := lk.ValueField.BaseGoType
		valColQ := quoteSQLIdent(dialect, lk.ValueField.Column)
		lblColQ := quoteSQLIdent(dialect, lk.LabelField.Column)
		fmt.Fprintf(b, "func (s *%s) %s(ctx context.Context, keys []%s) (map[%s]string, error) {\n", storeName, lk.MethodName, valType, valType)
		fmt.Fprintf(b, "\tout := make(map[%s]string, len(keys))\n", valType)
		b.WriteString("\tif len(keys) == 0 {\n\t\treturn out, nil\n\t}\n")
		b.WriteString("\tphs := make([]string, len(keys))\n")
		b.WriteString("\targs := make([]any, len(keys))\n")
		b.WriteString("\tfor i, k := range keys {\n\t\tphs[i] = sqlDialect.Placeholder(i + 1)\n\t\targs[i] = k\n\t}\n")
		fmt.Fprintf(b, "\tq := \"SELECT %s, %s FROM %s WHERE %s IN (\" + strings.Join(phs, \", \") + \")\"\n", escapeQuotes(valColQ), escapeQuotes(lblColQ), escapeQuotes(tableQ), escapeQuotes(valColQ))
		b.WriteString("\trows, err := s.db.QueryContext(ctx, q, args...)\n\tif err != nil {\n\t\treturn nil, err\n\t}\n\tdefer rows.Close()\n")
		b.WriteString("\tfor rows.Next() {\n")
		fmt.Fprintf(b, "\t\tvar k %s\n\t\tvar lbl sql.NullString\n", valType)
		b.WriteString("\t\tif err := rows.Scan(&k, &lbl); err != nil {\n\t\t\treturn nil, err\n\t\t}\n")
		b.WriteString("\t\tif lbl.Valid {\n\t\t\tout[k] = lbl.String\n\t\t}\n\t}\n")
		b.WriteString("\treturn out, rows.Err()\n}\n\n")
	}

	emitSQLScanner(b, res)

	if len(res.Filterable) > 0 {
		emitSQLFilterParser(b, res)
	}
}

func emitSQLBindArg(b *strings.Builder, resGoName string, f *ir.Field, varName, fieldExpr string) {
	if f.IsSlice || f.NeedsJSON {
		fmt.Fprintf(b, "\tvar %s any\n", varName)
		fmt.Fprintf(b, "\tif len(%s) > 0 {\n", fieldExpr)
		fmt.Fprintf(b, "\t\tjb, err := json.Marshal(%s)\n\t\tif err != nil {\n\t\t\treturn %s{}, err\n\t\t}\n", fieldExpr, resGoName)
		fmt.Fprintf(b, "\t\t%s = string(jb)\n\t}\n", varName)
		return
	}
	if f.Nullable {
		fmt.Fprintf(b, "\tvar %s any\n", varName)
		fmt.Fprintf(b, "\tif %s != nil {\n\t\t%s = *%s\n\t}\n", fieldExpr, varName, fieldExpr)
		return
	}
	fmt.Fprintf(b, "\t%s := %s\n", varName, fieldExpr)
}

func emitSQLScanner(b *strings.Builder, res *ir.Resource) {
	fmt.Fprintf(b, "func scan%s(row rowScanner) (%s, error) {\n", res.GoName, res.GoName)
	fmt.Fprintf(b, "\tvar rec %s\n", res.GoName)

	scanDests := make([]string, 0, len(res.Fields))
	var postScan []string

	for _, f := range res.Fields {
		if f.IsSlice || f.NeedsJSON {
			tmp := "raw" + f.GoName
			fmt.Fprintf(b, "\tvar %s sql.NullString\n", tmp)
			scanDests = append(scanDests, "&"+tmp)
			postScan = append(postScan, fmt.Sprintf("\tif %s.Valid && %s.String != \"\" {\n\t\tif err := json.Unmarshal([]byte(%s.String), &rec.%s); err != nil {\n\t\t\treturn %s{}, err\n\t\t}\n\t}", tmp, tmp, tmp, f.GoName, res.GoName))
			continue
		}
		if f.Nullable {
			tmp := "null" + f.GoName
			switch f.BaseGoType {
			case "string":
				fmt.Fprintf(b, "\tvar %s sql.NullString\n", tmp)
				scanDests = append(scanDests, "&"+tmp)
				postScan = append(postScan, fmt.Sprintf("\tif %s.Valid {\n\t\tv := %s.String\n\t\trec.%s = &v\n\t}", tmp, tmp, f.GoName))
			case "int64", "int", "uint64":
				fmt.Fprintf(b, "\tvar %s sql.NullInt64\n", tmp)
				scanDests = append(scanDests, "&"+tmp)
				postScan = append(postScan, fmt.Sprintf("\tif %s.Valid {\n\t\tv := %s(%s.Int64)\n\t\trec.%s = &v\n\t}", tmp, f.BaseGoType, tmp, f.GoName))
			case "float64":
				fmt.Fprintf(b, "\tvar %s sql.NullFloat64\n", tmp)
				scanDests = append(scanDests, "&"+tmp)
				postScan = append(postScan, fmt.Sprintf("\tif %s.Valid {\n\t\tv := %s.Float64\n\t\trec.%s = &v\n\t}", tmp, tmp, f.GoName))
			case "bool":
				fmt.Fprintf(b, "\tvar %s sql.NullBool\n", tmp)
				scanDests = append(scanDests, "&"+tmp)
				postScan = append(postScan, fmt.Sprintf("\tif %s.Valid {\n\t\tv := %s.Bool\n\t\trec.%s = &v\n\t}", tmp, tmp, f.GoName))
			case "time.Time":
				fmt.Fprintf(b, "\tvar %s sql.NullTime\n", tmp)
				scanDests = append(scanDests, "&"+tmp)
				postScan = append(postScan, fmt.Sprintf("\tif %s.Valid {\n\t\tv := %s.Time\n\t\trec.%s = &v\n\t}", tmp, tmp, f.GoName))
			}
			continue
		}
		scanDests = append(scanDests, "&rec."+f.GoName)
	}

	fmt.Fprintf(b, "\tif err := row.Scan(%s); err != nil {\n\t\treturn %s{}, err\n\t}\n", strings.Join(scanDests, ", "), res.GoName)
	for _, stmt := range postScan {
		b.WriteString(stmt)
		b.WriteByte('\n')
	}
	b.WriteString("\treturn rec, nil\n}\n\n")
}

func emitSQLFilterParser(b *strings.Builder, res *ir.Resource) {
	fmt.Fprintf(b, "func parse%sFilterVal(raw, field string) (any, bool) {\n", res.GoName)
	b.WriteString("\tswitch field {\n")
	for _, name := range res.Filterable {
		f := res.FieldsByName[name]
		fmt.Fprintf(b, "\tcase %q:\n", f.Name)
		switch f.BaseGoType {
		case "int64":
			b.WriteString("\t\tv, err := strconv.ParseInt(raw, 10, 64)\n\t\treturn v, err == nil\n")
		case "int":
			b.WriteString("\t\tv, err := strconv.Atoi(raw)\n\t\treturn v, err == nil\n")
		case "uint64":
			b.WriteString("\t\tv, err := strconv.ParseUint(raw, 10, 64)\n\t\treturn v, err == nil\n")
		case "float64":
			b.WriteString("\t\tv, err := strconv.ParseFloat(raw, 64)\n\t\treturn v, err == nil\n")
		case "bool":
			b.WriteString("\t\tv, err := strconv.ParseBool(raw)\n\t\treturn v, err == nil\n")
		case "time.Time":
			b.WriteString("\t\tif t, err := time.Parse(time.RFC3339Nano, raw); err == nil {\n\t\t\treturn t, true\n\t\t}\n")
			b.WriteString("\t\tt, err := time.Parse(\"2006-01-02\", raw)\n\t\treturn t, err == nil\n")
		default:
			b.WriteString("\t\treturn raw, true\n")
		}
	}
	b.WriteString("\tdefault:\n\t\treturn nil, false\n")
	b.WriteString("\t}\n}\n\n")
}

func quoteSQLIdent(dialect, ident string) string {
	if dialect == "mysql" {
		return "`" + ident + "`"
	}
	return `"` + ident + `"`
}

func sqlPlaceholder(dialect string, pos int) string {
	if dialect == "postgres" {
		return fmt.Sprintf("$%d", pos)
	}
	return "?"
}

func escapeQuotes(s string) string {
	return strings.ReplaceAll(s, `"`, `\"`)
}
