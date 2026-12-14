package codegen_test

import (
	"testing"

	"github.com/par-taheri/shaheen/internal/ast"
	"github.com/par-taheri/shaheen/internal/codegen"
	"github.com/par-taheri/shaheen/internal/ir"
	"github.com/par-taheri/shaheen/internal/parser"
	"github.com/par-taheri/shaheen/internal/validator"
)

func BenchmarkCompilePipeline(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		f, pDiags := parser.ParseFile("bench.heen", e2eHeenSchema)
		if pDiags.HasErrors() {
			b.Fatal(pDiags.Error())
		}
		s := &ast.Schema{Files: []*ast.File{f}}
		if vDiags := validator.Validate(s); vDiags.HasErrors() {
			b.Fatal(vDiags.Error())
		}
		prog, err := ir.Build(s, "postgres")
		if err != nil {
			b.Fatal(err)
		}
		if _, err := codegen.Generate(prog); err != nil {
			b.Fatal(err)
		}
	}
}
