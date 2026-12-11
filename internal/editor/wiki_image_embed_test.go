package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// wikiPictureHarness opens a document whose only picture is written as a wiki
// embed, waits for it to paint, and returns the embed's source offset.
func wikiPictureHarness(t *testing.T, w, height int, suffix string) (*harness, int) {
	t.Helper()
	dir, name := writePicture(t, w, height, pictureInk)
	src := "before\n\n![[" + name + suffix + "]]\n\nafter the picture, a paragraph long enough to read as the next block"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir, opts.VimBlockWalk = dir, VimWalkLines
	h.e.SetOptions(opts)
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
			return h, strings.Index(src, "![[")
		}
		if time.Now().After(deadline) {
			t.Fatal("the embed did not render as a picture")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// TestWikiImageEmbedIsTheSamePictureAsMarkdown pins the whole appearance: the
// embed is one picture block, its slot is the column, its pixels are painted in
// that slot, and nothing on it reads as a link.
func TestWikiImageEmbedIsTheSamePictureAsMarkdown(t *testing.T) {
	for _, tc := range []struct {
		name   string
		suffix string
		wantW  float32
	}{
		{"plain target", "", 0},
		{"width label", "|300", 300},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, imageAt := wikiPictureHarness(t, 120, 80, tc.suffix)
			leaf := h.e.leafAt(imageAt)
			if leaf == nil || !h.e.pictureBlock(leaf) {
				t.Fatalf("the embed is not a picture block: %+v", leaf)
			}
			obj, slot, pic, ok := h.e.pictureGeometry(leaf)
			if !ok {
				t.Fatal("the embed has no picture slot")
			}
			if abs(slot.W-h.e.colW) > .5 {
				t.Fatalf("the slot is %.1f wide, want the column's %.1f", slot.W, h.e.colW)
			}
			if tc.wantW > 0 && abs(obj.w-tc.wantW) > .5 {
				t.Fatalf("the picture is %.1f wide, want the label's %.1f", obj.w, tc.wantW)
			}
			wantAlt := filepath.Base("picture.png")
			if obj.alt != wantAlt {
				t.Fatalf("the picture's alt is %q, want the target's name %q", obj.alt, wantAlt)
			}
			// The picture's pixels are where the slot places them.
			ink := pictureInkBounds(t, h)
			want := ui.Rect{X: h.e.elemRect.X + pic.X, Y: h.e.elemRect.Y + pic.Y - h.e.scroll.Y, W: pic.W, H: pic.H}
			if abs(ink.X-want.X) > 1 || abs(ink.Y-want.Y) > 1 || abs(ink.W-want.W) > 1 || abs(ink.H-want.H) > 1 {
				t.Fatalf("the picture painted at %+v, want its box %+v", ink, want)
			}
			// It is the picture, not a link: no link ink, no label, no
			// underline, and no click target.
			if got := h.e.linkAt(imageAt + 2); got != "" {
				t.Fatalf("the embed still acts as a link to %q", got)
			}
			for _, p := range leaf.view.disp.pieces {
				if strings.Contains(p.text, "picture.png") {
					t.Fatalf("the block draws its target as text: %q", p.text)
				}
				if p.span.Underline || p.span.DottedUnderline {
					t.Fatalf("the block has link decoration: %+v", p.span)
				}
			}
			if got := leaf.view.disp.text; got != "￼" {
				t.Fatalf("the block's display is %q, want the object alone", got)
			}
		})
	}
}

// TestWikiImageEmbedInAFolderIsStillThePicture: the target is a path in the
// vault, like the attachments folder an embed usually names.
func TestWikiImageEmbedInAFolderIsStillThePicture(t *testing.T) {
	dir, name := writePicture(t, 120, 80, pictureInk)
	sub := filepath.Join(dir, "Attachments")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, name), filepath.Join(sub, name)); err != nil {
		t.Fatal(err)
	}
	tag := "![[Attachments/" + name + "]]"
	h := newHarness(t, "before\n\n"+tag+"\n\nafter")
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	at := strings.Index(h.e.Source(), "![[")
	h.frame()
	h.frame()
	leaf := h.e.leafAt(at)
	if leaf == nil || !h.e.pictureBlock(leaf) {
		t.Fatal("the embed of a file in a folder is not a picture block")
	}
	obj, _, _, ok := h.e.pictureGeometry(leaf)
	if !ok || !strings.HasSuffix(obj.imagePath, filepath.Join("Attachments", name)) {
		t.Fatalf("the embed resolved to %q, want the folder's file", obj.imagePath)
	}
	if obj.alt != name {
		t.Fatalf("the picture's alt is %q, want the file's name %q", obj.alt, name)
	}
}

// TestWikiImageAliasIsTheAlt: the wiki alias becomes the picture's alt the way
// Markdown's alt does, and the target's own name is used when there is none.
func TestWikiImageAliasIsTheAlt(t *testing.T) {
	dir, name := writePicture(t, 120, 80, pictureInk)
	h := newHarness(t, "before\n\n![[local/"+name+"|A caption]]\n\nafter")
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the embed did not render as a picture")
		}
		time.Sleep(2 * time.Millisecond)
	}
	obj := h.e.imageHits[0].obj
	if obj == nil || obj.alt != "A caption" {
		t.Fatalf("the picture's alt is %q, want the wiki alias", obj.alt)
	}
}

// TestWikiNoteEmbedStaysANoteEmbed: only an image target changes; a note embed
// and a canvas file keep their own behaviour.
func TestWikiNoteEmbedStaysANoteEmbed(t *testing.T) {
	const host = "Host paragraph.\n\n![[Projects/Target]]\n\nHost tail."
	h := newHarness(t, host)
	configureWikiEmbed(h, func(_, _ string) (string, string, bool) {
		return "/vault/Projects/Target.md", embeddedNoteMarkdown, true
	})
	at := strings.Index(host, "![[")
	if h.e.pictureBlock(h.e.leafAt(at)) {
		t.Fatal("a note embed became a picture block")
	}
	if obj := findEmbeddedNoteObject(h.e); obj == nil || obj.embed == nil {
		t.Fatal("the note embed lost its transclusion")
	}
	if len(h.e.imageHits) != 0 {
		t.Fatalf("a note embed produced %d image hits", len(h.e.imageHits))
	}
}

func TestWikiCanvasEmbedIsNotAPicture(t *testing.T) {
	const src = "before\n\n![[x.canvas]]\n\nafter"
	h := newHarness(t, src)
	at := strings.Index(src, "![[")
	if h.e.pictureBlock(h.e.leafAt(at)) {
		t.Fatal("a canvas embed became a picture block")
	}
	if len(h.e.imageHits) != 0 {
		t.Fatalf("a canvas embed produced %d image hits", len(h.e.imageHits))
	}
	if got := editorDisplayText(h.e); !strings.Contains(got, "x.canvas") {
		t.Fatalf("the canvas embed does not read as its label: %q", got)
	}
}

// TestWikiImageEmbedSourceRoundTrips: entering the block shows the embed's own
// bytes, editing them writes them verbatim, and undo restores them.
func TestWikiImageEmbedSourceRoundTrips(t *testing.T) {
	h, imageAt := wikiPictureHarness(t, 300, 300, "")
	before := h.e.Source()
	leaf := h.e.leafAt(imageAt)
	if !h.e.pictureBlock(leaf) {
		t.Fatal("the embed is not a picture block")
	}
	h.e.toggleSource(leaf)
	settlePictureSource(h)
	if got := strings.SplitN(h.e.leafAt(imageAt).view.disp.text, "\n", 2)[0]; got != "![[picture.png]]" {
		t.Fatalf("the entered line holds %q, want the wiki source", got)
	}
	// Editing in the target changes the document's own bytes.
	at := imageAt + len("![[pic")
	h.caretAt(at)
	h.typ("X")
	want := before[:at] + "X" + before[at:]
	if got := h.e.Source(); got != want {
		t.Fatalf("typing in the entered line gave %q, want %q", got, want)
	}
	h.e.Undo()
	h.frame()
	if got := h.e.Source(); got != before {
		t.Fatalf("undo gave %q, want the original embed", got)
	}
}

// TestMissingWikiImageStillGetsTheSlot: an embed of a file that is not there
// keeps the picture block and its column, as a missing Markdown image does.
func TestMissingWikiImageStillGetsTheSlot(t *testing.T) {
	dir := t.TempDir()
	h := newHarness(t, "before\n\n![[gone.png]]\n\nafter")
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	at := strings.Index(h.e.Source(), "![[")
	h.frame()
	leaf := h.e.leafAt(at)
	if leaf == nil || !h.e.pictureBlock(leaf) {
		t.Fatal("a missing embed is not a picture block")
	}
	obj, slot, _, ok := h.e.pictureGeometry(leaf)
	if !ok || abs(slot.W-h.e.colW) > .5 {
		t.Fatalf("a missing embed has no column-wide slot: %+v", slot)
	}
	if obj.bmp != nil || !strings.HasSuffix(obj.imagePath, "gone.png") {
		t.Fatalf("the missing picture is not the placeholder: path=%q bmp=%v", obj.imagePath, obj.bmp != nil)
	}
}

// TestWikiImageBlockIsClickedAndWalkedLikeAnImage: the press selects the block
// the way it selects an image, and Vim's walk enters it and shows its source.
func TestWikiImageBlockIsClickedAndWalkedLikeAnImage(t *testing.T) {
	h, imageAt := wikiPictureHarness(t, 300, 300, "")
	h.e.SetKeymap("vim")
	if len(h.e.imageHits) == 0 {
		t.Fatal("the embed has no picture hit")
	}
	hit := h.e.imageHits[0]
	h.tt.ClickAt(hit.box.X+hit.box.W/2, hit.box.Y+hit.box.H/2)
	h.frame()
	if want := "![[picture.png]]"; h.e.SelectedText() != want {
		t.Fatalf("clicking the picture selected %q, want the block %q", h.e.SelectedText(), want)
	}
	if h.e.selectedObject == nil {
		t.Fatal("the click did not pick the picture block")
	}
	if _, ok := pictureSourceAction(h, h.e.leafAt(imageAt)); !ok {
		t.Fatal("the picture block has no source action")
	}

	moveVimIntoPicture(t, h, imageAt, VimWalkLines)
	settlePictureSource(h)
	if got := strings.SplitN(h.e.leafAt(imageAt).view.disp.text, "\n", 2)[0]; got != "![[picture.png]]" {
		t.Fatalf("Vim's entered line holds %q, want the wiki source", got)
	}
}

// TestWikiImageResizeWritesTheWikiWidth: the grip's commit reuses the image
// path and writes the wiki's own `|width` suffix, not Markdown's.
func TestWikiImageResizeWritesTheWikiWidth(t *testing.T) {
	h, imageAt := wikiPictureHarness(t, 300, 200, "")
	if _, _, _, ok := h.e.pictureGeometry(h.e.leafAt(imageAt)); !ok {
		t.Fatal("the embed has no picture slot")
	}
	h.e.resizeImageSource(h.e.imageHits[0], 200)
	h.frame()
	want := "![[picture.png|200]]"
	if got := h.e.Source(); !strings.Contains(got, want) {
		t.Fatalf("the resize wrote %q, want the wiki's %q", got, want)
	}
	if obj2, _, _, ok := h.e.pictureGeometry(h.e.leafAt(imageAt)); !ok || abs(obj2.w-200) > .5 {
		t.Fatalf("the resized picture is not 200 wide: %+v", obj2)
	}
}
