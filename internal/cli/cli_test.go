package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/par-taheri/shaheen/internal/cli"
)

func TestCLIWorkflow(t *testing.T) {
	t.Parallel()

	t.Run("version", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		code := cli.Run([]string{"version"}, &out, &errBuf)
		if code != 0 || !strings.Contains(out.String(), "shaheen ") {
			t.Fatalf("version failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
		}
	})

	t.Run("check valid and invalid", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		validPath := filepath.Join(dir, "ok.heen")
		if err := os.WriteFile(validPath, []byte(`resource user { field id number @pk }`), 0o600); err != nil {
			t.Fatal(err)
		}

		var out, errBuf bytes.Buffer
		if code := cli.Run([]string{"check", "-in", validPath}, &out, &errBuf); code != 0 || strings.TrimSpace(out.String()) != "OK" {
			t.Fatalf("check valid failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
		}

		badPath := filepath.Join(dir, "bad.heen")
		if err := os.WriteFile(badPath, []byte(`resource user { field email string }`), 0o600); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		errBuf.Reset()
		if code := cli.Run([]string{"check", "-in", badPath}, &out, &errBuf); code != 1 || !strings.Contains(errBuf.String(), "@pk") {
			t.Fatalf("check invalid expected exit 1 with @pk diagnostic: code=%d err=%q", code, errBuf.String())
		}
	})

	t.Run("generate with sql override", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		schemaPath := filepath.Join(dir, "app.heen")
		outDir := filepath.Join(dir, "admin")
		if err := os.WriteFile(schemaPath, []byte(`
schema { package "admin" }
resource user {
  field id number @pk @readonly
  field email string @required @unique
}
`), 0o600); err != nil {
			t.Fatal(err)
		}

		var out, errBuf bytes.Buffer
		code := cli.Run([]string{"generate", "-in", schemaPath, "-out", outDir, "-sql", "postgres"}, &out, &errBuf)
		if code != 0 {
			t.Fatalf("generate failed: code=%d err=%q", code, errBuf.String())
		}

		for _, name := range []string{"schema_gen.go", "types_gen.go", "store_gen.go", "handler_gen.go", "sql_gen.go"} {
			if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
				t.Fatalf("expected %s to exist: %v", name, err)
			}
		}
	})
}
