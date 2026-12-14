package ui_test

import (
	"io/fs"
	"testing"

	"github.com/par-taheri/shaheen/ui"
)

func TestDistFSContainsSimurghAssets(t *testing.T) {
	t.Parallel()

	dist := ui.DistFS()
	for _, path := range []string{"index.html", "simurgh-logo.svg", "assets/scripts.js", "assets/style.css"} {
		info, err := fs.Stat(dist, path)
		if err != nil {
			t.Fatalf("missing embedded asset %q: %v", path, err)
		}
		if info.Size() == 0 {
			t.Fatalf("embedded asset %q is empty", path)
		}
	}
}
