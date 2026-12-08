package theme

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoSurfacePaintsItsOwnSelection guards the one row-selection token. Quick
// open, the command palette and the backlinks each hard-coded a blue that was
// neither the accent nor the faded row tint; a colour literal in a view is how
// that happened, so the module is not allowed to spell it again. Views ask
// theme.RowSelected (and theme.RowHover for a row's wash) instead.
func TestNoSurfacePaintsItsOwnSelection(t *testing.T) {
	// Spelled in parts so this guard does not match itself.
	needle := strings.Join([]string{"107,", "147,", "255"}, " ")
	var files []string
	err := filepath.WalkDir("../..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if path == "../.." {
				// The module root, whose name is the parent segment.
				return nil
			}
			if name := entry.Name(); name == "testdata" || name == "node_modules" || name == "tools" || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		if strings.Contains(string(body), needle) {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking the module: %v", err)
	}
	if len(files) > 0 {
		t.Fatalf("these files paint a selection colour of their own instead of theme.RowSelected: %v", files)
	}
}
