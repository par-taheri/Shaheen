package codegen

import (
	"strconv"
	"strings"

	"github.com/par-taheri/shaheen/internal/ir"
)

func emitSchemaFile(prog *ir.Program) (string, error) {
	var b strings.Builder
	writeHeader(&b, prog.Package, []string{"strings"})

	b.WriteString("// SchemaJSON contains the pre-compiled Simurgh Protocol v1.6.0 JSON manifest.\n")
	b.WriteString("var SchemaJSON = []byte(")
	b.WriteString(strconv.Quote(string(prog.SchemaJSON)))
	b.WriteString(")\n\n")

	b.WriteString("var scriptTagReplacer = strings.NewReplacer(\"</script\", \"<\\\\/script\", \"</SCRIPT\", \"<\\\\/SCRIPT\")\n\n")
	b.WriteString("// SchemaScriptTag returns the zero-fetch embedded Simurgh schema script element\n")
	b.WriteString("// ready for direct injection into index.html.\n")
	b.WriteString("func SchemaScriptTag() string {\n")
	b.WriteString("\tsafe := scriptTagReplacer.Replace(string(SchemaJSON))\n")
	b.WriteString("\treturn \"<script id=\\\"simurgh-schema\\\" type=\\\"application/json\\\">\\n\" + safe + \"\\n</script>\"\n")
	b.WriteString("}\n")

	return b.String(), nil
}
