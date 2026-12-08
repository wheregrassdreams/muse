package nativeui

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/library"
	"github.com/wheregrassdreams/tarn/platform"
	vaultfilesapp "github.com/wheregrassdreams/tarn/vault/files"
)

// TestACardDraggedIntoAFolderShrinksItsCopyAndFadesItsSlot: dragging an
// overview card over a folder target shrinks the copy to the hand and fades
// the card left in its slot — the neighbour keeps its resting ink — and the
// drop itself still lands in the folder.
func TestACardDraggedIntoAFolderShrinksItsCopyAndFadesItsSlot(t *testing.T) {
	root := t.TempDir()
	for _, f := range []struct{ dir, name string }{
		{"Projects/Atlas", "Design Notes.md"},
		{"", "Home.md"},
	} {
		dir := filepath.Join(root, filepath.FromSlash(f.dir))
		if f.dir != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		} else {
			dir = root
		}
		body := "# " + f.name + "\n\nBody text for the preview.\n"
		if f.name == "Home.md" {
			body = "# Home.md\n\nHomespun preview sentence.\n"
		}
		if err := os.WriteFile(filepath.Join(dir, f.name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, tt, _ := runtimeFixtureAt(t, root, filepath.Join(root, "Home.md"))
	// The drop's mover: real file operations over the fixture vault, with
	// trash-clean renames like the other fixtures use.
	a.SetDependencies(Dependencies{
		FileOperations: vaultfilesapp.NewFileOperations(platform.NewVaultFileSystem(func(path string) error {
			return os.RemoveAll(path)
		})),
	})
	tt.Frame()
	a.toggleSidebarFolder("Projects")
	a.toggleSidebarFolder("Projects/Atlas")
	a.selectCollection(library.IDAll)
	tt.Frame()
	tt.Frame()

	card, ok := tt.Find("Homespun preview sentence.")
	if !ok {
		t.Fatalf("the Home card body is missing; texts=%v", tt.Texts())
	}
	neighbour, ok := tt.Find("Body text for the preview.")
	if !ok {
		t.Fatalf("the Design Notes card body is missing; texts=%v", tt.Texts())
	}
	atlas, ok := tt.Find("Atlas")
	if !ok {
		t.Fatalf("the Atlas row is missing")
	}

	// The fade reads anywhere on the carried card's sheet; the neighbour's
	// own sheet must not move a pixel.
	type rectRange = struct{ x0, x1, y0, y1 int }
	changed := func(rest, during *image.RGBA, r rectRange) int {
		n := 0
		for y := r.y0; y < r.y1; y += 2 {
			for x := r.x0; x < r.x1; x += 2 {
				if rest.RGBAAt(x, y) != during.RGBAAt(x, y) {
					n++
				}
			}
		}
		return n
	}
	cardRect := rectRange{int(card.X) + 4, int(card.X+card.W) - 4, int(card.Y) + 4, int(card.Y+card.H) - 4}
	nearRect := rectRange{int(neighbour.X) + 4, int(neighbour.X+neighbour.W) - 4, int(neighbour.Y) + 4, int(neighbour.Y+neighbour.H) - 4}
	rest := tt.Image()

	tt.Press(card.X+card.W/2, card.Y+card.H/2)
	tt.Move(card.X+card.W/2+6, card.Y+card.H/2+6)
	tt.Frame()
	for step := 1; step <= 5; step++ {
		f := float32(step) / 5
		tt.Move(card.X+(atlas.X+60-card.X)*f, card.Y+(atlas.Y+atlas.H/2-card.Y)*f)
		tt.Frame()
	}
	tt.Frame()
	tt.Frame()
	during := tt.Image()

	if n := changed(rest, during, cardRect); n < 8 {
		t.Fatalf("the carried card did not fade in its slot (%d sampled pixels changed)", n)
	}
	if n := changed(rest, during, nearRect); n != 0 {
		t.Fatalf("the neighbour card moved with the drag (%d sampled pixels changed)", n)
	}

	// The drop lands: Home.md moves into the folder the scope showed. The
	// mover may reconcile the vault a beat later, so poll with frames.
	tt.Release(atlas.X+60, atlas.Y+atlas.H/2)
	moved := false
	for i := 0; i < 100 && !moved; i++ {
		tt.Frame()
		if _, err := os.Stat(filepath.Join(root, "Projects", "Atlas", "Home.md")); err == nil {
			moved = true
		}
	}
	if !moved {
		t.Fatalf("the dropped card's note did not move into the folder")
	}
	if _, err := os.Stat(filepath.Join(root, "Home.md")); err == nil {
		t.Fatal("the dropped note is still at the root")
	}
}
