// Package cli implements the shaheen command-line compiler (`generate`, `check`,
// and `version` subcommands) invoked via `go tool shaheen`.
package cli

import (
	"flag"
	"fmt"
	"io"

	"github.com/par-taheri/shaheen/internal/codegen"
	"github.com/par-taheri/shaheen/internal/ir"
	"github.com/par-taheri/shaheen/internal/parser"
	"github.com/par-taheri/shaheen/internal/validator"
)

// Version identifies the current Shaheen CLI release.
const Version = "0.1.0-dev"

// Run executes the shaheen CLI with args and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}

	switch args[0] {
	case "generate":
		return runGenerate(args[1:], stdout, stderr)
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "version", "-v", "--version":
		fmt.Fprintf(stdout, "shaheen %s\n", Version)
		return 0
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown subcommand %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func runGenerate(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("generate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	inPath := fs.String("in", ".", "path to .heen file or schema directory")
	outDir := fs.String("out", ".", "output directory for generated Go files")
	sqlDialect := fs.String("sql", "", "optional SQL dialect override (none|postgres|mysql|sqlite)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	if *sqlDialect != "" {
		switch *sqlDialect {
		case "none", "postgres", "mysql", "sqlite":
		default:
			fmt.Fprintf(stderr, "unsupported -sql dialect %q (expected none, postgres, mysql, or sqlite)\n", *sqlDialect)
			return 2
		}
	}

	schema, parseDiags := parser.ParsePath(*inPath)
	if parseDiags.HasErrors() {
		fmt.Fprintln(stderr, parseDiags.Error())
		return 1
	}

	if valDiags := validator.Validate(schema); valDiags.HasErrors() {
		fmt.Fprintln(stderr, valDiags.Error())
		return 1
	}

	prog, err := ir.Build(schema, *sqlDialect)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}

	files, err := codegen.Generate(prog)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}

	if err := codegen.WriteFiles(*outDir, files); err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}

	for _, f := range files {
		fmt.Fprintf(stdout, "generated %s\n", f.Name)
	}
	return 0
}

func runCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	inPath := fs.String("in", ".", "path to .heen file or schema directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	schema, parseDiags := parser.ParsePath(*inPath)
	if parseDiags.HasErrors() {
		fmt.Fprintln(stderr, parseDiags.Error())
		return 1
	}

	if valDiags := validator.Validate(schema); valDiags.HasErrors() {
		fmt.Fprintln(stderr, valDiags.Error())
		return 1
	}

	fmt.Fprintln(stdout, "OK")
	return 0
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  shaheen generate -in <path> -out <dir> [-sql none|postgres|mysql|sqlite]")
	fmt.Fprintln(w, "  shaheen check -in <path>")
	fmt.Fprintln(w, "  shaheen version")
}
