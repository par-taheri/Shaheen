// Command shaheen compiles .heen schema files into zero-reflection Go code
// and Simurgh Protocol v1.6.0 manifests.
package main

import (
	"os"

	"github.com/par-taheri/shaheen/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
