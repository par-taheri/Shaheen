package codegen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/par-taheri/shaheen/internal/ir"
)

func emitStoreFile(prog *ir.Program) (string, error) {
	needsTime := false
	for _, res := range prog.Resources {
		if res.PK != nil && res.PK.NeedsTime {
			needsTime = true
		}
		for _, lk := range res.ReferencedLookups {
			if lk.ValueField.NeedsTime {
				needsTime = true
			}
		}
	}

	imports := []string{"context"}
	if needsTime {
		imports = append(imports, "time")
	}
	slices.Sort(imports)
	imports = append(imports, "github.com/par-taheri/shaheen")

	var b strings.Builder
	writeHeader(&b, prog.Package, imports)

	b.WriteString("// Stores aggregates typed persistence interfaces for all registered resources.\n")
	b.WriteString("type Stores struct {\n")
	for _, res := range prog.Resources {
		fmt.Fprintf(&b, "\t%s %sStore\n", res.GoName, res.GoName)
	}
	b.WriteString("}\n\n")

	for _, res := range prog.Resources {
		pkType := res.PK.BaseGoType
		fmt.Fprintf(&b, "// %sStore defines the typed persistence contract for %s.\n", res.GoName, res.Name)
		fmt.Fprintf(&b, "type %sStore interface {\n", res.GoName)
		fmt.Fprintf(&b, "\tList(ctx context.Context, params shaheen.ListParams) ([]%s, int64, error)\n", res.GoName)
		fmt.Fprintf(&b, "\tGet(ctx context.Context, id %s) (%s, error)\n", pkType, res.GoName)
		fmt.Fprintf(&b, "\tCreate(ctx context.Context, rec %s) (%s, error)\n", res.GoName, res.GoName)
		fmt.Fprintf(&b, "\tUpdate(ctx context.Context, id %s, rec %s) (%s, error)\n", pkType, res.GoName, res.GoName)
		fmt.Fprintf(&b, "\tDelete(ctx context.Context, id %s) error\n", pkType)
		fmt.Fprintf(&b, "\tExists(ctx context.Context, field string, value any, excludeID *%s) (bool, error)\n", pkType)
		for _, lk := range res.ReferencedLookups {
			fmt.Fprintf(&b, "\t%s(ctx context.Context, keys []%s) (map[%s]string, error)\n", lk.MethodName, lk.ValueField.BaseGoType, lk.ValueField.BaseGoType)
		}
		b.WriteString("}\n\n")
	}

	return b.String(), nil
}
