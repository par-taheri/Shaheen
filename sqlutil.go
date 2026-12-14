package shaheen

import (
	"slices"
	"strconv"
	"strings"
)

// Dialect identifies a supported database/sql SQL dialect for generated stores.
type Dialect string

const (
	DialectPostgres Dialect = "postgres"
	DialectMySQL    Dialect = "mysql"
	DialectSQLite   Dialect = "sqlite"
)

// Placeholder formats a 1-based parameter placeholder for the target SQL dialect.
func (d Dialect) Placeholder(pos int) string {
	if d == DialectPostgres {
		return "$" + strconv.Itoa(pos)
	}
	return "?"
}

// QuoteIdent quotes a compile-time validated SQL identifier for the dialect.
// Callers must pass only static allowlisted column or table identifiers.
func (d Dialect) QuoteIdent(ident string) string {
	if d == DialectMySQL {
		return "`" + ident + "`"
	}
	return `"` + ident + `"`
}

// likeEscaper escapes SQL LIKE wildcard metacharacters using '!' so ESCAPE '!'
// behaves identically across PostgreSQL, MySQL, and SQLite without backslash
// string-literal ambiguity.
var likeEscaper = strings.NewReplacer(
	"!", "!!",
	"%", "!%",
	"_", "!_",
)

// SQLWhereBuilder accumulates parameterized WHERE predicates for generated
// database/sql Store implementations.
type SQLWhereBuilder struct {
	dialect Dialect
	clauses []string
	args    []any
}

// NewSQLWhereBuilder creates an empty SQLWhereBuilder for dialect.
func NewSQLWhereBuilder(dialect Dialect) *SQLWhereBuilder {
	return &SQLWhereBuilder{dialect: dialect}
}

// AddCond appends a parameterized comparison predicate (`col op ?`).
// Only static allowlisted columns and operators should be supplied.
func (b *SQLWhereBuilder) AddCond(column, op string, arg any) {
	pos := b.NextPos()
	b.clauses = append(b.clauses, b.dialect.QuoteIdent(column)+" "+op+" "+b.dialect.Placeholder(pos))
	b.args = append(b.args, arg)
}

// AddIn appends a parameterized IN list predicate. An empty slice produces a
// safe false predicate (`1 = 0`) so empty IN filters match zero rows.
func (b *SQLWhereBuilder) AddIn(column string, args []any) {
	if len(args) == 0 {
		b.clauses = append(b.clauses, "1 = 0")
		return
	}
	placeholders := make([]string, 0, len(args))
	for _, arg := range args {
		pos := b.NextPos()
		placeholders = append(placeholders, b.dialect.Placeholder(pos))
		b.args = append(b.args, arg)
	}
	b.clauses = append(b.clauses, b.dialect.QuoteIdent(column)+" IN ("+strings.Join(placeholders, ", ")+")")
}

// AddSearch appends a case-insensitive substring search group across columns.
func (b *SQLWhereBuilder) AddSearch(columns []string, query string) {
	if len(columns) == 0 || query == "" {
		return
	}
	pattern := "%" + likeEscaper.Replace(query) + "%"
	parts := make([]string, 0, len(columns))
	if b.dialect == DialectPostgres {
		pos := b.NextPos()
		ph := b.dialect.Placeholder(pos)
		b.args = append(b.args, pattern)
		for _, col := range columns {
			parts = append(parts, b.dialect.QuoteIdent(col)+" ILIKE "+ph+" ESCAPE '!'")
		}
	} else {
		lowerPattern := strings.ToLower(pattern)
		for _, col := range columns {
			pos := b.NextPos()
			ph := b.dialect.Placeholder(pos)
			b.args = append(b.args, lowerPattern)
			parts = append(parts, "LOWER("+b.dialect.QuoteIdent(col)+") LIKE "+ph+" ESCAPE '!'")
		}
	}
	b.clauses = append(b.clauses, "("+strings.Join(parts, " OR ")+")")
}

// WhereSQL returns the assembled WHERE clause prefixed with " WHERE ", or an
// empty string when no predicates were added.
func (b *SQLWhereBuilder) WhereSQL() string {
	if len(b.clauses) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(b.clauses, " AND ")
}

// Args returns a defensive copy of the bound query arguments.
func (b *SQLWhereBuilder) Args() []any {
	return slices.Clone(b.args)
}

// NextPos returns the 1-based index of the next bound parameter placeholder.
func (b *SQLWhereBuilder) NextPos() int {
	return len(b.args) + 1
}
