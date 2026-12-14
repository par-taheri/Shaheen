package shaheen_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestZeroRuntimeReflect enforces AGENTS.md's hard zero-reflection invariant:
// non-test files in package shaheen and internal/* must never import "reflect".
func TestZeroRuntimeReflect(t *testing.T) {
	t.Parallel()

	var files []string
	rootFiles, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("glob root: %v", err)
	}
	files = append(files, rootFiles...)

	for _, dir := range []string{"internal", "cmd", "examples", "ui"} {
		err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if !d.IsDir() && strings.HasSuffix(d.Name(), ".go") {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}

	if len(files) == 0 {
		t.Fatal("no Go source files found")
	}

	fset := token.NewFileSet()
	checked := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		checked++
		f, err := parser.ParseFile(fset, file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}
		for _, imp := range f.Imports {
			if imp.Path.Value == `"reflect"` {
				t.Fatalf("%s imports forbidden package \"reflect\"", file)
			}
		}
	}
	if checked == 0 {
		t.Fatal("expected at least one non-test .go file to check")
	}
}
