// Package ui embeds the compiled Simurgh Panel v1.6.0 frontend bundle so Go
// applications can serve the admin dashboard offline using shaheen.NewUIHandler.
package ui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var embedded embed.FS

// DistFS returns the embedded Simurgh Panel distribution rooted at dist/.
func DistFS() fs.FS {
	sub, err := fs.Sub(embedded, "dist")
	if err != nil {
		// "dist" is statically embedded via //go:embed all:dist.
		panic(err)
	}
	return sub
}
