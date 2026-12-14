package shaheen_test

import (
	"reflect"
	"testing"

	"github.com/par-taheri/shaheen"
)

func TestDialectPlaceholdersAndQuoting(t *testing.T) {
	t.Parallel()

	if got := shaheen.DialectPostgres.Placeholder(3); got != "$3" {
		t.Fatalf("postgres placeholder = %q, want $3", got)
	}
	if got := shaheen.DialectMySQL.Placeholder(3); got != "?" {
		t.Fatalf("mysql placeholder = %q, want ?", got)
	}
	if got := shaheen.DialectSQLite.Placeholder(3); got != "?" {
		t.Fatalf("sqlite placeholder = %q, want ?", got)
	}

	if got := shaheen.DialectPostgres.QuoteIdent("users"); got != `"users"` {
		t.Fatalf("postgres ident = %q", got)
	}
	if got := shaheen.DialectMySQL.QuoteIdent("users"); got != "`users`" {
		t.Fatalf("mysql ident = %q", got)
	}
}

func TestSQLWhereBuilder(t *testing.T) {
	t.Parallel()

	b := shaheen.NewSQLWhereBuilder(shaheen.DialectPostgres)
	if b.WhereSQL() != "" || b.NextPos() != 1 {
		t.Fatal("expected empty builder initially")
	}

	b.AddCond("published", "=", true)
	b.AddIn("status", []any{"open", "in_progress"})
	b.AddSearch([]string{"title", "content"}, "100%_test!")

	wantSQL := ` WHERE "published" = $1 AND "status" IN ($2, $3) AND ("title" ILIKE $4 ESCAPE '!' OR "content" ILIKE $4 ESCAPE '!')`
	if got := b.WhereSQL(); got != wantSQL {
		t.Fatalf("WhereSQL =\n%s\nwant:\n%s", got, wantSQL)
	}

	wantArgs := []any{true, "open", "in_progress", "%100!%!_test!!%"}
	args := b.Args()
	if !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("Args = %#v, want %#v", args, wantArgs)
	}
	if b.NextPos() != 5 {
		t.Fatalf("NextPos = %d, want 5", b.NextPos())
	}

	// Mutating returned slice must not affect builder state.
	args[0] = "tampered"
	if b.Args()[0] != true {
		t.Fatal("Args did not return defensive copy")
	}

	emptyIn := shaheen.NewSQLWhereBuilder(shaheen.DialectSQLite)
	emptyIn.AddIn("id", nil)
	if emptyIn.WhereSQL() != " WHERE 1 = 0" {
		t.Fatalf("empty AddIn = %q", emptyIn.WhereSQL())
	}
}
